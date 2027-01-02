package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

// HOCON, the config format of Akka and of agent networks: a model set there counts like one in a .conf file.
func TestHoconConfigIsRead(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"app.py":              "import anthropic\nclient = anthropic.Anthropic()\nclient.messages.create(model=cfg.model, messages=[])\n",
		"agents/search.hocon": "{\n    # Default to claude-3-7-sonnet-20250219.\n    \"args\": {\n        \"anthropic_model\": \"claude-opus-4-1-20250805\"\n    }\n}\n",
		"llm_config.hocon":    "llm {\n  // the one for all agents\n  model_name = claude-sonnet-4-5-20250929\n}\n",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	inv, err := Scan(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	dates := map[string]bool{}
	for _, p := range inv.Providers {
		for _, s := range p.Shutdowns {
			dates[s.Date] = true
		}
	}
	if !dates["2026-08-05"] || !dates["2026-11-30"] || len(dates) != 2 {
		t.Errorf("dates %v, want those of Opus 4.1 and Sonnet 4.5 only", dates)
	}
}
