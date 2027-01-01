package scanner

import "testing"

// Anchor Browser runs browsers for AI agents on its own servers. Reported in #181:
// the TypeScript SDK names the package and still produced no row.
func TestAnchorBrowserDetection(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"node", map[string]string{
			"package.json": `{"dependencies":{"anchorbrowser":"^1.0.0"}}`,
			"weather.ts": "import { agentTask } from 'anchorbrowser';\n" +
				"const result = await agentTask('Find the current weather in Tokyo', { taskOptions: { url: 'https://weather.com' } });\n" +
				"console.log(result.data.result);\n",
		}, TierCalled},
		{"python", map[string]string{
			"requirements.txt": "anchorbrowser==1.0.1\n",
			"task.py":          "from anchorbrowser import AgentTask\ntask = AgentTask('Find the current weather in Tokyo')\nresult = task.run()\n",
		}, TierCalled},
		{"direct API", map[string]string{
			"app.ts": "const r = await fetch('https://api.anchorbrowser.io/v1/sessions', {method: 'POST'});\n",
		}, TierCalled},
		{"a docs link only", map[string]string{
			"README.md": "The REST API is documented at https://docs.anchorbrowser.io/api-reference.\n",
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			got := tierOf(inv, "anchor-browser")
			if c.want == "" {
				if got == TierCalled {
					t.Fatalf("tier %q, want not called", got)
				}
				return
			}
			if got != c.want {
				t.Fatalf("tier %q, want %q", got, c.want)
			}
		})
	}
}
