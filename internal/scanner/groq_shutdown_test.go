package scanner

import (
	"strings"
	"testing"
)

// Round 127: Groq's own removal list. Its two most used Llama models went off on August 16, 2026.
func TestGroqShutdowns(t *testing.T) {
	const (
		llama = "Groq stopped serving llama-3.3-70b-versatile on the Groq API on 2026-08-16. Groq names openai/gpt-oss-120b as the replacement."
		tiers = " This is for the free and developer tiers: Groq says enterprise customers with a committed-spend contract are not affected."
	)
	sdk := "from groq import Groq\nclient = Groq()\n"
	openai := func(url string) string {
		return "from openai import OpenAI\nclient = OpenAI(base_url=\"" + url + "\", api_key=k)\n"
	}
	chat := func(model string) string {
		return "r = client.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	setDay(t, "2027-01-01")
	for _, c := range []struct{ name, file, src, want string }{ // want "": no shutdown reported
		{"sdk", "app/x.py", sdk + chat("llama-3.3-70b-versatile"), llama + tiers + " Source: https://console.groq.com/docs/deprecations (read 2026-12-31)."},
		{"small llama", "app/x.py", sdk + chat("llama-3.1-8b-instant"), "on 2026-08-16. Groq names openai/gpt-oss-20b as the replacement." + tiers},
		{"node", "app/x.ts", "import Groq from \"groq-sdk\";\nconst groq = new Groq();\nconst r = await groq.chat.completions.create({ model: \"llama-3.3-70b-versatile\", messages });\n", llama},
		{"ai sdk", "app/x.ts", "import { groq } from \"@ai-sdk/groq\";\nimport { generateText } from \"ai\";\nconst r = await generateText({ model: groq(\"llama-3.3-70b-versatile\"), prompt });\n", llama},
		{"langchain", "app/x.py", "from langchain_groq import ChatGroq\nllm = ChatGroq(model=\"llama-3.3-70b-versatile\")\nllm.invoke(q)\n", llama},
		{"openai client", "app/x.py", openai("https://api.groq.com/openai/v1") + chat("llama-3.3-70b-versatile"), llama},
		{"litellm", "app/x.py", "import litellm\nr = litellm.completion(model=\"groq/llama-3.3-70b-versatile\", messages=m)\n", "Groq stopped serving groq/llama-3.3-70b-versatile on the Groq API on 2026-08-16."},
		{"litellm, id with a maker", "app/x.py", "import litellm\nr = litellm.completion(model=\"groq/qwen/qwen3-32b\", messages=m)\n", "Groq stopped serving groq/qwen/qwen3-32b on the Groq API on 2026-07-17."},
		{"id with a maker", "app/x.py", sdk + chat("meta-llama/llama-4-scout-17b-16e-instruct"), "Groq stopped serving meta-llama/llama-4-scout-17b-16e-instruct on the Groq API on 2026-07-17."},
		{"compound, no replacement, no tiers", "app/x.py", sdk + chat("groq/compound"), "Groq stopped serving groq/compound on the Groq API on 2026-09-21. Source:"},
		{"old name only Groq had", "app/x.py", sdk + chat("llama3-70b-8192"), "Groq stopped serving llama3-70b-8192 on the Groq API on 2025-08-30. Source:"},
		{"speech to text", "app/x.py", sdk + "r = client.audio.transcriptions.create(model=\"distil-whisper-large-v3-en\", file=f)\n", "on 2025-08-23. Groq names whisper-large-v3-turbo as the replacement. Source:"},
		{"model in a constant", "app/x.py", sdk + "MODEL = \"llama-3.3-70b-versatile\"\nr = client.chat.completions.create(model=MODEL, messages=m)\n", llama},

		{"stays", "app/x.py", sdk + chat("openai/gpt-oss-120b"), ""},
		{"near miss", "app/x.py", sdk + chat("llama-3.3-70b-versatile-v2"), ""},
		{"same weights on openrouter", "app/x.py", openai("https://openrouter.ai/api/v1") + chat("qwen/qwen3-32b"), ""},
		{"same weights on together", "app/x.py", "from together import Together\nclient = Together()\n" + chat("meta-llama/llama-4-scout-17b-16e-instruct"), ""},
		{"another address", "app/x.py", openai("https://api.deepinfra.com/v1/openai") + chat("llama-3.3-70b-versatile"), ""},
		{"only a name", "app/x.py", "NAMES = [\"llama-3.3-70b-versatile\", \"playai-tts\"]\n", ""},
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
}
