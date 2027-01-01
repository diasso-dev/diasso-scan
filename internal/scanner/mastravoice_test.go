package scanner

import (
	"slices"
	"strings"
	"testing"
)

// Mastra has an npm package per voice vendor, and the class in it is the whole call: new OpenAIVoice(). The shapes are
// from Mastra's docs and from blinkospace/blinko, CedarCopilot/cedar-OS and mastra-ai/mastra, read 2027-01-01.
func TestMastraVoiceVendors(t *testing.T) {
	for pkg, c := range map[string][]string{
		"openai": {"OpenAIVoice", "openai"}, "openai-realtime": {"OpenAIRealtimeVoice", "openai"}, "deepgram": {"DeepgramVoice", "deepgram"},
		"elevenlabs": {"ElevenLabsVoice", "elevenlabs"}, "mistral": {"MistralVoice", "mistral"}, "sarvam": {"SarvamVoice", "sarvam"},
		"speechify": {"SpeechifyVoice", "speechify"}, "azure": {"AzureVoice", "azure-speech"}, "cloudflare": {"CloudflareVoice", "cloudflare-ai"},
		"aws-nova-sonic": {"NovaSonicVoice", "bedrock"}, "xai-realtime": {"XAIRealtimeVoice", "xai"}, "google-gemini-live": {"GeminiLiveVoice", "google-gemini"},
		"google": {"GoogleVoice", "google-tts", "google-speech"},
	} {
		inv, _ := scanTree(t, map[string]string{"src/a.ts": "import { Agent } from '@mastra/core/agent';\nimport { " + c[0] + " } from '@mastra/voice-" + pkg + "';\nexport const a = new Agent({\n  name: 'a',\n  voice: new " + c[0] + "(),\n});\n"})
		for _, id := range c[1:] {
			if tierOf(inv, id) != TierCalled {
				t.Errorf("@mastra/voice-%s: %s is %q, want called", pkg, id, tierOf(inv, id))
			}
		}
	}
	// A type, and the package in package.json alone, call nobody.
	inv, _ := scanTree(t, map[string]string{"package.json": `{"dependencies":{"@mastra/voice-deepgram":"^0.13.6"}}`,
		"src/a.ts": "import type { OpenAIVoice } from '@mastra/voice-openai';\nexport let v: OpenAIVoice;\n"})
	for _, id := range []string{"deepgram", "openai"} {
		if tierOf(inv, id) == TierCalled {
			t.Errorf("%s is called, want it mentioned at most", id)
		}
	}
	// Another address: the vendor there gets the audio.
	inv, _ = scanTree(t, map[string]string{"src/a.ts": "import { OpenAIVoice } from '@mastra/voice-openai';\nexport const v = new OpenAIVoice({\n  listeningModel: { name: 'whisper-large-v3', apiKey: process.env.GROQ_API_KEY, options: { baseURL: 'https://api.groq.com/openai/v1' } },\n});\n"})
	if tierOf(inv, "groq") != TierCalled || tierOf(inv, "openai") == TierCalled {
		t.Errorf("Groq's address: groq %q, openai %q", tierOf(inv, "groq"), tierOf(inv, "openai"))
	}
}

