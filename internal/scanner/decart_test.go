package scanner

import "testing"

// Decart generates video from a prompt and the media you give it. Reported in #180:
// the SDK names the package and the key and still produced no row.
func TestDecartDetection(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"node", map[string]string{
			"package.json": `{"dependencies":{"@decartai/sdk":"^0.3.0"}}`,
			"edit.ts": "import { createDecartClient, models } from \"@decartai/sdk\";\n" +
				"const client = createDecartClient({ apiKey: process.env.DECART_API_KEY });\n" +
				"const result = await client.queue.submitAndPoll({ model: models.video(\"lucy-latest\"), data: \"https://example.com/input_video.mp4\", prompt: \"Transform\" });\n",
		}, TierCalled},
		{"python", map[string]string{
			"requirements.txt": "decart\n",
			"edit.py": "import os\nfrom decart import DecartClient, models\n\n" +
				"async def edit(video, prompt):\n    async with DecartClient(api_key=os.getenv(\"DECART_API_KEY\")) as client:\n" +
				"        return await client.queue.submit_and_poll({\"model\": models.video(\"lucy-latest\"), \"data\": video, \"prompt\": prompt})\n",
		}, TierCalled},
		{"direct API", map[string]string{
			"app.ts": "const r = await fetch('https://api.decart.ai/v1/jobs/lucy-latest', {method: 'POST'});\n",
		}, TierCalled},
		{"a docs link only", map[string]string{
			"README.md": "See https://docs.platform.decart.ai/getting-started/quickstart for the client tokens.\n",
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			got := tierOf(inv, "decart")
			if c.want == "" {
				if got == TierCalled {
					t.Fatalf("tier %q, want not called", got)
				}
				return
			}
			if got != c.want {
				t.Fatalf("tier %q, want %q", got, c.want)
			}
		})
	}
}
