# Use Diasso Scan from an AI agent

`diasso-scan mcp` runs the scanner as an MCP server over stdio. A coding agent can ask it "is any AI model in this repo about to be shut off?" and gets the date, with the file and line. It also answers "which AI vendors and models does this repo use?" and "where do we call an LLM?". It can also draft an AI subprocessor list and the AI section of a security questionnaire.

The server reads files only. It never runs the scanned code, calls a vendor or opens a network connection, and it writes nothing to disk.

## Tools

| Tool | Returns |
|---|---|
| `scan_ai_vendors` | The inventory as JSON (`diasso.ai-inventory/v1`): providers with tier, models, regions and flags; findings with file and line. On a big repo it keeps the first findings that fit and says how many it left out. |
| `ai_subprocessor_table` | `AI-SUBPROCESSORS.md` as text: the subprocessor table, rows to confirm by hand, possible prompt logging, evidence per vendor. |
| `ai_questionnaire_draft` | `ai-questionnaire-draft.md` as text: draft answers to 31 AI questionnaire rows, each labelled with how much the code shows. |
| `ai_bom` | The CycloneDX 1.6 AI-BOM as JSON, the same file as `--cyclonedx`. If it is too long for one answer, it tells you the command to run. |
| `model_end_date` | For each model id you give it: the day the vendor stops it, the replacement the vendor names and the page that says so. Or that no date is known. It reads no files. |

The others take an optional `path` (default: the project directory) and `ignore`, a list of shell globs to skip.

## Which folders it may read

`diasso-scan mcp DIR...` allows the folders you list. With no folders, it allows the directory the client starts it in, unless that is `/` or your home directory. If the client supports MCP roots (Claude Code and VS Code do), the folders it reports are allowed too. A `path` outside all of them is refused.

## Install the binary

With [uv](https://docs.astral.sh/uv/) there is nothing to install: use `uvx diasso-scan mcp` as the command in any config below. For Claude Code:

```sh
claude mcp add diasso-scan -- uvx diasso-scan mcp
```

To have the binary on your `PATH`:

```sh
pipx install diasso-scan   # or: go install github.com/diasso-dev/diasso-scan@latest
```

Or take a binary from [Releases](https://github.com/diasso-dev/diasso-scan/releases) and put it on your `PATH` ([install notes](install.md)). The configs below call `diasso-scan` by name.

## Claude Code

```sh
claude mcp add diasso-scan -- diasso-scan mcp
```

Or install the plugin, which adds the MCP server and a skill that tells Claude when to use it:

```
/plugin marketplace add diasso-dev/diasso-scan
/plugin install diasso-scan@diasso
```

## Cursor

`.cursor/mcp.json` in the project (or `~/.cursor/mcp.json` for all projects):

```json
{
  "mcpServers": {
    "diasso-scan": {
      "command": "diasso-scan",
      "args": ["mcp", "${workspaceFolder}"]
    }
  }
}
```

Optional rule, so Cursor reaches for the scanner on these questions:

```sh
mkdir -p .cursor/rules
curl -fsSL -o .cursor/rules/diasso-scan.mdc https://raw.githubusercontent.com/diasso-dev/diasso-scan/main/docs/cursor-rule.mdc
```

## VS Code (Copilot agent mode)

`.vscode/mcp.json`:

```json
{
  "servers": {
    "diasso-scan": {
      "type": "stdio",
      "command": "diasso-scan",
      "args": ["mcp", "${workspaceFolder}"]
    }
  }
}
```

## GitHub Copilot CLI

```sh
copilot plugin marketplace add diasso-dev/diasso-scan
copilot plugin install diasso-scan@diasso
```

This one needs the diasso-scan binary on your PATH.

## Gemini CLI

```sh
gemini extensions install https://github.com/diasso-dev/diasso-scan
```

It runs the scanner with `uvx`, so you need [uv](https://docs.astral.sh/uv/).

## Codex CLI

```sh
codex mcp add diasso-scan -- diasso-scan mcp
```

## Claude Desktop

Download `diasso-scan-VERSION.mcpb` from [Releases](https://github.com/diasso-dev/diasso-scan/releases) and open it. Claude Desktop asks which folders the scanner may read. The bundle carries the binaries for macOS, Linux and Windows.

## Any other MCP client

Command `diasso-scan`, arguments `mcp` and the repo folder, transport stdio. The server is also listed in the [MCP Registry](https://registry.modelcontextprotocol.io) as `io.github.diasso-dev/diasso-scan`.

## AGENTS.md snippet

For agents that read `AGENTS.md` (Codex, Cursor, Copilot and others), add this to the repo's `AGENTS.md`:

```markdown
## AI vendors and models

`uvx diasso-scan . --out /tmp/diasso-scan` lists the AI vendors and models this code uses, with the
file and line for each. It also writes a draft AI subprocessor list (`AI-SUBPROCESSORS.md`) and draft
answers to the AI section of a security questionnaire (`ai-questionnaire-draft.md`). The diasso-scan
MCP tools return the same results. Vendors marked "called in code" are subprocessors; a person
confirms the other tiers. Before you write or change a model name in code, check it with
`uvx diasso-scan end-date MODEL` (or the MCP tool `model_end_date`). Without uv: `pipx run diasso-scan`, or
`go install github.com/diasso-dev/diasso-scan@latest`.
```

## Try it by hand

```sh
printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"sh","version":"0"}}}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"ai_subprocessor_table","arguments":{}}}' \
  | diasso-scan mcp .
```
