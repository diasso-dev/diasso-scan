package scanner

import "testing"

func TestBrightData(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"python", map[string]string{
			"requirements.txt": "brightdata-sdk\n",
			"scrape.py": `import asyncio
from brightdata import BrightDataClient

async def main():
    async with BrightDataClient() as client:
        result = await client.scrape_url("https://example.com")
        print(result.data)

asyncio.run(main())
`,
		}, TierCalled},
		{"direct API", map[string]string{
			"a.py": `import requests
r = requests.post("https://api.brightdata.com/request", json={"zone": zone, "url": url}, headers=h)
`,
		}, TierCalled},
		{"website link", map[string]string{
			"a.py": `HOMEPAGE = "https://brightdata.com/"
`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"brightdata": tc.want})
		})
	}
}
