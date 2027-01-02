package scanner

import "testing"

func TestResemble(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"node", map[string]string{
			"package.json": `{"dependencies":{"@resemble/node":"^3.5.3"}}`,
			"check.ts": `import { Resemble } from "@resemble/node";

Resemble.setApiKey(process.env.RESEMBLE_API_KEY!);

export async function checkRecording(url: string) {
  const response = await Resemble.v2.detection.detectAndGet({ url, intelligence: true });
  return response.item;
}
`,
		}, TierCalled},
		{"python", map[string]string{
			"requirements.txt": `resemble==1.9.0
`,
			"check.py": `import os
from resemble import Resemble

Resemble.api_key(os.environ["RESEMBLE_API_KEY"])

def check_recording(url):
    response = Resemble.v2.deepfake_detection.detect_and_get(url=url, intelligence=True)
    return response.get("item", {})
`,
		}, TierCalled},
		{"direct API", map[string]string{
			"check.py": `import os
import requests

def check_recording(url):
    r = requests.post(
        "https://app.resemble.ai/api/v2/detect",
        headers={"Authorization": f"Bearer {os.environ['RESEMBLE_API_KEY']}", "Prefer": "wait"},
        json={"url": url},
        timeout=120,
    )
    return r.json()["item"]
`,
		}, TierCalled},
		{"stream API", map[string]string{
			"stream.ts": `export async function synthesize(body: Record<string, unknown>) {
  return fetch("https://stream.resemble.ai/stream", {
    method: "POST",
    headers: { Authorization: "Bearer " + process.env.RESEMBLE_API_KEY! },
    body: JSON.stringify(body),
  });
}
`,
		}, TierCalled},
		{"open tool on your own machine", map[string]string{
			"requirements.txt": `resemble-enhance
`,
			"clean.py": `import torchaudio
from resemble_enhance.enhancer.inference import denoise

def clean(path):
    wav, sr = torchaudio.load(path)
    return denoise(wav.mean(0), sr, "cpu")
`,
		}, ""},
		{"sign-up link", map[string]string{
			"links.py": `SIGN_UP = "https://app.resemble.ai/users/sign_up"
`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"resemble": tc.want})
		})
	}
}
