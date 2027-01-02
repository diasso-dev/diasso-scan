package scanner

import "testing"

// A request body written as text: the model stands between escaped quotes, so it is no string literal of its own.
func TestBodyModels(t *testing.T) {
	setDay(t, "2027-01-02")
	for file, text := range map[string]string{
		"src/Ask.java": "class Ask {\n  String body = \"{\\\"model\\\": \\\"gpt-4o\\\", \\\"messages\\\": []}\";\n  void ask() { HttpRequest.newBuilder().uri(URI.create(\"https://api.openai.com/v1/chat/completions\")); }\n}\n",
		"ask.go":       "package ask\n\nfunc ask() {\n\tbody := \"{\\\"model\\\":\\\"gpt-4o\\\"}\"\n\thttp.Post(\"https://api.openai.com/v1/chat/completions\", \"application/json\", strings.NewReader(body))\n}\n",
	} {
		inv, _ := scanTree(t, map[string]string{file: text})
		p := providerOf(inv, "openai")
		if p == nil || p.Tier != TierCalled || len(p.Models) != 1 || p.Models[0] != "gpt-4o" || len(p.Shutdowns) != 1 {
			t.Errorf("%s: %+v, want OpenAI called with gpt-4o and its end date", file, p)
		}
	}
	// Only the value of "model" counts, not any quoted name in a text.
	for _, line := range []string{`s := "say \\"gpt-4o\\" twice"`, `s := "{\\"models\\": \\"gpt-4o\\"}"`, `s := "{\\"model\\": \\"%s\\"}"`} {
		for _, at := range bodyModels(line) {
			if _, ok := classifyModel(line[at[0]:at[1]]); ok {
				t.Errorf("%s: a model", line)
			}
		}
	}
}

func TestComparedWithStrcmp(t *testing.T) {
	setDay(t, "2027-01-02")
	const call = "<?php\n$r = file_get_contents('https://api.openai.com/v1/chat/completions', false, $ctx);\n"
	for line, want := range map[string]int{"if (strcmp($model, 'gpt-4o') === 0) { $n = 1; }\n": 0, "$body = ['model' => 'gpt-4o'];\n": 1} {
		inv, _ := scanTree(t, map[string]string{"src/ask.php": call + line})
		if p := providerOf(inv, "openai"); p == nil || len(p.Shutdowns) != want {
			t.Errorf("%s: %+v, want %d end dates", line, p, want)
		}
	}
}
