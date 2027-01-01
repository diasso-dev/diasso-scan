package scanner

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Field test 2026-12-19 on 15 open-source repos. Each test reproduces one
// issue at the repo's pinned commit, then checks that a real product call of
// the same shape still counts. Hosts are fakes unless a vendor's.

func notCalled(t *testing.T, inv *Inventory, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if got := tierOf(inv, id); got == TierCalled || got == TierUnlisted || got == TierCustomerKey {
			t.Errorf("%s tier = %q, want mentioned or absent", id, got)
		}
	}
}

// #1 Onlook: account pages opened in a browser (claude.ai, chatgpt.com) were
// "sent" because a ternary `? CLAUDE_USAGE_URL : CLAUDE_BILLING_URL` read like
// a url-named key. A host in a !== comparison stays a mention.
func TestField1WebLinksInTernary(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"apps/studio/src/renderer/src/agents/accountLinks.ts": "const CLAUDE_USAGE_URL = 'https://claude.ai/settings/usage';\n" +
			"const CLAUDE_BILLING_URL = 'https://claude.ai/settings/billing';\n" +
			"const CHATGPT_USAGE_URL = 'https://chatgpt.com/codex/settings/usage';\n" +
			"const CHATGPT_BILLING_URL = 'https://chatgpt.com/#settings/Account';\n\n" +
			"export function accountLink(harness: string, page: string): string {\n" +
			"  if (harness === 'codex') return page === 'usage' ? CHATGPT_USAGE_URL : CHATGPT_BILLING_URL;\n" +
			"  return page === 'usage' ? CLAUDE_USAGE_URL : CLAUDE_BILLING_URL;\n}\n\n" +
			"export function openAccountLink(url: string): void {\n  window.open(url, '_blank', 'noopener,noreferrer');\n}\n",
		"apps/studio/src/main/claude/billing.ts": "export function custom(base: string): boolean {\n  const url = new URL(base);\n" +
			"  return url.protocol !== 'https:' || url.hostname !== 'api.anthropic.com';\n}\n",
	})
	notCalled(t, inv, "anthropic", "openai")
	// Negative: a web host constant that a request sends, and a vendor API host
	// behind the same ternary shape, still count.
	inv, _ = scanTree(t, map[string]string{
		"src/codex.ts": "const CHATGPT_API = 'https://chatgpt.com/backend-api/codex/responses';\n\n" +
			"export async function send(body: string) {\n  return fetch(CHATGPT_API, { method: 'POST', body });\n}\n",
		"src/claude.ts": "const ANTHROPIC_URL = 'https://api.anthropic.com/v1/messages';\nconst PROXY_URL = 'https://proxy.fake-co.dev/v1/messages';\n\n" +
			"export function client(direct: boolean) {\n  return createClient({ url: direct ? ANTHROPIC_URL : PROXY_URL });\n}\n",
	})
	wantTiers(t, inv, map[string]string{"openai": TierCalled, "anthropic": TierCalled})
}

// #2 Traceroot: the pi-ai library's getModel("anthropic", ...) and the Daytona
// sandbox SDK were missed.
func TestField2PiAIAndDaytona(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"frontend/packages/core/src/model-resolver.ts": "import { getModel } from \"@earendil-works/pi-ai/compat\";\n" +
			"import type { Api, Model } from \"@earendil-works/pi-ai\";\n\n" +
			"export function resolve(provider: string, modelId: string): Model<Api> {\n  return getModel(provider as any, modelId as any);\n}\n\n" +
			"export function defaultModel(): Model<Api> {\n  return getModel(\"anthropic\" as any, \"claude-sonnet-4-5\" as any) as Model<Api>;\n}\n",
		"frontend/ee/agent/src/executors/daytona.ts": "import { Daytona } from \"@daytonaio/sdk\";\n\n" +
			"export class DaytonaExecutor {\n  constructor() {\n    this.daytona = new Daytona({\n      apiKey: process.env.DAYTONA_API_KEY,\n    });\n  }\n}\n",
	})
	wantTiers(t, inv, map[string]string{"anthropic": TierCalled, "daytona": TierCalled})
	// Sim's toolbox host and Corsair's analytics host are Daytona's, not unlisted endpoints.
	inv, _ = scanTree(t, map[string]string{
		"apps/sim/tools/daytona/utils.ts": "export const DAYTONA_API_BASE_URL = 'https://app.daytona.io/api'\n\n" +
			"export const DAYTONA_TOOLBOX_BASE_URL = 'https://proxy.app.daytona.io/toolbox'\n\n" +
			"export const DAYTONA_ANALYTICS_URL = 'https://analytics.app.daytona.io/api'\n\n" +
			"export async function run(id: string) {\n  return fetch(`${DAYTONA_TOOLBOX_BASE_URL}/${id}/process/execute`, { method: 'POST' })\n}\n",
	})
	wantTiers(t, inv, map[string]string{"daytona": TierCalled, "endpoint:proxy.app.daytona.io": "", "endpoint:analytics.app.daytona.io": ""})
	// Negative: another library's getModel("anthropic") names no pi-ai call.
	inv, _ = scanTree(t, map[string]string{
		"src/registry.ts": "import { getModel } from './models';\n\nexport const m = getModel(\"anthropic\", \"claude-sonnet-4-5\");\n",
	})
	notCalled(t, inv, "anthropic")
	for _, id := range piProviders {
		if byID[id] == nil {
			t.Errorf("piProviders maps to unknown vendor %q", id)
		}
	}
}

