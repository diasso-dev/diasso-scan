package scanner

import "testing"

func TestSkyvern(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"python", map[string]string{
			"requirements.txt": `skyvern==1.0.60
`,
			"task.py": `import os
from skyvern import Skyvern

skyvern = Skyvern(api_key=os.environ["SKYVERN_API_KEY"])

async def top_post():
    result = await skyvern.run_task(
        prompt="Get the title and points of the #1 post",
        url="https://news.ycombinator.com",
        wait_for_completion=True,
    )
    return result.output
`,
		}, TierCalled},
		{"typescript", map[string]string{
			"package.json": `{"dependencies":{"@skyvern/client":"^1.0.60"}}`,
			"task.ts": `import { Skyvern } from "@skyvern/client";

const skyvern = new Skyvern({ apiKey: process.env.SKYVERN_API_KEY! });

export async function topPost() {
  const result = await skyvern.runTask({
    prompt: "Get the title and points of the #1 post",
    url: "https://news.ycombinator.com",
    waitForCompletion: true,
  });
  return result.output;
}
`,
		}, TierCalled},
		{"direct API", map[string]string{
			"task.py": `import os
import requests

def start(prompt, url):
    r = requests.post(
        "https://api.skyvern.com/v1/run/tasks",
        headers={"x-api-key": os.environ["SKYVERN_API_KEY"]},
        json={"prompt": prompt, "url": url},
        timeout=60,
    )
    return r.json()["run_id"]
`,
		}, TierCalled},
		{"web app link", map[string]string{
			"links.py": `GET_A_KEY = "https://app.skyvern.com/settings/api-keys"
`,
		}, ""},
		{"docs link", map[string]string{
			"README.md": "See https://docs.skyvern.com/getting-started/quickstart for setup details.\n",
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"skyvern": tc.want})
		})
	}
}
