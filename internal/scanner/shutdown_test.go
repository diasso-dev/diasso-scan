package scanner

import (
	"strings"
	"testing"
	"time"
)

func TestModelShutdowns(t *testing.T) {
	py := func(model string) string {
		return "from openai import OpenAI\nc = OpenAI()\nr = c.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	claude := func(model string) string {
		return "import anthropic\nc = anthropic.Anthropic()\nr = c.messages.create(model=\"" + model + "\", max_tokens=9, messages=m)\n"
	}
	gemini := func(client, model string) string {
		return "from google import genai\nc = genai.Client(" + client + ")\nr = c.models.generate_content(model=\"" + model + "\", contents=m)\n"
	}
	mistral := func(model string) string {
		return "from mistralai import Mistral\nc = Mistral(api_key=k)\nr = c.chat.complete(model=\"" + model + "\", messages=m)\n"
	}
	const before, after = "2027-01-01", "2027-03-01"
	for _, c := range []struct{ name, src, day, want string }{ // want "": no shutdown reported
		{"openai", py("gpt-4o"), before, "OpenAI stops serving gpt-4o on the OpenAI API on 2027-01-14. OpenAI names gpt-6-luna as the replacement. Source: https://developers.openai.com/api/docs/deprecations"},
		{"on the day", py("gpt-4o"), "2027-01-14", "OpenAI stops serving gpt-4o on the OpenAI API on 2027-01-14."},
		{"after the date", py("gpt-4o"), after, "OpenAI said it would stop serving gpt-4o on the OpenAI API on 2027-01-14, and that date has passed. OpenAI names gpt-6-luna"},
		{"dated id", py("gpt-4o-2024-08-06"), before, "OpenAI stops serving gpt-4o-2024-08-06 on"},
		{"already stopped", py("gpt-4-0613"), before, "OpenAI stopped serving gpt-4-0613 on the OpenAI API on 2026-10-23."},
		{"past its date, not known to be off", py("gpt-5-mini"), before, "OpenAI said it would stop serving gpt-5-mini on the OpenAI API on 2026-12-11, and that date has passed."},
		{"replacement is stopped too", py("o1-mini"), before, "OpenAI stopped serving o1-mini on the OpenAI API on 2025-10-27. Source:"},
		{"near miss", py("gpt-4o-2024-08-07"), before, ""},
		{"near miss 2", py("gpt-4.1-mini-long-context"), before, ""},
		{"current model", py("gpt-6-luna"), before, ""},
		{"azure", "from openai import AzureOpenAI\nc = AzureOpenAI(azure_endpoint=\"https://x.openai.azure.com\")\nr = c.chat.completions.create(model=\"gpt-4o\", messages=m)\n", before, "Microsoft stops serving gpt-4o on the Azure OpenAI and Foundry API on 2027-04-14."},
		{"openrouter", "from openai import OpenAI\nc = OpenAI(base_url=\"https://openrouter.ai/api/v1\")\nr = c.chat.completions.create(model=\"openai/gpt-4o\", messages=m)\n", before, ""},
		{"bedrock", "import boto3\nb = boto3.client(\"bedrock-runtime\")\nr = b.converse(modelId=\"us.anthropic.claude-opus-4-5-20251101-v1:0\", messages=m)\n", before, "Amazon stops serving us.anthropic.claude-opus-4-5-20251101-v1:0 on the Amazon Bedrock API on 2027-05-23."},
		{"litellm to openai", "import litellm\nr = litellm.completion(model=\"openai/gpt-4o\", messages=m)\n", before, "OpenAI stops serving openai/gpt-4o on the OpenAI API"},
		{"litellm to azure", "import litellm\nr = litellm.completion(model=\"azure/gpt-4o\", messages=m)\n", before, "Microsoft stops serving azure/gpt-4o on the Azure OpenAI and Foundry API on 2027-04-14."},
		{"anthropic", claude("claude-opus-4-5"), before, "Anthropic stops serving claude-opus-4-5 on the Claude API on 2027-01-22. Anthropic names claude-opus-5-6 or claude-opus-5-5 as the replacement."},
		{"anthropic alias", claude("claude-opus-4-1"), before, "Anthropic stopped serving claude-opus-4-1 on the Claude API on 2026-08-05."},
		{"anthropic -latest", claude("claude-3-5-haiku-latest"), before, "Anthropic stopped serving claude-3-5-haiku-latest on the Claude API on 2026-02-19. Anthropic names claude-haiku-4-5-20251001"},
		{"anthropic -latest, no date found", claude("claude-3-5-sonnet-latest"), before, ""},
		{"anthropic -latest on openrouter", "from openai import OpenAI\nc = OpenAI(base_url=\"https://openrouter.ai/api/v1\")\nr = c.chat.completions.create(model=\"anthropic/claude-3-7-sonnet-latest\", messages=m)\n", before, ""},
		{"gemini 1.5", gemini("", "gemini-1.5-flash"), before, "Google stopped serving gemini-1.5-flash on the Gemini API on 2025-09-29. Source: https://ai.google.dev/gemini-api/docs/changelog (read"},
		{"gemini 1.5, id the changelog does not name", gemini("", "gemini-1.5-pro-002"), before, ""},
		{"gemini, long form", gemini("", "models/gemini-2.0-flash"), before, "Google stopped serving models/gemini-2.0-flash on the Gemini API on 2026-06-01."},
		{"claude on vertex", "from anthropic import AnthropicVertex\nc = AnthropicVertex()\nr = c.messages.create(model=\"claude-opus-4-5@20251101\", max_tokens=9, messages=m)\n", before, "Google stops serving claude-opus-4-5@20251101 on the Vertex AI API on 2027-01-22."},
		{"gemini, earliest date", gemini("", "gemini-3.1-flash-lite"), before, "Google may stop serving gemini-3.1-flash-lite on the Gemini API from 2027-05-07, the earliest date it gives."},
		{"gemini, earliest date passed", gemini("", "gemini-3.1-flash-lite"), "2027-06-01", "The earliest date Google gave for stopping gemini-3.1-flash-lite on the Gemini API, 2027-05-07, has passed."},
		{"gemini, rerouted", gemini("", "gemini-2.5-flash"), before, "From 2026-12-01, Google answers calls to gemini-2.5-flash on the Gemini API with gemini-3.5-flash-lite."},
		{"vertex", gemini("vertexai=True, project=\"p\"", "gemini-2.5-flash"), before, "Google said it would stop serving gemini-2.5-flash on the Vertex AI API on 2026-10-20, and that date has passed."},
		{"realtime", py("gpt-realtime"), before, "OpenAI stops serving gpt-realtime on the OpenAI API on 2027-01-20. OpenAI names gpt-realtime-2.1 as the replacement."},
		{"speech, the replacement needs other code", "from openai import OpenAI\nc = OpenAI()\nr = c.audio.speech.create(model=\"tts-1\", voice=\"alloy\", input=q)\n", before, "OpenAI names gpt-realtime-2.1-mini as the replacement. It doesn't work on /v1/audio/speech, so changing the name is not enough: you need new code for the Realtime API. Source:"},
		{"transcription, one of the two works there", "from openai import OpenAI\nc = OpenAI()\nr = c.audio.transcriptions.create(model=\"whisper-1\", file=f)\n", before, "OpenAI names gpt-live-transcribe or gpt-transcribe as the replacement. Of the two, only gpt-transcribe works on /v1/audio/transcriptions. Source:"},
		{"old completions, the replacement needs other code", "from openai import OpenAI\nc = OpenAI()\nr = c.completions.create(model=\"gpt-3.5-turbo-instruct\", prompt=q)\n", before, "OpenAI names gpt-5.6-terra as the replacement. It doesn't work on /v1/completions, so changing the name is not enough: you need new code for the Responses or Chat Completions API. Source:"},
		{"chat model with the same replacement", py("gpt-3.5-turbo-1106"), before, "OpenAI names gpt-5.6-terra as the replacement. Source:"},
		{"realtime mini, only the name changes", py("gpt-realtime-mini"), before, "OpenAI names gpt-realtime-2.1-mini as the replacement. Source:"},
		{"audio mini", py("gpt-audio-mini"), before, "OpenAI stops serving gpt-audio-mini on the OpenAI API on 2027-01-20. OpenAI names gpt-audio-1.5 as the replacement."},
		{"realtime, live model", py("gpt-realtime-2.1-mini"), before, ""},
		{"imagen", gemini("", "imagen-4.0-generate-001"), before, "Google stopped serving imagen-4.0-generate-001 on the Gemini API on 2026-08-17."},
		{"langchain default", "from langchain_openai import ChatOpenAI, OpenAI\nllm = OpenAI(temperature=0)\nllm.invoke(q)\n", before, "OpenAI stopped serving gpt-3.5-turbo-instruct on the OpenAI API on 2026-09-28."},
		{"langchain default, import over lines", "from langchain_openai import (\n    ChatOpenAI,\n    OpenAI,\n)\nllm = OpenAI(\n    temperature=0,\n)\n", before, "gpt-3.5-turbo-instruct"},
		{"langchain with a model", "from langchain_openai import OpenAI\nllm = OpenAI(\n    model=\"gpt-6-luna\",\n)\n", before, ""},
		{"langchain with unknown arguments", "from langchain_openai import OpenAI\nllm = OpenAI(**kw)\n", before, ""},
		{"langchain at another address", "from langchain_openai import OpenAI\nllm = OpenAI(base_url=\"http://localhost:8000/v1\")\n", before, ""},
		{"langchain chat class only", "from langchain_openai import ChatOpenAI\nllm = ChatOpenAI()\n", before, ""},
		{"openai's own class", "from openai import OpenAI\nfrom langchain_openai import ChatOpenAI\nc = OpenAI()\n", before, ""},
		{"langchain_community", "from langchain_community.llms import OpenAI\nllm = OpenAI()\n", before, ""},
		{"mistral, no replacement", mistral("codestral-latest"), "2026-12-30", "Mistral stops serving codestral-latest on the Mistral API on 2026-12-31. Source: https://docs.mistral.ai/models"},
		{"mistral, replacement", mistral("mistral-large-2512"), before, "Mistral stops serving mistral-large-2512 on the Mistral API on 2027-04-30. Mistral names Mistral Large 4 as the replacement. Old calls may go to that one. Source:"},
		{"mistral, stopped", mistral("open-mistral-nemo"), before, "Mistral stopped serving open-mistral-nemo on the Mistral API on 2026-07-31."},
		{"mistral, current model", mistral("mistral-large-latest"), before, ""},
		{"mistral on openrouter", "from openai import OpenAI\nc = OpenAI(base_url=\"https://openrouter.ai/api/v1\")\nr = c.chat.completions.create(model=\"mistralai/codestral-2508\", messages=m)\n", before, ""},
		{"only a name", "NAMES = [\"gpt-4o\"]\n", before, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			setDay(t, c.day)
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

	live, _ := scanTree(t, map[string]string{"app/x.py": py("gpt-realtime-2.1-mini")})
	if len(live.Providers) != 1 || !contains(live.Providers[0].Models, "gpt-realtime-2.1-mini") {
		t.Errorf("gpt-realtime-2.1-mini is not read as a model: %+v", live.Providers)
	}
	lc, _ := scanTree(t, map[string]string{"app/x.py": "from langchain_openai import OpenAI\nllm = OpenAI()\n"})
	if len(lc.Providers) == 0 || !strings.Contains(lc.Providers[0].Note, "without a model at app/x.py:2. It uses its default there, gpt-3.5-turbo-instruct.") {
		t.Errorf("no note on LangChain's default model: %+v", lc.Providers)
	}

	setDay(t, before)
	old, _ := scanTree(t, map[string]string{"app/x.py": py("gpt-6-luna")})
	cur, _ := scanTree(t, map[string]string{"app/x.py": py("gpt-4o")})
	for _, c := range []struct {
		a, b *Inventory
		want bool
	}{{old, cur, true}, {cur, old, false}} {
		var b strings.Builder
		if err := WriteChanges(&b, c.a, c.b, Diff(c.a, c.b)); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(b.String(), "stops serving gpt-4o "); got != c.want {
			t.Errorf("PR note = %v, want %v:\n%s", got, c.want, b.String())
		}
	}
	var page, qs strings.Builder
	if err := WritePage(&page, cur); err != nil {
		t.Fatal(err)
	}
	if err := WriteQuestionnaire(&qs, cur); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), "stops serving gpt-4o ") || !strings.Contains(qs.String(), "stops serving gpt-4o ") {
		t.Error("the page or the questionnaire draft does not name the shutdown")
	}
}

