package scanner

import (
	"strings"
	"testing"
)

// Regression fixtures from QA review round 5 (fx/f2-f4, anything-llm,
// tgpt). Each test is named after its fixture.

// ai05 returns the AI-05 draft answer from the rendered reports.
func ai05(all string) string {
	_, rest, _ := strings.Cut(all, "## AI-05.")
	_, rest, _ = strings.Cut(rest, "**Draft answer:** ")
	ans, _, _ := strings.Cut(rest, "\n")
	return ans
}

// H1: the OpenAI Agents SDK. Runner.run / run( is the OpenAI call;
// @function_tool / tools=[...] on an Agent is tool use (AI-05).
func TestGate5F2AgentsSDK(t *testing.T) {
	inv, all := scanTree(t, map[string]string{
		"backend/requirements.txt": "openai-agents==0.6.1\nfastapi\n",
		"backend/support.py": "from agents import Agent, Runner, function_tool\n\n\n@function_tool\ndef refund_order(order_id: str) -> str:\n" +
			"    return f\"refunded {order_id}\"\n\n\nsupport_agent = Agent(\n    name=\"Support\",\n    model=\"gpt-5-mini\",\n    tools=[refund_order],\n)\n\n\n" +
			"async def handle(user_message: str) -> str:\n    result = await Runner.run(support_agent, user_message)\n    return result.final_output\n",
	})
	wantTiers(t, inv, map[string]string{"openai": TierCalled, "openai-agents": TierMentioned})
	if a := ai05(all); !strings.HasPrefix(a, "Yes") {
		t.Errorf("AI-05 = %q, want Yes", a)
	}
	// Multi-line import (openai-cs-agents-demo guardrails.py), and JS @openai/agents.
	inv, _ = scanTree(t, map[string]string{
		"g.py":         "from agents import (\n    Agent,\n    Runner,\n)\n\nasync def check(x):\n    return await Runner.run_streamed(guard, x)\n",
		"package.json": "{\"dependencies\": {\"@openai/agents\": \"^0.3.0\"}}\n",
		"src/a.ts": "import { Agent, run, tool } from '@openai/agents';\nconst t = tool({ name: 'x', execute: async () => 'y' });\n" +
			"const agent = new Agent({ name: 'A', tools: [t] });\nexport const go = async (q: string) => await run(agent, q);\n",
	})
	wantTiers(t, inv, map[string]string{"openai": TierCalled})
	// Unless the agents get another model provider: the client's own host decides.
	inv, _ = scanTree(t, map[string]string{
		"a.py": "from agents import Agent, Runner\nfrom agents.extensions.models.litellm_model import LitellmModel\n" +
			"a = Agent(name=\"A\", model=LitellmModel(model=\"anthropic/claude-sonnet-4-5\"))\nr = Runner.run_sync(a, \"hi\")\n",
	})
	if tierOf(inv, "openai") == TierCalled {
		t.Error("LitellmModel agent: openai called, want not called")
	}
	// A local package named agents is not the SDK.
	inv, _ = scanTree(t, map[string]string{
		"app/main.py": "from agents import Planner, Coder\n\ndef go(q):\n    return Planner().run(q)\n",
	})
	if len(inv.Providers) != 0 {
		t.Errorf("local agents package: providers = %+v, want none", inv.Providers)
	}
}

// H2: new URL(...) only parses. A host compared through it is a mention;
// a URL object that reaches a request is sent.
func TestGate5F4NewURL(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"app/allow.ts": "import { streamText } from 'ai'\nconst BLOCKED = [new URL('https://api.anthropic.com').host, new URL('https://api.cohere.com').host]\n" +
			"export function isBlocked(u: string): boolean {\n  return BLOCKED.includes(new URL(u).host)\n}\n" +
			"export async function vendorStatus(): Promise<string> {\n  const r = await fetch('https://status.openai.com/api/v2/status.json')\n  return (await r.json()).status.indicator\n}\n",
	})
	wantTiers(t, inv, map[string]string{"anthropic": TierMentioned, "cohere": TierMentioned, "endpoint:status.openai.com": ""})
	inv, _ = scanTree(t, map[string]string{
		"a.ts": "const u = new URL('https://api.anthropic.com/v1/messages')\nexport const r = fetch(u, { method: 'POST' })\n",
		"b.ts": "export const r = fetch(new URL('https://api.cohere.com/v2/chat'))\n",
	})
	wantTiers(t, inv, map[string]string{"anthropic": TierCalled, "cohere": TierCalled})
}

