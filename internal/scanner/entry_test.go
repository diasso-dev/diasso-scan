package scanner

import (
	"slices"
	"strings"
	"testing"
)

// Round 157: in a list of vendors, each with its own model, the model went to
// whichever vendor of the file came first, or to nobody. Codewhale's list gave
// Groq the models of ModelScope and others, Farna's Groq model had no vendor.
func TestModelOfItsEntry(t *testing.T) {
	const (
		groqSDK = "from groq import Groq\nclient = Groq()\nr = client.chat.completions.create(model=name, messages=m)\n"
		groqTS  = "import Groq from \"groq-sdk\";\nconst client = new Groq();\nconst r = await client.chat.completions.create({ model: name, messages });\n"
		openai  = "import OpenAI from \"openai\";\nconst o = new OpenAI();\nconst r = await o.chat.completions.create({ model: name, messages });\n"
		llama   = "llama-3.3-70b-versatile"
	)
	entry := func(id, url, model string) string {
		return "    {\n      \"id\": \"" + id + "\",\n      \"base_url\": \"" + url + "\",\n      \"default_model\": \"" + model + "\",\n      \"docs_url\": \"https://console.groq.com/docs\",\n      \"models\": { \"ids\": \"verbatim\", \"aliases\": {} }\n    }"
	}
	list := func(entries ...string) string {
		return "{\n  \"providers\": [\n" + strings.Join(entries, ",\n") + "\n  ]\n}\n"
	}
	groqEntry := entry("groq", "https://api.groq.com/openai/v1", llama)
	for _, c := range []struct {
		name  string
		files map[string]string
		model string
		want  string // the vendor that has the model, "" = nobody
	}{
		// codewhale-hq/Codewhale crates/config/assets/provider_descriptors.json
		{"json list, own address", map[string]string{"assets/provider_descriptors.json": list(entry("x", "https://api.cerebras.ai/v1", "llama-3.3-70b"), groqEntry)}, "llama-3.3-70b", "cerebras"},
		{"json list, the entry after it", map[string]string{"assets/provider_descriptors.json": list(groqEntry, entry("modelscope", "https://api-inference.modelscope.cn/v1", "Qwen/Qwen3.5-397B-A17B"))}, "Qwen/Qwen3.5-397B-A17B", "modelscope"},
		{"json list, a host nobody knows", map[string]string{"assets/provider_descriptors.json": list(groqEntry, entry("cheap", "https://api.cheaperinference.example/v1", "llama-3.1-8b-instant"))}, "llama-3.1-8b-instant", ""},
		{"json list, groq keeps its own", map[string]string{"assets/provider_descriptors.json": list(entry("x", "https://api.cerebras.ai/v1", "llama-3.3-70b"), groqEntry)}, llama, "groq"},
		{"json list, model in a nested list", map[string]string{"assets/provider_descriptors.json": list(groqEntry, "    { \"id\": \"together\", \"base_url\": \"https://api.together.xyz/v1\", \"models\": { \"ids\": [\"Qwen/Qwen3-235B-A22B-Instruct-2507\"] } }")}, "Qwen/Qwen3-235B-A22B-Instruct-2507", "together"},
		// farnalabs/farna-control backend/src/farna/core/model_backend_presets.py
		{"python preset", map[string]string{"app/run.py": groqSDK, "app/presets.py": "PRESETS = [\n    Preset(\n        id=\"deepseek\",\n        provider=\"deepseek\",\n        default_model_id=\"deepseek-chat\",\n    ),\n    Preset(\n        id=\"groq\",\n        provider=\"groq\",\n        display_name=\"Groq\",\n        default_model_id=\"" + llama + "\",\n        default_params={\"temperature\": 0.6},\n    ),\n]\n"}, llama, "groq"},
		// twinnydotdev/twinny src/webview/providers/presets.tsx
		{"vendor as the first argument", map[string]string{"src/run.ts": groqTS, "src/presets.tsx": "export const PRESETS = [\n  hosted(API_PROVIDERS.Mistral, \"Mistral\", <SvgMistral />, \"mistral-small-latest\"),\n  hosted(API_PROVIDERS.Groq, \"Groq\", <SvgGroq />, \"" + llama + "\"),\n]\n"}, llama, "groq"},
		// SillyTavern public/scripts/openai.js
		{"vendor in the setting's name", map[string]string{"src/run.ts": groqTS, "src/settings.js": "const defaults = {\n    openai_model: 'gpt-4-turbo',\n    groq_model: '" + llama + "',\n    chutes_model: 'deepseek-ai/DeepSeek-V3-0324',\n};\n"}, llama, "groq"},
		{"cohere in the setting's name, openai in the file", map[string]string{"src/co.ts": "import { CohereClientV2 } from \"cohere-ai\";\nconst co = new CohereClientV2({ token });\nconst r = await co.chat({ model: name, messages });\n", "src/settings.js": openai + "const defaults = {\n    openai_model: 'gpt-4-turbo',\n    cohere_model: 'command-r-plus',\n};\n"}, "command-r-plus", "cohere"},
		{"default of an environment variable", map[string]string{"app/run.py": groqSDK, "app/settings.py": "MODEL = os.getenv(\"GROQ_MODEL\", \"" + llama + "\")\n"}, llama, "groq"},
		{"fallback of an environment variable", map[string]string{"src/run.ts": groqTS, "src/settings.ts": "export const model = process.env.GROQ_MODEL || \"" + llama + "\";\n"}, llama, "groq"},
		{"vendor as the entry's key", map[string]string{"src/run.ts": groqTS, "src/settings.ts": "export const DEFAULTS = {\n  groq: { model: \"" + llama + "\", temperature: 0.6 },\n};\n"}, llama, "groq"},
		{"list of models with a provider", map[string]string{"src/run.ts": groqTS, "src/models.ts": "export const MODELS = [\n  { id: \"" + llama + "\", label: \"Llama\", provider: \"groq\" },\n];\n"}, llama, "groq"},
		{"closed model at another host", map[string]string{"src/run.ts": openai, "src/hosts.ts": "export const HOSTS = [\n  { name: \"cheap\", baseURL: \"https://api.cheaperinference.example/v1\", model: \"gpt-4o-mini\" },\n];\n"}, "gpt-4o-mini", ""},
		// cline/cline sdk/packages/llms/src/providers/providers.generated.ts
		{"address in the entry's defaults", map[string]string{"src/run.ts": openai, "src/hosts.ts": "export const HOSTS = [\n  {\n    id: \"gisoo\",\n    defaultModelId: \"gpt-4o-mini\",\n    defaults: {\n      baseUrl: \"https://api.cheap.example/v1\",\n    },\n  },\n];\n"}, "gpt-4o-mini", ""},

		// what must stay as it was
		{"address in a neighbour of the entry", map[string]string{"src/run.ts": openai, "src/hosts.ts": "export const C = {\n  cheap: { baseUrl: \"https://api.cheap.example/v1\" },\n  model: \"gpt-4o-mini\",\n};\n"}, "gpt-4o-mini", "openai"},
		{"openai can be the format, not the vendor", map[string]string{"src/run.ts": "import OpenAI from \"openai\";\nconst o = new OpenAI({ baseURL: \"https://openrouter.ai/api/v1\" });\nconst r = await o.chat.completions.create({ provider: \"openai\", model: \"gpt-4o\", messages });\n"}, "gpt-4o", "openrouter"},
		{"a maker's name next to its model", map[string]string{"src/run.ts": "import OpenAI from \"openai\";\nconst o = new OpenAI({ baseURL: \"https://openrouter.ai/api/v1\" });\nconst MODELS = [{ provider: \"mistral\", id: \"mistral-large-latest\" }];\nconst r = await o.chat.completions.create({ model: MODELS[0].id, messages });\n"}, "mistral-large-latest", "openrouter"},
		{"a vendor the repo does not use", map[string]string{"src/run.ts": openai, "src/models.ts": "export const MODELS = [\n  { id: \"" + llama + "\", provider: \"groq\" },\n];\n"}, llama, ""},
		{"docs link is no address", map[string]string{"src/run.ts": openai + "const o2 = { docsUrl: \"https://docs.example.com\", model: \"gpt-4o-mini\" };\n"}, "gpt-4o-mini", "openai"},
		{"address of the entry before it", map[string]string{"src/run.ts": openai + "const a = [{ baseURL: \"https://api.cheap.example/v1\", model: x }, { model: \"gpt-4o-mini\" }];\n"}, "gpt-4o-mini", "openai"},
		{"a bracket in a text", map[string]string{"src/run.ts": openai + "const a = [{ baseURL: \"https://api.cheap.example/v1\", note: \"see ({[\" }];\nconst b = { model: \"gpt-4o-mini\" };\n"}, "gpt-4o-mini", "openai"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			var got []string
			for _, p := range inv.Providers {
				if slices.Contains(p.Models, c.model) {
					got = append(got, p.ID)
				}
			}
			if strings.Join(got, " ") != c.want {
				t.Errorf("%s is listed under %q, want %q", c.model, got, c.want)
			}
		})
	}
}

// SillyTavern's settings are in public/scripts/openai.js. The browser loads
// that file, so its models are the product's, not a repo script's.
func TestWebScriptsAreProduct(t *testing.T) {
	for p, dev := range map[string]bool{
		"public/scripts/openai.js": false, "app/static/scripts/chat/api.js": false, "src/wwwroot/scripts/ai.ts": false,
		"scripts/openai.js": true, "packages/x/scripts/run.ts": true, "docs/public/scripts/demo.js": true,
		"public/scripts/install.sh": true, "public/scripts/examples/a.js": true, "scripts/public/a.js": true, "static/scripts/build.py": true,
	} {
		if devPath(p) != dev {
			t.Errorf("devPath(%q) = %v, want %v", p, !dev, dev)
		}
	}
}
