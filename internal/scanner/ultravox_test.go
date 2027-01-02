package scanner

import "testing"

func TestUltravox(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"call in the browser", map[string]string{
			"package.json": `{"dependencies":{"ultravox-client":"^0.6.0"}}`,
			"call.ts": `import { UltravoxSession } from 'ultravox-client';

export function startCall(joinUrl: string) {
  const session = new UltravoxSession();
  session.joinCall(joinUrl);
  return session;
}
`,
		}, TierCalled},
		{"python", map[string]string{
			"requirements.txt": "ultravox-client\n",
			"call.py": `import ultravox_client as uv

async def start_call(join_url):
    session = uv.UltravoxSession()
    await session.join_call(join_url)
    return session
`,
		}, TierCalled},
		{"direct API", map[string]string{
			"create.ts": `export async function createCall(systemPrompt: string) {
  const res = await fetch("https://api.ultravox.ai/api/calls", {
    method: "POST",
    headers: { "X-API-Key": process.env.ULTRAVOX_API_KEY!, "Content-Type": "application/json" },
    body: JSON.stringify({ systemPrompt }),
  });
  return (await res.json()).joinUrl;
}
`,
		}, TierCalled},
		{"open model on your own machine", map[string]string{
			"local.py": `import transformers

pipe = transformers.pipeline(model="fixie-ai/ultravox-v0_5-llama-3_2-1b", trust_remote_code=True)
`,
		}, ""},
		{"sign-up link", map[string]string{
			"links.py": `GET_A_KEY = "https://app.ultravox.ai"
`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"ultravox": tc.want})
		})
	}
}
