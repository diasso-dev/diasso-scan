package scanner

import (
	"slices"
	"testing"
)

// A model that is only the key of a price isn't sent: apps keep the price of a model they moved off, for the bill.
func TestPriceRowGetsNoEndDate(t *testing.T) {
	js := func(s string) string {
		return "import OpenAI from 'openai';\nconst openai = new OpenAI();\n" + s + "\nexport const ask = () => openai.responses.create({ model: 'gpt-6-luna', input: 'hi' });\n"
	}
	py := func(s string) string {
		return "from openai import OpenAI\nclient = OpenAI()\n" + s + "\nclient.responses.create(model=\"gpt-6-luna\", input=\"hi\")\n"
	}
	gone := []string{"gpt-4o"}
	for name, c := range map[string]struct {
		file, src string
		want      []string
	}{
		"js Map":           {"a.js", js("const PRICES = new Map([\n  ['gpt-6-luna', gpt6(0.1, 0.5)],\n  ['gpt-4o', { input: 2.5, output: 10 }]\n]);"), nil},
		"js object":        {"a.ts", js("const PRICES = {\n  'gpt-4o': { input: 2.5, output: 10 },\n};"), nil},
		"js cached":        {"a.ts", js("const PRICES = { \"gpt-4o\": { inputPrice: 2.5, cachedInput: 1.25, outputPrice: 10.0 } };"), nil},
		"js per token":     {"a.ts", js("const PRICES = { 'gpt-4o': { input: 2.5e-6, output: 10 / 1_000_000 } };"), nil},
		"py dict":          {"a.py", py("PRICES = {\n    \"gpt-4o\": {\"input\": 2.50, \"output\": 10.00},\n}"), nil},
		"also set":         {"a.ts", js("const PRICES = { 'gpt-4o': { input: 2.5, output: 10 } };\nconst model = 'gpt-4o';"), gone},
		"a menu":           {"a.ts", js("const MODELS = { 'gpt-4o': { label: 'GPT-4o', input: 2.5, output: 10 } };"), gone},
		"limits":           {"a.ts", js("const MODELS = { 'gpt-4o': { input: 128000, output: 16384 } };"), gone},
		"a menu, two rows": {"a.ts", js("const MODELS = {\n  'gpt-4o': {\n    input: 2.5,\n    output: 10 },\n};"), gone},
		"settings":         {"a.ts", js("const MODELS = { 'gpt-4o': { temperature: 0.5 } };"), gone},
		"the value":        {"a.ts", js("const MODELS = { fast: 'gpt-4o', cost: { input: 2.5, output: 10 } };"), gone},
		"an argument":      {"a.ts", js("ask('gpt-4o', { input: 2, output: 10 });"), gone},
	} {
		if got := endingModels(t, map[string]string{c.file: c.src}); !slices.Equal(got, c.want) {
			t.Errorf("%s: models with an end date = %q, want %q", name, got, c.want)
		}
	}
}
