# Use the vendor list in Semgrep

Do you already run Semgrep? Then just use our rules there. They list the AI vendors in your code:

```sh
semgrep scan --config https://raw.githubusercontent.com/diasso-dev/diasso-scan/main/semgrep/ai-vendors.yaml .
```

Each finding is INFO and has the vendor's name in `metadata.vendor`. This prints just the names:

```sh
semgrep scan --json --config https://raw.githubusercontent.com/diasso-dev/diasso-scan/main/semgrep/ai-vendors.yaml . | jq -r '.results[].extra.metadata.vendor' | sort -u
```

The rules look at Python imports, JavaScript and TypeScript imports, and API addresses. Some apps use the `openai` package but send everything to DeepSeek. You get both names then. I'd just open the file to see which one it is.

## What you don't get

We ran the rules on gpt-researcher (commit `4ba90d3`). They found 36 vendors and Diasso Scan found 39. The rules only look at imports and addresses, so they miss a vendor you call in another way. They also can't tell you if a model is about to be turned off, or if the code only mentions a vendor.

The rules are MIT, like the rest of this repo. Copy them if you want. The file is made from `internal/scanner/rules.go`, so please send changes there.