// #3 Supermemory: an example file (claude-memory-simple-example.ts) and the
// SDK's demo app (apps/sdk-playground) are not the product.
func TestField3ExampleFileAndSDKPlayground(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"packages/tools/src/claude-memory-simple-example.ts": "import Anthropic from '@anthropic-ai/sdk';\n\nconst anthropic = new Anthropic();\n" +
			"export async function main() {\n  return anthropic.messages.create({ model: 'claude-sonnet-4-5', max_tokens: 100, messages: [] });\n}\n",
		"apps/sdk-playground/src/lib/chat-handlers.ts": "import OpenAI from 'openai';\n\nexport async function chat(prompt: string) {\n" +
			"  const client = new OpenAI();\n  return client.chat.completions.create({ model: 'gpt-5', messages: [{ role: 'user', content: prompt }] });\n}\n",
	})
	notCalled(t, inv, "anthropic", "openai")
	// Negative: a product LLM playground (Langfuse-style features/playground),
	// a product action that generates an example, and few-shot examples.ts.
	for _, rel := range []string{"web/src/features/playground/server/run.ts", "src/server/generate-example.ts", "src/prompts/examples.ts", "src/app/playground/route.ts"} {
		inv, _ = scanTree(t, map[string]string{
			rel: "import OpenAI from 'openai';\n\nexport async function run(prompt: string) {\n  const client = new OpenAI();\n" +
				"  return client.chat.completions.create({ model: 'gpt-5', messages: [{ role: 'user', content: prompt }] });\n}\n",
		})
		if got := tierOf(inv, "openai"); got != TierCalled {
			t.Errorf("%s: openai tier = %q, want called", rel, got)
		}
	}
}

// #4 Notte: a plain PostHog client stored in a variable named posthog_client is
// product analytics, not PostHog's LLM analytics.
func TestField4PlainPostHogClientVar(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"packages/notte-core/src/notte_core/telemetry.py": "import posthog\n\n\ndef _clients():\n    posthog_client = _posthog_client()\n" +
			"    return posthog_client\n\n\ndef capture(event):\n    posthog_client = _clients()\n    posthog_client.capture(event)\n",
	})
	notCalled(t, inv, "posthog-ai")
	// Negative: the AI wrapper's keyword argument, on one line or several.
	inv, _ = scanTree(t, map[string]string{
		"app/llm.py": "from posthog.ai.openai import OpenAI\n\nclient = OpenAI(\n    api_key=key,\n    posthog_client=posthog,\n)\n",
	})
	wantTiers(t, inv, map[string]string{"posthog-ai": TierCalled})
}

// #5 Zero: Cloudflare Workers AI through the AI binding (env.AI.run('@cf/...')).
func TestField5WorkersAIBinding(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"apps/server/src/thread-workflow-utils/workflow-functions.ts": "export async function summarize(env: Env, text: string) {\n" +
			"  const response = await env.AI.run('@cf/meta/llama-4-scout-17b-16e-instruct', {\n    messages: [{ role: 'user', content: text }],\n  });\n  return response;\n}\n",
	})
	wantTiers(t, inv, map[string]string{"cloudflare-ai": TierCalled})
	// Zero imports env from its own module: still the AI binding.
	inv, _ = scanTree(t, map[string]string{
		"apps/server/src/pipelines.ts": "import { env } from '../env';\n\nexport async function embed(text: string) {\n" +
			"  return env.AI.run(\n    '@cf/baai/bge-large-en-v1.5',\n    { text: [text] },\n  );\n}\n",
	})
	wantTiers(t, inv, map[string]string{"cloudflare-ai": TierCalled})
	// Negative: a test file is still a test.
	inv, _ = scanTree(t, map[string]string{
		"apps/server/src/workflow.test.ts": "it('runs', async () => { await env.AI.run('@cf/meta/llama-3', {}); });\n",
	})
	notCalled(t, inv, "cloudflare-ai")
}

