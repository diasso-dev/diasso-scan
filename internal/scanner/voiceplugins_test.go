package scanner

import (
	"strings"
	"testing"
	"time"
)

// A voice agent names its vendors by plugin: no SDK, no host, often no key in the file.
func TestVoicePlugins(t *testing.T) {
	for _, c := range []struct{ name, src, called, not string }{
		{"livekit, three plugins", "from livekit.plugins import cartesia, deepgram, silero\n\nsession = AgentSession(\n    stt=deepgram.STT(model=\"nova-3\"),\n    tts=cartesia.TTS(),\n    vad=silero.VAD.load(),\n)\n", "deepgram cartesia", ""},
		{"livekit, import over several lines", "from livekit.plugins import (\n    elevenlabs,\n    rime,\n)\n\ntts = elevenlabs.TTS()\n", "elevenlabs", ""},
		{"livekit, an alias", "from livekit.plugins import deepgram as dg\n\nstt = dg.STTv2()\n", "deepgram", ""},
		{"livekit, the class itself", "from livekit.plugins.deepgram import STT\n\nstt = STT()\n", "deepgram", ""},
		{"livekit, google.LLM", "from livekit.plugins import google\n\nllm = google.LLM()\n", "google-gemini", "google-vertex google-tts google-speech"},
		{"livekit, google on Vertex AI", "from livekit.plugins import google\n\nllm = google.LLM(vertexai=True, project=\"p\")\n", "google-vertex", "google-gemini"},
		{"livekit, google.realtime", "from livekit.plugins import google\n\nllm = google.realtime.RealtimeModel()\n", "google-gemini", ""},
		{"livekit, google.TTS", "from livekit.plugins import google\n\ntts = google.TTS()\n", "google-tts", "google-gemini google-speech"},
		{"livekit, google.STT", "from livekit.plugins import google\n\nstt = google.STT()\n", "google-speech", "google-gemini google-tts"},
		{"livekit, google.beta", "from livekit.plugins import google\n\ntts = google.beta.GeminiTTS()\n", "google-gemini", "google-tts"},
		{"livekit, aws", "from livekit.plugins import aws\n\nllm = aws.LLM()\nstt = aws.STT()\ntts = aws.TTS()\n", "bedrock transcribe", ""},
		{"livekit, aws voice only", "from livekit.plugins import aws\n\ntts = aws.TTS()\n", "", "bedrock transcribe"},
		{"livekit, azure voice", "from livekit.plugins import azure\n\nstt = azure.STT()\n", "azure-speech", "azure-openai"},
		{"livekit, azure model", "from livekit.plugins import azure\n\nllm = azure.responses.LLM()\n", "azure-openai", "azure-speech"},
		{"livekit, your own server", "from livekit.plugins import nvidia\n\nstt = nvidia.STT(server=\"localhost:50051\", use_ssl=False)\n", "", "nvidia"},
		{"livekit, a value and no call", "from livekit.plugins import elevenlabs\n\nsettings = elevenlabs.VoiceSettings(stability=0.5)\n", "", "elevenlabs"},
		{"pipecat", "from pipecat.services.cartesia.tts import CartesiaTTSService\nfrom pipecat.services.deepgram.stt import DeepgramSTTService\nfrom pipecat.services.openai.llm import OpenAILLMService\n\nstt = DeepgramSTTService(api_key=k)\nllm = OpenAILLMService(api_key=k)\ntts = CartesiaTTSService(api_key=k)\n", "deepgram cartesia openai", ""},
		{"pipecat before 0.0.62", "from pipecat.services.elevenlabs import ElevenLabsTTSService\nfrom pipecat.services.google import GoogleLLMService\n\nllm = GoogleLLMService(api_key=k)\ntts = ElevenLabsTTSService(api_key=k)\n", "elevenlabs google-gemini", "google-tts"},
		{"pipecat, google voice", "from pipecat.services.google.tts import GoogleTTSService\nfrom pipecat.services.google.stt import GoogleSTTService\n\ntts = GoogleTTSService()\nstt = GoogleSTTService()\n", "google-tts google-speech", "google-gemini"},
		{"pipecat, google on Vertex AI", "from pipecat.services.google.vertex.llm import GoogleVertexLLMService\n\nllm = GoogleVertexLLMService()\n", "google-vertex", "google-gemini"},
		{"pipecat, aws", "from pipecat.services.aws.llm import AWSBedrockLLMService\nfrom pipecat.services.aws.stt import AWSTranscribeSTTService\n\nllm = AWSBedrockLLMService()\nstt = AWSTranscribeSTTService()\n", "bedrock transcribe", ""},
		{"pipecat, azure", "from pipecat.services.azure.llm import AzureLLMService\nfrom pipecat.services.azure.tts import AzureTTSService\n\nllm = AzureLLMService(api_key=k, endpoint=e)\ntts = AzureTTSService(api_key=k)\n", "azure-openai azure-speech", "openai"},
		{"pipecat, a model in your own AWS account", "from pipecat.services.deepgram.sagemaker.stt import DeepgramSageMakerSTTService\n\nstt = DeepgramSageMakerSTTService(endpoint_name=\"x\", region=\"us-east-1\")\n", "sagemaker", "deepgram"},
		{"pipecat, another address", "from pipecat.services.openai.llm import OpenAILLMService\n\nllm = OpenAILLMService(api_key=k, base_url=\"https://api.groq.com/openai/v1\")\n", "groq", "openai"},
		{"pipecat, your own server", "from pipecat.services.cartesia.tts import CartesiaTTSService\n\ntts = CartesiaTTSService(api_key=\"x\", url=\"ws://localhost:8000\")\n", "", "cartesia"},
		{"pipecat, settings only", "from pipecat.services.deepgram.stt import DeepgramSTTService, DeepgramSTTSettings\n\na = DeepgramSTTSettings(model=\"nova-3\")\nb = DeepgramSTTService.Settings(model=\"nova-3\")\n", "", "deepgram"},
		{"pipecat, a helper that sends nothing", "from pipecat.services.assemblyai.stt import is_u3_pro_model\n\nok = is_u3_pro_model(name)\n", "", "assemblyai"},
		{"pipecat, your own class on top", "from pipecat.services.cartesia.tts import CartesiaTTSService\n\nclass Voice(CartesiaTTSService):\n    pass\n", "cartesia", ""},
		{"pipecat, a class on top of OpenAI's may go anywhere", "from pipecat.services.openai.llm import OpenAILLMService\n\nclass Mine(OpenAILLMService):\n    pass\n", "", "openai"},
		{"pipecat, runs here", "from pipecat.services.whisper.stt import WhisperSTTService\nfrom pipecat.services.kokoro.tts import KokoroTTSService\n\nstt = WhisperSTTService()\ntts = KokoroTTSService()\n", "", "openai"},
		{"somebody else's class of that name", "from mybot.voices import DeepgramSTTService\n\nstt = DeepgramSTTService(api_key=k)\n", "", "deepgram"},
	} {
		inv, _ := scanTree(t, map[string]string{"app/bot.py": c.src})
		for _, id := range strings.Fields(c.called) {
			if got := tierOf(inv, id); got != TierCalled {
				t.Errorf("%s: %s has tier %q, want called", c.name, id, got)
			}
		}
		for _, id := range strings.Fields(c.not) {
			if got := tierOf(inv, id); got == TierCalled {
				t.Errorf("%s: %s counts as called", c.name, id)
			}
		}
	}
}