func TestMastraOpenAIVoiceDefaults(t *testing.T) {
	setDay(t, "2027-01-01")
	const imp = "import { OpenAIVoice } from '@mastra/voice-openai';\n"
	const say, hear = "tts-1", "whisper-1"
	for _, c := range []struct {
		name, src string
		want      []string
	}{
		{"nothing given", imp + "export const a = new Agent({ name: 'a', voice: new OpenAIVoice() });\n", []string{say, hear}},
		{"empty object", imp + "const v = new OpenAIVoice({});\n", []string{say, hear}},
		{"only a speaker", imp + "const v = new OpenAIVoice({ speaker: 'nova' });\n", []string{say, hear}},
		{"another name", "import {\n  OpenAIVoice as Voice,\n} from \"@mastra/voice-openai\";\nconst v = new Voice();\n", []string{say, hear}},
		{"loaded late", "export async function f() {\n  const { OpenAIVoice } = await import('@mastra/voice-openai');\n  return new OpenAIVoice();\n}\n", []string{say, hear}},
		{"require", "const { OpenAIVoice } = require('@mastra/voice-openai');\nmodule.exports = new OpenAIVoice();\n", []string{say, hear}},
		{"speech without a name, listening not given", imp + "const v = new OpenAIVoice({\n  speechModel: {\n    apiKey: process.env.OPENAI_API_KEY,\n  },\n});\n", []string{say}},
		{"speech unnamed, listening named, and it speaks", imp + "const v = new OpenAIVoice({ speechModel: { apiKey }, listeningModel: { name: 'gpt-transcribe', apiKey } });\nawait v.speak('hi');\n", []string{say}},
		{"the speaking half of two", imp + "const v = new CompositeVoice({\n  input: new DeepgramVoice(),\n  output: new OpenAIVoice(),\n});\n", []string{say}},
		{"the listening half of two", imp + "const v = new CompositeVoice({\n  input: new OpenAIVoice(),\n  output: new ElevenLabsVoice(),\n});\n", []string{hear}},
		{"the listening half, with a name", imp + "const ear = new OpenAIVoice();\nconst v = new CompositeVoice({ listenProvider: ear, speakProvider: other });\n", []string{hear}},

		// Blinko: the constructor wants a key for both, the app only listens.
		{"speech unnamed, never speaks", imp + "const v = new OpenAIVoice({\n  speechModel: {\n    apiKey: config.apiKey,\n  },\n  listeningModel: {\n    name: config.modelKey,\n    apiKey: config.apiKey,\n  },\n});\n", nil},
		{"both named", imp + "const v = new OpenAIVoice({ speechModel: { name: m }, listeningModel: { name: n } });\nv.speak(t);\nv.listen(s);\n", nil},
		{"named in short form", imp + "const v = new OpenAIVoice({ speechModel: { name, apiKey } });\n", nil},
		{"settings from outside", imp + "const v = new OpenAIVoice(config);\n", nil},
		{"settings spread in", imp + "const v = new OpenAIVoice({ ...config });\n", nil},
		{"one model from outside", imp + "const v = new OpenAIVoice({ speechModel });\n", nil},
		{"one model spread in", imp + "const v = new OpenAIVoice({ speechModel: { ...base, apiKey } });\n", nil},
		{"own server", imp + "const v = new OpenAIVoice({ speechModel: { apiKey, options: { baseURL: url } } });\n", nil},
		{"a class of the same name from elsewhere", "import { OpenAIVoice } from './voice';\nconst v = new OpenAIVoice();\n", nil},
		{"in a comment", imp + "// const v = new OpenAIVoice();\n", nil},
		{"in a string", imp + "const help = 'write new OpenAIVoice() here';\n", nil},
	} {
		inv, _ := scanTree(t, map[string]string{"src/a.ts": c.src})
		got := slices.DeleteFunc(slices.Clone(modelsOf(inv, "openai")), func(m string) bool { return m != say && m != hear })
		slices.Sort(got)
		if !slices.Equal(got, c.want) && len(got)+len(c.want) > 0 {
			t.Errorf("%s: models %v, want %v", c.name, got, c.want)
		}
	}

	inv, _ := scanTree(t, map[string]string{"src/a.ts": imp + "\nconst v = new OpenAIVoice();\n"})
	p := providerOf(inv, "openai")
	if p == nil {
		t.Fatal("no OpenAI")
	}
	for _, want := range []string{
		"Mastra's OpenAIVoice() is built without a speech model at src/a.ts:3. It uses its default there, tts-1 in every release up to 0.13.6.",
		"Mastra's OpenAIVoice() is built without a listening model at src/a.ts:3. It uses its default there, whisper-1 in every release up to 0.13.6.",
	} {
		if !strings.Contains(p.Note, want) {
			t.Errorf("note %q\nlacks %q", p.Note, want)
		}
	}
	var days []string
	for _, s := range p.Shutdowns {
		days = append(days, s.Date)
	}
	slices.Sort(days)
	if !slices.Equal(days, []string{"2027-01-06", "2027-02-26"}) {
		t.Errorf("end dates %v", days)
	}
}

