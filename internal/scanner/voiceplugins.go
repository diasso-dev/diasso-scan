package scanner

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A voice agent built with LiveKit Agents or Pipecat names its vendors by plugin: deepgram.STT() on "from
// livekit.plugins import deepgram", CartesiaTTSService() from pipecat.services.cartesia.tts. The plugin knows the host,
// so the file has none. Read 2027-01-01 in the livekit-plugins-* packages on PyPI (1.9.8) and in all 122 releases of
// pipecat-ai (0.0.9 to 1.19.0). LiveKit's OpenAI plugin is in livekit.go.
// ponytail: plugins of vendors without a row in rules.go stay silent (Rime, Gladia, Inworld, Gradium, LMNT, Neuphonic,
// Ultravox, Tavus, Amazon Polly and more).

const liveKitNS, pipecatNS = "livekit.plugins.", "pipecat.services."

// liveKitMods, pipecatMods: the module behind the namespace, and its vendor. "" = the class decides (pluginVendor).
// Not in the Py lists of rules.go: the public Semgrep rules are made from those.
var (
	liveKitMods = map[string]string{
		"anthropic": "anthropic", "assemblyai": "assemblyai", "baseten": "baseten", "cartesia": "cartesia", "cerebras": "cerebras", "deepgram": "deepgram",
		"elevenlabs": "elevenlabs", "fal": "fal", "fireworksai": "fireworks", "fishaudio": "fishaudio", "groq": "groq", "hume": "hume",
		"meta": "meta-llama", "minimax": "minimax", "mistralai": "mistral", "nvidia": "nvidia", "perplexity": "perplexity", "runway": "runway",
		"sarvam": "sarvam", "simli": "simli", "soniox": "soniox", "speechify": "speechify", "speechmatics": "speechmatics", "xai": "xai",
		"aws": "", "azure": "", "google": "",
	}
	pipecatMods = map[string]string{
		"anthropic": "anthropic", "assemblyai": "assemblyai", "baseten": "baseten", "cartesia": "cartesia", "cerebras": "cerebras", "deepgram": "deepgram",
		"deepseek": "deepseek", "elevenlabs": "elevenlabs", "fal": "fal", "fireworks": "fireworks", "fish": "fishaudio", "grok": "xai",
		"groq": "groq", "heygen": "heygen", "hume": "hume", "inception": "inception", "keenable": "keenable", "mem0": "mem0", "meta": "meta-llama",
		"minimax": "minimax", "mistral": "mistral", "nebius": "nebius", "nim": "nvidia", "novita": "novita", "nvidia": "nvidia",
		"ollama": "ollama", "openai": "openai", "openai_realtime": "openai", "openai_realtime_beta": "openai", "openrouter": "openrouter",
		"perplexity": "perplexity", "qwen": "dashscope", "riva": "nvidia", "sambanova": "sambanova", "sarvam": "sarvam", "simli": "simli",
		"soniox": "soniox", "speechify": "speechify", "speechmatics": "speechmatics", "together": "together", "xai": "xai",
		"aws": "", "aws_nova_sonic": "", "azure": "", "google": "", "gemini_multimodal_live": "",
	}
)

var (
	liveKitClassRe = regexp.MustCompile(`^(?:[A-Z]\w*)?(?:LLM|STT|TTS)(?:v\d+|Realtime|Streaming)?$|^(?:RealtimeModel|ConverseModel|DecisionModel|AvatarSession)$`)
	pipecatClassRe = regexp.MustCompile(`^[A-Z]\w*Service$|^KeenableWebSearch$`)
	pluginAddrRe   = regexp.MustCompile(`\b(?:url|server)\s*=`) // what the plugins call base_url
	pluginLocalRe  = regexp.MustCompile(`\blocal_config\s*=`)   // Mem0 in the app's own process
	pipecatTTSRe   = regexp.MustCompile(`\bmodel\b|\*|\bbase_url\b|\bsettings\s*=\s*(?:[a-z_][\w.]*\b\s*(?:[,)]|$)|[a-z_]\w*\()`)
)

