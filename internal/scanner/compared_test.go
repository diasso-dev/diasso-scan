package scanner

import (
	"slices"
	"strings"
	"testing"
)

// A model name the code only compares with isn't sent, so it gets no end date. One that is also set somewhere keeps it.
func TestComparedModelGetsNoEndDate(t *testing.T) {
	js := func(s string) string {
		return "import OpenAI from 'openai';\nconst openai = new OpenAI();\n" + s + "\nexport const ask = (model) => openai.responses.create({ model: 'gpt-6-luna', input: 'hi' });\n"
	}
	py := func(s string) string {
		return "from openai import OpenAI\nclient = OpenAI()\n" + s + "\nclient.responses.create(model=\"gpt-6-luna\", input=\"hi\")\n"
	}
	rs := func(s string) string {
		return "const URL: &str = \"https://api.openai.com/v1/responses\";\n" + s + "\n"
	}
	const goCall = "package a\n\nfunc call() { http.Post(\"https://api.openai.com/v1/responses\", \"application/json\", body) }\n\n"
	const phpCall = "<?php\n$r = Http::withToken($key)->post('https://api.openai.com/v1/responses', ['input' => 'hi']);\n"
	const javaCall = "class A {\n  Object r = http.send(HttpRequest.newBuilder(URI.create(\"https://api.openai.com/v1/responses\")).build());\n"
	gone, two := []string{"gpt-4o"}, []string{"gpt-4.1", "gpt-4o"}
	for name, c := range map[string]struct {
		file, src string
		want      []string
	}{
		"js ===":                  {"a.ts", js("if (model === 'gpt-4o') opts.x = 1;"), nil},
		"js !==":                  {"a.ts", js("if (model !== 'gpt-4o') opts.x = 1;"), nil},
		"js name first":           {"a.ts", js("if ('gpt-4o' === model) opts.x = 1;"), nil},
		"js includes":             {"a.ts", js("if (model.includes('gpt-4o')) opts.x = 1;"), nil},
		"js startsWith":           {"a.ts", js("if (model?.startsWith('gpt-4o')) opts.x = 1;"), nil},
		"js two in one line":      {"a.ts", js("const old = model === 'gpt-4o' || model.startsWith('gpt-4.1');"), nil},
		"py ==":                   {"a.py", py("if model == \"gpt-4o\":\n    x = 1"), nil},
		"py in model":             {"a.py", py("if \"gpt-4o\" in model:\n    x = 1"), nil},
		"py not in model":         {"a.py", py("if \"gpt-4o\" not in model:\n    x = 1"), nil},
		"py startswith":           {"a.py", py("if model.startswith((\"gpt-4o\", \"gpt-4.1\")):\n    x = 1"), nil},
		"js some":                 {"a.ts", js("if (['gpt-4o', 'gpt-4.1'].some(m => model.includes(m))) opts.x = 1;"), nil},
		"py any":                  {"a.py", py("if any(m in model for m in (\"gpt-4o\", \"gpt-4.1\")):\n    x = 1"), nil},
		"rust contains":           {"src/a.rs", rs("fn f(model: &str) -> bool { model.contains(\"gpt-4o\") }"), nil},
		"rust starts_with":        {"src/a.rs", rs("fn f(model: &str) -> bool { model.starts_with(\"gpt-4o\") }"), nil},
		"rust ==":                 {"src/a.rs", rs("fn f(model: &str) -> bool { model == \"gpt-4o\" }"), nil},
		"go HasPrefix":            {"a.go", goCall + "func f(model string) bool { return strings.HasPrefix(strings.ToLower(model), \"gpt-4o\") }\n", nil},
		"go, a helper that sends": {"a.go", goCall + "func f() { send(strings.ToLower(x), \"gpt-4o\") }\n", gone},
		"ruby include?":           {"a.rb", "client = OpenAI::Client.new\nx = 1 if model.include?(\"gpt-4o\")\nclient.chat(parameters: { model: \"gpt-6-luna\" })\n", nil},
		"php":                     {"a.php", phpCall + "if (str_starts_with($model, 'gpt-4o')) { $x = 1; }\n", nil},
		"php, set":                {"a.php", phpCall + "$model = 'gpt-4o';\n", gone},
		"java equals":             {"A.java", javaCall + "  boolean f(String model) { return \"gpt-4o\".equals(model) || model.equals(\"gpt-4.1\"); }\n}\n", nil},
		"java, set":               {"A.java", javaCall + "  String model = \"gpt-4o\";\n}\n", gone},

		// Sent, or offered to be sent.
		"set on another line":         {"a.ts", js("if (model === 'gpt-4o') opts.x = 1;\nconst fallback = 'gpt-4o';"), gone},
		"set on the same line":        {"a.ts", js("const m = model === 'gpt-4o' ? 'gpt-4o' : pick();"), gone},
		"chosen by a comparison":      {"a.ts", js("const m = plan === 'pro' ? 'gpt-4o' : 'gpt-4.1';"), two},
		"old one swapped for another": {"a.ts", js("if (model === 'gpt-4o') model = 'gpt-4.1';"), []string{"gpt-4.1"}},
		"js default":                  {"a.ts", js("const m = opts.model || 'gpt-4o';"), gone},
		"py in a list of whole names": {"a.py", py("if model in (\"gpt-4o\", \"gpt-4.1\"):\n    x = 1"), two},
		"js in a list of whole names": {"a.ts", js("if (['gpt-4o', 'gpt-4.1'].includes(model)) opts.x = 1;"), two},
		"py loop":                     {"a.py", py("for m in (\"gpt-4o\", \"gpt-4.1\"):\n    ask(m)"), two},
		"py comprehension":            {"a.py", py("out = [ask(m) for m in [\"gpt-4o\", \"gpt-4.1\"]]"), two},
		"py allowed models":           {"a.py", py("if model not in (\"gpt-4o\", \"gpt-4.1\"):\n    raise ValueError(model)"), two},
		"js allowed models":           {"a.ts", js("if (!['gpt-4o', 'gpt-4.1'].includes(model)) throw new Error(model);"), two},
		"js, map over a list":         {"a.ts", js("['gpt-4o', 'gpt-4.1'].map((m) => ask(m));"), two},
		"js list with another use":    {"a.ts", js("const ok = pick(['gpt-4o', 'gpt-4.1']) || x.includes(model);"), two},
		"a call with an if":           {"a.py", py("r = ask(\"gpt-4o\" if x in y else m)"), gone},
		"argument after a comparison": {"a.ts", js("const r = has(x) && ask('gpt-4o');"), gone},
	} {
		if got := endingModels(t, map[string]string{c.file: c.src}); !slices.Equal(got, c.want) {
			t.Errorf("%s: models with an end date = %q, want %q", name, got, c.want)
		}
	}
}

