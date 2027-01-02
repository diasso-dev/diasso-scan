package scanner

import "testing"

func TestValyu(t *testing.T) {
	for _, tc := range []struct {
		name string
		file string
		code string
		want string
	}{
		{"Python client", "search.py", `from valyu import Valyu
client = Valyu()
results = client.search("gardening")
`, TierCalled},
		{"TypeScript client", "search.ts", `import { Valyu } from "valyu-js";
const client = new Valyu(process.env.VALYU_API_KEY);
await client.search("gardening");
`, TierCalled},
		{"AI SDK tool", "agent.ts", `import { webSearch } from "@valyu/ai-sdk";
const tools = { search: webSearch() };
`, TierCalled},
		{"API without SDK", "search.js", `fetch("https://api.valyu.ai/v1/search", { method: "POST" });`, TierCalled},
		// The scanner treats /mcp as an MCP signal, not a direct search call.
		{"MCP endpoint", "tools.js", `fetch("https://mcp.valyu.ai/mcp");`, ""},
		{"sign-up page", "links.py", `SIGN_UP = "https://platform.valyu.ai"`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{tc.file: tc.code})
			wantTiers(t, inv, map[string]string{"valyu": tc.want})
		})
	}
}
