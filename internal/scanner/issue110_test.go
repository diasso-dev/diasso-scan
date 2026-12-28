package scanner

import (
	"strings"
	"testing"
)

// Issue #110: TanStack AI adapters (@tanstack/ai-groq, @tanstack/ai-openai,
// @tanstack/ai-anthropic) were missing or only mentioned, so Groq had no row.
func TestIssue110TanStackAIGroq(t *testing.T) {
	route := `import { chat, chatParamsFromRequest, toServerSentEventsResponse } from "@tanstack/ai";
import { groqText } from "@tanstack/ai-groq";

export async function POST(request: Request) {
  const { messages, threadId, runId } = await chatParamsFromRequest(request);

  const stream = chat({
    adapter: groqText("openai/gpt-oss-120b"),
    messages,
    threadId,
    runId,
  });

  return toServerSentEventsResponse(stream);
}
`
	inv, _ := scanTree(t, map[string]string{
		"package.json":          `{"dependencies": {"@tanstack/ai": "latest", "@tanstack/ai-groq": "latest"}}`,
		"app/api/chat/route.ts": route,
	})
	wantTiers(t, inv, map[string]string{"groq": TierCalled})
	for _, p := range inv.Providers {
		if strings.HasPrefix(p.ID, "endpoint:") {
			t.Errorf("unexpected unlisted endpoint row %q for TanStack AI Groq", p.ID)
		}
	}

	inv, _ = scanTree(t, map[string]string{
		"package.json": `{"dependencies": {"@tanstack/ai-groq": "latest"}}`,
		"src/types.ts": "import type { GroqAdapterOptions } from \"@tanstack/ai-groq\";\nexport type Opts = GroqAdapterOptions;\n",
	})
	notCalled(t, inv, "groq")
}

func TestIssue110TanStackAIOpenAIAnthropic(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"package.json": `{"dependencies": {"@tanstack/ai": "latest", "@tanstack/ai-openai": "latest", "@tanstack/ai-anthropic": "latest"}}`,
		"app/api/openai/route.ts": `import { chat, chatParamsFromRequest, toServerSentEventsResponse } from "@tanstack/ai";
import { openaiText } from "@tanstack/ai-openai";

export async function POST(request: Request) {
  const { messages, threadId, runId } = await chatParamsFromRequest(request);
  const stream = chat({ adapter: openaiText("gpt-4.1"), messages, threadId, runId });
  return toServerSentEventsResponse(stream);
}
`,
		"app/api/anthropic/route.ts": `import { chat, chatParamsFromRequest, toServerSentEventsResponse } from "@tanstack/ai";
import { anthropicText } from "@tanstack/ai-anthropic";

export async function POST(request: Request) {
  const { messages, threadId, runId } = await chatParamsFromRequest(request);
  const stream = chat({ adapter: anthropicText("claude-sonnet-4-5"), messages, threadId, runId });
  return toServerSentEventsResponse(stream);
}
`,
	})
	wantTiers(t, inv, map[string]string{"openai": TierCalled, "anthropic": TierCalled})
	for _, p := range inv.Providers {
		if strings.HasPrefix(p.ID, "endpoint:") {
			t.Errorf("unexpected unlisted endpoint row %q for TanStack AI adapters", p.ID)
		}
	}

	inv, _ = scanTree(t, map[string]string{
		"package.json": `{"dependencies": {"@tanstack/ai-openai": "latest", "@tanstack/ai-anthropic": "latest"}}`,
		"src/docs.ts":  "export const adapters = [\"@tanstack/ai-openai\", \"@tanstack/ai-anthropic\"];\n",
	})
	notCalled(t, inv, "openai", "anthropic")
}