// #9 Cognee: a code call inside a JSON data string (a conformance case) is not
// a call. Product code calling the same constructor still counts.
func TestField9CodeInJSONString(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"integrations/conformance/capture_policy_cases.json": "{\n  \"cases\": [\n    {\n" +
			"      \"source\": \"tok = AutoTokenizer.from_pretrained(\\\"bert-base\\\")\",\n" +
			"      \"embed\": \"model = SentenceTransformer(\\\"all-MiniLM-L6-v2\\\")\"\n    }\n  ]\n}\n",
	})
	notCalled(t, inv, "hf-local")
	inv, _ = scanTree(t, map[string]string{
		"cognee/infrastructure/llm/tokenizer/adapter.py": "from transformers import AutoTokenizer\n\n\ndef load(name):\n    return AutoTokenizer.from_pretrained(name)\n",
		"config/models.json":                             "{\n  \"ollama\": { \"url\": \"http://localhost:11434\" }\n}\n",
	})
	wantTiers(t, inv, map[string]string{"hf-local": TierCalled})
}

// #11 Rowboat: Maritime (micro-VM hosting for managed agents) had no vendor
// row; its base URL reaches fetch through a parameter default.
func TestField11Maritime(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"apps/harbor/packages/server/src/connectors/maritime/api.ts": "export const MARITIME_API = 'https://api.maritime.sh';\n\n" +
			"export function maritimeApi(key: string, base = MARITIME_API): MaritimeApi {\n  const headers = { authorization: `Bearer ${key}` };\n" +
			"  async function call<T>(path: string): Promise<T> {\n    const res = await fetch(`${base}${path}`, { headers });\n    return (await res.json()) as T;\n  }\n  return { call };\n}\n",
	})
	wantTiers(t, inv, map[string]string{"maritime": TierCalled})
	// Negative: a parameter default that never reaches a request, and a call's
	// keyword argument (not a signature), stay mentions.
	inv, _ = scanTree(t, map[string]string{
		"src/hosts.ts": "export const MARITIME_API = 'https://api.maritime.sh';\n\nexport function label(key: string, base = MARITIME_API): string {\n" +
			"  return `${key}@${base}`;\n}\n",
		"src/hosts.py": "MARITIME_API = \"https://api.maritime.sh\"\n\nlabel = describe(name, base=MARITIME_API)\nbase = other_url()\nrequests.get(base)\n",
	})
	notCalled(t, inv, "maritime")
}

// #12 Latitude: the region table its trace importer reads (the customer's own
// Langfuse / LangSmith / Braintrust account) and an onboarding .env snippet
// (IBM watsonx) are not calls. Regional hosts (hipaa.cloud.langfuse.com,
// apac.api.smith.langchain.com, api-eu.braintrust.dev) are those vendors.
func TestField12ImportRegionsAndEnvSnippet(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"packages/domain/imports/src/entities/import-region.ts": "export const LANGFUSE_REGION_DEFINITIONS = {\n" +
			"  eu: { label: \"EU\", baseUrl: \"https://cloud.langfuse.com\" },\n  \"hipaa-us\": { label: \"HIPAA\", baseUrl: \"https://hipaa.cloud.langfuse.com\" },\n}\n" +
			"export const LANGSMITH_REGION_DEFINITIONS = {\n  \"gcp-apac\": { label: \"APAC\", baseUrl: \"https://apac.api.smith.langchain.com\" },\n" +
			"  \"aws-us\": { label: \"AWS US\", baseUrl: \"https://aws.api.smith.langchain.com\" },\n}\n" +
			"export const BRAINTRUST_REGION_DEFINITIONS = {\n  eu: { label: \"EU\", baseUrl: \"https://api-eu.braintrust.dev\" },\n}\n",
		"apps/web/src/components/onboarding-integration-snippets.ts": "export function envFor(provider: string): string {\n  switch (provider) {\n" +
			"    case \"watsonx\":\n      return `WATSONX_API_KEY=...\nWATSONX_PROJECT_ID=...\nWATSONX_URL=https://us-south.ml.cloud.ibm.com`\n" +
			"    default:\n      return \"\"\n  }\n}\n",
	})
	notCalled(t, inv, "langfuse", "langsmith", "braintrust", "ibm-watsonx")
	for _, p := range inv.Providers {
		if p.Tier == TierUnlisted {
			t.Errorf("regional host listed as unlisted endpoint: %s", p.ID)
		}
	}
	// Negative: tracing set up in product code, an LLM call in an importer, a
	// real watsonx request, and a template literal that is a prompt.
	inv, _ = scanTree(t, map[string]string{
		"apps/backend/src/instrumentation.ts": "import { LangfuseSpanProcessor } from '@langfuse/otel';\n\n" +
			"export const processor = new LangfuseSpanProcessor({ baseUrl: 'https://hipaa.cloud.langfuse.com' });\n",
		"packages/domain/imports/src/embed.ts": "import OpenAI from 'openai';\n\nconst client = new OpenAI();\n" +
			"export const embed = (text: string) => client.embeddings.create({ model: 'text-embedding-3-small', input: text });\n",
		"src/watsonx.ts": "export async function generate(input: string) {\n  return fetch(`https://us-south.ml.cloud.ibm.com/ml/v1/text/generation?version=2024-05-01`, {\n" +
			"    method: 'POST', body: JSON.stringify({ input }) });\n}\n",
	})
	wantTiers(t, inv, map[string]string{"langfuse": TierCalled, "openai": TierCalled, "ibm-watsonx": TierCalled})
}

