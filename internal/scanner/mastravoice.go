package scanner

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Mastra has an npm package per voice vendor: voice: new OpenAIVoice() from @mastra/voice-openai. The class sends to
// its vendor by itself, so the file names no SDK and no host. Read 2027-01-01 in the packages on npm and on main.
// ponytail: Murf, Gladia, PlayAI, Inworld and ModelsLab have such a package too, and no row in rules.go yet.

// mastraVoice: what stands behind @mastra/voice-, and its vendor. Not in the NPM lists of rules.go: the public Semgrep
// rules are made from those.
var mastraVoice = map[string]string{
	"aws-nova-sonic": "bedrock", "azure": "azure-speech", "cloudflare": "cloudflare-ai", "deepgram": "deepgram", "elevenlabs": "elevenlabs",
	"google": "google-tts", "google-gemini-live": "google-gemini", "mistral": "mistral", "openai": "openai", "openai-realtime": "openai",
	"sarvam": "sarvam", "speechify": "speechify", "xai-realtime": "xai",
}

// mastraVoiceSide: one half of OpenAIVoice, and the model it takes when it gets none: the same in all 53 releases
// from 0.1.0 (February 24, 2025) to 0.13.6 (December 17, 2026). Read them again when a date has passed.
type mastraVoiceSide struct {
	what, model string
	arg         *regexp.Regexp // its settings in the constructor
	role        *regexp.Regexp // the place in a CompositeVoice that only uses this half, up to the value
}

var mastraVoiceSides = [2]mastraVoiceSide{
	{"speech", "tts-1", regexp.MustCompile(`\bspeechModel\b\s*(:\s*\{)?`), regexp.MustCompile(`\b(?:output|speakProvider)\s*:\s*(?:new\s+)?([\w$]*)$`)},
	{"listening", "whisper-1", regexp.MustCompile(`\blisteningModel\b\s*(:\s*\{)?`), regexp.MustCompile(`\b(?:input|listenProvider)\s*:\s*(?:new\s+)?([\w$]*)$`)},
}

var (
	mastraVoiceRe = regexp.MustCompile(`\{([^{}]*)\}\s*(?:from\s*|=\s*(?:await\s+import|require)\(\s*)["']@mastra/voice-(openai|google|google-gemini-live)["']`)
	mastraUseRe   = regexp.MustCompile(`([\w$]+)\??\.(speak|listen)\(`)
	mastraOpenRe  = regexp.MustCompile(`\.\.\.|\b(?:name|options|baseURL)\b`) // a model is given, or something we can't see
)

// mastraVoices adds what the import alone doesn't say: Google's second vendor, Vertex AI, and the models OpenAIVoice picks.
func (s *fileScan) mastraVoices() {
	var code string
	built := false // the file builds an OpenAIVoice, under any name
	defer func() { s.voiceUses(built) }()
	for _, m := range mastraVoiceRe.FindAllStringSubmatch(strings.Join(joinJSImports(s.bind), "\n"), -1) {
		for _, part := range strings.Split(strings.ReplaceAll(m[1], ":", " as "), ",") {
			fs := strings.Fields(part)
			if len(fs) == 0 || fs[0] != "OpenAIVoice" && fs[0] != "GoogleVoice" && fs[0] != "GeminiLiveVoice" {
				continue
			}
			if code == "" {
				code = quotedBlank(strings.Join(s.lines, "\n"))
			}
			for _, at := range regexp.MustCompile(`\bnew\s+`+regexp.QuoteMeta(fs[len(fs)-1])+`\(`).FindAllStringIndex(code, maxCallsPerFn) {
				if len(s.out) >= maxPerFile {
					s.cut = true
					return
				}
				line := 1 + strings.Count(code[:at[0]], "\n")
				if fs[0] == "GoogleVoice" { // one class, two Google APIs
					s.add(Finding{File: s.rel, Line: line, Provider: "google-speech", Kind: "vendor-call", Match: "GoogleVoice() (Mastra)", Purpose: "speech"})
					continue
				}
				if fs[0] == "GeminiLiveVoice" {
					for i := range s.out {
						if f := &s.out[i]; f.Line == line && f.Kind == "vendor-call" && f.Provider == "google-gemini" && csVertexRe.MatchString(callArgs(code[at[1]:])) {
							f.Provider = "google-vertex"
						}
					}
					continue
				}
				built = true
				s.openAIVoice(code, at[0], at[1], line)
			}
		}
	}
}

