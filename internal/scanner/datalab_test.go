package scanner

import "testing"

func TestDatalab(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"python", map[string]string{
			"requirements.txt": "datalab-python-sdk==0.19.1\n",
			"convert.py": `from datalab_sdk import DatalabClient

def convert_pdf(path: str):
    client = DatalabClient()
    result = client.convert(path)
    return result.markdown
`,
		}, TierCalled},
		{"async python", map[string]string{
			"requirements.txt": "datalab-python-sdk==0.19.1\n",
			"convert.py": `from datalab_sdk import AsyncDatalabClient

async def convert_pdf(path: str):
    async with AsyncDatalabClient() as client:
        result = await client.convert(path)
        return result.markdown
`,
		}, TierCalled},
		{"direct API", map[string]string{
			"convert.py": `import os
import requests

def convert_pdf(path: str):
    headers = {"X-Api-Key": os.environ["DATALAB_API_KEY"]}
    with open(path, "rb") as f:
        res = requests.post("https://www.datalab.to/api/v1/convert", headers=headers, files={"file": f})
    return res.json()
`,
		}, TierCalled},
		{"sign-up link", map[string]string{
			"links.py": `SIGN_UP = "https://www.datalab.to/auth/sign_up"
`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"datalab": tc.want})
		})
	}
}
