# GitHub Action

The Action builds Diasso Scan from this repository inside your runner and scans your checkout there. Only two things leave the runner. One is the build artifact it uploads to your own workflow run. The other is the Drata push, and that only runs when you set `drata-token`.

```yaml
name: diasso-scan
on:
  pull_request:
  push:
    branches: [main]
jobs:
  diasso-scan:
    runs-on: ubuntu-latest
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@v7
        with:
          persist-credentials: false
      - uses: diasso-dev/diasso-scan@v0.5.16
        with:
          previous: .github/ai-subprocessors.json   # optional: a committed baseline
          fail-on-added: "true"                     # optional: fail a PR that adds a vendor
```

## Inputs

| Input | Default | What it does |
|---|---|---|
| `path` | `.` | Folder to scan, relative to the workspace. |
| `out` | `$RUNNER_TEMP/diasso-scan` | Report folder. Outside the checkout by default, so a committed symlink can't redirect it. |
| `previous` | none | Repo path of a committed `ai-subprocessors.json` baseline. |
| `fail-on-added` | `false` | With `previous`: fail the job when a vendor is added. |
| `require-baseline` | `false` | With `previous`: fail when the baseline file doesn't exist yet. |
| `artifact-name` | `ai-subprocessors` | Name of the uploaded artifact. |
| `cyclonedx` | `false` | Also write `ai-bom.cdx.json`, a CycloneDX 1.6 AI-BOM. It goes into the artifact with the other reports. |
| `comment` | `false` | With `previous`, on a pull request: post one comment that lists each vendor the PR adds, with file and line. Later pushes edit it. Needs `pull-requests: write`. See [PR comment](#pr-comment). |
| `drata-token` | none | Drata API key from a secret. When set, the Action sends the results to a Drata Custom Connection after the scan. See [drata.md](drata.md). |
| `drata-connection-id` | none | With `drata-token`: the Custom Connection id, or `name:<alias>`. |
| `drata-vendors` | `false` | With `drata-token`: also add each AI subprocessor to Drata Vendors with `isSubProcessor=true` (needs Drata TPRM). |
| `drata-api-url` | US | With `drata-token`: the API base URL for EU or APAC accounts. |

## Outputs

| Output | What it holds |
|---|---|
| `badge` | Markdown for a README badge with the number of AI vendors called in code. Empty when the scan wrote no report. |
| `cyclonedx` | Path of `ai-bom.cdx.json` when `cyclonedx` is `true`. Empty otherwise. |

## What it does

- The reports upload as the `ai-subprocessors` build artifact. The step summary shows vendor names and model ids only.
- On pull requests the Action reads `previous` from the base branch, so a PR can't add a vendor and update the baseline in the same change. It uses `git show` when the base branch is fetched, otherwise the GitHub API with the job token (`contents: read` is enough).
- With no baseline yet, it prints a notice and runs without `--diff`. To start the change log, run `diasso-scan . --out /tmp/diasso-scan && cp /tmp/diasso-scan/ai-subprocessors.json .github/` and commit the file.
- It refuses to write reports through a symlink.
- It also prints a line of Markdown you can paste into your README to get a badge. The badge shows how many vendors your code calls. The line is in the log, the step summary and the `badge` output. For a public repo on github.com the badge links to that repo's scan on diasso.dev. Otherwise it just links here.

```markdown
[![AI vendors: 3](https://img.shields.io/badge/AI%20vendors-3-blue)](https://diasso.dev/scan/?repo=owner/repo&src=badge)
```

## PR comment

Set `comment: "true"` and the Action also puts the new vendors in a PR comment. Reviewers see them right next to the code. It needs a baseline in `previous` and the `pull-requests: write` permission. This came in v0.5.7.

```yaml
    permissions:
      contents: read
      pull-requests: write
    steps:
      - uses: actions/checkout@v7
        with:
          persist-credentials: false
      - uses: diasso-dev/diasso-scan@v0.5.16
        with:
          previous: .github/ai-subprocessors.json
          comment: "true"
```

- The comment lists each vendor the PR adds that the baseline on the base branch lacks. It shows up to five file:line places per vendor.
- Each PR gets one comment. Every push edits it. The Action finds it again by a hidden `<!-- diasso-scan -->` line.
- When the PR adds no vendor, the Action posts nothing. When a later push takes the new vendor out, it edits the comment to say so.
- A PR from a fork gets a read-only token. So the Action just logs a warning and carries on, and the `fail-on-added` gate still runs.
- It only uses `gh` and the job token.

## What the gate can't catch

The gate catches honest changes. Someone with commit access can hide a vendor from it: a file over 512 KB (a JSON or YAML file over 256 KB), a line over 2,000 characters, a `vendor/` folder, or an edit to the workflow. A source file with more than one NUL byte per 4 KB is skipped as binary, and an unreadable file is skipped too; both are counted in the report header and listed in `truncated`, so check that list. Protect `.github/workflows/` and the baseline file with CODEOWNERS.

A live example runs on [diasso-dev/notes-ai-demo](https://github.com/diasso-dev/notes-ai-demo/actions).
