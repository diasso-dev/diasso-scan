package scanner

import "testing"

// Addresses that the results of well-known repos listed as an unknown company on January 1: most belong to a vendor in
// the table, the rest to nobody.
func TestKnownAddresses(t *testing.T) {
	for name, c := range map[string]struct{ file, src, want string }{
		"path template, fetch":  {"a.mjs", "const upstream = await fetch(`https://api.anthropic.com${request.url}`, { method: 'POST', headers, body });\n", "anthropic"},
		"path template, python": {"a.py", "import httpx\nr = httpx.post(f\"https://api.openai.com{path}\", json={\"messages\": messages})\n", "openai"},
		"path template, client": {"a.ts", "import OpenAI from 'openai';\nconst c = new OpenAI({ baseURL: `https://api.groq.com${path}` });\nawait c.chat.completions.create({ messages });\n", "groq"},
		"Baseten model":         {"a.py", "import httpx\nr = httpx.post(f\"https://model-{model_id}.api.baseten.co/production/predict\", json={\"prompt\": prompt})\n", "baseten"},
		"Azure Speech":          {"a.py", "import httpx\nr = httpx.post(f\"https://{region}.tts.speech.microsoft.com/cognitiveservices/v1\", data=ssml)\n", "azure-speech"},
		"Stagehand":             {"a.py", "import httpx\nr = httpx.post(\"https://api.stagehand.browserbase.com/v1/sessions\", json={\"prompt\": prompt})\n", "browserbase"},
		"Jina in China":         {"a.py", "import httpx\nr = httpx.get(\"https://r.jinaai.cn/\" + url)\n", "jina"},
		"Claude on AWS":         {"a.py", "import httpx\nr = httpx.post(f\"https://aws-external-anthropic.{region}.api.aws/v1/messages\", json={\"messages\": messages})\n", "anthropic"},
		"SageMaker":             {"a.py", "import httpx\nr = httpx.post(f\"https://runtime.sagemaker.{region}.{suffix}/endpoints/{model}/invocations\", json={\"prompt\": prompt})\n", "sagemaker"},
		"any name":              {"a.py", "import httpx, openai\nr = httpx.post(f\"https://{llm_provider}.com/v1/chat/completions\", json={\"messages\": messages})\n", ""},
		"reserved":              {"a.py", "import httpx, openai\nr = httpx.post(\"https://claude-agent.invalid/v1/chat/completions\", json={\"messages\": messages})\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			found := false
			for _, p := range inv.Providers {
				if p.Tier == TierUnlisted {
					t.Errorf("unlisted: %s", p.Name)
				}
				found = found || p.ID == c.want && p.Tier == TierCalled
			}
			if c.want != "" && !found {
				t.Errorf("%s is not called: %+v", c.want, inv.Providers)
			}
		})
	}
	// a template inside the host stays a label
	for in, want := range map[string]string{
		"https://api.openai.com${p}":                      "https://api.openai.com/x0tmpl",
		"https://${n}.openai.azure.com/openai":            "https://x0tmpl.openai.azure.com/openai",
		"https://bedrock-runtime.${r}.amazonaws.com":      "https://bedrock-runtime.x0tmpl.amazonaws.com",
		"https://api.x${n}.com/v1":                        "https://api.xx0tmpl.com/v1",
		"https://${h}":                                    "https://x0tmpl",
		"https://bedrock-runtime.{r}.amazonaws.com{path}": "https://bedrock-runtime.x0tmpl.amazonaws.com/x0tmpl",
	} {
		if got := tmplLabels(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}
