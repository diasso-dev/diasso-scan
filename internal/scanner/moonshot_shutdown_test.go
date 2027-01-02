package scanner

import (
	"strings"
	"testing"
)

// Moonshot's changelog gives the month its models went, its pricing page the end of December for the last three. Other hosts
// still run the open weights, so only a call to Moonshot itself counts.
func TestMoonshotShutdowns(t *testing.T) {
	const (
		page = "Source: https://platform.kimi.ai/docs/platform-changelog (read 2027-01-02)."
		temp = " It returns an error for any temperature but 1.0. "
		k3   = "on the Moonshot API in August 2026. Moonshot AI names kimi-k3 as the replacement." + temp + page
		may  = "on the Moonshot API in May 2026. Moonshot AI names kimi-k3 as the replacement." + temp + page
		dec  = "on the Moonshot API by the end of December 2026, and that has passed. Moonshot AI names kimi-k3.1-pro as the replacement." + temp + "Source: https://platform.kimi.ai/docs/pricing/chat (read 2027-01-02)."
	)
	openai := func(url, model string) string {
		return "from openai import OpenAI\nclient = OpenAI(base_url=\"" + url + "\", api_key=k)\nr = client.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	const ai, cn = "https://api.moonshot.ai/v1", "https://api.moonshot.cn/v1"
	for _, c := range []struct{ name, file, src, want string }{ // want "": no shutdown reported
		{"v1", "app/x.py", openai(cn, "moonshot-v1-8k"), "Moonshot AI stopped serving moonshot-v1-8k " + k3},
		{"v1 auto", "app/x.py", openai(ai, "moonshot-v1-auto"), "Moonshot AI stopped serving moonshot-v1-auto " + k3},
		{"v1 vision", "app/x.py", openai(ai, "moonshot-v1-32k-vision-preview"), k3},
		{"k2.5", "app/x.py", openai(ai, "kimi-k2.5"), "Moonshot AI stopped serving kimi-k2.5 " + k3},
		{"k2 preview", "app/x.py", openai(ai, "kimi-k2-0905-preview"), may},
		{"k2 thinking", "app/x.py", openai(ai, "kimi-k2-thinking-turbo"), may},
		{"latest", "app/x.py", openai(ai, "kimi-latest"), "Moonshot AI stopped serving kimi-latest on the Moonshot API in January 2026. " + page},
		{"thinking preview", "app/x.py", openai(ai, "kimi-thinking-preview"), "in November 2025. " + page},
		{"k2.6", "app/x.py", openai(ai, "kimi-k2.6"), "Moonshot AI said it would stop serving kimi-k2.6 " + dec},
		{"k2.7 code", "app/x.py", openai(cn, "kimi-k2.7-code-highspeed"), dec},
		{"fetch", "app/x.ts", "const r = await fetch(\"https://api.moonshot.cn/v1/chat/completions\", { method: \"POST\", headers, body: JSON.stringify({ model: \"moonshot-v1-32k\", messages }) });\n", k3},
		{"ai sdk", "app/x.ts", "import { moonshotai } from \"@ai-sdk/moonshotai\";\nimport { generateText } from \"ai\";\nconst r = await generateText({ model: moonshotai(\"kimi-k2.5\"), prompt });\n", k3},

		{"current", "app/x.py", openai(ai, "kimi-k3"), ""},
		{"openrouter", "app/x.py", openai("https://openrouter.ai/api/v1", "moonshotai/kimi-k2.5"), ""},
		{"alibaba", "app/x.py", openai("https://dashscope.aliyuncs.com/compatible-mode/v1", "kimi-k2.7-code"), ""},
		{"own server", "app/x.py", openai("http://localhost:8080/v1", "kimi-k2.6"), ""},
		{"only a name", "app/x.py", "NAMES = [\"moonshot-v1-8k\", \"kimi-latest\", \"kimi-k2.5\"]\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			setDay(t, "2027-01-02")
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
	setDay(t, "2027-01-02")
	if got := EndDate("kimi-k2.6"); !strings.Contains(got, dec) {
		t.Error(got)
	}
}