// H3: consumer web hosts of table vendors count when used as a request URL
// (and only then); M5: a chat-shaped path makes any file's request AI-related.
func TestGate5F3WebHosts(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"src/kimi.ts":    "export async function askKimi(text: string) {\n  return fetch('https://kimi.moonshot.cn/api/chat', { method: 'POST', body: text })\n}\n",
		"src/chatglm.ts": "import { fetchSSE } from './sse'\nexport const ask = (t: string) => fetchSSE('https://chatglm.cn/chatglm/backend-api/assistant/stream', { body: t })\n",
		"src/gpt.ts":     "export const ask = (t: string) => fetch('https://chatgpt.com/backend-api/conversation', { body: t })\n",
		"src/links.ts":   "export const help = 'https://claude.ai'\nexport const a = <a href=\"https://chatgpt.com\">ChatGPT</a>\n",
		"go/p.go":        "package p\n\nconst url = \"https://api.kilo.ai/api/openrouter/chat/completions\"\n\nfunc f() { http.NewRequest(\"POST\", url, nil) }\n",
		"go/q.go":        "package p\n\nfunc g() { http.Get(\"https://api.weather.gov/points\") }\n",
	})
	wantTiers(t, inv, map[string]string{"moonshot": TierCalled, "zhipu": TierCalled, "openai": TierCalled, "anthropic": "",
		"endpoint:api.kilo.ai": TierUnlisted, "endpoint:api.weather.gov": ""})
}

// M4: search, scrape and code hosts are never "Unlisted AI endpoint" rows.
// M3: Bedrock's bedrock-mantle host, templated region included.
func TestGate5SearchHostsAndMantle(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"web.js": "const OpenAI = require('openai')\nconst a = await fetch(`https://www.google.com/search?q=${q}`)\n" +
			"const b = await fetch('https://api.github.com/repos/x/y/releases')\nconst c = await fetch('https://api.tavily.com/search', { method: 'POST' })\n" +
			"const d = await fetch('https://html.duckduckgo.com/html/?q=' + q)\n",
		"bedrock.js": "const OpenAI = require('openai')\nconst client = new OpenAI({\n  baseURL: `https://bedrock-mantle.${process.env.AWS_REGION}.api.aws/v1`,\n});\n",
	})
	for _, p := range inv.Providers {
		if strings.HasPrefix(p.ID, "endpoint:") {
			t.Errorf("unexpected unlisted row %s", p.ID)
		}
	}
	wantTiers(t, inv, map[string]string{"bedrock": TierCalled})
}

// Dry-run 2 (research/dryrun-2/RECORD.md): Khoj's research mode sends
// model-written queries to Serper and page addresses to Firecrawl, and the scan
// missed both. Env var names only; no key values.
func TestDryRun2SearchScrapeVendors(t *testing.T) {
	inv, all := scanTree(t, map[string]string{
		"app/online_search.py": "import os\nimport aiohttp\n\nSERPER_DEV_API_KEY = os.getenv(\"SERPER_DEV_API_KEY\")\nSERPER_DEV_URL = \"https://google.serper.dev/search\"\n\n\n" +
			"async def search(query):\n    async with aiohttp.ClientSession() as session:\n" +
			"        async with session.post(SERPER_DEV_URL, headers={\"X-API-KEY\": SERPER_DEV_API_KEY}, json={\"q\": query}) as r:\n            return await r.json()\n",
		"app/read_page.py": "import os\nfrom firecrawl import FirecrawlApp\n\napp = FirecrawlApp(api_key=os.getenv(\"FIRECRAWL_API_KEY\"))\n\n\ndef read(url):\n    return app.scrape_url(url)\n",
	})
	wantTiers(t, inv, map[string]string{"serper": TierCalled, "firecrawl": TierCalled})
	if !strings.Contains(all, "Web search / scraping") {
		t.Error("report does not label Serper / Firecrawl as web search / scraping")
	}
	inv, _ = scanTree(t, map[string]string{
		"package.json": "{\"dependencies\": {\"@mendable/firecrawl-js\": \"^1.0.0\"}}\n",
		"src/tools.ts": "import Firecrawl from '@mendable/firecrawl-js';\nconst fc = new Firecrawl({ apiKey: process.env.FIRECRAWL_API_KEY });\n" +
			"export const read = (url: string) => fc.scrape(url);\n" +
			"export const search = (q: string) => fetch('https://google.serper.dev/search', {method: 'POST', headers: {'X-API-KEY': process.env.SERPER_API_KEY ?? ''}, body: JSON.stringify({q})});\n",
	})
	wantTiers(t, inv, map[string]string{"serper": TierCalled, "firecrawl": TierCalled})
	// A name in a comment or a key name alone is not a call.
	inv, _ = scanTree(t, map[string]string{".env.example": "SERPER_API_KEY=\nFIRECRAWL_API_KEY=\n"})
	for _, id := range []string{"serper", "firecrawl"} {
		if tierOf(inv, id) == TierCalled {
			t.Errorf("%s: env name only, want not called", id)
		}
	}
}

