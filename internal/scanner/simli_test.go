package scanner

import "testing"

func TestSimli(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"avatar in the browser", map[string]string{
			"package.json": `{"dependencies":{"simli-client":"^3.2.1"}}`,
			"avatar.ts": `import { SimliClient, LogLevel } from "simli-client";

export async function speak(token: string, video: HTMLVideoElement, audio: HTMLAudioElement, speech: Uint8Array) {
    const client = new SimliClient(token, video, audio, null, LogLevel.INFO);
    await client.start();
    client.sendAudioData(speech);
    return client;
}
`,
		}, TierCalled},
		{"python", map[string]string{
			"requirements.txt": `simli-ai
`,
			"avatar.py": `import os
from simli import SimliClient, SimliConfig
from simli.renderers.renderers import FileRenderer

async def speak(audio, face_id):
    async with SimliClient(api_key=os.environ["SIMLI_API_KEY"], config=SimliConfig(faceId=face_id)) as connection:
        await connection.send(audio)
        await FileRenderer(connection).render()
`,
		}, TierCalled},
		{"direct API", map[string]string{
			"token.ts": `export async function sessionToken(faceId: string) {
    const res = await fetch("https://api.simli.ai/compose/token", {
        method: "POST",
        headers: { "x-simli-api-key": process.env.SIMLI_API_KEY!, "Content-Type": "application/json" },
        body: JSON.stringify({ faceId }),
    });
    return res.json();
}
`,
		}, TierCalled},
		{"sign-up link", map[string]string{
			"links.py": `GET_A_KEY = "https://app.simli.com"
`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"simli": tc.want})
		})
	}
}