// #7 Laminar (open class X1): the repo traces its own app with its own SDK.
// The row keeps its tier (mem0 and langfuse really call their own cloud) and
// says it looks like the repo's own product; other vendors get no such note.
func TestField7OwnProductNote(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"package.json": "{\n  \"name\": \"lmnr\",\n  \"private\": true\n}\n",
		"frontend/instrumentation.ts": "export async function register() {\n  if (process.env.LMNR_PROJECT_API_KEY) {\n" +
			"    const { LaminarAiSdkTelemetry } = await import(\"@lmnr-ai/lmnr\");\n    registerTelemetry(new LaminarAiSdkTelemetry());\n  }\n}\n",
		"frontend/lib/ai.ts": "import OpenAI from 'openai';\n\nconst client = new OpenAI();\nexport const ask = (p: string) => client.chat.completions.create({ model: 'gpt-5', messages: [{ role: 'user', content: p }] });\n",
	})
	wantTiers(t, inv, map[string]string{"laminar": TierCalled, "openai": TierCalled})
	for _, p := range inv.Providers {
		if got := strings.Contains(p.Note, ownVendorNote); got != (p.ID == "laminar") {
			t.Errorf("%s: own-product note = %v", p.ID, got)
		}
	}
}

// #13 Corsair: 70k files with large generated JSON catalogs ran for 20
// minutes. JSON / YAML data over 256 KB is skipped and listed, and every
// size skip is counted, past the 100 lines truncated keeps. Code files and
// data under the cap are read as before.
func TestField13DataFileCap(t *testing.T) {
	big := "{\n  \"providers\": [\n" + strings.Repeat("    {\"name\": \"x\", \"baseUrl\": \"https://api.fireworks.ai/inference/v1\"},\n", 4000) + "  ]\n}\n"
	code := "import OpenAI from 'openai';\nconst client = new OpenAI();\nexport const ask = (p: string) => client.chat.completions.create({ model: 'gpt-5', messages: [{ role: 'user', content: p }] });\n" +
		strings.Repeat("export const pad = 'xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx';\n", 3500)
	files := map[string]string{
		"explorer/data/plugins/catalog.provider.json": big,
		"src/ai.ts": code,
		"templates/openai-connector.json": "{\n  \"value\": \"io.camunda:http-json:1\",\n  \"properties\": [\n    { \"id\": \"url\", \"value\": \"https://api.openai.com/v1/chat/completions\" }\n  ]\n}\n" +
			strings.Repeat("\n", 100000),
	}
	for i := 0; i < 105; i++ {
		files["zdump/d"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+i/26))+".yaml"] = strings.Repeat("k: v\n", 60000)
	}
	inv, page := scanTree(t, files)
	if len(big) <= maxDataFileSize || len(code) <= maxDataFileSize || len(code) > maxFileSize {
		t.Fatalf("fixture sizes: json %d, code %d", len(big), len(code))
	}
	notCalled(t, inv, "fireworks")
	wantTiers(t, inv, map[string]string{"openai": TierCalled})
	if !strings.Contains(strings.Join(inv.Truncated, "\n"), "explorer/data/plugins/catalog.provider.json: skipped, data file larger than 256 KB") {
		t.Errorf("data file skip not listed: %v", inv.Truncated[:min(3, len(inv.Truncated))])
	}
	if inv.SizeLimited != 106 || len(inv.Truncated) != maxTruncatedLn {
		t.Errorf("size limited = %d, truncated lines = %d", inv.SizeLimited, len(inv.Truncated))
	}
	if !strings.Contains(page, "Size limits: 106 file(s)") {
		t.Error("report header does not count every size skip")
	}
}

