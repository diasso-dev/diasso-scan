#!/usr/bin/env python3
"""Pack the released binaries for PyPI (one wheel per platform) and npm (one tarball with all of them).
Nothing is compiled or downloaded here, and neither package runs an install script.
Usage: registry_packages.py vX.Y.Z RELEASE_DIR OUT_DIR   (RELEASE_DIR holds checksums.txt and the archives)"""
import base64, hashlib, io, json, os, re, sys, tarfile, zipfile

WHEEL = {  # Go binaries are static on Linux, so one wheel serves glibc and musl. Go 1.26 needs macOS 12.
    "linux_amd64": "manylinux2014_x86_64.manylinux_2_17_x86_64.musllinux_1_1_x86_64",
    "linux_arm64": "manylinux2014_aarch64.manylinux_2_17_aarch64.musllinux_1_1_aarch64",
    "darwin_amd64": "macosx_12_0_x86_64", "darwin_arm64": "macosx_12_0_arm64",
    "windows_amd64": "win_amd64", "windows_arm64": "win_arm64"}
SUMMARY = "Finds the AI models in your code that get shut off, with the file and line. Also lists the AI vendors your code calls."
README = """# Diasso Scan

Finds the AI models in your code that get shut off, with the file and line. Also lists the AI vendors your code calls.

```sh
{run} path/to/repo
```

When a vendor has named the day a model stops, you get that date with the model, and the replacement if the vendor names one. To ask about one model: `{run} end-date gpt-4o`. To hear about the next one, run the [weekly GitHub Action](https://github.com/diasso-dev/diasso-scan#github-action-hear-about-it-before-a-model-stops). It opens an issue in your repo.

It also shows which AI vendors and models are in a repo, where the code calls them, and which of them get prompts or user data. It covers LLM APIs like OpenAI and Anthropic, plus vector stores and tracing tools. With `--cyclonedx` it also writes a CycloneDX 1.6 AI-BOM. From the same scan it writes an AI subprocessor list and draft answers to AI security questionnaire rows. It reads files only. It doesn't run your code or call any vendor.

This package holds the same binaries as the [GitHub release](https://github.com/diasso-dev/diasso-scan/releases). There is no install script.

To fail a pull request that adds an AI vendor, use the [GitHub Action](https://github.com/diasso-dev/diasso-scan/blob/main/docs/github-action.md). As an MCP server: `{run} mcp`.

Docs and source: https://github.com/diasso-dev/diasso-scan (MIT)

<!-- mcp-name: io.github.diasso-dev/diasso-scan -->
"""
LAUNCHER = """#!/usr/bin/env node
const { spawnSync } = require('child_process');
const os = { linux: 'linux', darwin: 'darwin', win32: 'windows' }[process.platform];
const arch = { x64: 'amd64', arm64: 'arm64' }[process.arch];
if (!os || !arch) {
  console.error(`diasso-scan: no binary for ${process.platform} ${process.arch}`);
  process.exit(2);
}
const bin = require('path').join(__dirname, `${os}_${arch}`, os === 'windows' ? 'diasso-scan.exe' : 'diasso-scan');
const r = spawnSync(bin, process.argv.slice(2), { stdio: 'inherit' });
if (r.error) console.error(`diasso-scan: ${r.error.message}`);
process.exit(r.status === null ? 2 : r.status);
"""


LEGAL = ("LICENSE", "NOTICE")


def binaries(version, rel):
    """platform -> (binary, {LICENSE, NOTICE}), each archive checked against checksums.txt."""
    sums = dict(reversed(l.split()) for l in open(os.path.join(rel, "checksums.txt")) if l.strip())
    out = {}
    for plat in WHEEL:
        win = plat.startswith("windows")
        name = f"diasso-scan_{version}_{plat}" + (".zip" if win else ".tar.gz")
        data = open(os.path.join(rel, name), "rb").read()
        if hashlib.sha256(data).hexdigest() != sums[name]:
            sys.exit(f"checksum mismatch: {name}")
        if win:
            z = zipfile.ZipFile(io.BytesIO(data))
            out[plat] = z.read("diasso-scan.exe"), {n: z.read(n) for n in LEGAL}
        else:
            t = tarfile.open(fileobj=io.BytesIO(data))
            out[plat] = t.extractfile("diasso-scan").read(), {n: t.extractfile(n).read() for n in LEGAL}
    return out


