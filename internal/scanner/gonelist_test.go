package scanner

import (
	"slices"
	"testing"
)

// endingModels: every model the OpenAI row gives an end date.
func endingModels(t *testing.T, files map[string]string) (out []string) {
	t.Helper()
	inv, _ := scanTree(t, files)
	for _, p := range inv.Providers {
		for _, s := range p.Shutdowns {
			out = append(out, s.Models...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// An app that moved off a model often keeps the old names in a list, to replace one a user saved long ago. Those are
// not sent any more, so they get no end date.
func TestModelsInARetiredListAreNotCalled(t *testing.T) {
	const jsCall = "\nexport const say = (text) => openai.audio.speech.create({ model: pick(), input: text });\n"
	const jsTop = "import OpenAI from 'openai';\nconst openai = new OpenAI();\n"
	const pyTop = "from openai import OpenAI\nclient = OpenAI()\n"
	const pyCall = "\ndef ask(m):\n    return client.chat.completions.create(model=pick(m), messages=[])\n"
	for name, c := range map[string]struct {
		file, src string
		want      []string
	}{
		"js set":                                 {"src/speech.mjs", jsTop + "const RETIRED_MODELS = new Set([\n  'gpt-4o-mini-tts',\n  'tts-1',\n  'tts-1-hd',\n]);\n" + jsCall, nil},
		"js set on one line":                     {"src/speech.mjs", jsTop + "const RETIRED_MODELS = new Set(['gpt-4o-mini-tts', 'tts-1']);\n" + jsCall, nil},
		"ts table, old to new":                   {"src/models.ts", jsTop + "export const DEPRECATED_MODEL_UPGRADES: Record<string, string> = {\n  'gpt-4o': 'gpt-6-luna',\n  'gpt-4.1': 'gpt-6-luna',\n};\n" + jsCall, nil},
		"ts table with a type that has brackets": {"src/models.ts", jsTop + "const REMOVED_MODELS: Record<string, { removed: readonly string[]; replacement: string }> = {\n  openai: {\n    removed: ['gpt-4o', 'gpt-4.1'],\n    replacement: 'gpt-6-luna',\n  },\n};\n" + jsCall, nil},
		"python set":                             {"app/models.py", pyTop + "_DEPRECATED_MODELS = frozenset({\n    \"gpt-4o\",\n    \"gpt-4.1\",\n})\n" + pyCall, nil},
		"python dict":                            {"app/models.py", pyTop + "RETIRED_MODELS: dict[str, str] = {\n    \"gpt-4o\": \"gpt-6-luna\",\n}\n" + pyCall, nil},
		"go map":                                 {"llm/models.go", "package llm\n\nimport \"github.com/openai/openai-go\"\n\nvar client = openai.NewClient()\n\nvar retiredModels = map[string]string{\n\t\"gpt-4o\": \"gpt-6-luna\",\n}\n", nil},

		"rust table, provider, old and new": {"src/storage.rs", "const RETIRED_DEFAULT_MODELS: &[(&str, &str, &str)] = &[\n    // Shuts down on 2027-01-14.\n    (\"openai\", \"gpt-4o-mini\", \"gpt-6-luna\"),\n];\nconst URL: &str = \"https://api.openai.com/v1/responses\";\n", nil},
		"rust list for the crate":           {"src/models.rs", "pub(crate) static RETIRED_MODELS: [&str; 2] = [\"gpt-4o\", \"gpt-4.1\"];\nconst URL: &str = \"https://api.openai.com/v1/responses\";\n", nil},

		// The new name is sent, so its own date still counts.
		"replacement that stops too":  {"src/models.ts", jsTop + "const RETIRED_MODELS = {\n  'gpt-4o': 'gpt-4.1',\n};\n" + jsCall, []string{"gpt-4.1"}},
		"old name still used below":   {"src/speech.mjs", jsTop + "const RETIRED_MODELS = new Set(['tts-1']);\nexport const say = (t) => openai.audio.speech.create({ model: 'tts-1', input: t });\n", []string{"tts-1"}},
		"list after it":               {"src/models.ts", jsTop + "const RETIRED_MODELS = ['gpt-4o'];\nconst MODELS = ['gpt-4.1'];\n" + jsCall, []string{"gpt-4.1"}},
		"never closed":                {"src/models.ts", jsTop + "const RETIRED_MODELS = ['gpt-4o',\nconst MODELS = ['gpt-4.1'];\n" + jsCall, []string{"gpt-4.1", "gpt-4o"}},
		"not deprecated":              {"src/models.ts", jsTop + "const NON_DEPRECATED_MODELS = ['gpt-4o'];\n" + jsCall, []string{"gpt-4o"}},
		"old parameters, live models": {"app/models.py", pyTop + "_DEPRECATED_PARAMS_BY_MODEL: dict[str, set[str]] = {\n    \"gpt-4o\": {\"temperature\"},\n}\n" + pyCall, []string{"gpt-4o"}},
		"undeprecated":                {"src/models.ts", jsTop + "const undeprecatedModels = ['gpt-4o'];\n" + jsCall, []string{"gpt-4o"}},
		"rust list of live models":    {"src/models.rs", "const MODELS: &[&str] = &[\"gpt-4o\"];\nconst URL: &str = \"https://api.openai.com/v1/responses\";\n", []string{"gpt-4o"}},
		"plain list":                  {"src/models.ts", jsTop + "const MODELS = ['gpt-4o'];\n" + jsCall, []string{"gpt-4o"}},
		"a call, not a list":          {"src/models.ts", jsTop + "const retiredModel = await openai.responses.create({ model: 'gpt-4o', input: 'hi' });\n", []string{"gpt-4o"}},
	} {
		if got := endingModels(t, map[string]string{c.file: c.src}); !slices.Equal(got, c.want) {
			t.Errorf("%s: models with an end date = %q, want %q", name, got, c.want)
		}
	}
}

// The same list with a row per model, Retirement("gpt-4o", JAN_14, "gpt-6-luna", setOf("gpt-4o-2024-08-06")), as an app
// keeps it to warn who still has that model chosen. And Kotlin's own lists.
func TestModelsInARetirementRowAreNotCalled(t *testing.T) {
	const url = "\nconst val URL = \"https://api.openai.com/v1/responses\"\n"
	const pyTop = "from openai import OpenAI\nclient = OpenAI()\n"
	const pyCall = "\ndef ask(m):\n    return client.chat.completions.create(model=pick(m), messages=[])\n"
	kt := func(src string) map[string]string { return one("app/src/main/kotlin/Models.kt", src+url) }
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"kotlin rows":             {kt("private val retirements: Map<String, List<Retirement>> = mapOf(\n    \"openai\" to listOf(\n        Retirement(\"gpt-4o\", JAN_14, \"gpt-6-luna\", setOf(\"gpt-4o-2024-08-06\")),\n        Retirement(\"gpt-4.1\", JAN_14, \"gpt-6-luna\"),\n    ),\n)\n"), nil},
		"kotlin row over lines":   {kt("val gone = listOf(\n    ModelRetirement(\n        id = \"gpt-4o\",\n        on = JAN_14,\n    ),\n)\n"), nil},
		"kotlin rows on one line": {kt("val gone = listOf(RetiredModel(\"gpt-4o\"), RetiredModel(\"gpt-4.1\"))\n"), nil},
		"kotlin set":              {kt("private val RETIRED_MODELS = setOf(\"gpt-4o\", \"gpt-4.1\")\n"), nil},
		"kotlin typed map":        {kt("internal val deprecatedModels: Map<String, String> = mapOf(\n    \"gpt-4o\" to \"gpt-6-luna\",\n)\n"), nil},
		"python rows":             {one("app/models.py", pyTop+"GONE = [\n    Deprecation(\"gpt-4o\", date(2027, 1, 14)),\n]\n"+pyCall), nil},

		"a row of live models next to it": {kt("val all = listOf(\n    ModelSpec(\"gpt-4.1\"),\n    Retirement(\"gpt-4o\", JAN_14),\n)\n"), []string{"gpt-4.1"}},
		"live model after a row":          {kt("val all = listOf(Retirement(\"gpt-4o\", JAN_14), ModelSpec(\"gpt-4.1\"))\n"), []string{"gpt-4.1"}},
		"live model between two rows":     {kt("val all = listOf(Retirement(\"gpt-4o\", JAN_14), ModelSpec(\"gpt-4.1\"), Retirement(\"gpt-4o-mini\", JAN_14))\n"), []string{"gpt-4.1"}},
		"kotlin set of live models":       {kt("private val MODELS = setOf(\"gpt-4o\")\n"), []string{"gpt-4o"}},
		"an old client that still calls":  {kt("val reply = DeprecatedModel(\"gpt-4o\").ask(text)\n"), []string{"gpt-4o"}},
		"a client with such a name":       {kt("val client = RetirementPlannerClient(\"gpt-4o\")\n"), []string{"gpt-4o"}},
		"row never closed":                {kt("val all = listOf(\n    Retirement(\"gpt-4o\",\n"), []string{"gpt-4o"}},
	} {
		if got := endingModels(t, c.files); !slices.Equal(got, c.want) {
			t.Errorf("%s: models with an end date = %q, want %q", name, got, c.want)
		}
	}
}

// Rust: a request struct whose address is built with format!, like { url: format!("https://.../{model}:generateContent") },
// is a call, as it is with a plain string. Before, a dead Gemini model in such an app got no date.
func TestRustFormatInAnAddressField(t *testing.T) {
	rs := func(field string) map[string]string {
		return one("src/ai.rs", "fn build(model: &str) -> HttpRequest {\n    HttpRequest {\n        "+field+",\n        body: json!({}),\n    }\n}\n")
	}
	const gem = `"https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent"`
	checkCalled(t, []calledCase{
		{"one line", rs("url: format!(" + gem + ")"), "google-gemini"},
		{"own line", rs("url: format!(\n            " + gem + "\n        )"), "google-gemini"},
		{"a link to the docs", rs("docs_url: format!(" + gem + ")"), ""},
		{"a message", rs("text: format!(" + gem + ")"), ""},
		{"printed", rs("text: say(format!(" + gem + "))"), ""},
	})
}
