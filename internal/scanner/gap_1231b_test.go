package scanner

import (
	"encoding/json"
	"strings"
	"testing"
)

// A notebook that is not written one source string per line: one line of JSON,
// or a cell on one line (server round 81).
func TestNotebookOneLine(t *testing.T) {
	setDay(t, "2027-01-01")
	const src = `[{"cell_type":"markdown","source":["import cohere\n","cohere.Client()"]},` +
		`{"cell_type":"code","outputs":[{"text":["import cohere\n","cohere.Client()"]}],"source":["!pip install x\n","from openai import OpenAI\n","c = OpenAI()\n"]},` +
		`{"cell_type":"code","source":"r = c.chat.completions.create(\n    model=\"gpt-4o\",\n    messages=m)"}]`
	perCell := "{\n\"cells\": " + strings.ReplaceAll(src, "},{\"cell_type\"", "},\n{\"cell_type\"") + "\n}\n"
	for name, c := range map[string]struct {
		text string
		line int // of the client
	}{
		"one line":           {`{"cells":` + src + `,"metadata":{},"nbformat":4}`, 1},
		"one line per cell":  {perCell, 3},
		"source on one line": {"{\n \"cells\": [\n  {\n   \"cell_type\": \"code\",\n   \"source\": [\"from openai import OpenAI\\n\", \"c = OpenAI()\\n\", \"r = c.chat.completions.create(model='gpt-4o', messages=m)\"]\n  }\n ]\n}\n", 5},
		"older format":       {`{"nbformat":3,"worksheets":[{"cells":[{"cell_type":"code","input":["from openai import OpenAI\n","c = OpenAI()\n","c.chat.completions.create(model='gpt-4o', messages=m)"]}]}]}`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			if !json.Valid([]byte(c.text)) {
				t.Fatal("the sample is not JSON")
			}
			inv, _ := scanTree(t, map[string]string{"app/a.ipynb": c.text})
			wantTiers(t, inv, map[string]string{"openai": TierCalled, "cohere": ""})
			p := providerOf(inv, "openai")
			if p == nil {
				return
			}
			if len(p.Shutdowns) != 1 {
				t.Errorf("shutdown notes = %v, want one for gpt-4o", p.Shutdowns)
			}
			last := strings.Count(c.text, "\n") + 1
			for _, f := range inv.Findings {
				if f.Line > last {
					t.Errorf("%s %s at line %d, the file has %d", f.Kind, f.Match, f.Line, last)
				}
				if f.Kind == "vendor-call" && f.Line != c.line {
					t.Errorf("client at line %d, want %d", f.Line, c.line)
				}
			}
		})
	}
	for name, text := range map[string]string{
		"cut off":  `{"cells":` + src[:len(src)-30],
		"a list":   `[1,2]`,
		"no cells": `{"cells":3}`,
		"empty":    ``,
	} {
		inv, _ := scanTree(t, map[string]string{"app/a.ipynb": text})
		if len(inv.Findings) != 0 {
			t.Errorf("%s: %v", name, inv.Findings)
		}
	}
	// The cap on a notebook's code holds here too.
	big := `{"cells":[{"cell_type":"code","source":["import openai\n","openai.OpenAI()\n","` + strings.Repeat("a", maxFileSize) + `"]}]}`
	inv, _ := scanTree(t, map[string]string{"huge.ipynb": big})
	if len(inv.Truncated) != 1 || len(inv.Findings) != 0 {
		t.Errorf("truncated = %v, findings %v", inv.Truncated, inv.Findings)
	}
}

// The vendor's own override setting in camelCase, or behind ?. : unset means
// the vendor (auto-playwright, server round 88).
func TestOwnBaseSettingCamelCase(t *testing.T) {
	setDay(t, "2027-01-01")
	oai := func(base string) string {
		return "import OpenAI from \"openai\";\nconst c = new OpenAI({\n  apiKey: o.key,\n  baseURL: " + base + ",\n});\nawait c.chat.completions.create({ model: o?.model ?? \"gpt-4o\", messages });\n"
	}
	ant := func(base string) string {
		return "import Anthropic from \"@anthropic-ai/sdk\";\nconst c = new Anthropic({\n  apiKey: o.key,\n  baseURL: " + base + ",\n});\nawait c.messages.create({ model: \"claude-sonnet-4-5\", max_tokens: 9, messages });\n"
	}
	for name, c := range map[string]struct {
		src, id string
		called  bool
	}{
		"behind ?.":           {oai("task.options?.openaiBaseUrl"), "openai", true},
		"camelCase":           {oai("config.openaiBaseURL"), "openai", true},
		"openAIApiBase":       {oai("config.openAIApiBase"), "openai", true},
		"constant behind ?.":  {oai("env?.OPENAI_BASE_URL"), "openai", true},
		"anthropic":           {ant("opts?.anthropicBaseUrl"), "anthropic", true},
		"any address":         {oai("task.options?.baseUrl"), "openai", false},
		"another vendor's":    {oai("config.groqBaseUrl"), "openai", false},
		"compatible":          {oai("config.openaiCompatibleBaseUrl"), "openai", false},
		"not OpenAI":          {oai("config.nonOpenaiBaseUrl"), "openai", false},
		"anthropic on openai": {oai("config.anthropicBaseUrl"), "openai", false},
	} {
		inv, _ := scanTree(t, map[string]string{"src/a.ts": c.src})
		p := providerOf(inv, c.id)
		if got := p != nil && p.Tier == TierCalled; got != c.called {
			t.Errorf("%s: called = %v, want %v (%+v)", name, got, c.called, p)
		}
		if c.called && c.id == "openai" && p != nil && len(p.Shutdowns) != 1 {
			t.Errorf("%s: shutdown notes = %v, want one", name, p.Shutdowns)
		}
	}
}

// A picture from Wikimedia handed to a model is not an AI endpoint. Their own
// inference API still is.
func TestWikimediaPictureHost(t *testing.T) {
	src := func(url string) string {
		return "import anthropic\nimport httpx\nURL = \"" + url + "\"\ndata = httpx.get(URL).content\nc = anthropic.Anthropic()\nc.messages.create(model=\"claude-sonnet-4-5\", max_tokens=9, messages=m)\n"
	}
	inv, _ := scanTree(t, map[string]string{"a.py": src("https://upload.wikimedia.org/wikipedia/commons/c/ca/x.jpg")})
	wantTiers(t, inv, map[string]string{"anthropic": TierCalled, "endpoint:upload.wikimedia.org": ""})
	inv, _ = scanTree(t, map[string]string{"a.py": src("https://api.wikimedia.org/service/lw/inference/v1/models/x:predict")})
	wantTiers(t, inv, map[string]string{"endpoint:api.wikimedia.org": TierUnlisted})
}
