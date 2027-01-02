package scanner

import (
	"os"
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
	// .url = and .uri = are the configs of esp_http_client and esp_websocket_client, PostSearch("Tavily", a helper.
	cReqRe = regexp.MustCompile(`(?:(?:\.|->)\s*(?:begin\w*|connect\w*|setUrl|[Oo]pen|[Gg]et|[Pp]ost|POST|GET|request)\s*\(` +
		`|(?:^|[\s{,]|\w)\.ur[li]\s*=|\bCURLOPT_URL\s*,|\bcurl_url_set\s*\(` +
		`|\b(?:\w+_)?(?:https?_)?(?:post|request|fetch)(?:_\w+)?\s*\(|\b(?:Post|Fetch)(?:Json|JSON|Search|Chat|Request|Data)?\s*\(|\b\w*(?:[Hh]ttps?|HTTPS?)_?(?:[Pp]ost|[Gg]et|[Rr]equest)\w*\s*\(` +
		`|\bQ(?:Url|NetworkRequest)(?:\s+\w+)?\s*[({]|\bcpr::Url\s*[({]|\bhttplib::(?:SSL)?Client(?:\s+\w+)?\s*[({])(?:[^;"]|"[^"\\]*"\s*,)*$`)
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
	for _, name := range cGivenTo(lines, i, pre) {
		if cNameSent(lines, name, 2) {
			return true
		}
	}
	return false
}

var (
	// cFieldRe: what a value is given to, when it isn't a plain constant: c->url = strdup(, url = custom ? custom : .
	cFieldRe = regexp.MustCompile(`(\w+)\s*=\s*(?:[^;=][^;]*[?:]\s*)?\(?\s*(?:\w*(?:strdup|String|string)\s*\(\s*|(?:std|fmt)::format\s*\(\s*"(?:\{\}|https?://)[^"]*"\s*,\s*)?(?:\w+(?:\.|->))*$`)
	// cCopyRe: the buffer a value is written into: snprintf(c->url, n, ; strlcpy(url, ; snprintf(url, n, "%s/chat", .
	cCopyRe = regexp.MustCompile(`\b(?:v?as|v?sn?)printf(?:_P)?\s*\(\s*&?(?:\w+(?:\.|->))*(\w+)\s*,(?:[^";]*"(?:%s|https?://)[^"]*"\s*,)?[^";]*$` +
		`|\bstrn?l?cpy\s*\(\s*(?:\w+(?:\.|->))*(\w+)\s*,[^";]*$`)
	// cParamRe: the name is a parameter where the function is written down: const char *url.
	cParamRe = regexp.MustCompile(`\b(?:char|[Ss]tring|string_view|QUrl)\s*(?:const\s*)?[*&\s]+(?:const\s+)?$`)
	// cHeadRe: the first line of a function that returns something: const char *url_for(const char *p) {.
	cHeadRe   = regexp.MustCompile(`^\s*(?:[\w:<>]+[\s*&]+)+(?:\w+::)*(\w+)\s*\([^;{}]*\)\s*(?:const|override|final|noexcept|\s)*(?:\{|$)`)
	cReturnRe = regexp.MustCompile(`\breturn\s*\(?\s*(?:\w*[Ss]tring\s*\(\s*|F\s*\(\s*)?$`)
	cNoHeadRe = regexp.MustCompile(`^\s*(?:\}\s*)?(?:else|return|new|case|throw)\b`)
)

// cGivenTo: the names that the value after pre on line i goes to. A function that returns it is one of them.
func cGivenTo(lines []string, i int, pre string) (names []string) {
	if m := cNameRe.FindStringSubmatch(pre); m != nil {
		names = append(names, m[1]+m[2])
	} else if m := cFieldRe.FindStringSubmatch(pre); m != nil {
		names = append(names, m[1])
	}
	if all := cCallStart(lines, i, pre); all != pre || strings.Contains(pre, "(") {
		if m := cCopyRe.FindStringSubmatch(all); m != nil {
			names = append(names, m[1]+m[2])
		} else if m := cNameRe.FindStringSubmatch(all); m != nil && m[1] != "" && len(names) == 0 {
			names = append(names, m[1])
		}
	}
	if fn := cReturnedBy(lines, i, pre); fn != "" {
		names = append(names, fn)
	}
	return names
}

