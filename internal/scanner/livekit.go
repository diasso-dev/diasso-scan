package scanner

import (
	"regexp"
	"strings"
)

// LiveKit Agents' OpenAI plugin: openai.TTS(), openai.LLM(), openai.STT() on
// "from livekit.plugins import openai". A call without a model gets no model
// here, but for TTS (livekitvoice.go): the defaults changed between releases (TTS tts-1 -> gpt-4o-mini-tts,
// STT whisper-1 -> gpt-4o-mini-transcribe, LLM gpt-4o -> gpt-4.1; read in
// livekit-plugins-openai 0.10.0 to 1.9.7, 2026-12-30).

var (
	liveKitFromRe   = regexp.MustCompile(`^\s*from\s+livekit\.plugins(\.openai(?:\.\w+)*)?\s+import\s+(.*)`)
	liveKitImportRe = regexp.MustCompile(`^\s*import\s+livekit\.plugins\.openai(?:\.\w+)*\s+as\s+(\w+)`)
	liveKitClientRe = regexp.MustCompile(`\bclient\s*=\s*([A-Za-z_][\w.]*)`)
	liveKitClasses  = map[string]string{"LLM": "chat / text generation", "TTS": "text-to-speech", "STT": "speech-to-text", "RealtimeModel": "chat / text generation"}
	// liveKitHosts: LLM.with_x() sends to x, at the default base_url of llm.py.
	liveKitHosts = map[string]string{
		"with_cerebras": "api.cerebras.ai/v1", "with_sambanova": "api.sambanova.ai/v1", "with_fireworks": "api.fireworks.ai/inference/v1",
		"with_x_ai": "api.x.ai/v1", "with_openrouter": "openrouter.ai/api/v1", "with_deepseek": "api.deepseek.com/v1", "with_groq": "api.groq.com/openai/v1",
		"with_cometapi": "api.cometapi.com/v1", "with_ollama": "localhost:11434/v1", "with_perplexity": "api.perplexity.ai",
		"with_together": "api.together.xyz/v1", "with_telnyx": "api.telnyx.com/v2/ai", "with_nebius": "api.studio.nebius.com/v1",
	}
)

// liveKitNames: the names a Python file binds to LiveKit's OpenAI plugin.
func liveKitNames(lines []string) map[string]bool {
	out := map[string]bool{}
	for _, line := range lines {
		if m := liveKitImportRe.FindStringSubmatch(line); m != nil {
			out[m[1]] = true
		}
		m := liveKitFromRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		for _, part := range strings.Split(strings.Trim(strings.TrimSpace(m[2]), "()"), ",") {
			if fs := strings.Fields(part); len(fs) > 0 && (m[1] != "" || fs[0] == "openai") {
				out[fs[len(fs)-1]] = true
			}
		}
	}
	return out
}

// liveKitCall lists a call on the plugin, with the vendor it sends to. The
// plugin's option objects (ServerVadOptions, tools) send nothing.
func (l *lineScan) liveKitCall(c sdkUse) {
	cls, with := c.last, ""
	if strings.HasPrefix(c.last, "with_") {
		p := strings.Split(c.chain, ".")
		with, cls = c.last, p[max(0, len(p)-2)]
	}
	if m := liveKitClientRe.FindStringSubmatch(c.args); liveKitClasses[cls] == "" || inText(c.pre) || m != nil && m[1] != "None" {
		return // a client handed in is read on its own line
	}
	v := l.f("vendor-call", "openai", shorten(c.chain)+"() (LiveKit Agents)")
	v.Purpose, v.byok = liveKitClasses[cls], keyPassedIn(c.args, l.envLines())
	_, _, set, _ := baseURL(c.args)
	switch {
	case with == "with_azure":
		v.Provider, v.carrier = "azure-openai", "openai"
	case set || with == "":
		sdkRedirect(&v, c.args)
	case liveKitHosts[with] != "":
		sdkRedirect(&v, `base_url="http://`+liveKitHosts[with]+`"`)
	default: // another company, not named here
		v.Provider, v.carrier = configEndpoint, "openai"
	}
	if v.Provider == "openai" {
		v.defEP = "openai" // OPENAI_BASE_URL moves it
		if cls == "TTS" && with == "" {
			l.liveKitSpeech(c)
			v.liveVoice = liveKitOldVoice(c.args)
		}
	}
	if !l.vseen[v.Provider] {
		l.vseen[v.Provider] = true
		l.add(v)
	}
}