// pluginName is what a name in the file stands for: path is what follows the module, "llm.GoogleLLMService" or "".
type pluginName struct{ ns, mod, path string }

// pluginNames: the names a Python file binds to a plugin.
func pluginNames(lines []string) map[string]pluginName {
	out := map[string]pluginName{}
	bind := func(full, name string) {
		for ns, mods := range map[string]map[string]string{liveKitNS: liveKitMods, pipecatNS: pipecatMods} {
			if rest, ok := strings.CutPrefix(full, ns); ok {
				mod, path, _ := strings.Cut(rest, ".")
				if _, ok := mods[mod]; ok && identRe.MatchString(name) {
					out[name] = pluginName{ns, mod, path}
				}
			}
		}
	}
	for _, line := range lines {
		m := pyImportRe.FindStringSubmatch(pyImportRe.in(line, ""))
		if m == nil || !strings.Contains(line, "livekit") && !strings.Contains(line, "pipecat") {
			continue
		}
		_, rest, _ := strings.Cut(line, "import ")
		for _, part := range strings.Split(strings.Trim(strings.TrimSpace(rest), "()"), ",") {
			fs := strings.Fields(part)
			if len(fs) == 0 || m[1] == "" && len(fs) < 3 { // import a.b.c binds only a
				continue
			}
			full := fs[0]
			if m[1] != "" {
				full = m[1] + "." + full
			}
			bind(full, fs[len(fs)-1])
		}
	}
	return out
}

// class: the class a use of the name ends in, "" if that is nothing that sends. Without "Service": GoogleSTTService
// has a TTS in it.
func (p pluginName) class(chain string) string {
	full := p.path
	if _, after, ok := strings.Cut(chain, "."); ok {
		full += "." + after
	}
	last := full[strings.LastIndexByte(full, '.')+1:]
	if p.ns == liveKitNS && liveKitClassRe.MatchString(last) || p.ns == pipecatNS && pipecatClassRe.MatchString(last) {
		return strings.TrimSuffix(last, "Service")
	}
	return ""
}

// vendor: who gets the data. Amazon, Google and Microsoft have several services behind one module.
func (p pluginName) vendor(cls, chain, args string) string {
	has := func(s string) bool { return strings.Contains(cls, s) }
	if has("SageMaker") { // a model of the vendor in the app's own AWS account
		return "sagemaker"
	}
	switch p.mod {
	case "aws", "aws_nova_sonic":
		switch {
		case has("STT"):
			return "transcribe"
		case has("LLM"), cls == "RealtimeModel":
			return "bedrock"
		}
		return "" // Polly
	case "azure":
		if (has("LLM") || has("Image")) && !has("VoiceLive") {
			return "azure-openai"
		}
		return "azure-speech"
	case "google", "gemini_multimodal_live":
		beta := strings.Contains(p.path+"."+chain, "beta") || p.ns == liveKitNS && has("Gemini")
		switch {
		case has("Vertex"), cls == "AIPlatformLLM", vertexRedirRe.MatchString(args):
			return "google-vertex"
		case has("TTS") && !beta: // Pipecat's GeminiTTSService too: it uses the Cloud Text-to-Speech client
			return "google-tts"
		case has("STT") && !beta && cls != "GeminiSTT":
			return "google-speech"
		}
		return "google-gemini"
	case "nvidia":
		if cls == "RealtimeModel" { // PersonaPlex, on your own machine
			return ""
		}
	case "openai", "openai_realtime", "openai_realtime_beta":
		if strings.HasPrefix(cls, "Azure") {
			return "azure-openai"
		}
	case "mem0":
		if pluginLocalRe.MatchString(args) {
			return ""
		}
	}
	if p.ns == liveKitNS {
		return liveKitMods[p.mod]
	}
	return pipecatMods[p.mod]
}

