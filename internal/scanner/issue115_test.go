package scanner

import "testing"

// Issue #115: Pydantic Logfire AI instrumentation records full model
// conversations, while plain logging (logfire.info / web instrumentation)
// should not report an AI subprocessor.
func TestIssue115LogfireOpenAI(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"requirements.txt": "openai\nlogfire\n",
		"app.py": `import openai
import logfire

client = openai.Client()
logfire.configure()
logfire.instrument_openai()

response = client.chat.completions.create(
    model="gpt-4.1",
    messages=[{"role": "user", "content": "Write a limerick about Python logging."}],
)
`,
	})
	wantTiers(t, inv, map[string]string{"openai": TierCalled, "logfire": TierCalled})
}

func TestIssue115LogfireAIInstrumentors(t *testing.T) {
	for _, tc := range []struct {
		name string
		call string
	}{
		{"openai_agents", "logfire.instrument_openai_agents()"},
		{"anthropic", "logfire.instrument_anthropic()"},
		{"pydantic_ai", "logfire.instrument_pydantic_ai()"},
		{"google_genai", "logfire.instrument_google_genai()"},
		{"mcp", "logfire.instrument_mcp()"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{
				"requirements.txt": "logfire\n",
				"app.py":           "import logfire\nlogfire.configure()\n" + tc.call + "\n",
			})
			wantTiers(t, inv, map[string]string{"logfire": TierCalled})
		})
	}
}

func TestIssue115LogfirePlainLoggingIgnored(t *testing.T) {
	for _, tc := range []struct {
		name string
		code string
	}{
		{"info", "import logfire\nlogfire.configure()\nlogfire.info('started')\n"},
		{"fastapi", "import logfire\nlogfire.configure()\nlogfire.instrument_fastapi(app)\n"},
		{"httpx", "import logfire\nlogfire.configure()\nlogfire.instrument_httpx()\n"},
		{"pydantic_validation", "import logfire\nlogfire.configure()\nlogfire.instrument_pydantic()\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{
				"requirements.txt": "logfire\n",
				"app.py":           tc.code,
			})
			wantTiers(t, inv, map[string]string{"logfire": ""})
		})
	}
}
