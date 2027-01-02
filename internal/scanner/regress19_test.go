package scanner

import (
	"bytes"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// v0.4.2: the 50-app report re-run on v0.4.1 (research/REPORT-V041-1220.md)
// and first-user QA S1-S4, S11 (research/FIRST-USER-QA-1219.md). Made-up code
// only; keys are fakes.

// R1: cline's createAmazonBedrock / createVertex and OpenMAIC's Bedrock client
// take an optional baseURL from config; v0.3.0's W1 rule moved them to "endpoint
// set by configuration". A cloud-signed SDK stays its cloud, and an SDK given
// the vendor's own key keeps the vendor (n8n's Gemini credential host).
func TestV042R1ConfigBaseURLKeepsVendor(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"src/bedrock.ts": "import { createAmazonBedrock } from '@ai-sdk/amazon-bedrock';\n" +
			"export const p = (config) => createAmazonBedrock({\n  region: config.region,\n  apiKey: config.apiKey,\n  baseURL: config.baseUrl ?? readOptionalString(config.options?.endpoint),\n});\n",
		"src/vertex.ts": "import { createVertexAnthropic } from '@ai-sdk/google-vertex/anthropic';\n" +
			"export const v = (config) => createVertexAnthropic({\n  project: config.project,\n  location: 'us-east5',\n  baseURL: config.baseUrl,\n});\n",
		"src/gemini.ts": "import { GoogleGenerativeAIEmbeddings } from '@langchain/google-genai';\n" +
			"export const e = (credentials) => new GoogleGenerativeAIEmbeddings({\n  apiKey: credentials.apiKey,\n  baseUrl: credentials.host as string,\n});\n",
	})
	wantTiers(t, inv, map[string]string{"bedrock": TierCalled, "google-vertex": TierCalled, "google-gemini": TierCalled, configEndpoint: ""})
	// Still pointed elsewhere: a dummy key, no key, or a URL built in place (W1).
	inv, _ = scanTree(t, map[string]string{
		"src/local.ts": "import { GoogleGenAI } from '@google/genai';\n" +
			"export const c = (host) => new GoogleGenAI({ apiKey: 'no-api-key-needed', httpOptions: { baseUrl: host } });\n",
		"src/gw.ts": "import { createGoogle } from '@ai-sdk/google';\n" +
			"export const g = (o) => createGoogle({ apiKey: o.licenseKey || '', baseURL: `${origin()}/gateway/google-ai-studio/v1beta` });\n",
	})
	// The carrier's import moves to where its client points (as in W1), so Gemini drops out.
	wantTiers(t, inv, map[string]string{"google-gemini": "", configEndpoint: TierUnlisted})
}

// R2: a vendor's /v1/models URL is a catalog read only when no key goes with
// it. In a provider registry (open-notebook's ProviderSpec with
// required_env=("OPENAI_API_KEY",), prompts through esperanto) or a keyed
// fetch (langflow's TypeSafe catalog) the vendor gets the customer's key.
func TestV042R2ModelListWithKey(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"app/ai/provider_registry.py": "_PROVIDER_SPECS = (\n    ProviderSpec(\n        name=\"openai\",\n        required_env=(\"OPENAI_API_KEY\",),\n" +
			"        openai_compat_discovery_url=\"https://api.openai.com/v1/models\",\n    ),\n)\n",
		"app/models/typesafe.py": "import httpx\n\ndef _catalog(api_key):\n    url = \"https://api.typesafe.ai/v1/models\"\n" +
			"    with httpx.Client() as client:\n        return client.get(url, headers={\"Authorization\": f\"Bearer {api_key}\"}).json()\n",
	})
	wantTiers(t, inv, map[string]string{"openai": TierCalled, "typesafe-ai": TierCalled})
}

