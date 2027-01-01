package scanner

import (
	"strings"
	"testing"
)

// Round 199: Fireworks gives its last days only in its changelog, and only for serverless. A call to a dedicated
// deployment has the deployment's name in it ("model#deployment"), so a plain id is serverless.
func TestFireworksShutdowns(t *testing.T) {
	const (
		gpt = "Fireworks AI stopped serving accounts/fireworks/models/gpt-oss-120b on the serverless Fireworks API on 2026-11-20. " +
			"This is only for serverless: dedicated deployments keep working. Source: https://docs.fireworks.ai/updates/changelog (read 2027-01-01)."
		kimi = "Fireworks AI took accounts/fireworks/models/kimi-k2p5 off the serverless Fireworks API, in a note of 2026-06-26."
	)
	client := "from openai import OpenAI\nclient = OpenAI(base_url=\"https://api.fireworks.ai/inference/v1\", api_key=k)\n"
	chat := func(model string) string {
		return "r = client.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	lite := func(model string) string {
		return "import litellm\nr = litellm.completion(model=\"" + model + "\", messages=m)\n"
	}
	const fw = "accounts/fireworks/models/"
	setDay(t, "2027-01-01")
	for _, c := range []struct{ name, file, src, want string }{ // want "": no shutdown reported
		{"openai client", "app/x.py", client + chat(fw+"gpt-oss-120b"), gpt},
		{"no day, only a note", "app/x.py", client + chat(fw+"kimi-k2p5"), kimi},
		{"replacement", "app/x.py", client + chat(fw+"deepseek-v4-pro-0813"), "on 2026-09-25. Fireworks AI names deepseek-v4p1-flash as the replacement."},
		{"llama", "app/x.py", client + chat(fw+"llama-v3p3-70b-instruct"), "on 2026-05-14. This is only"},
		{"ai sdk", "app/x.ts", "import { fireworks } from \"@ai-sdk/fireworks\";\nimport { generateText } from \"ai\";\nconst r = await generateText({ model: fireworks(\"" + fw + "gpt-oss-120b\"), prompt });\n", gpt},
		{"langchain", "app/x.py", "from langchain_fireworks import ChatFireworks\nllm = ChatFireworks(model=\"" + fw + "gpt-oss-120b\")\nllm.invoke(q)\n", gpt},
		{"litellm, long", "app/x.py", lite("fireworks_ai/" + fw + "deepseek-v3p1"), "stopped serving fireworks_ai/" + fw + "deepseek-v3p1 on the serverless Fireworks API on 2026-05-14."},
		{"litellm, short", "app/x.py", lite("fireworks_ai/glm-4p7"), "stopped serving fireworks_ai/glm-4p7 on"},

		{"stays", "app/x.py", client + chat(fw+"glm-5p3"), ""},
		{"stayed after all", "app/x.py", client + chat(fw+"nemotron-3-ultra-nvfp4"), ""},
		{"near miss", "app/x.py", client + chat(fw+"kimi-k2p6-acme"), ""},
		{"own deployment", "app/x.py", client + chat(fw+"gpt-oss-120b#accounts/acme/deployments/a1b2"), ""},
		{"own model, same name", "app/x.py", client + chat("accounts/acme/models/gpt-oss-120b"), ""},
		{"bare name, not an id of theirs", "app/x.py", client + chat("deepseek-v4-flash"), ""}, // Hindsight has both
		{"same weights on groq", "app/x.py", "from groq import Groq\nclient = Groq()\n" + chat("openai/gpt-oss-120b"), ""},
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
}
