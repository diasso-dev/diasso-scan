package scanner

import "testing"

func TestSpeechify(t *testing.T) {
	for _, tc := range []struct {
		name, file, source, want string
	}{
		{"Python HTTP", "speak.py", `import requests
requests.post("https://api.speechify.ai/v1/audio/speech", json={"input": "hello"})`, TierCalled},
		{"Node HTTP", "speak.mjs", `await fetch("https://api.speechify.ai/v1/audio/speech", { method: "POST" });`, TierCalled},
		{"Python SDK", "speak.py", `from speechify import Speechify
client = Speechify()
client.audio.speech(input="hello", voice_id="geffen_32")`, TierCalled},
		{"Node SDK", "speak.mjs", `import { SpeechifyClient } from "@speechify/api";
const client = new SpeechifyClient();
await client.audio.speech({ input: "hello", voice_id: "geffen_32" });`, TierCalled},
		{"Python dependency alone", "requirements.txt", "speechify-api\n", TierMentioned},
		{"Node dependency alone", "package.json", `{"dependencies":{"@speechify/api":"^5.0.0"}}`, TierMentioned},
		{"website link", "links.py", `HOMEPAGE = "https://speechify.com/"`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{tc.file: tc.source})
			wantTiers(t, inv, map[string]string{"speechify": tc.want})
		})
	}
}
