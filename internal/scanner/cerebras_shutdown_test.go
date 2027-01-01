package scanner

import (
	"strings"
	"testing"
)

// Round 163: Cerebras' own list. Cline and oh-my-pi still start with zai-glm-4.7, Codewhale with llama-3.3-70b.
func TestCerebrasShutdowns(t *testing.T) {
	const (
		llama = "Cerebras stopped serving llama-3.3-70b on the Cerebras API on 2026-02-16. Cerebras names gpt-oss-120b as the replacement."
		glm   = "Cerebras stopped serving zai-glm-4.7 on the Cerebras API on 2026-08-17. Source:"
	)
	sdk := "from cerebras.cloud.sdk import Cerebras\nclient = Cerebras()\n"
	openai := func(url string) string {
		return "from openai import OpenAI\nclient = OpenAI(base_url=\"" + url + "\", api_key=k)\n"
	}
	chat := func(model string) string {
		return "r = client.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	setDay(t, "2027-01-01")
	for _, c := range []struct{ name, file, src, want string }{ // want "": no shutdown reported
		{"sdk", "app/x.py", sdk + chat("llama-3.3-70b"), llama + " Source: https://inference-docs.cerebras.ai/support/deprecation (read 2026-12-31)."},
		{"glm, no replacement", "app/x.py", sdk + chat("zai-glm-4.7"), glm},
		{"small llama", "app/x.py", sdk + chat("llama3.1-8b"), "stopped serving llama3.1-8b on the Cerebras API on 2026-05-27."},
		{"qwen", "app/x.py", sdk + chat("qwen-3-235b-a22b-instruct-2507"), "on 2026-05-27. Cerebras names gpt-oss-120b"},
		{"coder, its replacement is off too", "app/x.py", sdk + chat("qwen-3-coder-480b"), "on 2025-11-05. Source:"},
		{"gemma still runs on dedicated", "app/x.py", sdk + chat("gemma-4-31b"), "on 2026-09-03. Cerebras names qwen-3.8-27b as the replacement. This is for Shared Inference: Cerebras says it still runs this model on Dedicated Inference."},
		{"node", "app/x.ts", "import Cerebras from \"@cerebras/cerebras_cloud_sdk\";\nconst client = new Cerebras();\nconst r = await client.chat.completions.create({ model: \"zai-glm-4.7\", messages });\n", glm},
		{"ai sdk", "app/x.ts", "import { cerebras } from \"@ai-sdk/cerebras\";\nimport { generateText } from \"ai\";\nconst r = await generateText({ model: cerebras(\"zai-glm-4.7\"), prompt });\n", glm},
		{"langchain", "app/x.py", "from langchain_cerebras import ChatCerebras\nllm = ChatCerebras(model=\"llama-3.3-70b\")\nllm.invoke(q)\n", llama},
		{"openai client", "app/x.py", openai("https://api.cerebras.ai/v1") + chat("zai-glm-4.7"), glm},
		{"litellm", "app/x.py", "import litellm\nr = litellm.completion(model=\"cerebras/llama-3.3-70b\", messages=m)\n", "Cerebras stopped serving cerebras/llama-3.3-70b on the Cerebras API on 2026-02-16."},
		{"litellm, name only Cerebras has", "app/x.py", "import litellm\nr = litellm.completion(model=\"cerebras/zai-glm-4.7\", messages=m)\n", "Cerebras stopped serving cerebras/zai-glm-4.7 on the Cerebras API on 2026-08-17."},
		{"model in a constant", "app/x.py", sdk + "MODEL = \"zai-glm-4.7\"\nr = client.chat.completions.create(model=MODEL, messages=m)\n", glm},

		{"stays", "app/x.py", sdk + chat("gpt-oss-120b"), ""},
		{"near miss", "app/x.py", sdk + chat("zai-glm-4.7-flash"), ""},
		{"same name at venice", "app/x.py", openai("https://api.venice.ai/api/v1") + chat("llama-3.3-70b"), ""},
		{"same name at deepinfra", "app/x.py", openai("https://api.deepinfra.com/v1/openai") + chat("gemma-4-31b"), ""},
		{"same weights on groq", "app/x.py", "from groq import Groq\nclient = Groq()\n" + chat("llama-3.3-70b"), ""},
		{"through openrouter", "app/x.py", openai("https://openrouter.ai/api/v1") + chat("cerebras/llama-3.3-70b"), ""},
		{"only a name", "app/x.py", "NAMES = [\"zai-glm-4.7\", \"gemma-4-31b\"]\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			var got []string
			for _, p := range inv.Providers {
				for _, s := range p.Shutdowns {
					got = append(got, s.Text)
				}
			}
			if all := strings.Join(got, "\n"); c.want == "" && all != "" || !strings.Contains(all, c.want) {
				t.Errorf("got %q, want %q: %+v", all, c.want, inv.Providers)
			}
		})
	}
	inv, _ := scanTree(t, map[string]string{"app/x.py": "NAMES = [\"zai-glm-4.7\", \"gemma-4-31b\"]\n"})
	if len(inv.Providers) != 0 {
		t.Errorf("a name alone names no vendor, got %+v", inv.Providers)
	}
}
