package scanner

import (
	"strings"
	"testing"
)

// StepFun's list of models that went. Two sites, two lists: the one for api.stepfun.com has six voice models more.
func TestStepFunShutdowns(t *testing.T) {
	const (
		page  = "Source: https://platform.stepfun.ai/docs/en/guides/model-migration (read 2027-01-02)."
		july  = "on the StepFun API on 2026-07-08. StepFun names step-1o-turbo-vision as the replacement. " + page
		image = "on the StepFun API on 2026-10-10. Its image APIs went the same day, so a new name is not enough. Source: https://platform.stepfun.ai/docs/en/announcements/image-model-retirement (read 2027-01-02)."
		cn    = "on the StepFun API on 2026-12-24, and that date has passed. StepFun names stepaudio-3-tts as the replacement. This is from its page for api.stepfun.com. The page for api.stepfun.ai doesn't name it. Source: https://platform.stepfun.com/docs/zh/guides/models/deprecations (read 2027-01-02)."
	)
	openai := func(url, model string) string {
		return "from openai import OpenAI\nclient = OpenAI(base_url=\"" + url + "\", api_key=k)\nr = client.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	const ai, com = "https://api.stepfun.ai/v1", "https://api.stepfun.com/v1"
	for _, c := range []struct{ name, file, src, want string }{ // want "": no shutdown reported
		{"8k", "app/x.py", openai(com, "step-1-8k"), "StepFun stopped serving step-1-8k " + july},
		{"mini", "app/x.py", openai(ai, "step-2-mini"), "StepFun stopped serving step-2-mini " + july},
		{"vision", "app/x.py", openai(ai, "step-1o-vision-32k"), july},
		{"a name like a step in a form", "app/x.py", openai(ai, "step-3"), "StepFun stopped serving step-3 on the StepFun API on 2026-07-08. StepFun names step-3.7-flash as the replacement. " + page},
		{"plan", "app/x.py", openai("https://api.stepfun.ai/step_plan/v1", "step-2-16k"), july},
		{"image", "app/x.py", "import requests\nr = requests.post(\"https://api.stepfun.com/v1/images/generations\", headers=h, json={\"model\": \"step-2x-large\", \"prompt\": p})\n", "StepFun stopped serving step-2x-large " + image},
		{"image, the replacement went too", "app/x.py", "import requests\nr = requests.post(\"https://api.stepfun.com/v1/images/generations\", headers=h, json={\"model\": \"step-1x-medium\", \"prompt\": p})\n", "StepFun stopped serving step-1x-medium on the StepFun API on 2026-07-08. Its image APIs went on 2026-10-10, so a new name is not enough. " + page},
		{"voice", "app/x.py", "import requests\nr = requests.post(\"https://api.stepfun.com/v1/audio/speech\", headers=h, json={\"model\": \"step-tts-2\", \"input\": p, \"voice\": v})\n", "StepFun said it would stop serving step-tts-2 " + cn},
		{"realtime", "app/x.py", openai(ai, "stepaudio-2.5-realtime"), "StepFun said it would stop serving stepaudio-2.5-realtime on the StepFun API on 2026-12-24, and that date has passed. StepFun names stepaudio-3-realtime as the replacement. " + page},
		{"preview", "app/x.py", openai(ai, "stepaudio-3-chat-preview"), "StepFun said it would stop serving stepaudio-3-chat-preview on the StepFun API on 2026-12-31, and that date has passed. StepFun names stepaudio-3-chat as the replacement. " + page},
		{"fetch", "app/x.ts", "const r = await fetch(\"https://api.stepfun.ai/v1/chat/completions\", { method: \"POST\", headers, body: JSON.stringify({ model: \"step-1-32k\", messages }) });\n", july},

		{"current", "app/x.py", openai(ai, "step-5"), ""},
		{"current flash", "app/x.py", openai(ai, "step-3.7-flash"), ""},
		{"openrouter", "app/x.py", openai("https://openrouter.ai/api/v1", "stepfun/step-3.5-flash"), ""},
		{"own server", "app/x.py", openai("http://localhost:8080/v1", "step-3"), ""},
		{"a form with steps", "app/x.tsx", "const r = await fetch(\"https://api.stepfun.ai/v1/chat/completions\", { method: \"POST\", headers, body: JSON.stringify({ model: \"step-5\", messages }) });\nexport const Steps = () => <ol><li id=\"step-3\" key=\"step-3\" /></ol>;\nconst next = { \"step-2\": \"step-3\" };\n", ""},
		{"only a name", "app/x.py", "NAMES = [\"step-1-8k\", \"step-2x-large\", \"step-tts-2\"]\nmodel = \"step-3\"\n", ""},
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
	if got := EndDate("step-3"); !strings.Contains(got, "2026-07-08") {
		t.Error(got)
	}
}

// The model names show up in the report, also the ones without a last day.
func TestStepFunNames(t *testing.T) {
	for _, m := range []string{"step-5", "step-5-preview", "step-3.7-flash", "step-3.5-flash-2603", "step-1o-turbo-vision", "stepaudio-3-tts", "stepaudio-2.5-asr-stream", "stepaudio-3-asr-max", "step-audio-r1.5", "step-asr-1.1", "step-tts-vivid", "step-router-v1", "step-image-edit-2"} {
		inv, _ := scanTree(t, map[string]string{"app/x.py": "import requests\nr = requests.post(\"https://api.stepfun.ai/v1/chat/completions\", headers=h, json={\"model\": \"" + m + "\", \"messages\": ms})\n"})
		found := false
		for _, p := range inv.Providers {
			found = found || p.ID == "stepfun" && contains(p.Models, m)
		}
		if !found {
			t.Errorf("%s: %+v", m, inv.Providers)
		}
	}
}
