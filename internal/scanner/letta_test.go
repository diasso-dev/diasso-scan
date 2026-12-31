package scanner

import "testing"

func TestLetta(t *testing.T) {
	for _, tc := range []struct {
		name, file, source, want string
	}{
		{"TypeScript client", "agent.ts", `import Letta from '@letta-ai/letta-client';
const client = new Letta();
await client.agents.messages.create("example", {streaming: true});`, TierCalled},
		{"agent SDK", "agent.ts", `import { LettaAgentClient } from "@letta-ai/letta-agent-sdk";
const client = new LettaAgentClient({backend: "cloud"});`, TierCalled},
		{"Python", "agent.py", "from letta_client import Letta\nclient = Letta()", TierCalled},
		{"cloud", "agent.py", `requests.get("https://api.letta.com/v1/agents")`, TierCalled},
		{"self-hosted", "agent.py", `from letta_client import Letta
client = Letta(base_url="http://localhost:8283")`, TierMentioned},
		{"dependency only", "package.json", `{"dependencies":{"@letta-ai/letta-client":"^1.12.1"}}`, TierMentioned},
		{"agent dependency", "package.json", `{"dependencies":{"@letta-ai/letta-agent-sdk":"^0.8.124"}}`, TierMentioned},
		{"website", "links.py", `HOME = "https://www.letta.com/"`, ""},
		{"unrelated host", "agent.py", `requests.get("https://api.letta.com.example.org/v1/agents")`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{tc.file: tc.source})
			wantTiers(t, inv, map[string]string{"letta": tc.want})
		})
	}
}