// cModelsRe: the code after a Gemini address that ends in /models/: the model follows, so it is no list of models.
var cModelsRe = regexp.MustCompile(`^"\s*(?:\+|\w|\))`)

// cModelList: the address is a list of models, in a C file.
func cModelList(u *urlRead) bool {
	return modelListPathRe.MatchString(u.path) && !(u.id == "google-gemini" && cModelsRe.MatchString(u.text[u.at[1]:]))
}

// cCallStart: pre with the lines before it, while they end inside the brackets of a call.
func cCallStart(lines []string, i int, pre string) string {
	for k := i - 1; k >= max(0, i-6); k-- {
		t := strings.TrimSpace(lines[k])
		if strings.HasPrefix(t, "#") && strings.HasSuffix(t, "\\") { // #define CHAT_URL \
			return strings.TrimRight(t, "\\ \t") + " " + pre
		}
		if !strings.HasSuffix(t, "(") && !strings.HasSuffix(t, ",") {
			break
		}
		pre = lines[k] + "\n" + pre
	}
	return pre
}

// cReturnedBy: the function that returns the value after pre on line i ("" if none).
func cReturnedBy(lines []string, i int, pre string) string {
	if !cReturnRe.MatchString(pre) {
		return ""
	}
	if m := cHeadRe.FindStringSubmatch(pre); m != nil && !cNoHeadRe.MatchString(pre) {
		return m[1] // String url() { return "https://..."; }
	}
	for k, ind := i-1, indentOf(lines[i]); k >= max(0, i-60) && ind > 0; k-- {
		t := strings.TrimSpace(lines[k])
		if t == "" || t == "{" || indentOf(lines[k]) >= ind {
			continue
		}
		if ind = indentOf(lines[k]); cNoHeadRe.MatchString(t) {
			continue
		}
		if m := cHeadRe.FindStringSubmatch(lines[k]); m != nil {
			return m[1]
		}
	}
	return ""
}

// cNameSent: a request in the file has name as its address.
func cNameSent(lines []string, name string, steps int) bool {
	if steps == 0 || name == "" {
		return false
	}
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
	for i, l := range lines {
		if !strings.Contains(l, name) || cDeclRe.MatchString(l) {
			continue
		}
		for _, at := range re.FindAllStringIndex(l, -1) {
			pre := l[:at[0]]
			if inLiteral(pre) || cParamRe.MatchString(pre) {
				continue
			}
			if cReqRe.MatchString(pre) || cReqRe.MatchString(cCallStart(lines, i, pre)) {
				return true
			}
			for _, to := range cGivenTo(lines, i, pre) {
				if to != name && cNameSent(lines, to, steps-1) {
					return true
				}
			}
		}
	}
	return false
}

// cIncludes: the C file includes a header with this name.
func cIncludes(text, header string) bool {
	return regexp.MustCompile(`(?m)^\s*#\s*include\s*[<"](?:[^">]*/)?` + regexp.QuoteMeta(header) + `[">]`).MatchString(text)
}

// cReaches: the C file s (its text and its code lines) includes the file that def belongs to, itself or in its own
// header, and sends what name holds or returns. fn: name is a function, and a class in chat.cpp is included as chat.h.
func cReaches(s srcFile, src []srcFile, text string, lines []string, def, name string, fn bool) bool {
	if !cNameSent(lines, name, 2) {
		return false
	}
	base := path.Base(def)
	if !fn {
		return cIncludes(text, base)
	}
	stem := strings.TrimSuffix(base, path.Ext(base))
	own := strings.TrimSuffix(s.rel, path.Ext(s.rel))
	for _, h := range src { // its own header, only if the scan reads it: a link can lead out of the repo
		if h.rel != s.rel && cFile(h.rel) && strings.TrimSuffix(h.rel, path.Ext(h.rel)) == own {
			if data, err := os.ReadFile(h.p); err == nil {
				text += "\n" + string(decodeText(data))
			}
		}
	}
	return cIncludes(text, stem+".h") || cIncludes(text, stem+".hpp") || cIncludes(text, stem+".hh")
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
