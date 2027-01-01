package scanner

import (
	"regexp"
	"strconv"
	"strings"
)

// ElevenLabs picks a model when a music or sound effects call names none. Both of those models have an end date, and a
// search for their names finds nothing in such code. Read 2027-01-01 in its API reference (music/compose, stream and
// compose-detailed, text-to-sound-effects/convert).
// ponytail: Python, JavaScript and TypeScript, with the body written out in the same file. A body from elsewhere stays
// silent: it may have a model. Read the defaults again when a date has passed, ElevenLabs may move them.

type elevenAPI struct {
	name, model string
	call        *regexp.Regexp // up to and with the bracket of the SDK call
	url         *regexp.Regexp // the address as a string, from its quote to its quote
	key         *regexp.Regexp // the field a request can't do without
}

var elevenAPIs = []elevenAPI{
	{"sound effects", "eleven_text_to_sound_v2",
		regexp.MustCompile(`\.(?:text_to_sound_effects|textToSoundEffects)\.convert\(`),
		regexp.MustCompile("[\"'`](?:https://api\\.(?:\\w+\\.residency\\.)?elevenlabs\\.io/v1|\\$?\\{[\\w.]+\\}(?:/v1)?|/v1)/sound-generation(?:\\?[^\"'`\\n]*)?[\"'`]"),
		regexp.MustCompile(`[{(,\s]["']?text["']?\s*[:=,}]`)},
	{"music", "music_v1",
		regexp.MustCompile(`\.music\.(?:compose|stream|compose_detailed|composeDetailed)\(`),
		regexp.MustCompile("[\"'`]https://api\\.(?:\\w+\\.residency\\.)?elevenlabs\\.io/v1/music(?:/stream|/detailed)?(?:\\?[^\"'`\\n]*)?[\"'`]"),
		regexp.MustCompile(`[{(,\s]["']?(?:prompt|composition_?[pP]lan)["']?\s*[:=,}]`)},
}

var (
	elevenModelRe  = regexp.MustCompile(`(?i)model_?id`)
	elevenSpreadRe = regexp.MustCompile(`(?:\.\.\.|\*\*)\s*[\w$]`) // fields from elsewhere; ...(d ? {x: d} : {}) shows its own
	elevenNamedRe  = regexp.MustCompile(`([\w$]+)\s*(?::\s*[\w.<>\[\], ]{1,60})?=\s*(?:new\s+URL\(\s*)?f?$`)
	elevenBodyRe   = regexp.MustCompile(`([\w$]+)[ \t]*(?::[ \t]*[\w.<>\[\], ]{1,60})?=[ \t]*(?:JSON\.stringify\(\s*|json\.dumps\(\s*)?\{`)
	elevenTextRe   = regexp.MustCompile(`([\w$]+)[ \t]*=[ \t]*(?:JSON\.stringify|json\.dumps)\(\s*([\w$]+)\s*[,)]`)
)

// elevenDefaults adds the model ElevenLabs takes for each music or sound effects call that names none.
func (s *fileScan) elevenDefaults() {
	known := false
	for _, f := range s.out {
		known = known || f.Provider == "elevenlabs"
	}
	if !known {
		return
	}
	src := strings.Join(s.lines, "\n")
	code := quotedBlank(src)
	for _, api := range elevenAPIs {
		var opens []int // where the arguments of a call start
		for _, m := range api.call.FindAllStringIndex(code, maxCallsPerFn) {
			opens = append(opens, m[1])
		}
		for _, m := range api.url.FindAllStringIndex(src, maxCallsPerFn) {
			if n := elevenNamedRe.FindStringSubmatch(src[strings.LastIndexByte(src[:m[0]], '\n')+1 : m[0]]); n != nil {
				opens = append(opens, callsWith(src, n[1])...)
			} else if at := openBefore(code, m[0]); at > 0 {
				opens = append(opens, at)
			}
		}
		for _, at := range opens {
			if len(s.out) >= maxPerFile {
				s.cut = true
				return
			}
			if !api.noModel(src, code, at) {
				continue
			}
			line := 1 + strings.Count(src[:at], "\n")
			s.add(Finding{File: s.rel, Line: line, Provider: "elevenlabs", Kind: "model", Match: api.model, ownModel: true,
				libNote: "ElevenLabs' " + api.name + " API is called without a model at " + s.rel + ":" + strconv.Itoa(line) +
					". It uses its default there, " + api.model + " on January 1, 2027. ElevenLabs says to set model_id yourself."})
		}
	}
}

