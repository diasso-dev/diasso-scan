<div align="center">

<a href="https://diasso.dev">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/diasso-logo-dark.svg">
    <img src="docs/assets/diasso-logo.svg" alt="Diasso" width="200">
  </picture>
</a>

# Diasso Scan

Finds the AI vendors and models your code calls, with the file and line. If a vendor is shutting a model down, it tells you the date.

[![CI](https://github.com/diasso-dev/diasso-scan/actions/workflows/ci.yml/badge.svg)](https://github.com/diasso-dev/diasso-scan/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/diasso-dev/diasso-scan)](https://github.com/diasso-dev/diasso-scan/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/diasso-dev/diasso-scan.svg)](https://pkg.go.dev/github.com/diasso-dev/diasso-scan)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

</div>

```console
$ uvx diasso-scan .
Anthropic                           5 refs  app.py:11  claude-sonnet-4-5
OpenAI                              5 refs  app.py:4   gpt-4o
Your code calls 2 AI vendors. 2 files scanned. Reports are in diasso-scan, start with AI-SUBPROCESSORS.md
diasso-scan: note: Anthropic stopped serving claude-sonnet-4-5 on the Claude API on 2026-11-30. Anthropic names claude-sonnet-5-6 as the replacement.
diasso-scan: note: OpenAI stops serving gpt-4o on the OpenAI API on 2027-01-14. OpenAI names gpt-6-luna as the replacement.
```

That's a two-file app. I cut the end of each note, where it links the vendor's own page. All the dates it knows are [on one page](https://diasso.dev/model-shutdown-dates/), and you can add them to your calendar.

No install needed: paste a public GitHub repo at [diasso.dev/scan](https://diasso.dev/scan/). That one runs on our server.

Here is a slightly bigger app:

```console
$ git clone --depth 1 https://github.com/diasso-dev/notes-ai-demo
$ uvx diasso-scan notes-ai-demo
Anthropic                           8 refs  worker/summarize.py:8         claude-haiku-5-5
Langfuse                           12 refs  app/api/feedback/route.ts:22  -
OpenAI                             14 refs  app/api/ask/route.ts:25       gpt-6-luna, text-embedding-3-small
Your code calls 3 AI vendors. 25 files scanned (14 skipped by type). Reports are in diasso-scan, start with AI-SUBPROCESSORS.md
```

Each count comes with the lines behind it. A few of the 14 OpenAI lines from `diasso-scan/AI-SUBPROCESSORS.md`:

```markdown
- `app/api/ask/route.ts:25` `responses.create` (chat / text generation); store=false requested; end-user id sent
- `lib/search.ts:10` `embeddings.create` (embeddings)
- `lib/ai/openai.ts:4` model `gpt-6-luna`
```

notes-ai-demo is a small app we keep public for this. Output is from v0.5.50. Unedited reports for three bigger public repos are in [`examples/`](examples/).

Run it to see which AI vendors and models are in a codebase, where the code calls them, and which ones get prompts or user data. It covers LLM APIs like OpenAI and Anthropic, plus vector stores and tracing tools ([full list](docs/vendors.md)). What each vendor keeps by default is on our [provider pages](https://diasso.dev/providers/), with links to the vendor's own terms.

From the same scan it writes an AI subprocessor list and draft answers to 31 AI questionnaire rows. That's what a customer's security review ends up asking for.

It only reads files. It doesn't run your code or call any vendor, so nothing leaves your machine unless you run `diasso-scan push drata`, which sends the report to the Drata URL you set.

How is this different from an SBOM or AI-BOM? Those list the AI packages you depend on. Diasso Scan reports the vendors your code actually calls, each with its file and line. Vendors it only sees named (an import, a model id, an env var) go in a separate list for you to confirm. That split is what a subprocessor list needs.

## Install

Run it from [PyPI](https://pypi.org/project/diasso-scan/) without installing, using [uv](https://docs.astral.sh/uv/):

```sh
uvx diasso-scan .
```

Or keep it around with `pipx install diasso-scan`. The package is the same Go binary.

With Go 1.24 or later:

```sh
go install github.com/diasso-dev/diasso-scan@latest
```

If your shell can't find `diasso-scan` afterwards, add `$(go env GOPATH)/bin` to your PATH. There are also binaries for Linux, macOS and Windows on the [releases page](https://github.com/diasso-dev/diasso-scan/releases) ([checksums](docs/install.md)).

With Homebrew on macOS or Linux:

```sh
brew install diasso-dev/tap/diasso-scan
```

With Scoop on Windows:

```powershell
scoop bucket add diasso https://github.com/diasso-dev/scoop-bucket
scoop install diasso-scan
```

Or run the Docker image, linux/amd64 and linux/arm64 ([details](docs/install.md#docker)):

```sh
docker run --rm -u "$(id -u):$(id -g)" -v "$PWD:/src" registry.gitlab.com/diasso-dev1/diasso-scan .
```

## Usage

```sh
diasso-scan .            # scan the current repo
diasso-scan path/to/repo --out reports
```

It writes three files into `./diasso-scan/`:

- `AI-SUBPROCESSORS.md` has one row per vendor with purpose, data sent, models, region and retention flags, then the evidence lines.
- `ai-questionnaire-draft.md` has the draft answers. Each says whether the code answers it or a policy has to.
- `ai-subprocessors.json` is the same thing for scripts ([schema](docs/usage.md#json-schema-diassoai-inventoryv1)). It isn't CycloneDX or SPDX. For a CycloneDX 1.6 AI-BOM, add [`--cyclonedx`](docs/usage.md#cyclonedx-ai-bom---cyclonedx).

<p align="center">
  <img src="docs/assets/demo.svg" alt="Diasso Scan run on notes-ai-demo: three AI vendors found, then questionnaire row AI-08 answered with file:line evidence" width="820">
</p>

To catch a pull request that adds a vendor, keep last run's JSON and diff against it:

```sh
diasso-scan . --diff previous.json --fail-on-added   # exit 3 if a vendor was added
```

Coding agents still write old model names. You can look one up without a scan:

```console
$ uvx diasso-scan end-date gpt-4o
gpt-4o: OpenAI stops serving gpt-4o on the OpenAI API on 2027-01-14. OpenAI names gpt-6-luna as the replacement. Source: https://developers.openai.com/api/docs/deprecations (read 2027-01-01).
```

All flags are in [docs/usage.md](docs/usage.md).

## GitHub Action: hear about it before a model stops

Save this as `.github/workflows/ai-models.yml`:

```yaml
name: ai-models
on:
  schedule:
    - cron: "0 7 * * 1"   # every Monday
  workflow_dispatch:
jobs:
  watch:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      issues: write
    steps:
      - uses: actions/checkout@v7
        with:
          persist-credentials: false
      - uses: diasso-dev/diasso-scan@v0.5.50
        with:
          watch: "true"
```

It opens an issue when a model you call gets an end date. I put the file and line in it, and the new model if the vendor names one. You get a comment if another date comes up later, and the issue closes when you've changed the last one. Dates move, so each run downloads [our list](https://diasso.dev/model-shutdown-dates/). Your code stays in the runner.

Want it stricter? Set `fail-on-ending: "30"`. Then the job just fails when a model you call stops within 30 days, and it does that on pull requests too.

## GitHub Action: fail a pull request that adds an AI vendor

Save this as `.github/workflows/diasso-scan.yml`:

```yaml
name: diasso-scan
on:
  pull_request:
jobs:
  diasso-scan:
    runs-on: ubuntu-latest
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@v7
        with:
          persist-credentials: false
      - uses: diasso-dev/diasso-scan@v0.5.50
        with:
          fail-on-added: "true"   # fail a PR that adds a vendor
```

That's all you need. On a pull request it scans your base branch too, and fails when the PR has a vendor that the base branch doesn't.

Do you want the list in your repo, so you can see when it changed? Then commit it, and set `previous: .github/ai-subprocessors.json`:

```sh
mkdir -p .github && uvx diasso-scan . --out /tmp/diasso-scan && cp /tmp/diasso-scan/ai-subprocessors.json .github/
```

The Action reads that file from the base branch. So a PR can't add a vendor and also change the list.

Set `comment: "true"` to get a PR comment too. It needs `pull-requests: write`. The comment lists each new vendor with its file:line, and each push edits it, so there is just one.

After each scan it also prints a README badge with the number of AI vendors your code calls. Copy it from the log, the step summary or the `badge` output:

```markdown
[![AI vendors: 3](https://img.shields.io/badge/AI%20vendors-3-blue)](https://diasso.dev/scan/?repo=owner/repo&src=badge)
```

To send the results to Drata from CI, see [docs/drata.md](docs/drata.md). More in [docs/github-action.md](docs/github-action.md). On GitLab, use the [CI component](docs/gitlab-ci.md). Bitbucket, Azure DevOps, Jenkins and CircleCI configs are in [docs/other-ci.md](docs/other-ci.md). There's also a [pre-commit hook](docs/install.md#pre-commit) and a [MegaLinter plugin](docs/megalinter.md). If you use Semgrep, take the [vendor list as Semgrep rules](docs/semgrep.md).

## Claude Code, Gemini CLI, Cursor and other agents (MCP)

`diasso-scan mcp` runs the scanner as an MCP server, so you can ask your agent "which AI vendors does this repo send data to?" and it answers from the scan, with file and line. The tools are `scan_ai_vendors`, `ai_subprocessor_table`, `ai_questionnaire_draft`, `ai_bom` and `model_end_date`. The server is read-only and stays inside the folders you allow.

Your agent can also check a model before it writes the name down. That's `model_end_date`, and there's a line for your `AGENTS.md` in [docs/agents.md](docs/agents.md#agentsmd-snippet).

Claude Code:

```sh
claude mcp add diasso-scan -- uvx diasso-scan mcp
```

Gemini CLI:

```sh
gemini extensions install https://github.com/diasso-dev/diasso-scan
```

One click for [Cursor](https://cursor.com/install-mcp?name=diasso-scan&config=eyJjb21tYW5kIjoidXZ4IiwiYXJncyI6WyJkaWFzc28tc2NhbiIsIm1jcCJdfQ%3D%3D) or [VS Code](https://vscode.dev/redirect/mcp/install?name=diasso-scan&config=%7B%22type%22%3A%22stdio%22%2C%22command%22%3A%22uvx%22%2C%22args%22%3A%5B%22diasso-scan%22%2C%22mcp%22%5D%7D). Both need [uv](https://docs.astral.sh/uv/).

Cursor by hand, in `.cursor/mcp.json`:

```json
{
  "mcpServers": {
    "diasso-scan": { "command": "uvx", "args": ["diasso-scan", "mcp", "${workspaceFolder}"] }
  }
}
```

In Claude itself, [add Diasso from the Claude directory](https://claude.ai/directory/connectors/diasso). That one runs on our server and reads public GitHub repos only.

If the binary is on your PATH, use `diasso-scan mcp` without `uvx`.

There's also a Claude Code plugin (`/plugin marketplace add diasso-dev/diasso-scan`) and a bundle for Claude Desktop. VS Code, Copilot CLI, Codex and an `AGENTS.md` snippet are in [docs/agents.md](docs/agents.md).

## What it finds

Each vendor lands in one of four tiers:

- Called in code means product code builds a client or sends a request. Only these go in the subprocessor table.
- Unlisted endpoint is an AI call to a host it doesn't know. You name the vendor.
- Customer key means the vendor is only reached with a key your customer brings.
- Mentioned covers a model id or env var, or code under `examples/` or `scripts/` (and `eval*/`). Confirm it or drop it.

Python, JS/TS, Go, Ruby and Rust get a full read. So do notebooks and the script part of Svelte, Vue and Astro files. Java, Kotlin, C#, PHP, Swift, C, C++ and Arduino sketches get the line rules: vendor hosts and base URLs, env var names, model ids and known SDK client calls. Imports aren't tracked in those, except the Google Gen AI and Cohere SDKs in Java and Kotlin, so expect more gaps. For Scala, Elixir and Dart it only reads build and config files. The vendor list is in [docs/vendors.md](docs/vendors.md).

## Limits

- It matches patterns with regexes and does no data-flow analysis. It follows a host from a constant to a request in the same file. The constant can also sit in a file you import, one import deep. That works in Python, TypeScript and Go. So far, not in the others. A model or endpoint loaded from a database or runtime config is invisible to it.
- Code shows what you ask a vendor for. It can't show what the vendor keeps, your DPA or your account settings. You confirm the final list.
- It skips tests, comments, Markdown, `node_modules`, `vendor/`, `.env` files, files over 512 KB and JSON or YAML data files over 256 KB. The report header counts what it skipped.
- If an app lets the user pick a provider, you get every provider the code can reach. It can't tell which one is the default.
- It misses things. Our latest first-contact check ran v0.3.4 on 12 open-source AI apps it had never seen, each pinned to a commit. 272 of its 276 vendor rows were right, so precision was at most 98.5%. It found 272 of the at least 340 vendors those apps call, so recall was at most 80.0%. Both are ceilings. We opened the cited line for about 60 rows and a script checked the rest, and a vendor that both we and the scanner missed isn't counted. Most misses were in apps with one folder per provider. Per-repo numbers, and the after-fix runs of later versions, are on the [bench page](https://diasso.dev/bench/#set-c).

More detail and a short FAQ: [docs/how-it-works.md](docs/how-it-works.md).

## Contributing

If the scan gets a row wrong or misses a vendor, please [tell us which row](https://github.com/diasso-dev/diasso-scan/issues/new?template=wrong-row.yml) with the repo and commit. That's the report we use most. A new vendor is one entry in [`internal/scanner/rules.go`](internal/scanner/rules.go) plus a test. Manifests it doesn't read yet are fair game too, e.g. conda `environment.yml` ([#29](https://github.com/diasso-dev/diasso-scan/issues/29)). See [CONTRIBUTING.md](CONTRIBUTING.md).

Want a small first PR? The [good first issues](https://github.com/diasso-dev/diasso-scan/labels/good%20first%20issue) each have a snippet that reproduces the miss and name the entry to change.

People who fixed something here so far: [@TurkishTM](https://github.com/TurkishTM), [@Anshieee](https://github.com/Anshieee), [@ds0008](https://github.com/ds0008), [@9jaDevo](https://github.com/9jaDevo), [@Nitjsefnie](https://github.com/Nitjsefnie), [@namanraii](https://github.com/namanraii), [@Yievu](https://github.com/Yievu), [@flaviomartil](https://github.com/flaviomartil), [@haseemajaz](https://github.com/haseemajaz), [@Kartikey22196](https://github.com/Kartikey22196), [@limeefun](https://github.com/limeefun), [@MeHalogen](https://github.com/MeHalogen), [@pradeep123935](https://github.com/pradeep123935), [@sarthakshetty94](https://github.com/sarthakshetty94), [@wilsonccccc](https://github.com/wilsonccccc), [@binaryguru101](https://github.com/binaryguru101), [@crypto09killer](https://github.com/crypto09killer), [@maxlongartist](https://github.com/maxlongartist), [@Phoenix0531-sudo](https://github.com/Phoenix0531-sudo), [@Fr0styBox](https://github.com/Fr0styBox) and [@xmacg198620](https://github.com/xmacg198620). Thank you. Your name goes here with your first merged PR.

Do you run it at work? Add your team to [ADOPTERS.md](ADOPTERS.md). If this saved you some grepping, a star helps other people find it.

Security issues: please report them privately, see [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE). Made by [Diasso](https://diasso.dev). We also answer whole security questionnaires, policy rows included, if you need that.

Part of the model names, and the host names that label unlisted AI endpoints, come from [models.dev](https://github.com/anomalyco/models.dev) (MIT). Its license is in [NOTICE](NOTICE).

Listed on:

[![Indexed on TensorBlock MCP Index](https://mcp-index.tensorblock.co/v1/servers/github-diasso-dev-diasso-scan-98694d07/badge.svg)](https://www.tensorblock.co/mcp/servers/github-diasso-dev-diasso-scan-98694d07)
[![diasso-scan MCP server](https://glama.ai/mcp/servers/diasso-dev/diasso-scan/badges/score.svg)](https://glama.ai/mcp/servers/diasso-dev/diasso-scan)
[![Open Source Alternatives](https://www.opensourcealternatives.to/badge-osa.svg)](https://www.opensourcealternatives.to)
