package scanner

import (
	"sort"
	"strings"
	"testing"
)

// Round 229: the address of a client is picked by a comparison (oblien/openship) or out of a table with a key that is
// itself a call (kolega-ai/kolega-code), and then handed to a class we don't know. Both gave "No AI vendor calls found".
func TestPickedAddressIsSent(t *testing.T) {
	for _, c := range []struct{ name, file, code, want string }{
		{"js choice, one line", "src/a.ts", "import { createGateway } from \"./sdk\";\nconst baseURL = provider === \"openai\" ? \"https://api.openai.com/v1\" : credential.baseUrl;\ncreateGateway({ baseURL });\n", "openai"},
		{"js choice, arms on their own lines", "src/a.ts", "import { createGateway } from \"./sdk\";\nconst baseURL =\n  provider === \"openai\"\n    ? \"https://api.openai.com/v1\"\n    : provider === \"anthropic\"\n      ? \"https://api.anthropic.com\"\n      // Groq\n      : provider === \"groq\"\n        ? \"https://api.groq.com/openai/v1\"\n        : credential.baseUrl;\ncreateGateway({ baseURL });\n", "anthropic groq openai"},
		{"js choice in an object", "src/a.ts", "import { createGateway } from \"./sdk\";\nexport const g = createGateway({ apiKey, baseURL: kind !== \"x\" ? \"https://api.openai.com/v1\" : \"https://api.groq.com/openai/v1\" });\n", "groq openai"},
		{"js choice kept in a name, then fetched", "src/a.ts", "const target = kind === \"a\" ? \"https://api.openai.com/v1/chat/completions\" : \"https://api.mistral.ai/v1/chat/completions\";\nconst r = await fetch(target, { method: \"POST\", body });\n", "mistral openai"},
		{"python choice", "app/a.py", "from .sdk import Gateway\nbase_url = \"https://api.openai.com/v1\" if kind == \"openai\" else \"https://api.groq.com/openai/v1\"\ng = Gateway(base_url=base_url)\n", "groq openai"},
		{"python choice in brackets", "app/a.py", "from .sdk import Gateway\nbase_url = (\n    \"https://api.openai.com/v1\"\n    if kind == \"openai\"\n    else \"https://api.groq.com/openai/v1\"\n)\ng = Gateway(base_url=base_url)\n", "groq openai"},
		{"php choice", "src/a.php", "<?php\n$baseUrl = $kind === 'openai' ? 'https://api.openai.com/v1' : 'https://api.groq.com/openai/v1';\n$g = new Gateway($baseUrl);\n", "groq openai"},
		{"python table, key made lower case", "app/a.py", "from .sdk import Gateway\n\ndef build(provider, key):\n    base_urls: Dict[str, str] = {\n        \"minimax\": \"https://api.minimax.io/anthropic\",\n        \"xai\": \"https://api.x.ai/v1\",\n    }\n    base_url = base_urls.get(provider.lower())\n    return Gateway(api_key=key, base_url=base_url)\n", "minimax xai"},
		{"python table, key and a default", "app/a.py", "from .sdk import Gateway\n\ndef build(provider, key):\n    urls = {\n        \"xai\": \"https://api.x.ai/v1\",\n    }\n    return Gateway(api_key=key, base_url=urls.get(str(provider).lower(), None))\n", "xai"},

		{"the address is what is compared", "src/a.ts", "const isOpenAI = baseURL === \"https://api.openai.com/v1\" ? 1 : 2;\n", ""},
		{"compared, with a base URL on the left", "src/a.ts", "const baseURLKind = url === \"https://api.openai.com/v1\" ? \"openai\" : \"other\";\n", ""},
		{"a link to the docs", "src/a.ts", "const docsUrl = kind === \"openai\" ? \"https://api.openai.com/docs/x\" : \"https://api.groq.com/docs/x\";\n", ""},
		{"a choice nobody sends", "src/a.ts", "const label = kind === \"openai\" ? \"https://api.openai.com/v1\" : \"https://api.groq.com/openai/v1\";\nshow(label);\n", ""},
		{"an argument of a print", "src/a.ts", "const baseURL = pick();\nconsole.log(kind === \"openai\" ? \"https://api.openai.com/v1\" : \"none\");\n", ""},
		{"no semicolons, the line above is another statement", "src/a.ts", "const baseURL = pick()\nshow(kind)\nconst label = kind === \"a\"\n  ? \"https://api.openai.com/v1\"\n  : \"none\"\n", ""},
		{"a switch label", "src/a.ts", "const baseURL = a ? b : c\nswitch (k) {\n  case \"a\":\n    \"https://api.openai.com/v1\"\n}\n", ""},
		{"a table only for show", "app/a.py", "names = {\n    \"xai\": \"https://api.x.ai/v1\",\n}\nprint(names.get(provider.lower()))\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.code})
			got := map[string]bool{}
			for _, f := range inv.Findings {
				if f.Kind == "endpoint" {
					got[f.Provider] = true
				}
			}
			var ids []string
			for id := range got {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			if s := strings.Join(ids, " "); s != c.want {
				t.Errorf("sent to %q, want %q", s, c.want)
			}
		})
	}
}