// R2: aider calls litellm.completion(**kwargs) through a lazy module, so a
// LiteLLM "provider/model" id it ships (model-settings.yml) is where the
// prompt goes. Without LiteLLM in the repo the same id is a mention.
func TestV042R2LiteLLMRoute(t *testing.T) {
	files := map[string]string{
		"app/resources/model-settings.yml": "- name: cohere_chat/command-a-03-2025\n  edit_format: diff\n",
		"app/models.py":                    "from app.llm import litellm\n\ndef send(**kwargs):\n    return litellm.completion(**kwargs)\n",
	}
	inv, _ := scanTree(t, files)
	wantTiers(t, inv, map[string]string{"cohere": TierMentioned})
	files["app/llm.py"] = "import litellm\n"
	inv, out := scanTree(t, files)
	wantTiers(t, inv, map[string]string{"cohere": TierCalled})
	if !strings.Contains(out, "LiteLLM sends to this provider") {
		t.Errorf("LiteLLM route evidence not named in the report")
	}
	// Help text and placeholders are not settings (strix, TrendRadar), and
	// openai/ with another maker's model is LiteLLM's OpenAI-compatible route.
	inv, _ = scanTree(t, map[string]string{
		"app/llm.py":     "import litellm\n",
		"app/env.py":     "def usage(out):\n    out.append(\"export APP_LLM='anthropic/claude-opus-4-7'\\n\")\n",
		"web/Ai.tsx":     "export const A = () => <Input placeholder=\"xai/grok-3-beta\" />\n",
		"web/presets.ts": "export const p = { model: 'openai/deepseek-chat', base: url }\n",
	})
	wantTiers(t, inv, map[string]string{"anthropic": TierMentioned, "xai": TierMentioned})
	if got := tierOf(inv, "openai"); got == TierCalled {
		t.Errorf("openai/deepseek-chat: openai tier = %q", got)
	}
	// A bare id stays a model mention: it does not say which provider LiteLLM picks.
	inv, _ = scanTree(t, map[string]string{"app/llm.py": "import litellm\n", "app/settings.yml": "- name: command-r-plus\n"})
	if got := tierOf(inv, "cohere"); got == TierCalled {
		t.Errorf("bare model id: cohere tier = %q", got)
	}
}

// S1: a file skipped for size is named on the report header (and on stderr by
// the CLI, which uses SizeSkipped).
func TestV042S1SizeSkippedNamed(t *testing.T) {
	big := "{\"providers\": [\n" + strings.Repeat("  {\"base_url\": \"https://api.moonshot.ai/v1\"},\n", 8000) + "{}]}\n"
	_, out := scanTree(t, map[string]string{"catalog/provider_catalog.json": big, "app.py": "import openai\n"})
	if !strings.Contains(out, "Size limits: 1 file(s)") || !strings.Contains(out, "`catalog/provider_catalog.json`") {
		t.Errorf("size-skipped catalog not named in the header")
	}
}

// S2: files are scanned by a worker pool; the output must not depend on it.
func TestV042S2ParallelDeterministic(t *testing.T) {
	files := map[string]string{}
	for i := range 60 {
		files["src/m"+strconv.Itoa(i)+".py"] = "import anthropic\nclient = anthropic.Anthropic()\nclient.messages.create(model=\"claude-sonnet-4-5\", messages=[])\n"
		files["web/p"+strconv.Itoa(i)+".ts"] = "fetch('https://api.groq.com/openai/v1/chat/completions', { method: 'POST' });\n"
	}
	files["package.json"] = "{\"name\": \"@acme/app\"}\n"
	files[".env.example"] = "OPENAI_API_KEY=\n"
	_, par := scanTree(t, files)
	prev := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(prev)
	_, seq := scanTree(t, files)
	strip := func(s string) string { // the temp dir name differs per scan
		var b bytes.Buffer
		for _, l := range strings.Split(s, "\n") {
			if !strings.Contains(l, "Test") && !strings.Contains(l, "\"repo\"") {
				b.WriteString(l + "\n")
			}
		}
		return b.String()
	}
	if strip(par) != strip(seq) {
		t.Errorf("parallel and one-worker scans differ")
	}
}

// S3/S4: Helicone's proxy hosts are Helicone; ChatGPT's gov backend is OpenAI.
// S11: the Incomplete banner names the languages the scanner reads.
func TestV042S3S4S11(t *testing.T) {
	inv, out := scanTree(t, map[string]string{
		"platform/settings.py": "from pydantic import BaseSettings\nimport openai\n\nclass Settings(BaseSettings):\n    helicone_api_base: str = \"https://oai.hconeai.com/v1\"\n\nclient = openai.OpenAI(base_url=Settings().helicone_api_base)\n",
		"codex/base_url.rs":    "const FEDRAMP_CHATGPT_BASE_URL: &str = \"https://gov.chatgpt.com/backend-api/\";\n",
		"native/a.dart":        "int main() { return 0; }\n",
	})
	if tierOf(inv, "endpoint:oai.hconeai.com") != "" || tierOf(inv, "helicone") == "" {
		t.Errorf("oai.hconeai.com: helicone %q, unlisted %q", tierOf(inv, "helicone"), tierOf(inv, "endpoint:oai.hconeai.com"))
	}
	if tierOf(inv, "endpoint:gov.chatgpt.com") != "" || tierOf(inv, "openai") == "" {
		t.Errorf("gov.chatgpt.com: openai %q, unlisted %q", tierOf(inv, "openai"), tierOf(inv, "endpoint:gov.chatgpt.com"))
	}
	if !strings.Contains(out, "Ruby, Rust, Java, Kotlin, C#, PHP, Swift, C and C++") {
		t.Errorf("Incomplete banner still lists only Python, JS/TS and Go")
	}
}
