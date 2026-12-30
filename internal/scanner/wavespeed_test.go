package scanner

import "testing"

func TestWaveSpeedAI(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"python", map[string]string{
			"requirements.txt": "wavespeed\n",
			"image.py": `import wavespeed

output = wavespeed.run(
    "wavespeed-ai/z-image/turbo",
    {"prompt": "Cat"},
)

print(output["outputs"][0])  # Output URL
`,
		}, TierCalled},
		{"node", map[string]string{
			"package.json": `{"dependencies":{"wavespeed":"^1.0.0"}}`,
			"image.js": `import wavespeed from "wavespeed";

const output = await wavespeed.run("wavespeed-ai/z-image/turbo", {
  prompt: "Cat",
});
console.log(output.outputs[0]);
`,
		}, TierCalled},
		{"direct api", map[string]string{
			"wavespeed.py": `import requests

requests.post("https://api.wavespeed.ai/api/v3/wavespeed-ai/z-image/turbo", json={"prompt": "Cat"})
`,
		}, TierCalled},
		{"other package", map[string]string{
			"package.json": `{"dependencies":{"wavespeed-other":"^1.0.0"}}`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"wavespeed": tc.want})
		})
	}
}
