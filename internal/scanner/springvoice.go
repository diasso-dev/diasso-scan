package scanner

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Spring AI hands an app a ready speech or transcription model: voice.call("hi") on an OpenAiAudioSpeechModel. The file
// names no host and no SDK of OpenAI, and the model is Spring AI's default unless the app sets one. Read 2027-01-01 in
// the sources of all 49 releases on Maven Central, 1.0.0-M5 to 2.1.1. Read them again when a date has passed.
// ponytail: OpenAI only. A model set anywhere in the repo keeps the default quiet, also if it's for another app there.

type springHalf struct {
	what, class, purpose string
	imp                  *regexp.Regexp // the file means OpenAI's class, not another vendor's behind the same interface
	java, kotlin         *regexp.Regexp // a variable of the class or its interface
	options              map[string]bool
}

var springHalves = [2]springHalf{
	{"speech", "OpenAiAudioSpeechModel", "text-to-speech", regexp.MustCompile(`(?m)^\s*import\s+org\.springframework\.ai\.openai\.(?:OpenAiAudioSpeech|audio\.speech\.)`),
		regexp.MustCompile(`\b(?:OpenAiAudioSpeechModel|(?:Streaming)?(?:TextTo)?SpeechModel)\s+(\w+)\s*[;,)=]`),
		regexp.MustCompile(`\b(\w+)\s*:\s*(?:OpenAiAudioSpeechModel|(?:Streaming)?(?:TextTo)?SpeechModel)\b`),
		map[string]bool{"OpenAiAudioSpeechOptions": true, "TextToSpeechOptions": true}},
	{"transcription", "OpenAiAudioTranscriptionModel", "speech-to-text", regexp.MustCompile(`(?m)^\s*import\s+org\.springframework\.ai\.openai\.OpenAiAudioTranscription`),
		regexp.MustCompile(`\b(?:OpenAiAudio)?TranscriptionModel\s+(\w+)\s*[;,)=]`),
		regexp.MustCompile(`\b(\w+)\s*:\s*(?:OpenAiAudio)?TranscriptionModel\b`),
		map[string]bool{"OpenAiAudioTranscriptionOptions": true, "AudioTranscriptionOptions": true}},
}

// springVoiceRange: the releases that take the model when none is set.
var springVoiceRange = map[string]string{"tts-1": "from 1.0.0-M5 to 1.1.0-M3", "gpt-4o-mini-tts": "from 1.1.0-M4 to 2.1.1", "whisper-1": "from 1.0.0-M5 to 2.1.1"}

var springVoiceConst = map[string]string{"TTS_1": "tts-1", "TTS_1_HD": "tts-1-hd", "GPT_4_O_MINI_TTS": "gpt-4o-mini-tts", "WHISPER_1": "whisper-1",
	"GPT_4O_TRANSCRIBE": "gpt-4o-transcribe", "GPT_4O_MINI_TRANSCRIBE": "gpt-4o-mini-transcribe"}

var (
	springOldRe     = regexp.MustCompile(`(?m)^\s*import\s+org\.springframework\.ai\.openai\.audio\.speech\.`) // gone in 1.1.0
	springNewRe     = regexp.MustCompile(`(?m)^\s*import\s+org\.springframework\.ai\.audio\.tts\.|\bOpenAiAudioSpeechOptions\.(?:Voice|AudioResponseFormat)\b`)
	springBuilderRe = regexp.MustCompile(`\b([A-Z]\w*)\s*\.\s*builder\(\)`)
	springStepRe    = regexp.MustCompile(`^\s*\.\s*\w+\(`)
	springSetRe     = regexp.MustCompile(`\.\s*(?:model|withModel|setModel)\(`)
	springConstRe   = regexp.MustCompile(`\.\s*(?:model|withModel|setModel)\(\s*(?:OpenAiAudioApi\s*\.\s*)?(?:TtsModel|WhisperModel|TranscriptionModels)\s*\.\s*(\w+)`)
	springAddrRe    = regexp.MustCompile(`\b(?:baseUrl|withBaseUrl|setBaseUrl|deploymentName|microsoftDeploymentName)\(|\bnew\s+OpenAiAudioApi\(\s*[^(),]+,`)
	springKeyAudio  = regexp.MustCompile(`^spring\.ai\.openai\.(?:audio\.(speech|transcription)\.)?(?:options\.)?(?:(model)|base-?url|(?:microsoft-?)?deployment-?name)$`)
	springEnvRe     = regexp.MustCompile(`\bSPRING_AI_OPENAI_(?:AUDIO_(SPEECH|TRANSCRIPTION)_)?(?:OPTIONS_)?(?:(MODEL)|BASE_?URL)\b`)
	springVersionRe = regexp.MustCompile(`(?i)(?:spring-?ai[\w.-]*version\W{1,12}|\bspring-?ai\s*=\s*["']|\bspring-ai(?:-[\w-]+)?:|<artifactId>spring-ai-bom</artifactId>\s*<version>)(\d+\.\d+\.\d+[\w.-]*)`)
)