// #13: the literal prefilter in front of the per-line rule regexes never
// skips a line a rule matches. Every rule has literals, and every fixture line
// a rule matches passes its prefilter.
func TestField13RuleHints(t *testing.T) {
	type rule struct {
		re *regexp.Regexp
		h  litHint
	}
	var rules []rule
	for _, v := range vendorCalls {
		rules = append(rules, rule{v.re, v.hint})
	}
	for i, a := range appSignals {
		rules = append(rules, rule{a.re, appSignalHints[i]})
	}
	for _, g := range genericCalls {
		rules = append(rules, rule{g.re, g.hint})
	}
	// 12-25 perf: the line regexes behind lineRe.in and the host table.
	for _, l := range []lineRe{liteImportRe, pyImportRe, jsImportRe, goImportRe, urlRe, regionRe, zdrRe, traceAttrRe, promptLogRe, keyRe,
		consumerRe, promptAssignRe, rbPromptRe, carrierCtorRe, openaiModBaseRe, modelProviderRe, javaClientRe, azureDeployPathRe, tmplHostRe} {
		rules = append(rules, rule{l.Regexp, l.hint})
	}
	for _, h := range hostRules {
		rules = append(rules, rule{h.re.Regexp, h.re.hint})
	}
	for k, a := range appSignals { // fileSig: its literals must survive blanking the line's string literals
		if a.kind == "llm-key-store" && strings.ContainsAny(strings.Join(appSignalHints[k].lits, ""), "\"'`") {
			t.Errorf("llm-key-store hint holds a quote: %q", appSignalHints[k].lits)
		}
	}
	if h := hintOf(`(?i)\b(?:ai|llm)_?(?:enabled|kill_?switch)\b`); strings.Join(h.lits, ",") != "enabled,switch" {
		t.Errorf("concat keeps the rarest part: %+v", h)
	}
	if re := regexp.MustCompile(`(?i)class`); !re.MatchString("claſs") || !hintOf(re.String()).may("claſs", foldLine("claſs")) {
		t.Error("long s: a (?i) rule's hint skips a line it matches")
	}
	for _, r := range rules {
		if !r.h.ok {
			t.Errorf("no literal hint for %s (always runs; fine, but slow)", r.re)
		}
	}
	if !envUpperUnderscore {
		t.Error("an env name without NAME_ shape turned the env prefilter off")
	}
	h := hintOf(`(?i)\bfoo\(|bar_baz`)
	if !h.ok || !h.fold || strings.Join(h.lits, ",") != "foo(,bar_baz" || !h.may("x FOO(", "x foo(") || h.may("food", "food") {
		t.Errorf("hint = %+v", h)
	}
	if h := hintOf(`(?:Async)?Client\(`); strings.Join(h.lits, ",") != "Client(" {
		t.Errorf("optional prefix: %+v", h)
	}
	if h := hintOf(`a*|b`); h.ok {
		t.Errorf("a*|b has no required literal: %+v", h)
	}
	n := 0
	filepath.WalkDir("testdata", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		data, _ := os.ReadFile(p)
		for _, l := range strings.Split(string(data), "\n") {
			for _, r := range rules {
				if r.re.MatchString(l) {
					n++
					if !r.h.may(l, foldLine(l)) {
						t.Errorf("%s: hint skips a matching line: %q", r.re, l)
					}
				}
			}
			if envRe().MatchString(l) && !upperUnderscore(l) {
				t.Errorf("env prefilter skips %q", l)
			}
		}
		return nil
	})
	if n < 20 {
		t.Errorf("only %d fixture lines matched a rule", n)
	}
}

// Cloud bench run 10 (v0.3.4, bench notes AA1-AA8).

