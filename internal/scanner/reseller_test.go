package scanner

import (
	"slices"
	"strings"
	"testing"
)

// Round 140: a model asked for at a reseller belongs to the reseller, also when the maker is called elsewhere in the
// repo. better-search-lab sent "openai/gpt-4o-mini" through Eden AI and got OpenAI's own shutdown date for it.
func TestResellerModels(t *testing.T) {
	setDay(t, "2026-12-31")
	direct := "import OpenAI from \"openai\";\nconst openai = new OpenAI();\nexport const a = (messages) => openai.chat.completions.create({ model: \"gpt-5.5\", messages });\n"
	post := func(url, model string) string {
		return "export async function ask(messages) {\n  return fetch(\"" + url + "\", { method: \"POST\", headers: { authorization: `Bearer ${key}` }, body: JSON.stringify({ model: \"" + model + "\", messages }) });\n}\n"
	}
	sdk := func(url, model string) string {
		return "import OpenAI from \"openai\";\nconst client = new OpenAI({ apiKey, baseURL: \"" + url + "\" });\nexport const b = (messages) => client.chat.completions.create({ model: \"" + model + "\", messages });\n"
	}
	eden := "https://api.edenai.run/v2/llm/chat"
	for _, c := range []struct{ name, src, model, want string }{
		{"fetch", post(eden, "openai/gpt-4o-mini"), "openai/gpt-4o-mini", "edenai"},
		{"model in a table", "export class Eden {\n  async ask(model, messages) {\n    const r = await this.fetchImpl(\"" + eden + "\", {\n      method: \"POST\",\n      body: JSON.stringify({ model, messages }),\n    });\n    return r.json();\n  }\n}\nexport const engines = (env) => [\n  { id: \"chatgpt\", model: env.CHATGPT_MODEL ?? \"openai/gpt-4o-mini\" },\n];\n", "openai/gpt-4o-mini", "edenai"},
		{"sdk", sdk("https://router.requesty.ai/v1", "openai/gpt-4o-mini"), "openai/gpt-4o-mini", "requesty"},
		{"sdk, plain id", sdk("https://aihubmix.com/v1", "gpt-4o-mini"), "gpt-4o-mini", "aihubmix"},
		{"github models", sdk("https://models.github.ai/inference", "openai/gpt-4o-mini"), "openai/gpt-4o-mini", "github-models"},

		{"the maker itself", post("https://api.openai.com/v1/chat/completions", "gpt-4o-mini"), "gpt-4o-mini", "openai"},
		{"both in one file", post(eden, "mistral/mistral-small-latest") + direct + "export const c = (messages) => openai.chat.completions.create({ model: \"gpt-4o-mini\", messages });\n", "gpt-4o-mini", "openai"},
		{"a shared client next to another service", "import { openai } from \"./direct\";\nimport { createClient } from \"@deepgram/sdk\";\nconst dg = createClient(k);\nexport const c = (messages) => openai.chat.completions.create({ model: \"gpt-4o-mini\", messages });\n", "gpt-4o-mini", "openai"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{"src/direct.ts": direct, "src/x.ts": c.src})
			var in []string
			for _, p := range inv.Providers {
				if slices.Contains(p.Models, c.model) {
					in = append(in, p.ID)
				}
				for _, s := range p.Shutdowns {
					if c.want != "openai" && strings.Contains(s.Text, c.model) {
						t.Errorf("%s: %s", p.ID, s.Text)
					}
				}
			}
			if !slices.Equal(in, []string{c.want}) {
				t.Errorf("%s is under %v, want %s", c.model, in, c.want)
			}
		})
	}

	// The settings file names the same id and sends nothing itself. "gpt-4o-mini" without the maker is what OpenAI takes.
	for id, want := range map[string]string{"openai/gpt-4o-mini": "edenai", "gpt-4o-mini": "openai"} {
		inv, _ := scanTree(t, map[string]string{"src/direct.ts": direct, "src/x.ts": post(eden, "openai/gpt-4o-mini"),
			"src/settings.ts": "export const fields = [{ field: \"chatModel\", env: \"CHAT_MODEL\", model: \"" + id + "\" }];\n"})
		got := ""
		for _, f := range inv.Findings {
			if f.File == "src/settings.ts" && f.Match == id {
				got = f.Provider
			}
		}
		if got != want {
			t.Errorf("settings file: %s is under %q, want %s", id, got, want)
		}
	}
}

// Round 140: the same Responses API call goes to OpenAI, Azure or somebody else, and only OpenAI's row may say that
// OpenAI stores the answer.
func TestResponsesStoreText(t *testing.T) {
	py := func(client string) string {
		return "from openai import OpenAI, AzureOpenAI\nclient = " + client + "\nr = client.responses.create(model=\"gpt-5.5\", input=q)\n"
	}
	const openai, azure, bedrock, other = "OpenAI stores responses by default (30 days)", "Azure keeps responses for 30 days by default", "Bedrock stores responses by default", "check whether this vendor stores responses by default"
	for _, c := range []struct{ name, src, want string }{
		{"openai", py("OpenAI()"), openai},
		{"azure, v1 address", py("OpenAI(base_url=\"https://YOUR-RESOURCE.openai.azure.com/openai/v1/\")"), azure},
		{"azure client", py("AzureOpenAI(azure_endpoint=e, api_version=v)"), azure},
		{"bedrock", py("OpenAI(base_url=\"https://bedrock-mantle.us-east-1.api.aws/openai/v1\")"), bedrock},
		{"openrouter", py("OpenAI(base_url=\"https://openrouter.ai/api/v1\")"), other},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{"app/x.py": c.src})
			var page, form strings.Builder
			if err := WritePage(&page, inv); err != nil {
				t.Fatal(err)
			}
			if err := WriteQuestionnaire(&form, inv); err != nil {
				t.Fatal(err)
			}
			for name, out := range map[string]string{"page": page.String(), "questionnaire": form.String()} {
				for _, s := range []string{openai, azure, bedrock, other} {
					if got := strings.Contains(out, s); got != (s == c.want) {
						t.Errorf("%s: %q in it: %v", name, s, got)
					}
				}
			}
		})
	}
}
