package scanner

import (
	"strings"
	"testing"
)

// Round 139: Cohere's own removal list. command-r and command-r-plus went off on September 15, 2025: the API answers
// "model 'command-r' was removed on September 15, 2025".
func TestCohereShutdowns(t *testing.T) {
	const (
		commands = " on the Cohere API on 2025-09-15. Cohere names command-r-08-2024, command-r-plus-08-2024 or command-a-03-2025 as the replacement."
		commandR = "Cohere stopped serving command-r" + commands
		embed    = " on the Cohere API on 2026-04-04. Cohere names embed-english-v3.0, embed-multilingual-v3.0 or embed-v4.0 as the replacement."
	)
	sdk := "import cohere\nco = cohere.ClientV2()\n"
	chat := func(model string) string {
		return "r = co.chat(model=\"" + model + "\", messages=m)\n"
	}
	openai := func(url string) string {
		return "from openai import OpenAI\nclient = OpenAI(base_url=\"" + url + "\", api_key=k)\n"
	}
	setDay(t, "2027-01-01")
	for _, c := range []struct{ name, file, src, want string }{ // want "": no shutdown reported
		{"sdk", "app/x.py", sdk + chat("command-r"), commandR + " Source: https://docs.cohere.com/docs/deprecations (read 2026-12-31)."},
		{"plus, dated name", "app/x.py", sdk + chat("command-r-plus-04-2024"), "Cohere stopped serving command-r-plus-04-2024" + commands},
		{"light", "app/x.py", sdk + chat("command-light"), "Cohere stopped serving command-light" + commands},
		{"node", "app/x.ts", "import { CohereClientV2 } from \"cohere-ai\";\nconst co = new CohereClientV2({ token });\nconst r = await co.chat({ model: \"command-r-plus\", messages });\n", "Cohere stopped serving command-r-plus" + commands},
		{"ai sdk", "app/x.ts", "import { cohere } from \"@ai-sdk/cohere\";\nimport { generateText } from \"ai\";\nconst r = await generateText({ model: cohere(\"command-r\"), prompt });\n", commandR},
		{"langchain", "app/x.py", "from langchain_cohere import ChatCohere\nllm = ChatCohere(model=\"command-r\")\nllm.invoke(q)\n", commandR},
		{"litellm", "app/x.py", "import litellm\nr = litellm.completion(model=\"cohere_chat/command-r\", messages=m)\n", "Cohere stopped serving cohere_chat/command-r" + commands},
		{"embeddings", "app/x.py", sdk + "r = co.embed(texts=t, model=\"embed-english-v2.0\", input_type=\"search_query\")\n", "Cohere stopped serving embed-english-v2.0" + embed},
		{"rerank", "app/x.py", sdk + "r = co.rerank(model=\"rerank-english-v2.0\", query=q, documents=d)\n", "Cohere stopped serving rerank-english-v2.0 on the Cohere API on 2025-04-30. Cohere names rerank-v3.5 as the replacement."},
		{"aya", "app/x.py", sdk + chat("c4ai-aya-expanse-8b"), "Cohere stopped serving c4ai-aya-expanse-8b on the Cohere API on 2026-04-04. Cohere names command-r7b-12-2024, command-a-03-2025 or command-a-reasoning-08-2025 as the replacement."},

		{"stays", "app/x.py", sdk + chat("command-r-08-2024"), ""},
		{"stays, newer embed", "app/x.py", sdk + "r = co.embed(texts=t, model=\"embed-english-v3.0\")\n", ""},
		{"aya 32b stays", "app/x.py", sdk + chat("c4ai-aya-expanse-32b"), ""},
		{"near miss", "app/x.py", sdk + chat("command-r-v2"), ""},
		{"bedrock", "app/x.py", "import cohere\nco = cohere.BedrockClientV2(aws_region=\"us-east-1\")\n" + chat("cohere.command-r-v1:0"), "Amazon stopped serving cohere.command-r-v1:0 on the Amazon Bedrock API on 2026-08-19."},
		{"openrouter", "app/x.py", openai("https://openrouter.ai/api/v1") + "r = client.chat.completions.create(model=\"cohere/command-r\", messages=m)\n", ""},
		{"ollama has a model of that name", "app/x.py", "import ollama\nr = ollama.chat(model=\"command-r\", messages=m)\n", ""},
		{"ollama, openai client", "app/x.py", openai("http://localhost:11434/v1") + "r = client.chat.completions.create(model=\"command-r-plus\", messages=m)\n", ""},
		{"only a name", "app/x.py", "NAMES = [\"command-r\", \"embed-english-v2.0\"]\n", ""},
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
