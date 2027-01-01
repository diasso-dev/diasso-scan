package scanner

import (
	"strings"
	"testing"
)

// Round 224: a host's name, a colon and the maker's id with its slash, "together:meta-llama/Llama-3.3-70B-Instruct-Turbo".
// LangChain, Pydantic AI, the AI SDK's registry and Puter all write it, and the scan read no model and often no vendor.
func TestHostPrefixBeforeAMakersID(t *testing.T) {
	const (
		lc  = "from langchain.chat_models import init_chat_model\nllm = init_chat_model(\"%\")\nprint(llm.invoke(q))\n"
		pyd = "from pydantic_ai import Agent\nagent = Agent(\"%\")\nprint(agent.run_sync(q))\n"
		reg = "import { createProviderRegistry, generateText } from \"ai\";\nimport { togetherai } from \"@ai-sdk/togetherai\";\nconst registry = createProviderRegistry({ togetherai });\nexport const run = (prompt) => generateText({ model: registry.languageModel(\"%\"), prompt });\n"
		put = "import Together from \"together-ai\";\nconst DEFAULT_MODEL = '%';\nconst client = new Together();\nexport const draw = (prompt) => client.images.generate({ prompt, model: DEFAULT_MODEL.replace('togetherai:', '') });\n"
		mas = "import { Agent } from \"@mastra/core/agent\";\nexport const a = new Agent({ name: \"x\", instructions: \"y\", model: \"%\" });\n"
	)
	setDay(t, "2027-01-01")
	for _, c := range []struct {
		name, file, code, id, vendor string
		called                       bool
		date                         string
	}{
		{"langchain together", "app/a.py", lc, "together:meta-llama/Llama-3.3-70B-Instruct-Turbo", "together", true, "2026-10-22"},
		{"langchain groq", "app/a.py", lc, "groq:qwen/qwen3-32b", "groq", true, "2026-07-17"},
		{"langchain fireworks", "app/a.py", lc, "fireworks:accounts/fireworks/models/glm-5p2", "fireworks", true, "2026-09-25"},
		{"langchain openrouter", "app/a.py", lc, "openrouter:openai/gpt-4o-mini", "openrouter", true, ""},
		{"pydantic ai groq", "app/a.py", pyd, "groq:qwen/qwen3-32b", "groq", true, "2026-07-17"},
		{"pydantic ai together", "app/a.py", pyd, "together:meta-llama/Llama-3.3-70B-Instruct-Turbo", "together", true, "2026-10-22"},
		{"pydantic ai openrouter", "app/a.py", pyd, "openrouter:google/gemini-2.5-flash", "openrouter", true, ""},
		{"ai sdk registry", "src/a.ts", reg, "togetherai:meta-llama/Llama-3.3-70B-Instruct-Turbo", "together", true, "2026-10-22"},
		{"puter image", "src/a.ts", put, "togetherai:black-forest-labs/FLUX.2-dev", "together", true, "2027-01-04"},
		{"puter video, small letters", "src/a.ts", put, "togetherai:wan-ai/wan2.7-t2v", "together", true, "2027-01-04"},
		{"mastra together", "src/a.ts", mas, "togetherai/meta-llama/Llama-3.3-70B-Instruct-Turbo", "together", true, "2026-10-22"},
		{"mastra fireworks", "src/a.ts", mas, "fireworks-ai/accounts/fireworks/models/glm-5p2", "fireworks", true, "2026-09-25"},

		{"somebody's own fireworks model", "app/a.py", lc, "fireworks:accounts/acme/models/glm-5p2", "fireworks", true, ""},
		{"name only, no library", "app/a.py", "LABEL = \"%\"\n", "groq:qwen/qwen3-32b", "groq", false, ""},
		{"a dataset", "app/a.py", lc, "huggingface:stanfordnlp/imdb", "", false, ""},
		{"a vendor that hosts only its own", "app/a.py", lc, "anthropic:acme/claude-4-5", "", false, ""},
		{"another prefix", "app/a.py", lc, "cache:qwen/qwen3-32b", "", false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: strings.ReplaceAll(c.code, "%", c.id)})
			vendor, date, called := "", "", false
			for _, p := range inv.Providers {
				if !contains(p.Models, c.id) {
					continue
				}
				vendor += p.ID
				for _, s := range p.Shutdowns {
					date += s.Date
				}
			}
			for _, f := range inv.Findings {
				called = called || f.Provider == c.vendor && vendor != "" && (f.Kind == "call" || f.Kind == "vendor-call" || f.Kind == "model" && (f.lcRoute || f.pydRoute || f.msRoute))
			}
			if vendor != c.vendor || date != c.date || called != c.called {
				t.Errorf("%s: on %q, date %q, called %v; want %q, %q, %v", c.id, vendor, date, called, c.vendor, c.date, c.called)
			}
		})
	}
}
