package scanner

import (
	"path"
	"regexp"
	"strings"
)

// C, C++ and Arduino sketches get the line rules with Go's comment handling (fileKind). Here is what those rules
// don't know: how a C program sends a request, and a library whose header makes the client.

func cFile(rel string) bool {
	switch strings.ToLower(path.Ext(rel)) {
	case ".c", ".h", ".cpp", ".cc", ".cxx", ".hpp", ".hh", ".ino":
		return true
	}
	return false
}

// cWords: one of them is in every C file that has something for the rules: an address, a key or a token, a model, an
// AI vendor or library. Most files of a database or a game have none, and the rules took ten times as long on them.
var cWords = []string{"://", "api.", "api_key", "api-key", "api_token", "apikey", "auth_token", ".com\"", ".ai\"", ".cn\"", ".io\"", ".dev\"", ".net\"", "openai", "claude",
	"anthropic", "gpt", "gemini", "whisper", "tts-", "chat", "mistral", "deepseek", "qwen", "llama", "embedding", "langfuse", "\"model", "model\\", "setmodel", "sentry_"}

// cUpper: words that are noise in small letters: mcp is in memcpy, _key in every index.
var cUpper = []string{"_KEY", "_TOKEN", "MCP", "LLM", "OTEL"}

// cWorthReading: lines are raw without the comments. A key in a comment counts too.
func cWorthReading(raw, lines []string) bool {
	joined := strings.Join(lines, "\n")
	for _, w := range cUpper {
		if strings.Contains(joined, w) {
			return true
		}
	}
	low := foldLine(joined)
	for _, w := range cWords {
		if strings.Contains(low, w) {
			return true
		}
	}
	return keyRe.in(strings.Join(raw, "\n"), "") != ""
}

var (
	// cReqRe: the code before an address that is the argument of a request or a connection: http.begin(, client->connect(,
	// curl_easy_setopt(curl, CURLOPT_URL, , https_post_json(, QUrl(, httplib::SSLClient cli(, cpr::Url{.
	cReqRe = regexp.MustCompile(`(?:(?:\.|->)\s*(?:begin\w*|connect\w*|setUrl|open|[Gg]et|[Pp]ost|POST|GET|request)\s*\(` +
		`|\bCURLOPT_URL\s*,|\bcurl_url_set\s*\(` +
		`|\b(?:\w+_)?(?:https?_)?(?:post|request|fetch)(?:_\w+)?\s*\(|\b\w*(?:[Hh]ttps?|HTTPS?)_?(?:[Pp]ost|[Gg]et|[Rr]equest)\w*\s*\(` +
		`|\bQ(?:Url|NetworkRequest)(?:\s+\w+)?\s*[({]|\bcpr::Url\s*[({]|\bhttplib::(?:SSL)?Client(?:\s+\w+)?\s*[({])[^;"]*$`)
	// cDeclRe: the function that sends, where it is written down and not called: String https_post_json(const char* url.
	cDeclRe   = regexp.MustCompile(`^\s*(?:static\s+|inline\s+|virtual\s+)*[\w:<>]+[\s*&]+[\w:]+\s*\([^;]*(?:\)\s*(?:const\s*)?\{?|,)\s*$`)
	cNameRe   = regexp.MustCompile(`(?:^\s*#\s*define\s+(\w+)|(?:^|[\s*&])(\w+)\s*(?:\[[^\]]*\]\s*)?=)\s*\(?\s*(?:(?:std::)?\w*[Ss]tring\s*\(|F\s*\()?\s*$`)
	cDefineRe = regexp.MustCompile(`^#\s*define\s+\w+\s`) // no comment: #define CHAT_URL "https://..."
	cListRe   = regexp.MustCompile(`(?:^|[\s*&])(\w+)\s*\[[^\]]*\]\s*=\s*\{[^{}]*$`)
)