// Pipecat's OpenAITTSService took a model that ends on January 6 in every release, and a search for the name finds nothing.
func TestPipecatSpeechDefault(t *testing.T) {
	old := now
	now = func() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = old })
	const imp = "from pipecat.services.openai.tts import OpenAITTSService\n\n"
	const note = "Pipecat's OpenAITTSService() is called without a model at app/bot.py:3. It uses its default there, gpt-4o-mini-tts"
	for _, c := range []struct {
		name, src string
		want      bool
	}{
		{"no arguments", "tts = OpenAITTSService()\n", true},
		{"a voice", "tts = OpenAITTSService(\n    api_key=os.getenv(\"OPENAI_API_KEY\"),\n    voice=\"nova\",\n)\n", true},
		{"settings in place", "tts = OpenAITTSService(settings=OpenAITTSService.Settings(voice=\"nova\"))\n", true},
		{"a model", "tts = OpenAITTSService(model=\"my-voice\")\n", false},
		{"a model in the settings", "tts = OpenAITTSService(\n    settings=OpenAITTSService.Settings(\n        model=MODEL,\n    ),\n)\n", false},
		{"settings from elsewhere", "tts = OpenAITTSService(settings=cfg)\n", false},
		{"fields from elsewhere", "tts = OpenAITTSService(**cfg)\n", false},
		{"another server", "tts = OpenAITTSService(base_url=\"http://localhost:8880/v1\", voice=\"x\")\n", false},
	} {
		inv, _ := scanTree(t, map[string]string{"app/bot.py": imp + c.src})
		var gotNote, dates string
		for _, p := range inv.Providers {
			if p.ID == "openai" {
				gotNote, dates = p.Note, shutdownText(p.Shutdowns)
			}
		}
		if strings.Contains(gotNote, note) != c.want || strings.Contains(dates, "2027-01-06") != c.want {
			t.Errorf("%s: note %q, dates %q, want them: %v", c.name, gotNote, dates, c.want)
		}
	}
}

