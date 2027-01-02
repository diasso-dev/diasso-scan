# Install

## Python (uv or pipx)

Run it without installing:

```
uvx diasso-scan .
```

Or install it with `pipx install diasso-scan`. The [PyPI package](https://pypi.org/project/diasso-scan/) holds the same Go binary, for Linux, macOS and Windows on amd64 and arm64.

## Node (npx)

We're not on the npm registry yet, but `npx` can run the package from our GitHub release:

```
npx https://github.com/diasso-dev/diasso-scan/releases/download/v0.5.50/diasso-scan-0.5.50.tgz .
```

It's about 19 MB, because it holds the binary for every platform. It needs Node 18 or later and runs no install script.

## Go

With Go 1.24 or later:

```
go install github.com/diasso-dev/diasso-scan@latest
```

The binary goes to `$(go env GOPATH)/bin`.

## Homebrew

On macOS or Linux:

```
brew install diasso-dev/tap/diasso-scan
```

Homebrew 7 won't load a formula from a third-party tap until you trust it. Installing it by its full name, as above, does that for you; in a terminal, brew asks first. Run `brew upgrade diasso-scan` to get new releases.

## Scoop

On Windows:

```
scoop bucket add diasso https://github.com/diasso-dev/scoop-bucket
scoop install diasso-scan
```

Run `scoop update diasso-scan` to get new releases. The bucket installs the zip from the release page and checks its SHA-256.

## Release binaries

Linux, macOS and Windows, amd64 and arm64, from the [releases page](https://github.com/diasso-dev/diasso-scan/releases). Check the archive against `checksums.txt`. Set `p` to `darwin_arm64` (Apple silicon), `darwin_amd64` (Intel Mac), `linux_amd64` or `linux_arm64`:

```
v=0.5.50 p=darwin_arm64
curl -sSLO https://github.com/diasso-dev/diasso-scan/releases/download/v$v/diasso-scan_${v}_$p.tar.gz
curl -sSLO https://github.com/diasso-dev/diasso-scan/releases/download/v$v/checksums.txt
shasum -a 256 -c checksums.txt --ignore-missing   # Linux: sha256sum -c --ignore-missing checksums.txt
tar xzf diasso-scan_${v}_$p.tar.gz diasso-scan
./diasso-scan --version
```

Run it as `./diasso-scan PATH`, or move it onto your `PATH`. Run from this folder, the reports go to `./diasso-scan-report`, because `./diasso-scan` is the binary.

On macOS the release binary is not notarized, so Gatekeeper blocks a copy downloaded with a browser. Clear the flag with `xattr -d com.apple.quarantine diasso-scan`, download with `curl` (which sets no flag), or use `go install`.

## Docker

The image `registry.gitlab.com/diasso-dev1/diasso-scan` is the release binary on a distroless base, built for linux/amd64 and linux/arm64. It runs as user 65532. Mount your repo at `/src` and scan it:

```
docker run --rm -u "$(id -u):$(id -g)" -v "$PWD:/src" registry.gitlab.com/diasso-dev1/diasso-scan .
```

The reports end up in `./diasso-scan` in your repo. Pass `-u` so the scan runs as you. Then it can write there, and the files are yours. Each release gets its own tag, like `:v0.5.50`. Use `latest` for the newest one. It's built in [our GitLab project](https://gitlab.com/diasso-dev1/diasso-scan) from the same release files, after a checksum check.

## GitHub Action

See [github-action.md](github-action.md). For GitLab CI, see [gitlab-ci.md](gitlab-ci.md). For Bitbucket, Azure DevOps, Jenkins and CircleCI, see [other-ci.md](other-ci.md).

## pre-commit

To run the scan from [pre-commit](https://pre-commit.com), add this to `.pre-commit-config.yaml`:

```yaml
repos:
  - repo: https://github.com/diasso-dev/diasso-scan
    rev: v0.5.50
    hooks:
      - id: diasso-scan
        args: [--diff, .github/ai-subprocessors.json, --fail-on-added]   # optional: fail a commit that adds a vendor
```

To stop a commit when the code calls a model that ends within 30 days, use `args: [--fail-on-ending, "30"]`.

If you only want to hear about models that end, use the hook `diasso-scan-lint` instead. It writes no files. See [docs/megalinter.md](megalinter.md).

pre-commit builds the hook with Go, and downloads Go first if you don't have it. The hook scans the whole working tree, including files you haven't staged. It writes the reports to `./diasso-scan/`, so add that folder to `.gitignore` and keep the baseline somewhere else.

## Build from source

```
git clone https://github.com/diasso-dev/diasso-scan
cd diasso-scan && go build .
```

The tool uses the Go standard library only.
