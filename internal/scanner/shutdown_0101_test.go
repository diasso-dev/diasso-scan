package scanner

import (
	"strings"
	"testing"
)

// Round 211: last days DeepSeek, xAI, Perplexity and ElevenLabs wrote on their own pages.
func TestMoreVendorShutdowns(t *testing.T) {
	openai := func(url, model string) string {
		return "from openai import OpenAI\nclient = OpenAI(base_url=\"" + url + "\", api_key=k)\nr = client.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	eleven := "from elevenlabs.client import ElevenLabs\nclient = ElevenLabs(api_key=k)\n"
	const (
		ds   = "https://api.deepseek.com"
		xai  = "https://api.x.ai/v1"
		pplx = "https://api.perplexity.ai"
		chat = "DeepSeek said it would stop serving deepseek-chat on the DeepSeek API on 2026-07-24, and that date has passed. Source: https://api-docs.deepseek.com/updates (read 2027-01-01)."
	)
	setDay(t, "2027-01-01")
	for _, c := range []struct{ name, file, src, want string }{ // want "": no shutdown reported
		{"deepseek-chat", "app/x.py", openai(ds, "deepseek-chat"), chat},
		{"deepseek-chat, old address", "app/x.py", openai(ds+"/v1", "deepseek-chat"), chat},
		{"deepseek-reasoner", "app/x.py", openai(ds, "deepseek-reasoner"), "stop serving deepseek-reasoner on the DeepSeek API on 2026-07-24"},
		{"deepseek, langchain", "app/x.py", "from langchain_deepseek import ChatDeepSeek\nllm = ChatDeepSeek(model=\"deepseek-chat\")\nllm.invoke(q)\n", chat},
		{"deepseek, ai sdk", "app/x.ts", "import { deepseek } from \"@ai-sdk/deepseek\";\nimport { generateText } from \"ai\";\nconst r = await generateText({ model: deepseek(\"deepseek-chat\"), prompt });\n", chat},
		{"deepseek, litellm", "app/x.py", "import litellm\nr = litellm.completion(model=\"deepseek/deepseek-chat\", messages=m)\n", "stop serving deepseek/deepseek-chat on the DeepSeek API on 2026-07-24"},
		{"deepseek v4 flash", "app/x.py", openai(ds, "deepseek-v4-flash"), "From 2026-09-10, DeepSeek answers calls to deepseek-v4-flash on the DeepSeek API with deepseek-flash."},
		{"deepseek, current", "app/x.py", openai(ds, "deepseek-flash"), ""},
		{"deepseek, current pro", "app/x.py", openai(ds, "deepseek-v4-pro"), ""},
		{"deepseek on openrouter", "app/x.py", openai("https://openrouter.ai/api/v1", "deepseek/deepseek-chat"), ""},

		{"grok 3", "app/x.py", openai(xai, "grok-3"), "From 2026-05-15, xAI answers calls to grok-3 on the xAI API with grok-4.3. Source: https://docs.x.ai/developers/migration/may-15-retirement"},
		{"grok 4.1 fast", "app/x.py", openai(xai, "grok-4-1-fast-reasoning"), "answers calls to grok-4-1-fast-reasoning on the xAI API with grok-4.3."},
		{"grok code, its replacement is gone too", "app/x.py", openai(xai, "grok-code-fast-1"), "xAI stopped serving grok-code-fast-1 on the xAI API on 2026-05-15. Source: https://docs.x.ai/developers/migration/may-15-retirement"},
		{"grok build", "app/x.py", openai(xai, "grok-build-0.1"), "xAI stopped serving grok-build-0.1 on the xAI API on 2026-11-19. Source: https://docs.x.ai/developers/release-notes"},
		{"grok, current", "app/x.py", openai(xai, "grok-4.7"), ""},
		{"grok, not on the list", "app/x.py", openai(xai, "grok-3-mini"), ""},
		{"grok on openrouter", "app/x.py", openai("https://openrouter.ai/api/v1", "x-ai/grok-3"), ""},

		{"sonar reasoning", "app/x.py", openai(pplx, "sonar-reasoning"), "Perplexity stopped serving sonar-reasoning on the Perplexity API on 2025-12-15. Perplexity names sonar-reasoning-pro as the replacement."},
		{"old sonar", "app/x.py", openai(pplx, "llama-3.1-sonar-small-128k-online"), "on 2025-02-22. Perplexity names sonar or sonar-pro as the replacement."},
		{"decider flash", "app/x.py", openai(pplx, "pplx-decider-flash-v1.2"), "Perplexity stopped serving pplx-decider-flash-v1.2 on the Perplexity API on 2026-12-28. Perplexity names pplx-decider-flash-v1.3 as the replacement."},
		{"decider, still there", "app/x.py", openai(pplx, "pplx-decider-v1.2"), ""},
		{"sonar, current", "app/x.py", openai(pplx, "sonar-pro"), ""},

		{"music", "app/x.py", eleven + "a = client.music.compose(prompt=p, model_id=\"music_v1\")\n", "ElevenLabs stops serving music_v1 on the ElevenLabs API on 2027-01-31. ElevenLabs names music_v2_5 as the replacement."},
		{"sound effects", "app/x.py", eleven + "a = client.text_to_sound_effects.convert(text=p, model_id=\"eleven_text_to_sound_v2\")\n", "on 2027-03-01. ElevenLabs names eleven_text_to_sound_v3"},
		{"music, rest", "app/x.ts", "const r = await fetch(\"https://api.elevenlabs.io/v1/music\", { method: \"POST\", headers, body: JSON.stringify({ prompt, model_id: \"music_v1\" }) });\n", "music_v1 on the ElevenLabs API on 2027-01-31"},
		{"elevenlabs, current", "app/x.py", eleven + "a = client.music.compose(prompt=p, model_id=\"music_v2_5\")\n", ""},
		{"scribe, answered by v3, v2 suggested", "app/x.py", eleven + "a = client.speech_to_text.convert(file=f, model_id=\"scribe_v1\")\n", "From 2026-11-30, ElevenLabs answers calls to scribe_v1 on the ElevenLabs API with scribe_v3. Its models page suggests scribe_v2 instead of the old one. Source: https://elevenlabs.io/docs/changelog"},
		{"scribe, experimental", "app/x.py", eleven + "a = client.speech_to_text.convert(file=f, model_id=\"scribe_v1_experimental\")\n", "answers calls to scribe_v1_experimental on the ElevenLabs API with scribe_v3."},
		{"scribe, current", "app/x.py", eleven + "a = client.speech_to_text.convert(file=f, model_id=\"scribe_v2\")\n", ""},
		{"music_v1 without elevenlabs", "app/x.py", "TABLE = \"music_v1\"\n" + openai(ds, "deepseek-flash"), ""},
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

// MoneyPrinterTurbo has LiteLLM, and a file for each reseller with its own address. The reseller's model is not the maker's.
func TestResellerDefaultIsNotLiteLLM(t *testing.T) {
	lite := "import litellm\n\ndef ask(model, m):\n    return litellm.completion(model=model, messages=m)\n"
	spec := func(model, url string) string {
		return "from app.spec import Spec\n\nPROVIDER = Spec(\n    \"x\",\n    default_model=\"" + model + "\",\n    default_base_url=\"" + url + "\",\n)\n"
	}
	setDay(t, "2027-01-01")
	for _, c := range []struct{ name, src, want string }{
		{"reseller we don't know", spec("deepseek/deepseek-v4-flash", "https://api.martllm.com/v1"), ""},
		{"reseller, openai model", spec("openai/gpt-4.1-mini", "https://api.martllm.com/v1"), ""},
		{"openrouter", spec("deepseek/deepseek-v4-flash", "https://openrouter.ai/api/v1"), ""},
		{"the vendor's own address", spec("deepseek/deepseek-v4-flash", "https://api.deepseek.com"), "From 2026-09-10, DeepSeek answers"},
		{"no address", "DEFAULT_MODEL = \"deepseek/deepseek-v4-flash\"\n", "From 2026-09-10, DeepSeek answers"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{"app/ask.py": lite, "app/defs/x.py": c.src})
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