// noModel: the body of the call whose arguments start at from is in sight, and it has no model.
func (a elevenAPI) noModel(src, code string, from int) bool {
	end := from + len(callArgs(code[from:]))
	if k := a.key.FindStringIndex(src[from-1 : end]); k != nil {
		return settled(src, code, from-1+k[0]+1)
	}
	// The body has a name: the last object of that name before the call, in the same block.
	words := map[string]bool{}
	for _, w := range wordRe.FindAllString(code[from:end], -1) {
		words[w] = true
	}
	for _, m := range elevenTextRe.FindAllStringSubmatch(code[:from], -1) { // data = json.dumps(payload)
		if words[m[1]] {
			words[m[2]] = true
		}
	}
	defs := elevenBodyRe.FindAllStringSubmatchIndex(code[:from], -1)
	for i := len(defs) - 1; i >= 0; i-- {
		d := defs[i]
		name := code[d[2]:d[3]]
		if !words[name] {
			continue
		}
		body := src[d[1]-1 : min(len(src), d[1]+len(callArgs(code[d[1]:]))+1)] // with its brackets: { text }
		k := a.key.FindStringIndex(body)
		if k == nil {
			continue
		}
		between := src[d[1]:from]
		return settled(src, code, d[1]-1+k[0]+1) && !elevenModelRe.MatchString(between) && sameBlock(code, d[2], from) &&
			!regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`(?:\.update\(|\[\s*[^"'\s])|assign\(\s*`+regexp.QuoteMeta(name)+`\b`).MatchString(between)
	}
	return false
}

var wordRe = regexp.MustCompile(`[\w$]+`)

// settled: the object or argument list around at names no model and takes no fields from elsewhere.
func settled(src, code string, at int) bool {
	open := openBefore(code, at)
	end := open + len(callArgs(code[open:]))
	return !elevenModelRe.MatchString(src[open:end]) && !elevenSpreadRe.MatchString(code[open:end])
}

// openBefore: the place behind the bracket that is open at at, 0 if there is none.
func openBefore(code string, at int) int {
	for i, depth := at-1, 0; i >= 0 && i > at-64<<10; i-- {
		switch code[i] {
		case ')', ']', '}':
			depth++
		case '(', '[', '{':
			if depth--; depth < 0 {
				return i + 1
			}
		}
	}
	return 0
}

// callsWith: where the arguments start of each call that gets name first, or after the method: post(url, ...),
// request("POST", url, ...), fetch(url.toString(), ...), fetch(`${API}?x=y`, ...).
func callsWith(src, name string) (at []int) {
	n := regexp.QuoteMeta(name)
	re := regexp.MustCompile(`\(\s*(?:["'][^"'\n]*["']\s*,\s*)?(?:url\s*=\s*)?(?:` + n + `(?:\.toString\(\)|\.href)?|str\(` + n + `\)|f?["` + "`" + `']\$?\{` + n + `\}(?:\?[^"'` + "`" + `\n]*)?["'` + "`" + `])\s*,`)
	for _, m := range re.FindAllStringIndex(src, maxCallsPerFn) {
		at = append(at, m[0]+1)
	}
	return at
}

// sameBlock: no line between from and to is further left than the line of from.
func sameBlock(code string, from, to int) bool {
	start := strings.LastIndexByte(code[:from], '\n') + 1
	lines := strings.Split(code[start:to], "\n")
	for _, l := range lines[1:] {
		if t := strings.TrimSpace(l); t != "" && indentOf(l) < indentOf(lines[0]) {
			return false
		}
	}
	return true
}

// quotedBlank blanks the text of strings, byte for byte, in Python and JavaScript without comments. The quotes stay.
// ponytail: the code in an f-string or a template is blanked too, and a quote in a JavaScript regexp ends with its line.
func quotedBlank(src string) string {
	b := []byte(src)
	for i := 0; i < len(b); i++ {
		if b[i] != '"' && b[i] != '\'' && b[i] != '`' {
			continue
		}
		delim := src[i : i+1]
		if t := strings.Repeat(delim, 3); delim != "`" && strings.HasPrefix(src[i:], t) {
			delim = t
		}
		for i += len(delim); i < len(b) && !strings.HasPrefix(src[i:], delim); i++ {
			if b[i] == '\n' && len(delim) == 1 && delim != "`" {
				break
			}
			if b[i] == '\\' && i+1 < len(b) {
				b[i] = ' '
				i++
			}
			if b[i] != '\n' {
				b[i] = ' '
			}
		}
		i += len(delim) - 1
	}
	return string(b)
}
