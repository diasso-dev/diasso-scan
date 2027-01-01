package scanner

import (
	"strings"
	"testing"
	"time"
)

// A folder named eval is test code, unless it is the package this repo ships.
func TestEvalProduct(t *testing.T) {
	const py = "import anthropic\n\nclient = anthropic.Anthropic()\nclient.messages.create(model=\"claude-sonnet-4-6\", max_tokens=5, messages=m)\n"
	const js = "import Anthropic from '@anthropic-ai/sdk';\nconst client = new Anthropic();\nawait client.messages.create({ model: 'claude-sonnet-4-6', max_tokens: 5, messages });\n"
	const npm = `{"name": "@acme/judge", "version": "1.0.0", "main": "dist/index.js", "files": ["dist"]}`
	for _, c := range []struct {
		name   string
		files  map[string]string
		called bool
	}{
		{"python, the folder is the package", map[string]string{"pyproject.toml": "[project]\nname = \"evalkit\"\n", "evalkit/judge.py": py}, true},
		{"python, src layout and a dash in the name", map[string]string{"pyproject.toml": "[project]\nname = \"acme-evals\"\n", "src/acme_evals/judge.py": py}, true},
		{"python, setup.py", map[string]string{"setup.py": "from setuptools import setup\nsetup(\n    name=\"evalkit\",\n)\n", "evalkit/judge.py": py}, true},
		{"python, setup.cfg next to a pyproject without a name", map[string]string{"pyproject.toml": "[build-system]\nrequires = [\"setuptools\"]\n", "setup.cfg": "[metadata]\nname = evalkit\n", "evalkit/judge.py": py}, true},
		{"npm, a published package", map[string]string{"package.json": `{"private": true}`, "acme-eval-lib/package.json": npm, "acme-eval-lib/src/judge.ts": js}, true},
		{"npm, a command", map[string]string{"packages/evals/package.json": `{"name": "evals", "bin": {"evals": "x.js"}, "files": ["x.js"]}`, "packages/evals/src/judge.ts": js}, true},

		{"python, another product's evals", map[string]string{"pyproject.toml": "[project]\nname = \"acme\"\n", "evals/judge.py": py}, false},
		{"python, evals with a project file of their own", map[string]string{"pyproject.toml": "[project]\nname = \"acme\"\n", "evals/pyproject.toml": "[project]\nname = \"evals\"\n", "evals/judge.py": py}, false},
		{"npm, a private package", map[string]string{"evals/package.json": `{"name": "evals", "private": true, "main": "x.js", "files": ["x.js"]}`, "evals/judge.ts": js}, false},
		{"npm, a package file that only lists what to install", map[string]string{"evals/package.json": `{"name": "evals", "version": "1.0.0", "main": "index.js"}`, "evals/judge.ts": js}, false},
		{"examples of an eval package stay examples", map[string]string{"evalkit/examples/judge.py": py, "pyproject.toml": "[project]\nname = \"evalkit\"\n"}, false},
		{"an eval package below examples", map[string]string{"examples/evals/package.json": npm, "examples/evals/judge.ts": js}, false},
		{"evals inside an eval package", map[string]string{"evalkit/evals/judge.py": py, "pyproject.toml": "[project]\nname = \"evalkit\"\n"}, false},
	} {
		inv, _ := scanTree(t, c.files)
		if got := tierOf(inv, "anthropic") == TierCalled; got != c.called {
			t.Errorf("%s: called = %v, want %v", c.name, got, c.called)
		}
	}
}

// The default models of an eval tool stand in a table by vendor. They get their dates when the tool itself is the product.
func TestEvalProductDates(t *testing.T) {
	old := now
	now = func() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) }
	defer func() { now = old }()
	inv, _ := scanTree(t, map[string]string{
		"acme-eval-cli/package.json":     `{"name": "acme-evals", "bin": {"acme-evals": "dist/index.js"}, "files": ["dist"]}`,
		"acme-eval-cli/src/defaults.ts":  "export const DEFAULT_JUDGE_MODELS: Record<string, string> = {\n  openai: 'gpt-5-mini',\n  anthropic: 'claude-sonnet-4-6',\n};\n",
		"acme-eval-cli/src/judge.ts":     "import OpenAI from 'openai';\nconst client = new OpenAI();\nexport const ask = (model, messages) => client.chat.completions.create({ model, messages });\n",
		"acme-eval-cli/src/unrelated.ts": "export const x = 1;\n",
	})
	if tierOf(inv, "openai") != TierCalled {
		t.Fatal("openai is not called")
	}
	for _, f := range inv.Findings {
		if f.Kind == "model" && f.Match == "gpt-5-mini" && !f.Dev {
			return
		}
	}
	t.Error("gpt-5-mini is missing or counts as test code")
}

// Ruby: the class has the address and the path, a module it includes sends the request.
func TestRubyAddressInClass(t *testing.T) {
	class := func(addr, uri string) string {
		return "class Provider::OpenAI < Provider\n  include Provider::HttpStreaming\n\n  " + addr + "\n  DEFAULT_MODEL = 'gpt-4o'.freeze\n\n  def build_uri(_model)\n    " + uri + "\n  end\nend\n"
	}
	for _, c := range []struct {
		name, src string
		called    bool
	}{
		{"DEFAULT_ADDRESS and address", class("DEFAULT_ADDRESS = 'https://api.openai.com/v1'.freeze", `URI("#{address}/chat/completions")`), true},
		{"BASE_URL itself", class(`BASE_URL = "https://api.openai.com/v1"`, `URI.parse("#{BASE_URL}/chat/completions")`), true},
		{"DEFAULT_BASE_URL and @base_url", class(`DEFAULT_BASE_URL = "https://api.openai.com/v1"`, `URI.join("#{@base_url}/", "chat/completions")`), true},
		{"another name", class("DEFAULT_ADDRESS = 'https://api.openai.com/v1'.freeze", `URI("#{proxy}/chat/completions")`), false},
		{"a word that only contains the name", class("DEFAULT_ADDRESS = 'https://api.openai.com/v1'.freeze", `URI("#{mail_address}/send")`), false},
		{"no path is built", class("DEFAULT_ADDRESS = 'https://api.openai.com/v1'.freeze", `"#{address}/chat/completions"`), false},
		{"a link for people", class("DEFAULT_ADDRESS = 'https://platform.openai.com/docs'.freeze", `URI("#{address}/models")`), false},
	} {
		inv, _ := scanTree(t, map[string]string{"app/models/provider/open_ai.rb": c.src})
		if got := tierOf(inv, "openai") == TierCalled; got != c.called {
			t.Errorf("%s: called = %v, want %v", c.name, got, c.called)
		}
		if c.called && !strings.Contains(strings.Join(modelsOfVendor(inv, "openai"), " "), "gpt-4o") {
			t.Errorf("%s: gpt-4o is missing", c.name)
		}
	}
}

func modelsOfVendor(inv *Inventory, id string) (out []string) {
	for _, f := range inv.Findings {
		if f.Kind == "model" && f.Provider == id {
			out = append(out, f.Match)
		}
	}
	return out
}