// isClass: the name was imported as a class or a constant, not as a module.
func (p pluginName) isClass() bool {
	last := p.path[strings.LastIndexByte(p.path, '.')+1:]
	return last != strings.ToLower(last)
}

// bindPlugins gives the plugin names to the rules for SDK names. A name that is a class but sends nothing
// (DeepgramSTTSettings) is taken out of them.
func (s *fileScan) bindPlugins() {
	s.plugins = pluginNames(s.bind)
	for name, p := range s.plugins {
		delete(s.sdk, name)
		cls := p.class(name)
		if !p.isClass() {
			cls = "LLM" // any: the call says which
		}
		if id := p.vendor(cls, "", ""); cls != "" && id != "" {
			s.sdk[name] = id
		}
	}
}

// pluginImports: the vendors of the classes a line imports from a module that holds several services.
func pluginImports(line string) []string {
	var ids []string
	for name, p := range pluginNames([]string{line}) {
		if liveKitMods[p.mod] != "" || pipecatMods[p.mod] != "" || !p.isClass() {
			continue // pyIndex has it, or the call says which
		}
		if cls := p.class(name); cls != "" {
			if id := p.vendor(cls, "", ""); id != "" && !contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	slices.Sort(ids) // a map's own order changes from run to run
	return ids
}

// base: a class on top of the plugin's sends to id too. One on OpenAI's or Azure's may send anywhere, like a class on the
// SDK's own client, and a name can say that it goes to Vertex AI.
func (p pluginName) base(id, name string) bool {
	return p.ns == "" || id != "openai" && id != "azure-openai" && (id != "google-gemini" || !strings.Contains(name, "Vertex"))
}

// pluginCall lists a call on a plugin, with the vendor it sends to. Its option objects send nothing.
func (l *lineScan) pluginCall(p pluginName, c sdkUse) {
	cls := p.class(c.chain)
	if cls == "" || inText(c.pre) {
		return
	}
	id := p.vendor(cls, c.chain, c.args)
	if id == "" {
		return
	}
	lib := "LiveKit Agents"
	if p.ns == pipecatNS {
		lib = "Pipecat"
	}
	v := l.f("vendor-call", id, shorten(c.chain)+"() ("+lib+")")
	switch {
	case strings.Contains(cls, "STT"):
		v.Purpose = "speech-to-text"
	case strings.Contains(cls, "TTS"):
		v.Purpose = "text-to-speech"
	case strings.Contains(cls, "LLM"), strings.HasSuffix(cls, "Model"):
		v.Purpose = "chat / text generation"
	}
	v.byok = keyPassedIn(c.args, l.envLines())
	sdkRedirect(&v, pluginAddrRe.ReplaceAllString(c.args, "base_url="))
	if v.Provider == "openai" {
		v.defEP = "openai" // OPENAI_BASE_URL moves it
		if cls == "OpenAITTS" {
			l.pipecatSpeech(c)
		}
	}
	if !l.vseen[v.Provider] {
		l.vseen[v.Provider] = true
		l.add(v)
	}
}

// pipecatSpeech adds the model Pipecat's OpenAI voice takes when the code names none: tts-1 in 0.0.26 to 0.0.58 and
// gpt-4o-mini-tts in 0.0.59 to 1.19.0. Both end on the same day. Read it again when that day has passed.
// ponytail: a model set later (tts.set_model, an update frame) isn't seen.
func (l *lineScan) pipecatSpeech(c sdkUse) {
	args := quotedBlank(strings.TrimPrefix(c.args, "("))
	if pipecatTTSRe.MatchString(callArgs(args)) {
		return
	}
	f := l.f("model", "openai", "gpt-4o-mini-tts")
	f.ownModel = true
	f.libNote = "Pipecat's OpenAITTSService() is called without a model at " + l.rel + ":" + strconv.Itoa(l.ln) +
		". It uses its default there, gpt-4o-mini-tts in every release from 0.0.59 to 1.19.0. Another model name won't help: Pipecat has OpenAIRealtimeTTSService for the new one, from 1.18.0."
	l.add(f)
}
