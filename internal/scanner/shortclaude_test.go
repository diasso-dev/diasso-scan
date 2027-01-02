package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Anthropic's page only has the dated names. People also write the name without the day, or with a dot.
func TestShortClaudeNamesGetTheDate(t *testing.T) {
	for m, want := range map[string][2]string{
		"claude-sonnet-4":            {"2026-06-15", "claude-sonnet-4-20250514"},
		"anthropic/claude-sonnet-4":  {"2026-06-15", "claude-sonnet-4-20250514"},
		"claude-opus-4":              {"2026-06-15", "claude-opus-4-20250514"},
		"claude-opus-4.1":            {"2026-08-05", "claude-opus-4-1-20250805"},
		"claude-opus-4.5":            {"2027-01-22", "claude-opus-4-5-20251101"},
		"claude-sonnet-4.5":          {"2026-11-30", "claude-sonnet-4-5-20250929"},
		"claude-3-7-sonnet":          {"2026-02-19", "claude-3-7-sonnet-20250219"},
		"claude-3.7-sonnet":          {"2026-02-19", "claude-3-7-sonnet-20250219"},
		"claude-3-5-sonnet":          {"2025-10-28", "claude-3-5-sonnet-20241022"},
		"claude-3.5-sonnet-20241022": {"2025-10-28", "claude-3-5-sonnet-20241022"},
		"claude-3-5-haiku":           {"2026-02-19", "claude-3-5-haiku-20241022"},
		"claude-3-haiku":             {"2026-04-20", "claude-3-haiku-20240307"},
		"claude-3-opus":              {"2026-01-05", "claude-3-opus-20240229"},
		"claude-3-sonnet":            {"2025-07-21", "claude-3-sonnet-20240229"},
		"claude-2":                   {"2025-07-21", "claude-2.1"},
		"claude-instant-1":           {"2024-11-06", "claude-instant-1.2"},
	} {
		ss := shutdowns("anthropic", []string{m})
		if len(ss) != 1 || ss[0].Date != want[0] || !strings.Contains(ss[0].Text, want[1]) || ss[0].Models[0] != m {
			t.Errorf("%s: want %v, got %+v", m, want, ss)
		}
		if len(ss) == 1 && !strings.Contains(ss[0].Text, "doesn't have the name "+m) {
			t.Errorf("%s: the text doesn't say that the name isn't on the list: %s", m, ss[0].Text)
		}
	}
	// Names on the list read as before, and nothing newer gets a date. -latest of 3.5 Sonnet has no date anywhere.
	for _, m := range []string{"claude-sonnet-4-20250514", "claude-sonnet-4-0", "claude-opus-4-1", "claude-2.1"} {
		if ss := shutdowns("anthropic", []string{m}); len(ss) != 1 || strings.Contains(ss[0].Text, "doesn't have the name") {
			t.Errorf("%s: %+v", m, ss)
		}
	}
	for _, m := range []string{"claude-sonnet-4-6", "claude-sonnet-4.6", "claude-opus-4.8", "claude-opus-5", "claude-sonnet-5", "claude-haiku-4.5", "claude-3-5-sonnet-latest", "claude-3", "claude", "claude-sonnet", "my-claude-sonnet-4", "claude-sonnet-4-mini"} {
		if ss := shutdowns("anthropic", []string{m}); ss != nil {
			t.Errorf("%s: no date expected, got %+v", m, ss)
		}
	}
	// Only Anthropic's own rows: a gateway or a cloud has its own names and days.
	if ss := shutdowns("bedrock", []string{"claude-sonnet-4"}); ss != nil {
		t.Errorf("bedrock: %+v", ss)
	}
	if got := EndDate("claude-sonnet-4"); !strings.Contains(got, "2026-06-15") {
		t.Errorf("end-date: %s", got)
	}
}

// A short name is often a prefix, a family or a table key. Only one that is set as the model gets the day.
func TestShortClaudeNameInAScan(t *testing.T) {
	py := "import anthropic\nclient = anthropic.Anthropic()\n"
	for name, c := range map[string]struct {
		file, src string
		want      bool
	}{
		"in the call":          {"app.py", py + "r = client.messages.create(model=\"claude-sonnet-4\", max_tokens=100, messages=[])\n", true},
		"default of a setting": {"app.py", py + "ANTHROPIC_MODEL: str = \"claude-sonnet-4\"\nclient.messages.create(model=ANTHROPIC_MODEL, messages=[])\n", true},
		"default in getenv":    {"app.py", py + "m = os.getenv(\"ANTHROPIC_MODEL\", \"claude-sonnet-4\")\nclient.messages.create(model=m, messages=[])\n", true},
		"python or":            {"app.py", py + "def ask(model=None):\n    model = model or \"claude-sonnet-4\"\n    client.messages.create(model=model, messages=[])\n", true},
		"with a dot":           {"app.py", py + "r = client.messages.create(model=\"claude-sonnet-4.5\", messages=[])\n", true},
		"js ??":                {"app.ts", "import Anthropic from '@anthropic-ai/sdk'\nconst client = new Anthropic()\nconst model = opts.model ?? 'claude-sonnet-4'\nclient.messages.create({ model, messages: [] })\n", true},
		"js ||":                {"app.ts", "import Anthropic from '@anthropic-ai/sdk'\nconst client = new Anthropic()\nclient.messages.create({ model: process.env.MODEL || \"claude-sonnet-4\", messages: [] })\n", true},
		"php":                  {"Ai.php", "<?php\n$r = Http::withHeaders([])->post('https://api.anthropic.com/v1/messages', [\n    'model' => 'claude-sonnet-4',\n]);\n", true},
		"php ??":               {"Ai.php", "<?php\n$r = Http::withHeaders([])->post('https://api.anthropic.com/v1/messages', [\n    'model' => $this->config['model'] ?? 'claude-sonnet-4',\n]);\n", true},

		"a comparison":     {"app.py", py + "if model == \"claude-sonnet-4\":\n    client.messages.create(model=model, messages=[])\n", false},
		"part of a name":   {"app.py", py + "if \"gpt-4\" in model or \"claude-sonnet-4\" in model:\n    client.messages.create(model=model, messages=[])\n", false},
		"a prefix":         {"app.py", py + "if model.startswith(\"claude-sonnet-4\"):\n    client.messages.create(model=model, messages=[])\n", false},
		"table of sizes":   {"app.py", py + "SIZES = {\n    \"claude-sonnet-4\": 200000,\n}\nclient.messages.create(model=model, messages=[])\n", false},
		"list of prefixes": {"app.ts", "import Anthropic from '@anthropic-ai/sdk'\nconst client = new Anthropic()\nconst LONG_MODEL_PREFIXES = [\"claude-opus-4\", \"claude-sonnet-4\"]\nclient.messages.create({ model, messages: [] })\n", false},
	} {
		dir := t.TempDir()
		if name == "table of sizes" { // set as the model only in an example: no note about the product
			if err := os.Mkdir(filepath.Join(dir, "examples"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "examples", "a.py"), []byte("row = {\"model\": \"claude-sonnet-4\"}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, c.file), []byte(c.src), 0o600); err != nil {
			t.Fatal(err)
		}
		inv, err := Scan(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, called := false, false
		for _, p := range inv.Providers {
			if p.ID == "anthropic" {
				called, got = p.Tier == TierCalled, len(p.Shutdowns) > 0
			}
		}
		if !called || got != c.want {
			t.Errorf("%s: called %v, date %v, want %v", name, called, got, c.want)
		}
	}
}
