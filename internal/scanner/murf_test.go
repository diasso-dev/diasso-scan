package scanner

import "testing"

func TestMurf(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"python", map[string]string{
			"requirements.txt": `murf==2.4.2
`,
			"voiceover.py": `import os
from murf import Murf

client = Murf(api_key=os.environ["MURF_API_KEY"])

def voiceover(text):
    res = client.text_to_speech.generate(
        text=text,
        voice_id="Terrell",
        locale="en-US",
    )
    return res.audio_file
`,
		}, TierCalled},
		{"direct API", map[string]string{
			"voiceover.ts": `export async function voiceover(text: string) {
  const res = await fetch("https://api.murf.ai/v1/speech/generate", {
    method: "POST",
    headers: { "api-key": process.env.MURF_API_KEY!, "Content-Type": "application/json" },
    body: JSON.stringify({ text, voiceId: "Terrell" }),
  });
  return (await res.json()).audioFile;
}
`,
		}, TierCalled},
		{"regional API", map[string]string{
			"stream.ts": `export async function stream(text: string, key: string) {
  const res = await fetch("https://in.api.murf.ai/v1/speech/stream", {
    method: "POST",
    headers: { "api-key": key, "Content-Type": "application/json" },
    body: JSON.stringify({ text, voiceId: "Gordon", model: "falcon-2.1" }),
  });
  return res.body;
}
`,
		}, TierCalled},
		{"sign-up link", map[string]string{
			"links.py": `GET_A_KEY = "https://murf.ai/api/signup"
`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"murf": tc.want})
		})
	}
}