// The name stays in the list of models: the code knows it. And lint's line is the one that sends it, not the comparison.
func TestComparedModelStaysListed(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"a.ts": "import OpenAI from 'openai';\nconst openai = new OpenAI();\n" +
		"if (model === 'gpt-4o') opts.x = 1;\nif (model === 'gpt-4.1') opts.x = 1;\nopenai.responses.create({ model: 'gpt-4o', input: 'hi' });\n"})
	for _, p := range inv.Providers {
		if p.ID == "openai" && !(slices.Contains(p.Models, "gpt-4.1") && slices.Contains(p.Models, "gpt-4o")) {
			t.Errorf("models: %q", p.Models)
		}
	}
	rs := sarifResults(inv, "")
	if len(rs) == 0 {
		t.Fatal("no line for gpt-4o")
	}
	for _, r := range rs {
		if n := r.Locations[0].Physical.Region.Start; n != 5 || strings.Contains(r.Message.Text, "gpt-4.1") {
			t.Errorf("line %d: %s", n, r.Message.Text)
		}
	}
}

// Outside the product it's the same: a test that checks the name isn't a call.
func TestComparedModelInAScript(t *testing.T) {
	src := "from openai import OpenAI\nclient = OpenAI()\nr = client.responses.create(model=\"gpt-6-luna\", input=\"hi\")\nassert r.model != \"gpt-4o\"\n"
	if got := endingModels(t, map[string]string{"scripts/try.py": src}); got != nil {
		t.Errorf("end dates: %q", got)
	}
}
