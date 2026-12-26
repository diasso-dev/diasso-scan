# GitLab CI

This component adds a job that downloads a diasso-scan release, checks it against its `checksums.txt` and scans your checkout. Reports stay in your pipeline as a job artifact.

It's in the [GitLab CI/CD Catalog](https://gitlab.com/explore/catalog/diasso-dev1/diasso-scan-ci). On GitLab.com, add this to `.gitlab-ci.yml`:

```yaml
include:
  - component: gitlab.com/diasso-dev1/diasso-scan-ci/diasso-scan@0.5.16
    inputs:
      baseline: .gitlab/ai-subprocessors.json   # optional: a committed baseline
      fail-on-added: true                       # optional: fail an MR that adds a vendor
```

Self-managed GitLab can't see that catalog, so use `remote:` there. It pulls the template from GitHub:

```yaml
include:
  - remote: https://raw.githubusercontent.com/diasso-dev/diasso-scan/v0.5.16/templates/diasso-scan.yml
    inputs:
      baseline: .gitlab/ai-subprocessors.json   # optional: a committed baseline
      fail-on-added: true                       # optional: fail an MR that adds a vendor
```

That gives you a `diasso-scan` job in the `test` stage. The URL's tag pins the job, and `version` picks which scanner release runs. If you'd rather not fetch YAML from GitHub on every run, you can just copy [`templates/diasso-scan.yml`](../templates/diasso-scan.yml) into your repo and include it with `local:`. The inputs are the same.

## Inputs

| Input | Default | What it does |
|---|---|---|
| `version` | `0.5.16` | diasso-scan release to run. |
| `path` | `.` | Folder to scan, relative to the checkout. |
| `baseline` | none | Repo path of a committed `ai-subprocessors.json`. |
| `fail-on-added` | `false` | With `baseline`: fail the job when a vendor is added. |
| `require-baseline` | `false` | With `baseline`: fail when the baseline file doesn't exist yet. |
| `cyclonedx` | `false` | Also write `ai-bom.cdx.json`, a CycloneDX 1.6 AI-BOM. |
| `image` | `alpine:3` | Job image. If the image has `go`, the job runs `go install github.com/diasso-dev/diasso-scan@vX` and skips the download. |
| `stage` | `test` | Stage the job runs in. |
| `job-name` | `diasso-scan` | Job name, so you can include the component twice. |

## What it does

- It downloads a linux amd64 or arm64 build to match your runner, and stops if that archive doesn't match `checksums.txt`. With a Go image, Go's checksum database does this check.
- It writes reports to `diasso-scan/` in your project folder. They upload as a job artifact whether or not the job passes, and an MR links to them.
- In a merge request pipeline it reads `baseline` from your target branch with `git fetch --depth=1`, so an MR can't add a vendor and update its own baseline at once. (On Alpine it installs git first if it's missing.) In a branch pipeline it just reads that file from your checkout.
- With no baseline yet, it prints a note and runs without `--diff`. To start a change log, run `diasso-scan . --out /tmp/diasso-scan && mkdir -p .gitlab && cp /tmp/diasso-scan/ai-subprocessors.json .gitlab/` and commit that file.
- When `fail-on-added` is on and a vendor was added, the job fails (scanner exit code 3). Its log has an `added:` line for each new vendor.
- It refuses to write reports through a committed `diasso-scan` symlink.

To change anything else, add a job with that same name to your `.gitlab-ci.yml`, and GitLab merges your keys into it. For example, to run it only in merge request pipelines:

```yaml
diasso-scan:
  rules:
    - if: $CI_PIPELINE_SOURCE == "merge_request_event"
```

## What the gate can't catch

It has the same limits as the [GitHub Action](github-action.md#what-the-gate-cant-catch). Someone who can edit `.gitlab-ci.yml` can switch the job off, so protect that file and the baseline with protected branches or code owners.
