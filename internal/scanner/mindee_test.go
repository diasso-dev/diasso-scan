package scanner

import "testing"

// Mindee reads documents and returns the fields it found, so the file leaves the
// machine. Reported in #182: the Node SDK named the package and the key and still
// produced no row.
func TestMindeeDetection(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"node", map[string]string{
			"package.json": `{"dependencies":{"mindee":"^5.13.0"}}`,
			"read.ts": "import * as mindee from \"mindee\";\n" +
				"const mindeeClient = new mindee.Client({ apiKey: process.env.MINDEE_V2_API_KEY });\n" +
				"const inputSource = new mindee.PathInput({ inputPath: filePath });\n" +
				"const response = await mindeeClient.enqueueAndGetResult(mindee.product.Extraction, inputSource, { modelId });\n",
		}, TierCalled},
		{"python", map[string]string{
			"requirements.txt": "mindee\n",
			"app.py":           "from mindee import Client, PathInput, product\nclient = Client(api_key=os.environ['MINDEE_API_KEY'])\nresult = client.parse(product.Extraction, PathInput('./invoice.pdf'))\n",
		}, TierCalled},
		{"direct API v2", map[string]string{
			"app.ts": "const r = await fetch('https://api-v2.mindee.net/v2/products/extraction/enqueue', {method: 'POST'});\n",
		}, TierCalled},
		{"direct API v1", map[string]string{
			"app.py": "import requests\nr = requests.post('https://api.mindee.net/v1/products/mindee/invoices/v4/predict', headers=h, files=f)\n",
		}, TierCalled},
		{"a docs link only", map[string]string{
			"README.md": "See https://api-v2.mindee.net/v2/products/extraction for the endpoint.\n",
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			got := tierOf(inv, "mindee")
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