func TestSerpAPISearchVendor(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"requirements.txt": "google-search-results==2.4.2\n",
		"app.py": "from serpapi import GoogleSearch\nimport os\n\n" +
			"def lookup(q):\n    return GoogleSearch({'q': q, 'api_key': os.getenv('SERP_API_KEY')}).get_dict()\n",
	})
	wantTiers(t, inv, map[string]string{"serpapi": TierCalled})

	inv, _ = scanTree(t, map[string]string{
		"package.json": `{"dependencies":{"serpapi":"1.0.0"}}`,
		"index.ts":     "export const search = () => fetch('https://serpapi.com/search');\n",
	})
	wantTiers(t, inv, map[string]string{"serpapi": TierCalled})

	inv, _ = scanTree(t, map[string]string{"local.py": "from serpapi import Helper\n"})
	wantTiers(t, inv, map[string]string{"serpapi": TierMentioned})
}

// Issue #76: xAI was missed for the @grok/sdk npm package and for OpenAI-
// compatible clients pointed at api.grok.com (the host the xAI quickstart
// now uses). Env/keys are fake.
func TestXaiGrokSDKAndApiGrokHost(t *testing.T) {
	// @grok/sdk (xai-org/xai-sdk-ts), as in the xAI quickstart.
	inv, _ := scanTree(t, map[string]string{
		"package.json": `{"dependencies":{"@grok/sdk":"latest"}}`,
		"index.ts": "import { Grok } from '@grok/sdk';\n\nconst client = new Grok();\n" +
			"const response = await client.responses.create({\n  model: 'grok-4.7',\n  input: 'Say in one sentence why leaves are green.',\n});\nconsole.log(response.toText());\n",
	})
	wantTiers(t, inv, map[string]string{"xai": TierCalled})

	// OpenAI SDK pointed at xAI's current host (api.grok.com).
	inv, _ = scanTree(t, map[string]string{
		"requirements.txt": "openai\n",
		"main.py": "from openai import OpenAI\n\nclient = OpenAI(api_key=\"fake-key\", base_url=\"https://api.grok.com/v1\")\n\n" +
			"response = client.responses.create(model=\"grok-4.7\", input=\"hi\")\nprint(response.output_text)\n",
	})
	wantTiers(t, inv, map[string]string{"xai": TierCalled})
}

func TestBasetenOpenAICompat(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"requirements.txt": "openai\n",
		"chat.py": "import os\nfrom openai import OpenAI\n\n" +
			"client = OpenAI(\n    base_url=\"https://inference.baseten.co/v1\",\n    api_key=os.environ[\"BASETEN_API_KEY\"],\n)\n\n" +
			"response = client.chat.completions.create(\n    model=\"zai-org/GLM-5.3\",\n    messages=[{\"role\": \"user\", \"content\": \"Explain inference in one sentence.\"}],\n)\n" +
			"print(response.choices[0].message.content)\n",
	})
	wantTiers(t, inv, map[string]string{"baseten": TierCalled})
	if tierOf(inv, "openai") == TierCalled {
		t.Errorf("openai should not be marked called when base_url points to inference.baseten.co")
	}
}

func TestXaiOldOfficialSDK(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"package.json": `{"dependencies":{"@xai-official/sdk":"0.2.14"}}`,
		"index.ts": "import { Grok } from '@xai-official/sdk';\n\nconst client = new Grok();\n" +
			"const response = await client.responses.create({\n  model: 'grok-4.7',\n  input: 'Say in one sentence why the sea is blue.',\n});\nconsole.log(response.toText());\n",
	})
	wantTiers(t, inv, map[string]string{"xai": TierCalled})
}

func TestWeaviateNodePackage(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"package.json": `{"dependencies":{"@weaviate/node":"latest"}}`,
		"index.ts": "import weaviate, { WeaviateClient, ApiKey } from '@weaviate/node';\n" +
			"const client: WeaviateClient = await weaviate.connectToWeaviateCloud(process.env.WEAVIATE_URL!, {\n" +
			"  authCredentials: new ApiKey(process.env.WEAVIATE_API_KEY!),\n" +
			"});\n" +
			"const teas = client.collections.get('Tea');\n" +
			"await teas.query.nearText('smoky black tea', { limit: 2 });\n" +
			"await client.close();\n",
	})
	wantTiers(t, inv, map[string]string{"weaviate": TierCalled})
}
