---
name: ai-subprocessor-inventory
description: Lists the AI vendors and models a codebase uses, with the file and line for each, using diasso-scan. Use when the user asks which AI or LLM vendors, models or model ids a repo uses, where the code calls an LLM, where prompts or customer data go, or for an AI bill of materials. Also use to list AI subprocessors for a DPA or trust page, to draft the AI section of a security questionnaire (SIG, CAIQ, HECVAT or a customer's own), or to check whether a change adds an AI vendor.
when_to_use: Requests like 'which AI vendors and models does this repo use', 'list every place we call an LLM', 'which model ids are in the code', 'do we use OpenAI anywhere', 'is any model we use about to be shut down', 'make an AI-BOM', 'did this PR add an AI provider', 'list our AI subprocessors', 'fill in the AI questions in this security questionnaire'.
---

# AI vendors and models in a codebase

diasso-scan reads the code and lists the AI vendors and models it uses. It knows over 170 AI vendors and the ways code reaches them (SDK clients, raw HTTP, gateways like LiteLLM and OpenRouter, base URLs set by an env var). It separates vendors the code calls from ones that are only mentioned.

## Run it

If the diasso-scan MCP tools are connected, call them:

- `scan_ai_vendors` for the vendor list as JSON (providers with tier, models, regions, flags; findings with file and line).
- `ai_subprocessor_table` for a markdown subprocessor table ready for a DPA, trust page or vendor list.
- `ai_questionnaire_draft` for draft answers to AI questionnaire rows, each with its evidence.
- `ai_bom` for a CycloneDX 1.6 AI bill of materials, as JSON.

Pass `path` when the repo is not the project root. Pass `ignore` globs for vendored code or fixtures.

Otherwise use the CLI. `uvx` runs it from PyPI without installing anything:

```sh
uvx diasso-scan PATH --out /tmp/diasso-scan
```

Without uv, use `pipx run diasso-scan`, `brew install diasso-dev/tap/diasso-scan`, `go install github.com/diasso-dev/diasso-scan@latest` (Go 1.24+) or a binary from https://github.com/diasso-dev/diasso-scan/releases.

Read `/tmp/diasso-scan/AI-SUBPROCESSORS.md`, `ai-questionnaire-draft.md` and `ai-subprocessors.json`. It reads files only and never runs the scanned code.

For an AI bill of materials, add `--cyclonedx`. It writes `ai-bom.cdx.json` in CycloneDX 1.6 next to the other files. The MCP tool `ai_bom` returns the same file as text.

If a model is about to be switched off, the report has the date and what the vendor says to use instead. Azure OpenAI, Bedrock and Vertex AI set their own dates, and you get those for calls that go there.

The scan shows retention settings that are in the code. For what each vendor keeps by default, see https://diasso.dev/providers/, which links to the vendor's own pages.

To check a branch for a new vendor: scan the base branch to `base.json`, then run `uvx diasso-scan . --diff base.json --fail-on-added` (exit 3 means a vendor was added). To do that on every pull request, the repo has a GitHub Action: https://github.com/diasso-dev/diasso-scan/blob/main/docs/github-action.md.

## Present the results

- Lead with the vendors in the "called in code" tier. Those are the AI subprocessors. Give each one's purpose, models and one or two `file:line` references.
- List "mentioned", "unlisted endpoint" and "customer key" rows separately as things to confirm. Don't add them to a subprocessor list on your own.
- Say what code can't show: contract terms, DPAs, zero-data-retention agreements, account settings, and anything configured only at deploy time.
- For a questionnaire, keep the draft's labels ("Evidence in code", "Needs policy answer") and leave policy answers for the user to fill in. Never invent a retention period, region or certification.
- If the scan header says files were skipped or a language isn't analysed, tell the user the list may be incomplete for those parts.