// AA1 big-AGI: a host constant reached through an env fallback
// (`process.env.X || CONST`, `os.environ.get("X", CONST)`) is sent.
func TestRun10AA1EnvFallbackHost(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"src/modules/llms/server/openai/openai.access.ts": "const DEFAULT_GROQ_HOST = 'https://api.groq.com/openai';\nconst DEFAULT_PERPLEXITY_HOST = 'https://api.perplexity.ai';\n" +
			"export function access(dialect: string, key: string, body: unknown) {\n  switch (dialect) {\n    case 'groq':\n" +
			"      return fetch((process.env.GROQ_API_HOST || DEFAULT_GROQ_HOST) + '/v1/chat/completions', { method: 'POST', headers: { Authorization: 'Bearer ' + key }, body: JSON.stringify(body) });\n" +
			"    case 'perplexity':\n      return fetch(DEFAULT_PERPLEXITY_HOST + '/chat/completions', { method: 'POST', headers: { Authorization: 'Bearer ' + key }, body: JSON.stringify(body) });\n  }\n}\n",
		"agent/parallel.py": "import os\nimport httpx\n\nDEFAULT_BASE = \"https://api.parallel.ai\"\n\n" +
			"def search(q, key):\n    base = os.environ.get(\"PARALLEL_BASE_URL\", DEFAULT_BASE)\n    return httpx.post(base + \"/v1beta/search\", json={\"q\": q}, headers={\"x-api-key\": key})\n",
	})
	wantTiers(t, inv, map[string]string{"groq": TierCalled, "perplexity": TierCalled, "parallel": TierCalled})
	// The real big-AGI shape: a host helper with a fallback, assigned to a
	// local, then a url: key built by another host helper.
	inv, _ = scanTree(t, map[string]string{
		"src/modules/llms/server/openai/openai.access.ts": "const DEFAULT_GROQ_HOST = 'https://api.groq.com/openai';\n\n" +
			"export function openAIAccess(access: any, apiPath: string): { headers: HeadersInit, url: string } {\n  switch (access.dialect) {\n    case 'groq':\n" +
			"      let groqKey = access.oaiKey || llmsServerKeyForHost(access.oaiHost, env.GROQ_API_KEY, DEFAULT_GROQ_HOST);\n" +
			"      const groqHost = llmsFixupHost(access.oaiHost || DEFAULT_GROQ_HOST, apiPath);\n\n" +
			"      return {\n        headers: {\n          'Authorization': `Bearer ${groqKey}`,\n        },\n        url: llmsApiUrl(groqHost, apiPath),\n      };\n  }\n}\n",
	})
	wantTiers(t, inv, map[string]string{"groq": TierCalled})
	// Negative: the same fallback that only builds a label stays a mention.
	inv, _ = scanTree(t, map[string]string{
		"src/label.ts": "const DEFAULT_GROQ_HOST = 'https://api.groq.com/openai';\nexport const label = 'Groq at ' + (process.env.GROQ_API_HOST || DEFAULT_GROQ_HOST);\n" +
			"const shown = displayHost(process.env.GROQ_API_HOST || DEFAULT_GROQ_HOST);\nconsole.log(shown);\nconst ok = isAllowedUrl(DEFAULT_GROQ_HOST);\n",
	})
	notCalled(t, inv, "groq")
}

// AA2 nanobot: httpx.AsyncClient().get/post to a vendor host is a request.
func TestRun10AA2HttpxAsyncClient(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"nanobot/agent/tools/web.py": "import httpx\n\nclass WebSearch:\n    async def _search_kagi(self, query, n):\n" +
			"        r = await httpx.AsyncClient().get(\"https://kagi.com/api/v0/search\", params={\"q\": query, \"limit\": n}, headers={\"Authorization\": \"Bot \" + self.key})\n        return r.json()\n" +
			"    async def _search_serper(self, query, n):\n        r = await httpx.AsyncClient().post(\"https://google.serper.dev/search\", json={\"q\": query}, headers={\"X-API-KEY\": self.key})\n        return r.json()\n",
	})
	wantTiers(t, inv, map[string]string{"kagi": TierCalled, "serper": TierCalled})
	// The real nanobot shape: a verb-named JSON helper takes the URL.
	inv, _ = scanTree(t, map[string]string{
		"nanobot/agent/tools/web.py": "class WebSearch:\n    async def _search_kagi(self, query, n):\n        api_key = self._api_key(\"kagi\")\n" +
			"        data = await self._post_search_json(\n            \"https://kagi.com/api/v1/search\", {\"Authorization\": f\"Bearer {api_key}\"},\n            {\"query\": query, \"limit\": n},\n        )\n        return data\n" +
			"    async def _search_exa(self, query, n):\n        data = await self._post_search_json(\"https://api.exa.ai/search\", headers, body)\n        return data\n",
	})
	wantTiers(t, inv, map[string]string{"kagi": TierCalled, "exa": TierCalled})
	// Negative: a dict read on a call result is not a request.
	inv, _ = scanTree(t, map[string]string{
		"app/links.py": "def kagi_link(cfg):\n    return load_config().get(\"https://kagi.com/search\", \"\")\n\n" +
			"def exa_docs():\n    return posture_api(\"https://api.exa.ai/docs\")\n",
	})
	notCalled(t, inv, "kagi", "exa")
}

// AA3 airi: a mock database helper is test code.
func TestRun10AA3MockFiles(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"server/apps/api/src/libs/mock-db.ts": "export async function setup(db: any) {\n  await db.exec('CREATE EXTENSION IF NOT EXISTS vector')\n}\n",
	})
	notCalled(t, inv, "pgvector")
	for _, n := range []string{"mock-db.ts", "mocks.py", "client.mock.ts", "openai_fake.py", "stub_llm.go"} {
		if !devPath("src/" + n) {
			t.Errorf("%s: want dev", n)
		}
	}
	// Negatives: product features and words that start with mock/fake/stub.
	for _, n := range []string{"mock-interview.ts", "mockup.tsx", "stubborn.ts", "fake-news-detector.py", "mocktail.ts", "fakeout.go"} {
		if devPath("src/" + n) {
			t.Errorf("%s: want product", n)
		}
	}
}

