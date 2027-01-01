package scanner

import (
	"strings"
	"testing"
)

// OpenAI's /v1/audio/translations ends with whisper-1, and its guide says a new model name doesn't move such a call.
// The shapes are from public code found 2027-01-01.
func TestOpenAITranslationsEnd(t *testing.T) {
	setDay(t, "2027-01-01")
	const py = "from openai import OpenAI\nclient = OpenAI()\n"
	const js = "import OpenAI from 'openai'\nconst client = new OpenAI()\n"
	const url = "import requests\nurl = \"https://api.openai.com/v1/audio/translations\"\nr = requests.post(url, headers=h, files=f, data={\"model\": \"whisper-1\"})\n"
	for _, c := range []struct{ name, file, src, want string }{ // want "": nothing about the endpoint
		{"Python", "app/a.py", py + "t = client.audio.translations.create(\n    model=\"whisper-1\",\n    file=f,\n)\n", "app/a.py:3"},
		{"the model in a name", "app/a.py", py + "def f(model, file):\n    return client.audio.translations.create(model=model, file=file)\n", "app/a.py:4"},
		{"TypeScript", "app/a.ts", js + "const t = await client.audio.translations.create({ model: 'whisper-1', file })\n", "app/a.ts:3"},
		{"the address", "app/a.py", url, "app/a.py:2"},
		{"a script", "scripts/a.py", py + "t = client.audio.translations.create(model=\"whisper-1\", file=f)\n", "scripts/a.py"},

		{"transcription", "app/a.py", py + "t = client.audio.transcriptions.create(model=\"whisper-1\", file=f)\n", ""},
		{"Groq", "app/a.py", "from groq import Groq\nclient = Groq()\nt = client.audio.translations.create(model=\"whisper-large-v3\", file=f)\n", ""},
		{"Azure", "app/a.py", "from openai import AzureOpenAI\nclient = AzureOpenAI(azure_endpoint=e)\nt = client.audio.translations.create(model=\"whisper\", file=f)\n", ""},
		{"own server", "app/a.py", "from openai import OpenAI\nclient = OpenAI(base_url=\"http://localhost:8000/v1\", api_key=\"x\")\nt = client.audio.translations.create(model=\"openai/whisper-large-v3\", file=f)\n", ""},
		{"the new address", "app/a.ts", "const r = await fetch('https://api.openai.com/v1/realtime/translations/client_secrets', { method: 'POST', headers })\n", ""},
		{"in a comment", "app/a.py", py + "# client.audio.translations.create(model=m, file=f)\nr = client.responses.create(model=\"gpt-6-luna\", input=q)\n", ""},
	} {
		inv, _ := scanTree(t, map[string]string{c.file: c.src})
		var got []Shutdown
		for _, p := range inv.Providers {
			for _, s := range p.Shutdowns {
				if strings.Contains(s.Text, "/v1/audio/translations") {
					got = append(got, s)
				}
			}
		}
		if c.want == "" {
			if len(got) != 0 {
				t.Errorf("%s: %+v, want nothing", c.name, got)
			}
			continue
		}
		if len(got) != 1 || got[0].Date != "2027-02-26" || !strings.Contains(got[0].Text, c.want) || !strings.Contains(got[0].Text, "gpt-realtime-translate") || got[0].Dev != strings.HasPrefix(c.file, "scripts/") {
			t.Errorf("%s: %+v, want one for %s", c.name, got, c.want)
		}
	}
}

// Google's two agents that are past their day: they're called with agent=, not model=.
func TestGeminiAgentsEnded(t *testing.T) {
	setDay(t, "2027-01-01")
	const py = "from google import genai\nclient = genai.Client()\n"
	for _, c := range []struct{ name, src, want string }{
		{"antigravity", py + "r = client.interactions.create(agent=\"antigravity-preview-05-2026\", input=q)\n", "Google stopped serving antigravity-preview-05-2026 on the Gemini API on 2026-10-05. Google names antigravity-preview-09-2026 as the replacement."},
		{"deep research", py + "r = client.interactions.create(input=q, agent=\"deep-research-pro-preview-12-2025\", background=True)\n", "Google stopped serving deep-research-pro-preview-12-2025 on the Gemini API on 2026-10-23. Google names deep-research-preview-04-2026 as the replacement."},
		{"the new ones", py + "r = client.interactions.create(agent=\"antigravity-preview-09-2026\", input=q)\ns = client.interactions.create(agent=\"deep-research-preview-04-2026\", input=q)\n", ""},
	} {
		inv, _ := scanTree(t, map[string]string{"app/a.py": c.src})
		var all string
		for _, p := range inv.Providers {
			for _, s := range p.Shutdowns {
				all += s.Text + "\n"
			}
		}
		if c.want == "" && all != "" || !strings.Contains(all, c.want) {
			t.Errorf("%s: %q, want %q", c.name, all, c.want)
		}
	}
}