def wheel(version, plat, binary, legal, out):
    info, exe = f"diasso_scan-{version}.dist-info", "diasso-scan" + (".exe" if plat.startswith("windows") else "")
    tags = "".join(f"Tag: py3-none-{t}\n" for t in WHEEL[plat].split("."))
    meta = (f"Metadata-Version: 2.4\nName: diasso-scan\nVersion: {version}\nSummary: {SUMMARY}\nAuthor: Diasso\n"
            "License-Expression: MIT\nLicense-File: LICENSE\nLicense-File: NOTICE\nRequires-Python: >=3.8\nKeywords: model-deprecation,ai,llm,ai-vendors,llm-models,inventory,ai-bom,sbom,static-analysis,subprocessors,security,compliance\n"
            "Project-URL: Homepage, https://diasso.dev\nProject-URL: Source, https://github.com/diasso-dev/diasso-scan\n"
            f"Description-Content-Type: text/markdown\n\n{README.format(run='uvx diasso-scan')}")
    files = [(f"diasso_scan-{version}.data/scripts/{exe}", binary, 0o755), *((f"{info}/licenses/{n}", d, 0o644) for n, d in legal.items()),
             (f"{info}/METADATA", meta.encode(), 0o644),
             (f"{info}/WHEEL", f"Wheel-Version: 1.0\nGenerator: diasso-scan\nRoot-Is-Purelib: false\n{tags}".encode(), 0o644)]
    record = "".join(f"{n},sha256={base64.urlsafe_b64encode(hashlib.sha256(d).digest()).rstrip(b'=').decode()},{len(d)}\n" for n, d, _ in files)
    files.append((f"{info}/RECORD", (record + f"{info}/RECORD,,\n").encode(), 0o644))
    with zipfile.ZipFile(os.path.join(out, f"diasso_scan-{version}-py3-none-{WHEEL[plat]}.whl"), "w", zipfile.ZIP_DEFLATED) as z:
        for n, d, mode in files:
            i = zipfile.ZipInfo(n)
            i.external_attr, i.compress_type = (0o100000 | mode) << 16, zipfile.ZIP_DEFLATED
            z.writestr(i, d)


def npm(version, bins, out):
    pkg = {"name": "diasso-scan", "version": version, "description": SUMMARY, "bin": {"diasso-scan": "bin/diasso-scan.js"}, "files": ["bin"],
           "license": "MIT", "author": "Diasso", "homepage": "https://diasso.dev", "repository": {"type": "git", "url": "git+https://github.com/diasso-dev/diasso-scan.git"},
           "keywords": ["ai", "llm", "subprocessors", "ai-bom", "security", "compliance", "openai", "anthropic"], "engines": {"node": ">=18"},
           "os": ["linux", "darwin", "win32"], "cpu": ["x64", "arm64"]}
    files = [("package.json", json.dumps(pkg, indent=2).encode(), 0o644), ("README.md", README.format(run="npx diasso-scan").encode(), 0o644),
             *((n, d, 0o644) for n, d in bins["linux_amd64"][1].items()), ("bin/diasso-scan.js", LAUNCHER.encode(), 0o755)]
    files += [(f"bin/{p}/diasso-scan" + (".exe" if p.startswith("windows") else ""), b, 0o755) for p, (b, _) in bins.items()]
    with tarfile.open(os.path.join(out, f"diasso-scan-{version}.tgz"), "w:gz") as t:
        for n, d, mode in files:
            i = tarfile.TarInfo("package/" + n)
            i.size, i.mode = len(d), mode
            t.addfile(i, io.BytesIO(d))


if __name__ == "__main__":
    tag, rel, out = sys.argv[1:4]
    if not re.fullmatch(r"v\d+\.\d+\.\d+", tag):
        sys.exit(f"bad tag: {tag}")
    bins = binaries(tag[1:], rel)
    for sub in ("pypi", "npm"):
        os.makedirs(os.path.join(out, sub), exist_ok=True)
    for plat, (binary, legal) in bins.items():
        wheel(tag[1:], plat, binary, legal, os.path.join(out, "pypi"))
    npm(tag[1:], bins, os.path.join(out, "npm"))
