package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A client pointed at a host named like the repo is not a call to the SDK's maker.
// The host stays in the report, with a note that it may be the project's own.
func TestClientAtHostNamedLikeRepo(t *testing.T) {
	py := "from openai import OpenAI\nclient = OpenAI(base_url=\"https://api.nosuchvendor.ai/v1\", api_key=key)\nclient.chat.completions.create(model=\"some-model\", messages=m)\n"
	js := "import OpenAI from 'openai';\nconst client = new OpenAI({ baseURL: 'https://api.nosuchvendor.ai/v1', apiKey: key });\nclient.chat.completions.create({ model: 'some-model', messages });\n"
	anth := "import anthropic\nclient = anthropic.Anthropic(base_url=\"https://api.nosuchvendor.ai\", api_key=key)\nclient.messages.create(model=\"some-model\", max_tokens=9, messages=m)\n"
	sdk := "import { createMistral } from '@ai-sdk/mistral';\nimport { generateText } from 'ai';\nconst mistral = createMistral({ baseURL: 'https://api.nosuchvendor.ai/v1', apiKey: key });\nexport const ask = () => generateText({ model: mistral('some-model'), prompt: 'hi' });\n"
	home := "{\n  \"name\": \"web\",\n  \"homepage\": \"https://www.nosuchvendor.ai\"\n}\n"
	for _, c := range []struct {
		name, dir string
		files     map[string]string
		own       bool
	}{
		{"python, other folder", "app", map[string]string{"a.py": py}, false},
		{"python", "nosuchvendor", map[string]string{"a.py": py}, true},
		{"javascript", "nosuchvendor", map[string]string{"a.ts": js}, true},
		{"anthropic", "nosuchvendor", map[string]string{"a.py": anth}, true},
		{"ai sdk", "nosuchvendor", map[string]string{"a.ts": sdk}, true},
		{"homepage", "app", map[string]string{"a.ts": js, "package.json": home}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), c.dir)
			if err := os.Mkdir(root, 0o755); err != nil {
				t.Fatal(err)
			}
			for f, s := range c.files {
				if err := os.WriteFile(filepath.Join(root, f), []byte(s), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			inv, err := Scan(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, p := range inv.Providers {
				switch p.ID {
				case "endpoint:api.nosuchvendor.ai":
					found = true
					if got := strings.Contains(p.Note, ownHostNote); got != c.own {
						t.Errorf("own-host note %v, want %v: %s", got, c.own, p.Note)
					}
				case "openai", "anthropic", "mistral":
					if p.Tier == TierCalled {
						t.Errorf("%s reported as called", p.ID)
					}
				}
			}
			if !found {
				t.Error("api.nosuchvendor.ai is missing")
			}
		})
	}
}
