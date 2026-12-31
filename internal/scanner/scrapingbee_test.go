package scanner

import "testing"

func TestScrapingBee(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"javascript", map[string]string{
			"package.json": `{"dependencies":{"scrapingbee":"^2.0.0"}}`,
			"search.js": `const { ScrapingBeeClient } = require("scrapingbee");
const bee = new ScrapingBeeClient(process.env.SCRAPINGBEE_API_KEY);
async function lookup(question) {
    return await bee.chatGPT({prompt: question, params: {search: true}});
}
`,
		}, TierCalled},
		{"python", map[string]string{
			"requirements.txt": "scrapingbee\n",
			"article.py": `import os
from scrapingbee import ScrapingBeeClient

bee = ScrapingBeeClient(api_key=os.environ["SCRAPINGBEE_API_KEY"])
page = bee.get("https://example.com", params={"ai_query": "Summarize this article"})
`,
		}, TierCalled},
		{"direct request", map[string]string{
			"fetch.py": `import requests
REGISTER_URL = "https://app.scrapingbee.com/account/register"
page = requests.get("https://app.scrapingbee.com/api/v1/", params=options)
`,
		}, TierCalled},
		{"sign-up link", map[string]string{
			"links.py": `REGISTER_URL = "https://app.scrapingbee.com/account/register"`,
		}, ""},
		{"dependency only", map[string]string{
			"requirements.txt": "scrapingbee\n",
		}, TierMentioned},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"scrapingbee": tc.want})
			if tc.want == "" && len(inv.Providers) != 0 {
				t.Fatalf("unexpected providers: %v", inv.Providers)
			}
		})
	}
}
