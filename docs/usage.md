# Usage

```
diasso-scan [PATH] [--out DIR] [--repo NAME] [--commit SHA] [--ignore GLOB] [--cyclonedx] [--sarif]
             [--diff previous/ai-subprocessors.json [--fail-on-added]]
diasso-scan end-date MODEL...
diasso-scan mcp [DIR...]
diasso-scan --version
```

PATH is a local checkout (default: the current directory), not a URL. Flags may come before or after it.

| Flag | Default | What it does |
|---|---|---|
| `--out DIR` | `diasso-scan` | Folder for the reports. If `./diasso-scan` is a file (the downloaded binary), the default becomes `diasso-scan-report` and the tool says so. A report folder inside the scanned repo is never scanned itself. |
| `--repo NAME` | folder name | Repository name shown in the reports. Give it as `github.com/owner/name` with `--commit` and each evidence line in the Markdown reports links to that line at that commit. The GitHub Action does this for you. |
| `--commit SHA` | none | Commit recorded in the reports. |
| `--ignore GLOB` | none | Skip repo-relative paths matching a shell glob (`path.Match`; a matching folder skips its subtree). Repeatable and comma-separated. Paths use `/`; a `\` is read as `/`, so `app\api\*` works too. |
| `--diff FILE` | none | A previous `ai-subprocessors.json`. Also writes `ai-subprocessors-changes.md`. |
| `--cyclonedx` | off | Also write `ai-bom.cdx.json`, a CycloneDX 1.6 AI-BOM (see below). A run without the flag deletes an old one from `--out`. |
| `--sarif` | off | Also write `ai-models.sarif`: each line that calls a model with an end date, for [GitHub code scanning](github-action.md#see-them-in-the-security-tab). A run without the flag deletes an old one from `--out`. |
| `--fail-on-added` | off | With `--diff`: exit 3 when a vendor was added (as a subprocessor, unlisted endpoint or customer-key provider). |
| `--fail-on-ending DAYS` | off | Exit 4 when product code calls a model that its vendor stops within DAYS, or already stopped. `0` is only the ones past their date. Old names that the vendor answers with a newer model don't count. |
| `--version` | | Print the version and exit. |

Exit codes: 0 done, 1 error, 3 `--fail-on-added` tripped, 4 `--fail-on-ending` tripped. If both did, you get 3.

`diasso-scan end-date gpt-4o` tells you when the vendor stops that model and what it names as the replacement. You can give more than one. It scans nothing, and the dates come with the version you have.

If you write the reports inside the repo you scan, add the folder to `.gitignore`.

`diasso-scan mcp` starts an MCP server on stdio for coding agents instead of scanning. DIR are the folders it may scan. Setup for each agent is in [agents.md](agents.md).

## Reports

- `AI-SUBPROCESSORS.md`: a draft page for a trust center. One row per vendor: purpose, data categories (a guess from variable names), models, regions, retention and training flags, and the evidence list.
- `ai-questionnaire-draft.md`: draft answers to 31 AI questionnaire rows (ids AI-01 to AI-80). Each answer has evidence and a status: "Evidence in code", "Partly from code: needs policy answer" or "Needs policy answer". When the code can't answer a row, the draft says so.
- `ai-subprocessors.json`: the same inventory for machines (schema below).
- `ai-subprocessors-changes.md`, written when you pass `--diff`. It lists the vendors and models added or removed since the previous inventory, which is what a subprocessor change notice needs.

## JSON schema (`diasso.ai-inventory/v1`)

Top level:

| Field | Type | Meaning |
|---|---|---|
| `schema` | string | Always `diasso.ai-inventory/v1`. |
| `repo`, `commit` | string | From `--repo` / `--commit`. |
| `tool_version` | string | Scanner version that wrote the file. |
| `rules_version` | int | Detection rules version; 0 or missing means before v0.2.0. |
| `files_scanned`, `code_files_analysed`, `files_skipped_by_type` | int | Counts. |
| `unanalysed_source_files` | object | Language to number of source files the scanner can't read. |
| `files_skipped_binary`, `files_unreadable` | int | Files skipped as binary content or unreadable. |
| `files_size_limited` | int | Files skipped or cut short by the size limits: files over 512 KB, JSON and YAML data files over 256 KB, files with too many findings. Counts all of them; `truncated` lists the first 100. |
| `truncated` | array | Files skipped, unreadable or cut short by the size limits. Check this list. |
| `ai_dependencies_outside_repo` | array | AI packages whose code is not in the repo, as `file:line name`: a `file:` / `link:` npm dependency on a folder outside the repo, or an LLM crate the scanner has no rules for. The vendors they call are not in the report. Omitted when empty. |
| `providers` | array | One entry per vendor (below). |
| `findings` | array | Every matched signal (below). |

`providers[]`: `id`, `name`, `kind` (`llm`, `web`, `vector-db`, `observability`, `framework`, `self-hosted`, `sandbox`), `subprocessor` (bool), `tier` (`called-in-code`, `unlisted-endpoint`, `customer-key`, `mentioned`), `reason` (why a mention is not confirmed), `note`, `purposes`, `models`, `model_shutdowns`, `regions`, `endpoints`, `data_categories`, `flags`, `files`, `evidence_count`.

`model_shutdowns[]`: `models`, `date`, `replacement`, `source`, `text`, `dev_only`, `rerouted`. It is there when OpenAI, Anthropic, Google, Mistral, Together AI, Groq, Cohere, Voyage AI, Cerebras or Fireworks AI lists a stop date for a model your code calls on their own API. A model you ask for at a reseller, like Eden AI or Requesty, gets no date, because the reseller may keep it longer. `dev_only` is true when only a script, a notebook, an example or an eval calls it. `rerouted` is true when the vendor still answers the old name, with a newer model. Azure, Bedrock and Vertex AI set their own dates, so a call there gets the cloud's date and not the maker's. Gateways get none.

`findings[]`: `file`, `line`, `provider`, `kind` (`import`, `dependency`, `env`, `endpoint`, `host`, `vendor-call`, `call`, `model`, `region`, `flag`, `prompt-logging`), `match` (the matched token), `purpose`, `model`, `region`, `flags`, `data_categories`, `dev_only`.

## CycloneDX AI-BOM (`--cyclonedx`)

`ai-bom.cdx.json` holds the same inventory in CycloneDX 1.6 JSON. SBOM tools that read CycloneDX, such as Dependency-Track, can load it.

- Each vendor is a `service`. Its `endpoints` are the hosts we found in code. A vendor from the scanner's table gets `x-trust-boundary: true` unless it runs on your own machines. We can't tell who runs an unlisted endpoint, so we leave the field out. `data` lists the data categories as `inbound` flows. They are a guess from field names. That's how the Markdown reports get them too.
- Each model id is a `machine-learning-model` component.
- Each AI package is a `library` component. It gets a purl when a manifest declares it and the scanner knows the ecosystem. Maven and Swift packages are the exception. The report drops their group, and a purl needs it.
- Components keep file and line in `evidence.occurrences`. Services are different. CycloneDX gives them nowhere to put evidence, so each service lists `file:line kind: match` in its `diasso:evidence` properties.
- `diasso:tier` is the tier from the JSON. From strongest to weakest: `called-in-code`, `customer-key`, `unlisted-endpoint`, `mentioned`. A library that reaches more than one vendor gets the strongest one. The rest of the `diasso:` properties copy the matching fields from the JSON. `metadata` has the scanner version, the rules version and the commit.
- The `serialNumber` and `bom-ref` values come from the content. Scan the same code twice and you get the same file. Only `metadata.timestamp` changes, and `SOURCE_DATE_EPOCH` pins that too.

## Diffing across scanner versions

The JSON records `tool_version` and `rules_version`. Against a baseline written by other rules, `--diff` prints a note, and a vendor whose evidence was already in the baseline under another name is listed as "added (scanner update)". Those rows do not trip `--fail-on-added`.

## Speed

One core, about 100 files a second. A small repo takes under a second; vercel/ai (11,000 files) about 70 seconds. Monorepos with many large JSON catalogs or locale files are slower, about 20 files a second (LibreChat, 5,200 files, about 4 minutes). On a terminal a progress line goes to stderr every 5 seconds, every 30 seconds elsewhere.
