package scanner

import (
	"strings"
	"testing"
)

// Round 113: Together AI's own removal list (63 models go on January 4, most of them for images and video).
func TestTogetherShutdowns(t *testing.T) {
	const flux = "Together AI stops serving black-forest-labs/FLUX.2-pro on the serverless Together API on 2027-01-04."
	sdk := "from together import Together\nclient = Together()\n"
	openai := func(url string) string {
		return "from openai import OpenAI\nclient = OpenAI(base_url=\"" + url + "\", api_key=k)\n"
	}
	img := func(model string) string {
		return "r = client.images.generate(model=\"" + model + "\", prompt=p)\n"
	}
	chat := func(model string) string {
		return "r = client.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	setDay(t, "2027-01-01")
	for _, c := range []struct{ name, file, src, want string }{ // want "": no shutdown reported
		{"image", "app/x.py", sdk + img("black-forest-labs/FLUX.2-pro"), flux + " Source: https://docs.together.ai/docs/deprecations (read 2026-12-31)."},
		{"image, several lines", "app/x.py", sdk + "r = client.images.generate(\n    prompt=p,\n    model=\"black-forest-labs/FLUX.2-pro\",\n)\n", flux},
		{"image, node", "app/x.ts", "import Together from \"together-ai\";\nconst together = new Together();\nconst r = await together.images.create({ model: \"black-forest-labs/FLUX.2-pro\", prompt });\n", flux},
		{"image, openai client", "app/x.py", openai("https://api.together.xyz/v1") + img("black-forest-labs/FLUX.2-pro"), flux},
		{"another maker's id", "app/x.py", sdk + img("google/flash-image-2.5"), "Together AI stops serving google/flash-image-2.5 on"},
		{"openai's id, Together's date", "app/x.py", sdk + img("openai/gpt-image-2"), "Together AI stops serving openai/gpt-image-2 on the serverless Together API on 2027-01-04."},
		{"voice", "app/x.py", sdk + "r = client.audio.speech.create(model=\"cartesia/sonic-3\", input=t, voice=v)\n", "Together AI stops serving cartesia/sonic-3 on"},
		{"chat", "app/x.py", sdk + chat("Qwen/Qwen3.7-Max"), "Together AI stops serving Qwen/Qwen3.7-Max on"},
		{"litellm", "app/x.py", "import litellm\nr = litellm.completion(model=\"together_ai/Qwen/Qwen3.7-Max\", messages=m)\n", "Together AI stops serving together_ai/Qwen/Qwen3.7-Max on"},
		{"removed already", "app/x.py", sdk + chat("meta-llama/Llama-3.3-70B-Instruct-Turbo"), "Together AI stopped serving meta-llama/Llama-3.3-70B-Instruct-Turbo on the serverless Together API on 2026-10-22."},
		{"removed already, the spelling in use", "app/x.py", sdk + img("black-forest-labs/FLUX.1-schnell-Free"), "Together AI stopped serving black-forest-labs/FLUX.1-schnell-Free on the serverless Together API on 2025-12-23."},
		{"replacement", "app/x.py", sdk + chat("openai/gpt-oss-20b"), "on 2026-09-15. Together AI names Qwen/Qwen3.5-9B as the replacement."},
		{"back after a removal, going again", "app/x.py", sdk + img("stabilityai/stable-diffusion-xl-base-1.0"), "stops serving stabilityai/stable-diffusion-xl-base-1.0 on the serverless Together API on 2027-01-04."},
		{"model in a constant", "app/x.py", sdk + "IMG = \"black-forest-labs/FLUX.2-pro\"\n" + "r = client.images.generate(model=IMG, prompt=p)\n", flux},

		{"voice that stays", "app/x.py", sdk + "r = client.audio.speech.create(model=\"cartesia/sonic-2\", input=t, voice=v)\n", ""},
		{"chat that stays", "app/x.py", sdk + chat("Qwen/Qwen3.5-9B"), ""},
		{"same weights, other id", "app/x.py", sdk + chat("meta-llama/Llama-3.3-70B-Instruct"), ""},
		{"deepinfra", "app/x.py", openai("https://api.deepinfra.com/v1/openai") + img("black-forest-labs/FLUX.2-pro"), ""},
		{"groq", "app/x.py", "from groq import Groq\nclient = Groq()\n" + chat("openai/gpt-oss-20b"), ""},
		{"openrouter", "app/x.py", openai("https://openrouter.ai/api/v1") + chat("meta-llama/Llama-3.3-70B-Instruct-Turbo"), ""},
		{"replicate", "app/x.py", "import replicate\nr = replicate.run(\"black-forest-labs/FLUX.1-schnell\", input=i)\n", ""},
		{"local weights next to a Together chat", "app/x.py", sdk + chat("Qwen/Qwen3.5-9B") + "from sentence_transformers import SentenceTransformer\ne = SentenceTransformer(\"BAAI/bge-large-en-v1.5\")\n", ""},
		{"local diffusers next to a Together chat", "app/x.py", sdk + chat("Qwen/Qwen3.5-9B") + "from diffusers import DiffusionPipeline\np = DiffusionPipeline.from_pretrained(\"stabilityai/stable-diffusion-xl-base-1.0\")\n", ""},
		{"local weights, over lines", "app/x.py", sdk + chat("Qwen/Qwen3.5-9B") + "from transformers import AutoTokenizer\nt = AutoTokenizer.from_pretrained(\n    \"meta-llama/Llama-3.3-70B-Instruct-Turbo\",\n    use_fast=True,\n)\n", ""},
		{"local name in a constant", "app/x.py", sdk + chat("Qwen/Qwen3.5-9B") + "from sentence_transformers import SentenceTransformer\nE = \"BAAI/bge-large-en-v1.5\"\ne = SentenceTransformer(E)\n", ""},
		{"only a name", "app/x.py", "NAMES = [\"black-forest-labs/FLUX.2-pro\"]\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			var got []string
			for _, p := range inv.Providers {
				for _, s := range p.Shutdowns {
					got = append(got, s.Text)
				}
			}
			if all := strings.Join(got, "\n"); c.want == "" && all != "" || !strings.Contains(all, c.want) {
				t.Errorf("got %q, want %q: %+v", all, c.want, inv.Providers)
			}
		})
	}

	// The names that only Together's list knows say nothing about another vendor in the file.
	inv, _ := scanTree(t, map[string]string{"app/x.py": "from groq import Groq\nclient = Groq()\nr = client.chat.completions.create(model=pick(), messages=m)\nEMBED = \"BAAI/bge-large-en-v1.5\"\nIMG = \"black-forest-labs/FLUX.2-pro\"\n"})
	for _, f := range inv.Findings {
		if strings.Contains(f.Match, "bge-") || strings.Contains(f.Match, "FLUX") {
			t.Errorf("placed on %s: %+v", f.Provider, f)
		}
	}
}