// AA8 openclaw / n8n: a static model catalog JSON on a vendor's host is not an
// AI endpoint.
func TestRun10AA8ModelCatalogJSON(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"extensions/nvidia/provider-catalog.ts": "export const NVIDIA_DEFAULT_MODEL_ID = \"nvidia/nemotron-3-ultra-550b-a55b\";\n" +
			"const NVIDIA_MODELS_URL = \"https://integrate.api.nvidia.com/v1/models\";\nconst NVIDIA_FEATURED_MODELS_URL =\n" +
			"  \"https://assets.ngc.nvidia.com/products/api-catalog/featured-models.json\";\n\n" +
			"export async function featured() {\n  const res = await fetch(NVIDIA_FEATURED_MODELS_URL);\n  return res.json();\n}\n",
		"packages/agents/src/sdk/catalog.ts": "import { splitModelId } from '@n8n/ai-utilities/agent-config';\n\nconst MODELS_DEV_URL = 'https://models.dev/api.json';\n\n" +
			"const MODELS_DEV_PROVIDER_ALIASES: Record<string, string> = {\n\t'amazon-bedrock': 'aws-bedrock',\n\tazure: 'azure-openai',\n};\n\n" +
			"export async function load() {\n  return (await fetch(MODELS_DEV_URL)).json();\n}\n",
	})
	for _, p := range inv.Providers {
		if strings.HasPrefix(p.ID, "endpoint:") && p.Tier != TierMentioned {
			t.Errorf("unexpected row %s (%s)", p.ID, p.Tier)
		}
	}
	// Negative: a JSON-named path on an API that takes a prompt still counts.
	inv, _ = scanTree(t, map[string]string{
		"src/llm.ts": "import OpenAI from 'openai';\nconst client = new OpenAI();\nexport async function ask(prompt: string) {\n" +
			"  return fetch('https://llm.acme-gpu.ai/v1/chat/completions.json', { method: 'POST', body: JSON.stringify({ messages: [{ role: 'user', content: prompt }] }) });\n}\n",
	})
	if tierOf(inv, "endpoint:llm.acme-gpu.ai") != TierUnlisted {
		t.Errorf("endpoint:llm.acme-gpu.ai tier = %q, want unlisted", tierOf(inv, "endpoint:llm.acme-gpu.ai"))
	}
}