// springVoice notes what a file says about Spring AI's voice models. settleSpring puts the files together: the model and
// the address often stand in application.yml. Kinds read there and never output: spring-set (a model is set),
// spring-addr (an address we can't follow), spring-moved (another vendor's), spring-version.
func (s *fileScan) springVoice() {
	note := func(kind, half, match string) {
		s.add(Finding{File: s.rel, Kind: kind, spring: strings.ToLower(half), Match: match})
	}
	if base := strings.ToLower(path.Base(s.rel)); s.kind == "jvm" || base == "gradle.properties" {
		for _, m := range springVersionRe.FindAllStringSubmatch(strings.Join(s.raw, "\n"), maxCallsPerFn) {
			note("spring-version", "", m[1])
		}
	}
	if s.kind == "config" || s.kind == "env" {
		for _, l := range s.lines {
			if m := springEnvRe.FindStringSubmatch(l); m != nil && (m[2] == "" || m[1] != "") {
				note(map[bool]string{true: "spring-set", false: "spring-addr"}[m[2] != ""], m[1], "")
			}
		}
	}
	if !jvmFile(s.rel) {
		return
	}
	src := strings.Join(s.lines, "\n")
	if !strings.Contains(src, "org.springframework.ai.") || !strings.Contains(src, "OpenAiAudio") && !springOldRe.MatchString(src) {
		return
	}
	code := quotedBlank(src)
	if springAddrRe.MatchString(code) {
		note("spring-addr", "", "")
	}
	// A builder's .model(...) belongs to its own class. What is left after the builders is a setter or a kept builder.
	rest := []byte(code)
	var set [2]bool
	for _, m := range springBuilderRe.FindAllStringSubmatchIndex(code, maxCallsPerFn) {
		end := m[1]
		for {
			step := springStepRe.FindStringIndex(code[end:])
			if step == nil {
				break
			}
			end += step[1]
			end = min(len(code), end+len(callArgs(code[end:]))+1)
		}
		for i, h := range springHalves {
			set[i] = set[i] || h.options[code[m[2]:m[3]]] && springSetRe.MatchString(code[m[1]:end])
		}
		for i := m[0]; i < end; i++ {
			if rest[i] != '\n' {
				rest[i] = ' '
			}
		}
	}
	loose := springSetRe.Match(rest)
	line := func(at int) int { return 1 + strings.Count(code[:at], "\n") }
	for i, h := range springHalves {
		for name := range h.options {
			set[i] = set[i] || loose && strings.Contains(code, name)
		}
		if set[i] {
			note("spring-set", h.what, "")
		}
		if !h.imp.MatchString(src) {
			continue
		}
		for _, n := range append(h.java.FindAllStringSubmatch(code, 20), h.kotlin.FindAllStringSubmatch(code, 20)...) {
			at := regexp.MustCompile(`\b` + n[1] + `\s*\.\s*(?:call|stream|transcribe)\(`).FindStringIndex(code)
			if at == nil {
				continue
			}
			model := "whisper-1"
			if i == 0 {
				model = ""
				if springOldRe.MatchString(src) {
					model = "tts-1"
				} else if springNewRe.MatchString(src) {
					model = "gpt-4o-mini-tts"
				}
			}
			s.add(Finding{File: s.rel, Line: line(at[0]), Provider: "openai", Kind: "vendor-call", Match: h.class + " (Spring AI)", Purpose: h.purpose, spring: h.what})
			s.add(Finding{File: s.rel, Line: line(at[0]), Provider: "openai", Kind: "model", Match: model, ownModel: true, spring: h.what, libNote: h.class})
			break
		}
	}
	for _, m := range springConstRe.FindAllStringSubmatchIndex(code, maxCallsPerFn) {
		if id := springVoiceConst[code[m[2]:m[3]]]; id != "" {
			s.add(Finding{File: s.rel, Line: line(m[2]), Provider: "openai", Kind: "model", Match: id, ownModel: true, spring: "named"})
		}
	}
}

// settleSpring keeps a default only if nothing in the repo sets the model, and the vendor only if nothing moves the address.
func settleSpring(all []Finding) []Finding {
	set, addr, moved, version := map[string]bool{}, map[string]bool{}, false, ""
	for _, f := range all {
		switch f.Kind {
		case "spring-set":
			set[f.spring] = true
		case "spring-addr":
			addr[f.spring] = true
		case "spring-moved":
			moved = true
		case "spring-version":
			if version != "" && version != f.Match {
				version = "*" // several apps
			} else {
				version = f.Match
			}
		}
	}
	out := all[:0]
	for _, f := range all {
		if f.Kind == "spring-set" || f.Kind == "spring-addr" || f.Kind == "spring-moved" || f.Kind == "spring-version" {
			continue
		}
		if f.spring != "" {
			if (addr[""] || addr[f.spring]) && !moved || moved && f.Kind == "model" {
				continue
			}
			if moved {
				f.defEP = "spring-openai" // only then: an address for the chat alone doesn't move the voice
			}
			if f.libNote != "" {
				old := strings.HasPrefix(version, "1.0.") || strings.HasPrefix(version, "1.1.0-M") && version != "1.1.0-M4"
				switch {
				case f.Match == "tts-1" && version == "1.1.0-M4", f.Match == "" && version != "" && version != "*" && !old:
					f.Match = "gpt-4o-mini-tts"
				case f.Match == "" && old:
					f.Match = "tts-1"
				}
				if f.Match == "" || set[f.spring] {
					continue
				}
				f.libNote = "Spring AI's " + f.libNote + " is called without a model at " + f.File + ":" + strconv.Itoa(f.Line) + ". It uses its default there, " +
					f.Match + " in every release " + springVoiceRange[f.Match] + ", unless your settings outside this repo name one."
			}
		}
		out = append(out, f)
	}
	return out
}
