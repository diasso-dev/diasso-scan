# GitHub Action

The Action builds Diasso Scan from this repository inside your runner and scans your checkout there. Only two things leave the runner. One is the build artifact it uploads to your own workflow run. The other is the Drata push, and that only runs when you set `drata-token`. With `watch` it also downloads our list of end dates from diasso.dev. That's a plain file, and nothing about your repo goes with the request.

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
      - uses: diasso-dev/diasso-scan@v0.5.46
        with:
          fail-on-added: "true"   # optional: fail a PR that adds a vendor
```

## Inputs

| Input | Default | What it does |
|---|---|---|
| `path` | `.` | Folder to scan, relative to the workspace. |
| `out` | `$RUNNER_TEMP/diasso-scan` | Report folder. Outside the checkout by default, so a committed symlink can't redirect it. |
| `previous` | none | Repo path of a committed `ai-subprocessors.json` baseline. Without it, a pull request is compared with a scan of its base branch. |
| `fail-on-added` | `false` | Fail the job when a pull request adds a vendor. |
| `fail-on-ending` | off | Fail the job when product code calls a model that its vendor stops within this many days, or already stopped. `"30"` is a good start. |
| `require-baseline` | `false` | With `previous`: fail when the baseline file doesn't exist yet. |
| `artifact-name` | `ai-subprocessors` | Name of the uploaded artifact. |
| `cyclonedx` | `false` | Also write `ai-bom.cdx.json`, a CycloneDX 1.6 AI-BOM. It goes into the artifact with the other reports. |
| `sarif` | `false` | Also write `ai-models.sarif` for GitHub code scanning. See [Security tab](#see-them-in-the-security-tab). |
| `comment` | `false` | On a pull request: post one comment that lists each vendor the PR adds, with file and line. Later pushes edit it. Needs `pull-requests: write`. See [PR comment](#pr-comment). |
| `watch` | `false` | On a schedule or a push: keep one issue with the models you call that have an end date. Needs `issues: write`. See [Watch your models](#watch-your-models). |
| `drata-token` | none | Drata API key from a secret. When set, the Action sends the results to a Drata Custom Connection after the scan. See [drata.md](drata.md). |
| `drata-connection-id` | none | With `drata-token`: the Custom Connection id, or `name:<alias>`. |
| `drata-vendors` | `false` | With `drata-token`: also add each AI subprocessor to Drata Vendors with `isSubProcessor=true` (needs Drata TPRM). |
| `drata-api-url` | US | With `drata-token`: the API base URL for EU or APAC accounts. |

## Outputs

| Output | What it holds |
|---|---|
| `badge` | Markdown for a README badge with the number of AI vendors called in code. Empty when the scan wrote no report. |
| `cyclonedx` | Path of `ai-bom.cdx.json` when `cyclonedx` is `true`. Empty otherwise. |
| `sarif` | Path of `ai-models.sarif` when `sarif` is `true`. Empty otherwise. |

## What it does

- The reports upload as the `ai-subprocessors` build artifact. The step summary shows vendor names, the first file and line, model ids and any model end dates.
- On pull requests the Action reads `previous` from the base branch, so a PR can't add a vendor and update the baseline in the same change. It uses `git show` when the base branch is fetched, otherwise the GitHub API with the job token (`contents: read` is enough).
- You don't need a baseline file. If there is none, and you use `fail-on-added` or `comment`, the Action fetches the base branch and scans that too. It takes about twice as long. If your job checks out submodules it doesn't do this, it prints a warning. Then you need the file.
- To make the file, run `mkdir -p .github && diasso-scan . --out /tmp/diasso-scan && cp /tmp/diasso-scan/ai-subprocessors.json .github/` and commit the file.
- It refuses to write reports through a symlink.
- It also prints a line of Markdown you can paste into your README to get a badge. The badge shows how many vendors your code calls. The line is in the log, the step summary and the `badge` output. For a public repo on github.com the badge links to that repo's scan on diasso.dev. Otherwise it just links here.

```markdown
[![AI vendors: 3](https://img.shields.io/badge/AI%20vendors-3-blue)](https://diasso.dev/scan/?repo=owner/repo&src=badge)
```

## Watch your models

Run the Action once a week with `watch: "true"`. The [README has the whole file](../README.md#github-action-hear-about-it-before-a-model-stops). It opens an issue when product code calls a model that has an end date, and a new date adds a comment to it. Close the issue if you don't want to fix it, and you only hear from it again when there's a new date.

It reads the model name from your code. If the name comes from a database or a secret, it can't know. Azure OpenAI, Bedrock and Vertex AI set their own dates, and a call there gets that one. On Azure your code has the name of a deployment, so we can only give a date if you named it after the model. Pull requests are skipped.

GitHub turns off scheduled jobs in a public repo after 60 days without a commit.

## See them in the Security tab

You can also see the lines in the Security tab on GitHub. Set `sarif: "true"`, and then upload the file in the next step. This is the whole job:

```yaml
name: ai-models
on:
  push:
    branches: [main]
  schedule:
    - cron: "17 6 * * 1"
jobs:
  ai-models:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      actions: read # only for a private repo
      security-events: write
    steps:
      - uses: actions/checkout@v7
      - uses: diasso-dev/diasso-scan@v0.5.46
        id: scan
        with:
          sarif: "true"
      - uses: github/codeql-action/upload-sarif@v4
        with:
          sarif_file: ${{ steps.scan.outputs.sarif }}
          category: diasso-scan
```

A model past its date is an error and a coming date is a warning. Scripts and examples only get a note. When you change the line, GitHub closes the alert on the next run. In a private repo you need GitHub Code Security for this.

## PR comment

Set `comment: "true"` and the Action also puts the new vendors in a PR comment. Reviewers see them right next to the code. It needs the `pull-requests: write` permission. This came in v0.5.7.

```yaml
    permissions:
      contents: read
      pull-requests: write
    steps:
      - uses: actions/checkout@v7
        with:
          persist-credentials: false
      - uses: diasso-dev/diasso-scan@v0.5.46
        with:
          comment: "true"
```

- The comment lists each vendor the PR adds that the base branch doesn't have. It shows up to five file:line places per vendor.
- Each PR gets one comment. Every push edits it. The Action finds it again by a hidden `<!-- diasso-scan -->` line.
- When the PR adds no vendor, the Action posts nothing. When a later push takes the new vendor out, it edits the comment to say so.
- A PR from a fork gets a read-only token. So the Action just logs a warning and carries on, and the `fail-on-added` gate still runs.
- It only uses `gh` and the job token.

## What the gate can't catch

The gate catches honest changes. Someone with commit access can hide a vendor from it: a file over 512 KB (a JSON or YAML file over 256 KB), a line over 2,000 characters, a `vendor/` folder, or an edit to the workflow. A source file with more than one NUL byte per 4 KB is skipped as binary, and an unreadable file is skipped too; both are counted in the report header and listed in `truncated`, so check that list. Protect `.github/workflows/` and the baseline file with CODEOWNERS.

A live example runs on [diasso-dev/notes-ai-demo](https://github.com/diasso-dev/notes-ai-demo/actions).