// openAIVoice: new OpenAIVoice(...) at from, its arguments start at args.
func (s *fileScan) openAIVoice(code string, from, args, line int) {
	given := strings.TrimSpace(callArgs(code[args:]))
	if given != "" && !strings.HasPrefix(given, "{") {
		return // settings from elsewhere
	}
	var body [2]string // the settings of each half
	var has [2]bool
	rest := given
	for i, side := range mastraVoiceSides {
		m := side.arg.FindStringSubmatchIndex(given)
		if m == nil {
			continue
		}
		has[i], body[i] = true, "..." // a variable: may have a model
		if m[2] >= 0 {
			body[i] = callArgs(given[m[1]:])
			rest = strings.Replace(rest, body[i], "", 1)
		}
	}
	if strings.Contains(rest, "...") {
		return
	}
	for i, side := range mastraVoiceSides {
		// The constructor wants a key for both halves, also if the app only listens (blinko).
		f := Finding{File: s.rel, Line: line, Provider: "openai", Kind: "model", Match: side.model, ownModel: true, voice: side.what, needUse: has[1-i],
			libNote: "Mastra's OpenAIVoice() is built without a " + side.what + " model at " + s.rel + ":" + strconv.Itoa(line) +
				". It uses its default there, " + side.model + " in every release up to 0.13.6."}
		if s.voiceRole(code, from, 1-i) || mastraOpenRe.MatchString(body[i]) {
			continue
		}
		if s.voiceRole(code, from, i) {
			f.voice, f.needUse = "", false
		}
		s.add(f)
	}
}

// voiceUses notes which half of a voice the file uses: agent.voice.speak(text). all: take any name, the voice is built here.
func (s *fileScan) voiceUses(all bool) {
	for i, l := range s.lines {
		if !strings.Contains(l, ".speak(") && !strings.Contains(l, ".listen(") || len(l) > maxLineBytes {
			continue
		}
		for _, m := range mastraUseRe.FindAllStringSubmatch(l, -1) {
			who := strings.ToLower(m[1])
			if !strings.Contains(who, "voice") && (!all || who == "app" || who == "speechsynthesis" || strings.HasSuffix(who, "server")) {
				continue
			}
			half := "speech"
			if m[2] == "listen" {
				half = "listening"
			}
			s.add(Finding{File: s.rel, Line: i + 1, Kind: "voice-use", voice: half}) // read by settleVoices, never output
		}
	}
}

// settleVoices drops the default of a half that the package doesn't use. An app that shows neither keeps both: Mastra's
// own server has a route for each.
func settleVoices(all []Finding) []Finding {
	used := map[[2]string]bool{}
	for _, f := range all {
		if f.Kind == "voice-use" {
			used[[2]string{f.pkg, f.voice}] = true
		}
	}
	return slices.DeleteFunc(all, func(f Finding) bool {
		if f.voice == "" || f.Kind == "voice-use" {
			return f.Kind == "voice-use"
		}
		other := "speech"
		if f.voice == other {
			other = "listening"
		}
		return !used[[2]string{f.pkg, f.voice}] && (f.needUse || used[[2]string{f.pkg, other}])
	})
}

var mastraNamedRe = regexp.MustCompile(`([\w$]+)\s*(?::\s*[\w$.]+\s*)?=\s*$`)

// voiceRole: the voice built at from is that half of a CompositeVoice, in place or by its name.
func (s *fileScan) voiceRole(code string, from, half int) bool {
	before := code[strings.LastIndexByte(code[:from], '\n')+1 : from]
	if mastraVoiceSides[half].role.MatchString(before) {
		return true
	}
	n := mastraNamedRe.FindStringSubmatch(before)
	if n == nil {
		return false
	}
	for _, m := range regexp.MustCompile(`\b`+regexp.QuoteMeta(n[1])+`\b`).FindAllStringIndex(code[from:], maxCallsPerFn) {
		if r := mastraVoiceSides[half].role.FindStringSubmatch(code[max(0, from+m[0]-60) : from+m[1]]); r != nil && r[1] == n[1] {
			return true
		}
	}
	return false
}
