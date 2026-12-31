package scanner

import "testing"

func TestLandingAI(t *testing.T) {
	for _, tc := range []struct {
		name, file, source, want string
	}{
		{"Python SDK", "parse.py", `from pathlib import Path
from landingai_ade import LandingAIADE
client = LandingAIADE()
parsed = client.v2.parse(document=Path("invoice.pdf"))`, TierCalled},
		{"TypeScript SDK", "parse.ts", `import LandingAIADE from "landingai-ade";
const client = new LandingAIADE();
await client.v2.parse({document_url: "https://example.com/invoice.pdf"});`, TierCalled},
		{"Python dependency", "requirements.txt", "landingai-ade\n", TierMentioned},
		{"Node dependency", "package.json", `{"dependencies":{"landingai-ade":"^2.14.1"}}`, TierMentioned},
		{"docs", "links.py", `DOCS = "https://docs.landing.ai/"`, ""},
		{"unrelated host", "other.py", `requests.post("https://api.ade.landing.ai.example.org/v2/parse")`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{tc.file: tc.source})
			wantTiers(t, inv, map[string]string{"landingai": tc.want})
		})
	}

	for _, endpoint := range []string{
		"api.va.landing.ai/v1/ade/parse",
		"api.va.eu-west-1.landing.ai/v1/ade/parse",
		"api.ade.landing.ai/v2/parse",
		"api.ade.eu-west-1.landing.ai/v2/parse",
	} {
		t.Run(endpoint, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{
				"parse.py": "import requests\nrequests.post(\"https://" + endpoint + "\", files=files)",
			})
			wantTiers(t, inv, map[string]string{"landingai": TierCalled})
		})
	}
}
