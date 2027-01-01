package scanner

import (
	"slices"
	"strings"
	"testing"
)

// Round 128: a file named for prices or costs was never opened, so a client in
// it was not seen. It is read now, and counts only when it talks to a model.
func TestClientInPriceFile(t *testing.T) {
	const (
		pyClient = "from openai import OpenAI\nclient = OpenAI()\n"
		pyChat   = "r = client.chat.completions.create(model=\"gpt-4o-mini\", messages=m)\n"
	)
	for _, c := range []struct {
		name, file, src string
		want            map[string]string
	}{
		{"python client", "app/prices.py", pyClient + pyChat, map[string]string{"openai": TierCalled}},
		{"same words around it", "app/llm_low_price_presets.py", pyClient + pyChat, map[string]string{"openai": TierCalled}},
		{"node", "src/price.ts", "import Anthropic from \"@anthropic-ai/sdk\";\nconst a = new Anthropic();\nconst r = await a.messages.create({ model: \"claude-opus-4-5\", messages });\n", map[string]string{"anthropic": TierCalled}},
		{"ai sdk", "src/estimate-costs.ts", "import { openai } from \"@ai-sdk/openai\";\nimport { generateObject } from \"ai\";\nconst r = await generateObject({ model: openai(\"gpt-4.1\"), schema, prompt });\n", map[string]string{"openai": TierCalled}},
		{"module call", "app/costs.py", "import openai\nr = openai.chat.completions.create(model=\"gpt-4o\", messages=m)\n", map[string]string{"openai": TierCalled}},
		{"langchain", "app/pricing.py", "from langchain_anthropic import ChatAnthropic\nllm = ChatAnthropic(model=\"claude-opus-4-5\")\nllm.invoke(q)\n", map[string]string{"anthropic": TierCalled}},
		{"litellm", "app/pricing.py", "import litellm\nr = litellm.completion(model=\"groq/llama-3.3-70b-versatile\", messages=m)\n", map[string]string{"groq": TierCalled}},
		{"plain request", "app/pricing.py", "import requests\nr = requests.post(\"https://api.openai.com/v1/chat/completions\", headers=h, json=body)\n", map[string]string{"openai": TierCalled}},
		{"address in a constant", "src/pricing.ts", "const BASE = \"https://api.openai.com/v1\";\nconst r = await fetch(`${BASE}/chat/completions`, { method: \"POST\", body });\n", map[string]string{"openai": TierCalled}},
		{"a client next to a price list it fetches", "app/pricing.py", pyClient + pyChat + "import requests\np = requests.get(\"https://openrouter.ai/api/v1/models\")\n", map[string]string{"openai": TierCalled, "openrouter": ""}},

		{"price table", "app/prices.py", "PRICES = {\n    \"gpt-4o\": {\"input\": 2.5},\n    \"claude-opus-4-5\": {\"input\": 5},\n}\n", nil},
		{"price list of a gateway", "app/pricing.py", "import requests\nr = requests.get(\"https://openrouter.ai/api/v1/models\")\n", nil},
		{"own bill at the vendor", "src/costs.ts", "const r = await fetch(`https://api.openai.com/v1/organization/costs?start_time=${from}`, { headers });\n", nil},
		{"own usage of messages", "src/cost.ts", "const r = await fetch(\"https://api.anthropic.com/v1/organizations/usage_report/messages\", { headers });\n", nil},
		{"own usage report in a module file", "tools/cost-report.mjs", "const BASE = 'https://api.anthropic.com/v1/organizations/usage_report/messages';\nconst r = await fetch(`${BASE}?limit=31`, { headers });\n", nil},
		{"client that lists models", "app/prices.py", pyClient + "for m in client.models.list():\n    print(m.id)\n", nil},
		{"helper with a vendor's name", "src/prices.ts", "const T = [...openai(\"gpt-4o\", 2.5, 10), ...anthropic(5, 25)];\n", nil},
		{"call only in a text", "src/cost-report.mjs", "const help = `\nconst msg = await anthropic.messages.create({...});\n`;\n", nil},
		{"own routes that look like Azure's", "app/pricing.py", "import litellm\nROUTES = {\n    \"/chat/completions\",\n    \"/openai/deployments/{model:path}/chat/completions\",\n}\n", map[string]string{"azure-openai": "", "litellm": ""}},
		{"a database row next to an AI import", "app/cost_rollup.py", "import litellm\nprices.upsert(data=row)\n", map[string]string{"litellm": ""}},
		{"azure by address", "app/pricing.py", "import os, requests\nr = requests.post(f\"{os.environ['AZURE_OPENAI_ENDPOINT']}/openai/deployments/gpt-4o/chat/completions\", json=body)\n", map[string]string{"azure-openai": TierCalled}},
		{"test of a price file", "app/prices_test.py", pyClient + pyChat, nil},
		{"json", "app/prices.json", "{\"model\": \"gpt-4o\", \"url\": \"https://api.openai.com/v1/chat/completions\"}\n", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			wantTiers(t, inv, c.want)
			if len(c.want) == 0 && len(inv.Providers) != 0 {
				t.Errorf("want no vendor, got %+v", inv.Providers)
			}
		})
	}
}

// The price rows next to a client are not models in use: they would bring
// shutdown dates for models the code never asks for.
func TestPriceRowsNextToClient(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"app/pricing.py": "from openai import OpenAI\n" +
		"PRICES = {\n    \"gpt-4-turbo\": (10, 30),\n    \"o1-pro\": {\"input\": 150},\n}\n" +
		"ROWS = [\n    {\"model\": \"gpt-4.5-preview\", \"input\": 75.0},\n    {\n        \"model\": \"o1-mini\",\n        \"input\": 1.1,\n    },\n    (\"gpt-3.5-turbo\", 0.5, 1.5),\n]\n" +
		"p.add_argument(\"--base-model\", default=\"gpt-4.1-nano\")\nMODEL = \"gpt-4o-mini\"\nclient = OpenAI()\nr = client.chat.completions.create(model=MODEL, messages=m, temperature=0)\n" +
		"s = client.chat.completions.create(\n    model=\"gpt-4.1\",\n    temperature=0,\n    messages=m,\n)\n"})
	got := slices.Clone(modelsOf(inv, "openai"))
	slices.Sort(got)
	if s := strings.Join(got, ","); s != "gpt-4.1,gpt-4.1-nano,gpt-4o-mini" {
		t.Errorf("models = %q, want gpt-4.1,gpt-4.1-nano,gpt-4o-mini", s)
	}
}

// A price file that asks for an address kept elsewhere reads prices there. It
// does not make the vendor a called one.
func TestPriceFileDoesNotSendForOthers(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"src/hosts.ts":   "export const deepgram = \"https://api.deepgram.com/v1\";\n",
		"src/pricing.ts": "import { deepgram } from \"./hosts\";\nconst r = await fetch(`${deepgram}/projects`);\n",
	})
	if got := tierOf(inv, "deepgram"); got == TierCalled {
		t.Errorf("deepgram tier = %q", got)
	}
}
