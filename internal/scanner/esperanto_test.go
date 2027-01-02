package scanner

import (
	"slices"
	"testing"
)

// lfnovo/podcast-creator gave "No AI vendor calls found" on 2027-01-02: it asks Esperanto for every model.
func TestEsperanto(t *testing.T) {
	const imp = "from esperanto import AIFactory\n\n"
	const open = "from esperanto import AIFactory, EmptyCompletionError\n\ndef build(provider, name, config):\n    return AIFactory.create_language(\n        provider, name, config=config\n    ).to_langchain()\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  map[string]string
		model string // listed under openai
	}{
		{"by place", map[string]string{"app.py": imp + "model = AIFactory.create_language(\"openai\", \"gpt-4o\")\n"}, map[string]string{"openai": TierCalled}, "gpt-4o"},
		{"by name, other order", map[string]string{"app.py": imp + "model = AIFactory.create_language(\n    model_name=\"gpt-4o\",\n    provider=\"openai\",\n)\n"}, map[string]string{"openai": TierCalled}, "gpt-4o"},
		{"from the factory module", map[string]string{"app.py": "from esperanto.factory import AIFactory\n\nm = AIFactory.create_embedding(\"voyage\", \"voyage-3-large\")\n"}, map[string]string{"voyage": TierCalled, "openai": ""}, ""},
		{"gateway keeps the model", map[string]string{"app.py": imp + "m = AIFactory.create_language(\"openrouter\", \"openai/gpt-4o\")\n"}, map[string]string{"openrouter": TierCalled, "openai": ""}, ""},
		{"settings name the vendor", map[string]string{
			"src/nodes.py":      open,
			"src/graph.py":      "def graph(configurable):\n    outline_provider = configurable.get(\"outline_provider\", \"openai\")\n    outline_model = configurable.get(\"outline_model\", \"gpt-4o\")\n    return outline_provider, outline_model\n",
			"src/episodes.json": "{\"profiles\": {\"a\": {\n  \"transcript_provider\": \"anthropic\",\n  \"transcript_model\": \"claude-sonnet-5-5\"\n}}}\n",
		}, map[string]string{"openai": TierCalled, "anthropic": TierCalled}, "gpt-4o"},

		{"same settings without Esperanto", map[string]string{"src/graph.py": "def graph(c):\n    return c.get(\"auth_provider\", \"google\")\n"}, map[string]string{"google-gemini": ""}, ""},
		{"own class of that name", map[string]string{"app.py": "from app.factory import AIFactory\n\nm = AIFactory.create_language(\"openai\", x)\n"}, map[string]string{"openai": ""}, ""},
		{"only in a test", map[string]string{"tests/test_app.py": open, "src/login.py": "def f(c):\n    return c.get(\"auth_provider\", \"google\")\n"}, map[string]string{"google-gemini": ""}, ""},
		{"comparison", map[string]string{"src/nodes.py": open, "src/x.py": "def f(provider):\n    return provider == \"groq\"\n"}, map[string]string{"groq": ""}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			wantTiers(t, inv, c.want)
			if c.model == "" {
				return
			}
			for _, p := range inv.Providers {
				if p.ID == "openai" && slices.Contains(p.Models, c.model) && len(p.Shutdowns) > 0 {
					return
				}
			}
			t.Errorf("openai lacks %s and its end date", c.model)
		})
	}
}