func setDay(t *testing.T, day string) {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	old := now
	now = func() time.Time { return d }
	t.Cleanup(func() { now = old })
}

// TestShutdownTable: dates parse, no id is listed twice for a vendor, every id
// is one the scanner can report, and no replacement is itself on the list.
func TestShutdownTable(t *testing.T) {
	for id, v := range shutdownVendors {
		if byID[id] == nil {
			t.Errorf("%s: not in the vendor table", id)
		}
		seen := map[string]bool{}
		for _, r := range v.rows {
			if _, err := time.Parse(time.DateOnly, r.date); err != nil {
				t.Error(err)
			}
			for _, m := range strings.Fields(r.models) {
				if seen[m] {
					t.Errorf("%s: %s twice", id, m)
				}
				seen[m] = true
				lit := m
				if id == "fireworks" { // its API only takes the long form
					lit = "accounts/fireworks/models/" + m
				}
				if _, ok := classifyModel(lit); !ok && !shortNameRe.MatchString(m) && !stepRe.MatchString(m) && !contains(cloudWords, m) { // the short ones: TestShortModelNames, TestStepFunShutdowns
					t.Errorf("%s: the scanner never reports %s", id, m)
				}
			}
		}
		for _, r := range v.rows {
			for _, m := range strings.Fields(r.replacement) {
				if seen[m] && !contains(clouds, id) { // a cloud gives each model its last day at launch, so every replacement has one
					t.Errorf("%s: replacement %s is stopping too", id, m)
				}
			}
		}
	}
}