// cSent: the address on line i, after pre (valuePrefix), goes into a request in this file: on the spot, or through a name it is given to.
// ponytail: names, not scopes, and two steps (const char* HOST = "..."; String url = HOST; http.begin(url)).
func cSent(lines []string, i int, pre string) bool {
	if inLiteral(pre) {
		return false
	}
	from := max(0, i-30)
	for k := i; k > from; k-- { // the statement the address is part of
		if t := strings.TrimSpace(lines[k-1]); strings.HasSuffix(t, ";") || strings.HasSuffix(t, "}") || strings.HasPrefix(t, "#") {
			from = k
		}
	}
	all := strings.Join(append(append([]string{}, lines[from:i]...), pre), "\n")
	if m := cListRe.FindStringSubmatch(all); m != nil {
		return cNameSent(lines, m[1], 2)
	}
	if k := max(from, i-3); cReqRe.MatchString(strings.Join(append(append([]string{}, lines[k:i]...), pre), "\n")) {
		return true
	}
	if m := cNameRe.FindStringSubmatch(pre); m != nil {
		return cNameSent(lines, m[1]+m[2], 2)
	}
	return false
}

// cNameSent: a request in the file has name as its address.
func cNameSent(lines []string, name string, steps int) bool {
	if steps == 0 || name == "" {
		return false
	}
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
	for _, l := range lines {
		if !strings.Contains(l, name) || cDeclRe.MatchString(l) {
			continue
		}
		for _, at := range re.FindAllStringIndex(l, -1) {
			if pre := l[:at[0]]; inLiteral(pre) {
				continue
			} else if cReqRe.MatchString(pre) {
				return true
			} else if m := cNameRe.FindStringSubmatch(pre); m != nil && m[1]+m[2] != name && cNameSent(lines, m[1]+m[2], steps-1) {
				return true
			}
		}
	}
	return false
}

// cIncludes: the C file includes a header with this name.
func cIncludes(text, header string) bool {
	return regexp.MustCompile(`(?m)^\s*#\s*include\s*[<"](?:[^">]*/)?` + regexp.QuoteMeta(header) + `[">]`).MatchString(text)
}

// cName: the name that the address after pre is given to: const char* HOST = "...", #define HOST "...".
func cName(pre string) string {
	if m := cNameRe.FindStringSubmatch(pre); m != nil {
		return m[1] + m[2]
	}
	return ""
}

// cOAIRe: clients of the OpenAI-ESP32 library, in a file that includes its header: OpenAICreate(key) in C,
// OpenAI openai(key) in C++. cSpeechRe: the speech call of ESP32-audioI2S, audio.openai_speech(key, "tts-1", ...).
var (
	cOAIUseRe  = regexp.MustCompile(`(?m)^\s*#\s*include\s*[<"](?:[\w./-]*/)?OpenAI(?:-ESP32)?\.h[>"]`)
	cOAIRe     = regexp.MustCompile(`\bOpenAICreate\s*\(|^\s*(?:static\s+)?OpenAI\s+\w+\s*[({]|\bnew\s+OpenAI\s*\(`)
	cOAIBaseRe = regexp.MustCompile(`\bOpenAIChangeBaseURL\s*\(\s*[^,]+,\s*([^)]*)`)
	cSpeechRe  = regexp.MustCompile(`(?:\.|->)openai_speech\s*\(`)
)

// cClient: the OpenAI client made on line i. uses: the file includes the library.
func cClient(line string, lines []string, uses bool, f func(kind, prov, match string) Finding) (out []Finding) {
	if at := cSpeechRe.FindStringIndex(line); at != nil && !inText(line[:at[0]]) {
		return []Finding{f("vendor-call", "openai", "openai_speech()")}
	}
	at := cOAIRe.FindStringIndex(line)
	if !uses || at == nil || inText(line[:at[0]]) {
		return nil
	}
	host, port, set := "", "", false
	for _, l := range lines { // another server, set after the client is made
		if m := cOAIBaseRe.FindStringSubmatch(l); m != nil {
			if host, port, set, _ = baseURL("base_url=" + m[1]); host == "" {
				return nil // from a setting: OpenAI stays a mention, with the models
			}
			break
		}
	}
	return []Finding{carrierCall(f, "OpenAI-ESP32", host, port, set)}
}