// The chat model in a Pipecat bot gets its date.
func TestPipecatModelDate(t *testing.T) {
	old := now
	now = func() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = old })
	inv, _ := scanTree(t, map[string]string{"app/bot.py": "from pipecat.services.openai.llm import OpenAILLMService\n\nllm = OpenAILLMService(\n    api_key=k,\n    settings=OpenAILLMService.Settings(model=\"gpt-4o\"),\n)\n"})
	for _, p := range inv.Providers {
		if p.ID == "openai" && strings.Contains(shutdownText(p.Shutdowns), "2027-01-14") {
			return
		}
	}
	t.Error("gpt-4o in a Pipecat bot has no date")
}

// The import line names the voice first, the prompt still goes to the model, and each vendor of the line counts.
func TestVoicePluginPromptGoesToTheModel(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"app/bot.py": "from livekit.plugins import cartesia, deepgram, openai\n\n" +
		"llm = openai.LLM(model=\"gpt-4.1\")\ntts = cartesia.TTS()\nprompt = f\"You are talking to {user.first_name}.\"\nchat.add_message(role=\"system\", content=f\"You are {agent_name} agent. {userdata.summarize()}\")\n"})
	imports, fields := 0, 0
	for _, f := range inv.Findings {
		if f.Kind == "import" {
			imports++
		}
		if f.Kind == "prompt-field" {
			if fields++; f.Provider != "openai" {
				t.Errorf("prompt field %s goes to %s", f.Match, f.Provider)
			}
		}
	}
	if imports != 3 || fields == 0 {
		t.Errorf("%d imports and %d prompt fields, want 3 and some", imports, fields)
	}
}

// Three mistakes the comparison of real repos showed (dograh, Pipecat's own repo).
func TestVoicePluginsLeaveTheRestAlone(t *testing.T) {
	// A class on top of Azure's doesn't take the OpenAI models of the file with it.
	inv, _ := scanTree(t, map[string]string{"app/llm.py": "from openai import AsyncOpenAI\nfrom pipecat.services.azure.llm import AzureLLMService as Base\n\n" +
		"class AzureLLMService(Base):\n    pass\n\nclient = AsyncOpenAI()\nr = client.chat.completions.create(model=\"gpt-5\", messages=m)\n"})
	for _, p := range inv.Providers {
		if p.ID == "azure-openai" && contains(p.Models, "gpt-5") || p.ID == "openai" && !contains(p.Models, "gpt-5") {
			t.Errorf("gpt-5: %s has %v", p.ID, p.Models)
		}
	}
	// A reseller's id isn't Bedrock's because the repo also calls Bedrock.
	inv, _ = scanTree(t, map[string]string{
		"app/bot.py":    "from pipecat.services.aws.llm import AWSBedrockLLMService\n\nllm = AWSBedrockLLMService()\n",
		"app/models.py": "OPENROUTER_MODELS = [\n    \"anthropic/claude-sonnet-4\",\n]\n"})
	for _, p := range inv.Providers {
		if p.ID == "bedrock" && len(p.Models) > 0 {
			t.Errorf("bedrock has %v", p.Models)
		}
	}
	// In the repo that holds the plugins, an import of one is no copy of the vendor's SDK.
	inv, _ = scanTree(t, map[string]string{
		"src/pipecat/__init__.py": "", "src/pipecat/services/__init__.py": "", "src/pipecat/services/openai/__init__.py": "", "src/pipecat/services/openai/llm.py": "class OpenAILLMService:\n    pass\n",
		"src/pipecat/services/nvidia/llm.py": "from openai import AsyncOpenAI\nfrom pipecat.services.openai.llm import OpenAILLMService\n\nclient = AsyncOpenAI(api_key=k, base_url=\"https://integrate.api.nvidia.com/v1\")\n"})
	if got := tierOf(inv, "nvidia"); got != TierCalled {
		t.Errorf("nvidia has tier %q, want called", got)
	}
	// The import of Google's class keeps a Gemini model with Google, next to another vendor's class.
	inv, _ = scanTree(t, map[string]string{"app/llm.py": "from pipecat.services.google.llm import GoogleLLMService\nfrom pipecat.services.openrouter.llm import OpenRouterLLMService\n\n" +
		"class Mine(\n    Mixin, GoogleLLMService\n):\n    pass\n\nllm = OpenRouterLLMService(api_key=k)\nif model.startswith(\"gemini-2.0-flash\"):\n    pass\n"})
	for _, p := range inv.Providers {
		if p.ID == "openrouter" && len(p.Models) > 0 {
			t.Errorf("openrouter has %v", p.Models)
		}
	}
}
