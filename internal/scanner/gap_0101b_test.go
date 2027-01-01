package scanner

import (
	"strings"
	"testing"
)

// Round 193: the model stands in another file than the client (BlinkShot keeps it in a constant, EasyEdit in the default of
// its request schema). It is the host's when the product has no other place that serves models.
func TestModelInAnotherFileThanItsHost(t *testing.T) {
	const (
		together = "import Together from \"together-ai\";\nimport { buildRequest } from \"./request\";\nconst client = new Together();\nexport const draw = (p) => client.images.generate(buildRequest(p));\n"
		constant = "export const IMAGE_MODEL =\n  \"Rundiffusion/Juggernaut-Lightning-Flux\" as const;\nexport const buildRequest = (prompt) => ({ prompt, model: IMAGE_MODEL });\n"
		groq     = "from groq import Groq\nfrom app.config import MODEL\nclient = Groq()\nr = client.chat.completions.create(model=MODEL, messages=m)\n"
	)
	setDay(t, "2027-01-01")
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string // "vendor model", "": the model is nobody's
		id    string
	}{
		{"constant", map[string]string{"lib/client.ts": together, "lib/request.ts": constant}, "together", "Rundiffusion/Juggernaut-Lightning-Flux"},
		{"schema default", map[string]string{"lib/client.ts": together, "app/actions.ts": "import { z } from \"zod\";\nconst schema = z.object({\n  model: z.enum(MODELS).default(\"black-forest-labs/FLUX.2-flex\"),\n});\n"}, "together", "black-forest-labs/FLUX.2-flex"},
		{"groq, python", map[string]string{"app/llm.py": groq, "app/config.py": "MODEL = \"llama-3.3-70b-versatile\"\n"}, "groq", "llama-3.3-70b-versatile"},
		{"openai package pointed at the host", map[string]string{"package.json": `{"dependencies": {"openai": "^6.0.0"}}`, "lib/client.ts": "import OpenAI from \"openai\";\nconst client = new OpenAI({ baseURL: \"https://api.together.xyz/v1\", apiKey: process.env.TOGETHER_API_KEY });\nexport const draw = (b) => client.images.generate(b);\n", "lib/request.ts": constant}, "together", "Rundiffusion/Juggernaut-Lightning-Flux"},

		{"a second host in the product", map[string]string{"lib/client.ts": together, "lib/other.ts": "import Replicate from \"replicate\";\nconst replicate = new Replicate();\nexport const run = (m, i) => replicate.run(m, { input: i });\n", "lib/request.ts": constant}, "", "Rundiffusion/Juggernaut-Lightning-Flux"},
		{"a second host, only its key", map[string]string{"lib/client.ts": together, ".env.example": "REPLICATE_API_TOKEN=\n", "lib/request.ts": constant}, "", "Rundiffusion/Juggernaut-Lightning-Flux"},
		{"host only in a script", map[string]string{"scripts/client.ts": together, "lib/request.ts": constant}, "", "Rundiffusion/Juggernaut-Lightning-Flux"},
		{"host only as a dependency", map[string]string{"package.json": `{"dependencies": {"together-ai": "^0.9.0"}}`, "lib/request.ts": constant}, "", "Rundiffusion/Juggernaut-Lightning-Flux"},
		{"price table", map[string]string{"lib/client.ts": together, "lib/costs.ts": "export const COSTS = {\n  \"black-forest-labs/FLUX.2-flex\": 0.03,\n};\n"}, "", "black-forest-labs/FLUX.2-flex"},
		{"comment", map[string]string{"lib/client.ts": together, "lib/note.ts": "// was \"black-forest-labs/FLUX.2-flex\"\nexport const a = 1;\n"}, "", "black-forest-labs/FLUX.2-flex"},
		{"test file", map[string]string{"lib/client.ts": together, "lib/request.test.ts": constant}, "", "Rundiffusion/Juggernaut-Lightning-Flux"},
		{"embeddings on this machine", map[string]string{"app/llm.py": "from together import Together\nclient = Together()\nr = client.chat.completions.create(model=pick(), messages=m)\n", "app/embed.py": "from fastembed import TextEmbedding\ne = TextEmbedding(model_name=\"BAAI/bge-large-en-v1.5\")\n"}, "", "BAAI/bge-large-en-v1.5"},
		{"another host's list", map[string]string{"app/llm.py": groq, "app/config.py": "IMG = \"black-forest-labs/FLUX.2-flex\"\n"}, "", "black-forest-labs/FLUX.2-flex"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			var got, dates []string
			for _, p := range inv.Providers {
				if contains(p.Models, c.id) {
					got = append(got, p.ID)
				}
				for _, s := range p.Shutdowns {
					dates = append(dates, s.Models...)
				}
			}
			if strings.Join(got, ",") != c.want || contains(dates, c.id) != (c.want != "") {
				t.Errorf("model on %q, dates %q, want %q", got, dates, c.want)
			}
		})
	}
}
