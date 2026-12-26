# Send Diasso Scan results to Drata

From v0.5.9, `diasso-scan push drata` sends an earlier scan's results to a Drata Custom Connection: one record per AI vendor, with the files and lines where the code uses it. With `--drata-vendors` it also adds each AI subprocessor to Drata Vendors and marks it as a subprocessor.

It reads the `ai-subprocessors.json` the scan already wrote, so it doesn't scan again. Push is the only Diasso Scan command that makes a network call, and only you start it. A plain scan sends nothing.

## What you need

- A Drata **Advanced or Enterprise** plan. Drata sells Custom Connections only on those plans; on other plans the API answers 402 and push stops with an error.
- A Drata API key with the **Custom Connections Data: Create** permission. Add **Custom Connections Management: List** if you don't pass `--resource-id`.
- For `--drata-vendors`: the Drata TPRM feature and the **Vendors** list, create and update permissions. Without TPRM, push prints one line, skips the vendor step and still sends the records.
- Drata's API terms accepted in the Drata app. Until then the API answers 412.

## Create the Custom Connection (once)

One API call with the same key does it. Replace `1` with your workspace id:

```sh
curl -sS -X POST https://public-api.drata.com/public/v2/custom-connections \
  -H "Authorization: Bearer $DRATA_API_KEY" -H "Content-Type: application/json" \
  -d '{"name": "Diasso Scan AI vendors", "providerTypes": ["CUSTOM"], "workspaceIds": [1],
       "displayNameKey": "vendor",
       "sampleData": {"id": "github.com/acme/app:openai", "vendor": "OpenAI", "vendorId": "openai",
         "kind": "llm", "subprocessor": true, "tier": "called-in-code", "models": "gpt-4o",
         "evidence": "app/llm.py:12, app/chat.py:40", "evidenceCount": 2,
         "repo": "github.com/acme/app", "commit": "0123abc", "scanner": "diasso-scan v0.5.9",
         "pushedAt": "2027-01-05T10:00:00Z"}}'
```

The `id` in the answer is your connection id. EU and APAC accounts use `public-api.eu.drata.com` or `public-api.apac.drata.com` in place of `public-api.drata.com`.

## Run it

```sh
diasso-scan .                       # writes diasso-scan/ai-subprocessors.json
export DRATA_API_KEY=...            # read from the environment only, never a flag
diasso-scan push drata --connection-id 123
diasso-scan push drata --connection-id 123 --drata-vendors   # also update Vendors
```

| Setting | What it does |
|---|---|
| `DRATA_API_KEY` | Your Drata API key. Required. Push never prints it. |
| `DRATA_API_URL` | API base URL. Default `https://public-api.drata.com/public/v2`. EU: `https://public-api.eu.drata.com/public/v2`. APAC: `https://public-api.apac.drata.com/public/v2`. |
| `--connection-id` | Connection id, or `name:<alias>`. Defaults to `DRATA_CONNECTION_ID`. |
| `--resource-id` | Custom Resource id. Default: the connection's only resource. |
| `--out` | Folder with the scan's reports. Default `diasso-scan`. |
| `--drata-vendors` | Also add each AI subprocessor to Vendors with `isSubProcessor=true`. |

Push exits with 1 when Drata rejects the key (401 or 403), when the plan lacks Custom Connections (402) or when the API terms are not accepted (412). On 429 it waits and retries, up to five times.

## GitHub Action

Store the key as a repository secret, then:

```yaml
- uses: diasso-dev/diasso-scan@v0.5.16
  with:
    drata-token: ${{ secrets.DRATA_API_KEY }}
    drata-connection-id: "123"
    drata-vendors: "true"     # optional, needs Drata TPRM
    # drata-api-url: https://public-api.eu.drata.com/public/v2
```

The Action runs push after the scan, and only when `drata-token` is set.

## What gets sent

Each record holds:

- vendor name and id, kind (`llm`, `vector-db` and so on) and tier, and whether it counts as a subprocessor
- the model ids found for that vendor
- up to 200 `file:line` locations, plus the total count
- the repo name, the commit, the scanner version and the push time

With `--drata-vendors`, Drata gets each subprocessor's name and `isSubProcessor=true`.

Push sends no source code: no lines from your files, no matched text, no secrets. Drata gets names, model ids, file paths and line numbers, and it goes to your own Drata account only.

## How records update

Records are keyed by repo and vendor (`github.com/acme/app:openai`), so several repos can share one connection, and each push updates that repo's records. If you remove a vendor from your code, its old record stays and its `pushedAt` stops changing. Delete it in Drata, or write a Custom Test that flags records with an old `pushedAt`.

Drata takes at most 5 MB per request, so push splits a large report into several requests.