// Mastra's own repo builds these packages. They are no vendor's SDK, so what they send still counts.
func TestMastraVoiceOwnPackages(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"package.json": `{"name":"mastra-monorepo"}`,
		"voice/deepgram/package.json": "{\n  \"name\": \"@mastra/voice-deepgram\",\n  \"dependencies\": { \"@deepgram/sdk\": \"^3\" }\n}\n",
		"voice/deepgram/src/index.ts": "import { createClient } from '@deepgram/sdk';\nexport class DeepgramVoice {\n  client = createClient(process.env.DEEPGRAM_API_KEY);\n  async speak(text: string) {\n    return this.client.speak.request({ text }, { model: 'aura' });\n  }\n}\n"})
	if tierOf(inv, "deepgram") != TierCalled {
		t.Errorf("deepgram is %q, want called", tierOf(inv, "deepgram"))
	}
}

func TestMastraGeminiLiveOnVertex(t *testing.T) {
	const imp = "import { GeminiLiveVoice as Live } from '@mastra/voice-google-gemini-live';\n"
	for src, want := range map[string]string{
		"export const v = new Live({\n  vertexAI: true,\n  project: 'p',\n});\n": "google-vertex",
		"export const v = new Live({ vertexAI: false, apiKey: k });\n":           "google-gemini",
		"export const v = new Live({ apiKey: process.env.GOOGLE_API_KEY });\n":   "google-gemini",
		"export const v = new Live();\nconst help = { vertexAI: true };\n":       "google-gemini",
	} {
		inv, _ := scanTree(t, map[string]string{"src/a.ts": imp + src})
		for _, id := range []string{"google-vertex", "google-gemini"} {
			if got := tierOf(inv, id) == TierCalled; got != (id == want) {
				t.Errorf("%q: %s called = %v, want %s", src, id, got, want)
			}
		}
	}
}

// Which half an app uses often stands in another file: agent.voice.listen() in a route. In mastra-ai/voice-examples at
// 4795ac0d the memo app only listens, and the story app in the same repo only speaks.
func TestMastraVoiceUsedElsewhere(t *testing.T) {
	const agent = "import { OpenAIVoice } from '@mastra/voice-openai';\nexport const a = new Agent({ name: 'a', voice: new OpenAIVoice() });\n"
	const blinko = "import { OpenAIVoice } from '@mastra/voice-openai';\nexport const a = new OpenAIVoice({ speechModel: { apiKey }, listeningModel: { name: m, apiKey } });\n"
	const pkg = "{\n  \"name\": \"x\"\n}\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"only listens", map[string]string{"app/route.ts": "const t = (await a.voice?.listen(stream)) as string;\n"}, []string{"whisper-1"}},
		{"only speaks", map[string]string{"app/Story.tsx": "const r = await agent.voice.speak(text);\n"}, []string{"tts-1"}},
		{"both", map[string]string{"app/r.ts": "const t = await voice.listen(s);\nawait voice.speak(t);\n"}, []string{"tts-1", "whisper-1"}},
		{"neither in sight", map[string]string{"app/r.ts": "app.listen(3000);\n"}, []string{"tts-1", "whisper-1"}},
		{"the other package speaks", map[string]string{"web/package.json": pkg, "web/r.ts": "await agent.voice.speak(t);\n", "app/r.ts": "await agent.voice.listen(t);\n"}, []string{"whisper-1"}},
		{"a key for both, speaks in another file", map[string]string{"app/a.ts": blinko, "app/r.ts": "await agent.voice.speak(t);\n"}, []string{"tts-1"}},
		{"a key for both, listens in another file", map[string]string{"app/a.ts": blinko, "app/r.ts": "await agent.voice.listen(t);\n"}, nil},
		{"a server that listens on a port", map[string]string{"app/a.ts": agent + "app.listen(3000);\nhttpServer.listen(1);\n", "app/r.ts": "await agent.voice.speak(t);\n"}, []string{"tts-1"}},
	} {
		files := map[string]string{"app/package.json": pkg, "app/a.ts": agent}
		for k, v := range c.files {
			files[k] = v
		}
		inv, _ := scanTree(t, files)
		got := slices.Clone(modelsOf(inv, "openai"))
		slices.Sort(got)
		if !slices.Equal(got, c.want) && len(got)+len(c.want) > 0 {
			t.Errorf("%s: models %v, want %v", c.name, got, c.want)
		}
	}
}
