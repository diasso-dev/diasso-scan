package scanner

import (
	"strings"
	"testing"
)

// Round 187: Mistral hosted Z.ai's GLM 5.2 and retired it. Z.ai and other hosts serve GLM too, so the date is only for calls to Mistral.
func TestMistralGLMShutdown(t *testing.T) {
	sdk := "from mistralai import Mistral\nclient = Mistral(api_key=k)\n"
	openai := func(url string) string {
		return "from openai import OpenAI\nclient = OpenAI(base_url=\"" + url + "\", api_key=k)\n"
	}
	chat := func(model string) string {
		return "r = client.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	complete := func(model string) string { return "r = client.chat.complete(model=\"" + model + "\", messages=m)\n" }
	const gone = " on the Mistral API on 2026-10-31. Mistral names GLM 5.3 as the replacement."
	setDay(t, "2027-01-02")
	for _, c := range []struct{ name, src, want string }{ // want "": no shutdown reported
		{"sdk", sdk + complete("zai-glm-5-2"), "Mistral stopped serving zai-glm-5-2" + gone},
		{"short name", sdk + complete("glm-5-2"), "Mistral stopped serving glm-5-2" + gone},
		{"openai client", openai("https://api.mistral.ai/v1") + chat("zai-glm-5-2"), "Mistral stopped serving zai-glm-5-2" + gone},
		// Retired the day before the page was read. Only the date is known, nobody has seen a call fail.
		{"codestral", sdk + complete("codestral-2508"), "Mistral said it would stop serving codestral-2508 on the Mistral API on 2026-12-31, and that date has passed."},
		{"new one stays", sdk + complete("zai-glm-5-3"), ""},
		{"z.ai sdk", "from zai import ZaiClient\nclient = ZaiClient(api_key=k)\n" + chat("glm-5-2"), ""},
		{"z.ai address", openai("https://api.z.ai/api/paas/v4") + chat("glm-5-2"), ""},
		{"deepinfra", openai("https://api.deepinfra.com/v1/openai") + chat("zai-glm-5-2"), ""},
		{"z.ai call next to a mistral one", sdk + complete("mistral-small-2603") + "z = OpenAI(base_url=\"https://api.z.ai/api/paas/v4\")\nr = z.chat.completions.create(model=\"glm-5-2\", messages=m)\n", ""},
		{"only a name", "NAMES = [\"zai-glm-5-2\", \"glm-5-2\"]\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{"app/x.py": c.src})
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
	inv, _ := scanTree(t, map[string]string{"app/x.py": "NAMES = [\"zai-glm-5-2\"]\n"})
	if len(inv.Providers) != 0 {
		t.Errorf("a name alone names no vendor, got %+v", inv.Providers)
	}
}