// AA4 hermes-agent / openclaw: a provider plugin's address with no AI
// library in the file. hermes: ModelProvider(transport=ApiEndpoint(url)).
// openclaw: ARCEE_BASE_URL next to a model table (contextWindow, maxTokens),
// used from another file.
func TestRun10AA4ProviderPluginHosts(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"plugins/model-providers/arcee/__init__.py": "\"\"\"Arcee AI provider profile.\"\"\"\n\nfrom providers import ApiEndpoint, ModelProvider\n\nModelProvider(\n" +
			"    name=\"arcee\", aliases=(\"arcee-ai\", \"arceeai\"),\n    transport=ApiEndpoint(\"https://api.arcee.ai/api/v1\", env_vars=(\"ARCEEAI_API_KEY\",)),\n).register()\n",
		"plugins/model-providers/gmi/__init__.py": "from providers import ApiEndpoint, ModelProvider\n\nModelProvider(\n    name=\"gmi\",\n" +
			"    transport=ApiEndpoint(\"https://api.gmi-serving.com/v1\", env_vars=(\"GMI_API_KEY\",)),\n).register()\n",
		"extensions/liquid/models.ts": "import type { ModelDefinitionConfig } from \"openclaw/plugin-sdk/provider-model-shared\";\n\n" +
			"export const LIQUID_BASE_URL = \"https://api.liquid.ai/v1\";\n\nexport const LIQUID_MODEL_CATALOG: ModelDefinitionConfig[] = [\n  {\n" +
			"    id: \"lfm-7b\",\n    name: \"LFM 7B\",\n    reasoning: false,\n    input: [\"text\"],\n    contextWindow: 32768,\n    maxTokens: 8192,\n  },\n];\n",
	})
	wantTiers(t, inv, map[string]string{"endpoint:api.arcee.ai": TierUnlisted, "endpoint:api.gmi-serving.com": TierUnlisted, "endpoint:api.liquid.ai": TierUnlisted})
	// hermes-agent's ProviderProfile(base_url=...) and the bench repro's
	// ProviderSpec(default_api_base=...).
	inv, _ = scanTree(t, map[string]string{
		"plugins/model-providers/gmi/__init__.py": "from providers.base import ProviderProfile\n\ngmi = ProviderProfile(\n    name=\"gmi\", display_name=\"GMI Cloud\",\n" +
			"    signup_url=\"https://www.gmicloud.ai/\", env_vars=(\"GMI_API_KEY\", \"GMI_BASE_URL\"),\n    base_url=\"https://api.gmi-serving.com/v1\", auth_type=\"api_key\",\n)\n",
		"providers/registry.py": "from spec import ProviderSpec\nARCEE = ProviderSpec(\n    name=\"arcee\",\n    keywords=(\"arcee\",),\n    env_key=\"ARCEE_API_KEY\",\n    default_api_base=\"https://api.arcee.ai/v1\",\n)\n",
	})
	wantTiers(t, inv, map[string]string{"endpoint:api.arcee.ai": TierUnlisted, "endpoint:api.gmi-serving.com": TierUnlisted})
	// Negatives: an endpoint object with no model provider near it, and a base
	// URL constant with no model table, stay out.
	inv, _ = scanTree(t, map[string]string{
		"billing/stripe.py":   "from http_api import ApiEndpoint\n\nSTRIPE = ApiEndpoint(\"https://api.stripe.com/v1\", env_vars=(\"STRIPE_KEY\",))\n",
		"billing/profiles.py": "from payments import PaymentProviderProfile\n\nPADDLE = PaymentProviderProfile(\n    name=\"paddle\",\n    base_url=\"https://api.paddle-billing.io/v1\",\n)\n",
		"src/search.ts":       "export const SEARCH_BASE_URL = \"https://api.typesense.example-cloud.io/v1\";\n\nexport const PAGE_SIZE = 20;\n",
	})
	for _, p := range inv.Providers {
		if strings.HasPrefix(p.ID, "endpoint:") && p.Tier == TierUnlisted {
			t.Errorf("unexpected row %s (%s)", p.ID, p.Tier)
		}
	}
}

// AA6: E2B is a code sandbox, not an LLM.
func TestRun10AA6SandboxKind(t *testing.T) {
	for _, id := range []string{"e2b", "daytona"} {
		if p := byID[id]; p == nil || p.Kind != "sandbox" {
			t.Errorf("%s kind = %v, want sandbox", id, p)
		}
	}
}

// activepieces d37c0ab (research/CLAUDE-QUALITY-1219.md, Q4): "deploy
// completion" inside a long log message is text, not a logged LLM completion.
func TestLogTextCompletionWord(t *testing.T) {
	logged := func(files map[string]string) []string {
		inv, _ := scanTree(t, files)
		var got []string
		for _, f := range inv.Findings {
			if f.Kind == "prompt-logging" {
				got = append(got, f.File+":"+f.Match)
			}
		}
		return got
	}
	ai := "import OpenAI from 'openai'\nconst client = new OpenAI()\n"
	if got := logged(map[string]string{
		"src/workers/rpc/worker-rpc-service.ts": ai + "export function check(log: any, rpcMethod: string, logFields: object) {\n" +
			"    log.error(logFields, `[workerRpc#${rpcMethod}] Withholding work — a release version could not be read from package.json (reported as 0.0.0); this will NOT self-heal on deploy completion, check the worker/app deployment (cwd/packaging)`)\n}\n",
	}); len(got) != 0 {
		t.Errorf("log text flagged as prompt logging: %v", got)
	}
	// Positive: a completion object passed to the logger still counts.
	if got := logged(map[string]string{
		"src/chat.ts": ai + "export async function ask(log: any, prompt: string) {\n  const completion = await client.chat.completions.create({ model: 'gpt-4o', messages: [{ role: 'user', content: prompt }] })\n" +
			"  log.info({ completion }, `finished the long-running chat request for the workspace assistant after streaming every token back to the browser window`)\n  return completion\n}\n",
	}); len(got) != 1 {
		t.Errorf("completion object logging = %v, want 1 finding", got)
	}
}

// AA5 hermes-agent: a client call is cited before a URL row (billing links).
func TestRun10AA5EvidenceOrder(t *testing.T) {
	order := []Finding{{Kind: "vendor-call"}, {Kind: "endpoint"}, {Kind: "env"}, {Kind: "model"}, {Kind: "vendor-call", Dev: true}}
	for i := 1; i < len(order); i++ {
		if evRank(order[i-1]) >= evRank(order[i]) {
			t.Errorf("evRank(%+v) >= evRank(%+v)", order[i-1], order[i])
		}
	}
}
