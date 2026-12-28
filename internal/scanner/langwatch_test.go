package scanner

import "testing"

func TestLangWatch(t *testing.T) {
	// Called via Python SDK setup() and autotrack_openai_calls (#116).
	inv, _ := scanTree(t, map[string]string{
		"requirements.txt": "openai\nlangwatch\n",
		"app.py": `import langwatch
from openai import OpenAI

langwatch.setup()
client = OpenAI()

@langwatch.trace()
def handle_message(text: str):
    langwatch.get_current_trace().autotrack_openai_calls(client)
    r = client.chat.completions.create(model="gpt-5", messages=[{"role": "user", "content": text}])
    return r.choices[0].message.content
`,
	})
	wantTiers(t, inv, map[string]string{"openai": TierCalled, "langwatch": TierCalled})

	// Another object's .setup() call must not match LangWatch.
	inv, _ = scanTree(t, map[string]string{
		"app.py": "import logging\n\nmy_langwatch.setup()\n",
	})
	wantTiers(t, inv, map[string]string{"langwatch": ""})

	// A prose/comment mention without a dependency, env var, or call must not match.
	inv, _ = scanTree(t, map[string]string{
		"app.py": "# TODO: evaluate langwatch.setup() later\nprint('hello')\n",
	})
	wantTiers(t, inv, map[string]string{"langwatch": ""})
}
