---
name: ai-models-and-vendors
description: Checks whether an AI model id is shut down or about to be, and lists the AI models and vendors a codebase calls with file and line, using diasso-scan. Use before writing, suggesting or changing a model id in code (gpt-4o, claude-sonnet-4-5, gemini-2.5-pro and others), when asked whether a model is deprecated or what replaces it, and when asked which AI vendors or models a repo uses or where it calls an LLM.
license: MIT
---

# AI models and vendors

Model ids in your training data may be off by now. The vendors turn models off on a set day, and the call then fails.

Both commands run on this machine and send nothing about the code anywhere. They need [uv](https://docs.astral.sh/uv/). Without it, use `pipx run diasso-scan` instead of `uvx diasso-scan`.

## Before you write a model id

```sh
uvx diasso-scan@latest end-date gpt-4o claude-sonnet-4-5
```

One line per model: the date, the replacement the vendor names, and the vendor's page.

- The date has passed, or is less than three months away: don't use the model. Tell the user the date and the replacement.
- "No end date known" doesn't mean that the id is right. Check it on the vendor's page if you aren't sure.
- Azure OpenAI, Amazon Bedrock and Vertex AI set their own dates. You get those for calls that go there.

A replacement can need other parameters. Read the vendor's page before you change more than the name.

## What the repo uses now

Run this in the repo's root:

```sh
uvx diasso-scan@latest . --out "${TMPDIR:-/tmp}/diasso-scan"
```

It prints each vendor the code calls, with the first file and line and the model ids. A `note:` line names a model with an end date. The full list is in `ai-subprocessors.json` in the output folder: `providers[]` has the models and `model_shutdowns`, `findings[]` has every file and line.

Only the tier `called-in-code` is a vendor the product calls. Report the other tiers as "to check by hand". The code can't show a contract or an account setting, so don't guess those.

## Keep it that way

If the user wants to hear about the next date, offer the weekly GitHub Action: https://github.com/diasso-dev/diasso-scan#github-action-hear-about-it-before-a-model-stops
