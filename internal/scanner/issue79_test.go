package scanner

import "testing"

// #79: SambaNova's own SDK is named sambanova on PyPI and npm. An app with that
// as its only AI dependency had no provider row.
func TestIssue79SambaNovaSDK(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"requirements.txt": "sambanova\n",
		"main.py": "import os\nfrom sambanova import SambaNova\n\nclient = SambaNova(api_key=os.environ.get(\"SAMBANOVA_API_KEY\"))\n" +
			"completion = client.chat.completions.create(\n    messages=[{\"role\": \"user\", \"content\": \"Write a couplet about fast chips.\"}],\n    model=\"gpt-oss-120b\",\n)\n",
	})
	wantTiers(t, inv, map[string]string{"sambanova": TierCalled})

	inv, _ = scanTree(t, map[string]string{
		"package.json": `{"dependencies": {"sambanova": "latest"}}`,
		"index.mjs": "import SambaNova from 'sambanova';\n\nconst client = new SambaNova({ apiKey: process.env['SAMBANOVA_API_KEY'] });\n" +
			"const completion = await client.chat.completions.create({\n  messages: [{ role: 'user', content: 'Write a couplet about fast chips.' }],\n  model: 'gpt-oss-120b',\n});\n",
	})
	wantTiers(t, inv, map[string]string{"sambanova": TierCalled})

	// The name in a dependency list, a comment or a key name is not a call.
	inv, _ = scanTree(t, map[string]string{
		"package.json": `{"dependencies": {"sambanova": "latest"}}`,
		".env.example": "SAMBANOVA_API_KEY=\n",
		"notes.py":     "# from sambanova import SambaNova\n",
	})
	notCalled(t, inv, "sambanova")
}
