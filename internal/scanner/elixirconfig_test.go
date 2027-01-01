package scanner

import (
	"strings"
	"testing"
	"time"
)

// Elixir keeps its settings in config/*.exs: the vendor's address and the default model stand there, other files read them.
func TestElixirConfig(t *testing.T) {
	old := now
	now = func() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) }
	defer func() { now = old }()
	const conf = "import Config\n\nconfig :acme, Acme.Prompts,\n  providers: %{\n    \"openai\" => %{\n      \"key\" => get_env(\"OPENAI_API_KEY\"),\n      \"model\" => get_env(\"OPENAI_API_MODEL\") || \"gpt-4o\",\n      \"base_url\" => get_env(\"OPENAI_API_BASE_URL\") || \"https://api.openai.com/v1/\"\n    }\n  }\n"
	const keyword = "import Config\n\nconfig :acme, :llm,\n  model: System.get_env(\"MODEL\", \"gpt-4o\"),\n  base_url: System.get_env(\"OPENAI_BASE_URL\", \"https://api.openai.com/v1\")\n"
	for _, c := range []struct {
		name, file, src string
		called, model   bool
	}{
		{"runtime.exs", "config/runtime.exs", conf, true, true},
		{"an umbrella app", "apps/web/config/config.exs", conf, true, true},
		{"keyword list", "config/config.exs", keyword, true, true},
		{"test settings", "config/test.exs", conf, false, false},
		{"a comment", "config/config.exs", "import Config\n\n# config :acme, base_url: \"https://api.openai.com/v1\", model: \"gpt-4o\"\n", false, false},
		{"a link", "config/config.exs", "import Config\n\nconfig :acme, docs: \"https://platform.openai.com/docs\"\n", false, false},
		{"a script outside config", "priv/repo/seeds.exs", conf, false, false},
	} {
		inv, _ := scanTree(t, map[string]string{c.file: c.src, "lib/acme.ex": "defmodule Acme do\nend\n"})
		if got := tierOf(inv, "openai") == TierCalled; got != c.called {
			t.Errorf("%s: called = %v, want %v", c.name, got, c.called)
		}
		if got := strings.Contains(strings.Join(modelsOfVendor(inv, "openai"), " "), "gpt-4o"); got != c.model {
			t.Errorf("%s: gpt-4o = %v, want %v", c.name, got, c.model)
		}
		if inv.Unanalysed["Elixir"] == 0 {
			t.Errorf("%s: the report no longer says that Elixir code isn't read", c.name)
		}
	}
	inv, _ := scanTree(t, map[string]string{"config/dev.exs": conf})
	if tierOf(inv, "openai") == TierCalled {
		t.Error("dev.exs counts as the product")
	}
}
