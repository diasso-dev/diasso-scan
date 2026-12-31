package scanner

import "testing"

func TestExtend(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"node", map[string]string{
			"package.json": `{"dependencies":{"extend-ai":"^2.6.0"}}`,
			"parse.ts": `import { ExtendClient } from "extend-ai";

const client = new ExtendClient();

const result = await client.parse({ file: { url: "https://example.com/invoice.pdf" } });

for (const chunk of result.output.chunks) {
  console.log(chunk.content);
}
`,
		}, TierCalled},
		{"python", map[string]string{
			"requirements.txt": "extend-ai\n",
			"parse.py": `from extend_ai import Extend

client = Extend()

result = client.parse(file={"url": "https://example.com/invoice.pdf"})

for chunk in result.output.chunks:
    print(chunk.content)
`,
		}, TierCalled},
		{"direct API", map[string]string{
			"a.py": `import requests
r = requests.post("https://api.extend.ai/parse", json={"file": {"url": url}}, headers=h)
`,
		}, TierCalled},
		{"direct API in the EU", map[string]string{
			"a.py": `import requests
r = requests.post("https://api.eu1.extend.ai/parse", json={"file": {"url": url}}, headers=h)
`,
		}, TierCalled},
		{"direct API, second US region", map[string]string{
			"a.py": `import requests
r = requests.post("https://api.us2.extend.app/parse", json={"file": {"url": url}}, headers=h)
`,
		}, TierCalled},
		{"docs link", map[string]string{
			"a.py": `DOCS = "https://docs.extend.ai/"
`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"extend": tc.want})
		})
	}
}
