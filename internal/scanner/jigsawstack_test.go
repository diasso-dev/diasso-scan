package scanner

import "testing"

func TestJigsawStack(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"AI scrape", map[string]string{
			"package.json": `{"dependencies":{"jigsawstack":"^0.4.0"}}`,
			"scrape.js": `import { JigsawStack } from "jigsawstack";

const jigsaw = JigsawStack({ apiKey: process.env.JIGSAWSTACK_API_KEY });

export async function readPrices(url) {
    const resp = await jigsaw.web.ai_scrape({
        url: url,
        element_prompts: ["prices"],
    });
    return resp;
}
`,
		}, TierCalled},
		{"python", map[string]string{
			"requirements.txt": `jigsawstack
`,
			"transcribe.py": `import os
from jigsawstack import JigsawStack

jigsaw = JigsawStack(api_key=os.environ["JIGSAWSTACK_API_KEY"])
result = jigsaw.audio.speech_to_text({"url": url})
print(result)
`,
		}, TierCalled},
		{"direct API", map[string]string{
			"fetch.py": `import requests
r = requests.post("https://api.jigsawstack.com/v1/ai/scrape", headers=headers, json={"url": url, "element_prompts": ["prices"]})
`,
		}, TierCalled},
		{"sign-up link", map[string]string{
			"links.py": `SIGN_UP = "https://jigsawstack.com/dashboard"
`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"jigsawstack": tc.want})
		})
	}
}
