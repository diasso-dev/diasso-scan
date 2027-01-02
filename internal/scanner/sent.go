package scanner

import (
	"regexp"
	"strings"
)

// keyNear: an API key or Authorization header within a few lines of line i.
// ponytail: a fixed window (6 before, 8 after), no data flow; an unrelated
// key name next to a public model-list constant also counts.
func keyNear(lines []string, i int) bool {
	for _, l := range lines[max(0, i-6):min(len(lines), i+9)] {
		if keyNearRe.MatchString(l) {
			return true
		}
	}
	return false
}

var keyNearRe = regexp.MustCompile(`(?i)authorization|bearer|api[_-]?key`)

// settleSent decides the endpoints assigned to a name: sent when the name
// reaches a request or base-URL argument on another line of the file
// (OPEN_ROUTER_BASE_URL used as base_url=..., vertexURL in http.Post(...)).
// Otherwise a vendor host is a "host" mention and an unlisted one is dropped.
func settleSent(out []Finding, lines []string) []Finding {
	kept, sentHost := out[:0], map[string]bool{}
	for _, f := range out {
		if f.Kind == "endpoint" && f.assign != "" {
			unlisted := strings.HasPrefix(f.Provider, "endpoint:")
			// A consumer web host counts only as a request URL, never through a
			// url-named key, as in sentAt: `? CLAUDE_USAGE_URL : ...` in a ternary
			// reads like a key (Onlook's account links, field test 1219 #1).
			if j := nameSent(f.assign, f.Line-1, lines, (!unlisted || apiURLRe.MatchString(f.Match)) && !webHost(f.Match)); j < 0 {
				if unlisted || webHost(f.Match) {
					continue
				}
				if topLevel(lines, f.Line-1, f.assign) {
					f.xname, f.xregion = f.assign, f.Region
				}
				f.Kind, f.Region = "host", ""
			} else if unlisted && (!f.aiSig && !aiCallSite(lines, j) || shareHostRe.MatchString(f.Match)) {
				f.Kind, f.Provider, f.Region = "outbound-host", "", "" // sent, but not with an AI payload (bench bug 1)
			} else {
				sentHost[f.Match] = true
			}
		}
		f.assign = ""
		kept = append(kept, f)
	}
	final := kept[:0]
	for _, f := range kept {
		if !(f.Kind == "outbound-host" && sentHost[f.Match]) { // listed as an unlisted endpoint instead
			final = append(final, f)
		}
	}
	return final
}

// nameSent returns the first line where name reaches a request or base-URL
// argument, or -1. A name that is the default of a parameter in a one-line
// function signature (`function maritimeApi(key, base = MARITIME_API)`) is
// sent when that parameter reaches a request in the next 80 lines (Rowboat's
// Maritime client, field test 1219 #11). ponytail: one hop, no scope tracking.
func nameSent(name string, def int, lines []string, loose bool) int {
	return nameSentIn(name, def, lines, loose, 0, len(lines), true)
}

// logLitRe: a string literal of any length, for the logger check. literalRe
// stops at 160 characters, so "deploy completion" in a long log message read
// as a logged LLM completion (activepieces d37c0ab, CLAUDE-QUALITY Q4).
var logLitRe = regexp.MustCompile("\"(?:[^\"\\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\\n]|\\\\.)*'|`(?:[^`\\\\]|\\\\.)*`")

// assignViaRe: a name assigned from an expression that ends at a value
// slot: `x = NAME`, `x = a || NAME`, `x = fixupHost(a || NAME`. m[2] is the
// helper's name, if any.
var assignViaRe = regexp.MustCompile(`^\s*(?:(?:export\s+)?(?:const|let|var)\s+)?([A-Za-z_$][\w$]*)\s*(?::\s*[\w\[\]|. <>]+?)?\s*=\s*(?:[\w$.]*?([\w$]+)\(\s*)?(?:[^;()=]*?(?:\|\||\?\?)\s*)?$`)

// ternaryViaRe: a name assigned from a ternary that ends at one of its arms.
var ternaryViaRe = regexp.MustCompile(`^\s*(?:(?:export\s+)?(?:const|let|var)\s+)?([A-Za-z_$][\w$]*)\s*(?::\s*[\w\[\]|. <>]+?)?\s*=\s*[^=;{}][^;{}]*?\s\?\s*(?:[^;{}:]*?\s:\s*)?$`)

var paramDefaultRe = regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?(?:function\s*\*?\s*[\w$]*|def\s+\w+)\s*\((?:[^()]*?,\s*)?([A-Za-z_$][\w$]*)\s*(?::\s*[\w\[\]|. <>]+?)?\s*=\s*$`)

// ownerRe: the class or object a constant of the same file is read through.
var ownerRe = regexp.MustCompile(`\b(?:self|this|cls|[A-Z]\w*)\.#?$`)

func nameSentIn(name string, def int, lines []string, loose bool, from, to int, hop bool) int {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
	for j := from; j < to; j++ {
		l := lines[j]
		if j == def || len(l) > 2000 || !strings.Contains(l, name) {
			continue
		}
		for _, loc := range re.FindAllStringIndex(l, 8) {
			at := loc[0]
			if m := schemeRe.FindStringIndex(l[:at]); m != nil { // `https://${host}/v1`: the URL starts at the scheme
				at = m[0]
			}
			if m := ownerRe.FindStringIndex(l[:at]); m != nil { // f"{self.BASE}/listen": the value starts at self
				at = m[0]
			}
			if sentAt(lines, j, l, at, loose) || structSent(lines, j, l, loc[0], loc[1]) {
				return j
			}
			if m := paramDefaultRe.FindStringSubmatch(l[:at]); hop && m != nil && nameSentIn(m[1], j, lines, loose, j, min(len(lines), j+80), false) >= 0 {
				return j
			}
			// `const groqHost = llmsFixupHost(access.oaiHost || DEFAULT_GROQ_HOST, p)`:
			// one hop through a local built from the name (big-AGI, run 10 AA1).
			// const def = coding ? CODING_HOST : NAME: the same, one more hop allowed
			// (const base = host || def; big-AGI's Moonshot hosts).
			if m := ternaryViaRe.FindStringSubmatch(l[:at]); hop && m != nil && m[1] != name && strings.Count(m[0], "(") == strings.Count(m[0], ")") &&
				nameSentIn(m[1], j, lines, loose, j, min(len(lines), j+80), true) >= 0 {
				return j
			}
			if m := assignViaRe.FindStringSubmatch(l[:at]); hop && m != nil && m[1] != name && (m[2] == "" || hostFnRe.MatchString(m[2]) || fmtFnRe.MatchString(m[2])) &&
				nameSentIn(m[1], j, lines, loose, j, min(len(lines), j+80), false) >= 0 {
				return j
			}
		}
	}
	return -1
}

// aiCallSite: the request near line i carries an AI payload (model,
// messages, prompt, max_tokens), an AI-shaped path, an LLM client name or a
// table vendor's URL. ponytail: a fixed
// window of 3 lines before and 12 after, not the call's own arguments; a
// payload built far from the request is missed (the host is then listed as
// another outbound host, not dropped).
func aiCallSite(lines []string, i int) bool {
	for _, l := range lines[max(0, i-3):min(len(lines), i+13)] {
		if len(l) > 2000 || pyImportRe.MatchString(l) || jsImportRe.MatchString(l) {
			continue // an import names the file's SDK, not this request
		}
		if aiPayloadRe.MatchString(l) || aiSigPathRe.MatchString(l) || aiIdentRe.MatchString(l) {
			return true
		}
		for _, m := range urlRe.FindAllStringSubmatch(l, 4) {
			if id, _ := matchHost(strings.ToLower(m[2])); id != "" { // next to a vendor's own URL (provider metadata)
				return true
			}
		}
	}
	return false
}

// aiIdentNear: an LLM client used near line i (aiClientUseRe), outside prose
// strings ("enables LLMs to ..." in a description) and declarations. ponytail:
// a fixed window of 6 lines before (the registry call that opens the object,
// a few keys above its baseUrl) and 12 after, like aiCallSite.
func aiIdentNear(lines []string, i int) bool {
	prose := func(s string) string {
		if strings.Contains(s, " ") {
			return `""`
		}
		return s
	}
	for _, l := range lines[max(0, i-6):min(len(lines), i+13)] {
		if len(l) <= 2000 && !pyImportRe.MatchString(l) && !jsImportRe.MatchString(l) && (aiClientUseRe.MatchString(declNameRe.ReplaceAllString(literalRe.ReplaceAllStringFunc(l, prose), "")) || modelDefRe.MatchString(l)) {
			return true
		}
	}
	return false
}

// returnRe / fnNameRe / urlGetterRe: a vendor URL returned (return, a match
// arm, Ok(...)) by a function named for a base URL or endpoint is an address
// setting (QA W1). ponytail: the nearest function definition above, 60
// lines at most.
var (
	returnRe    = regexp.MustCompile(`(?:\breturn|=>|\bOk\()\s*["'\x60]?$`)
	fnNameRe    = regexp.MustCompile(`\b(?:fn|def|func|function)\s+(?:\([^)]*\)\s*)?(\w+)\s*[(<]`)
	urlGetterRe = regexp.MustCompile(`(?i)base_?url|api_?base|endpoint|api_?url|api_?host`)
)

func urlGetter(lines []string, i int) bool {
	for k := i; k >= max(0, i-60); k-- {
		if m := fnNameRe.FindStringSubmatch(lines[k]); m != nil {
			return urlGetterRe.MatchString(m[1])
		}
	}
	return false
}

var (
	// baseKeyRe: the text before a value is an address setting: a key or
	// variable named like a base URL or URL (base_url=, baseURL:, YAML
	// base-url:, OPEN_ROUTER_BASE_URL =, azureEndpoint =, apiHost:, url:), possibly
	// behind an env / config default (os.getenv("X", ...), process.env.X ||
	// ..., x or ..., c ? a : ...). Never a comparison (==, !=, startswith).
	baseKeyRe = regexp.MustCompile(`(?i)(?:^|[^\w$-])["']?[\w$-]*(?:base[_-]?ur[il]|api[_-]?base(?:[_-]?ur[il])?|[_-]base|endpoint|server[_-]?ur[il]|api[_-]?host)["']?\s*(?::\s*[\w\[\]., |&'<>]+?\s*=|:=|=>|=|:)\s*` + valueDefault + `$`)
	// envKeyRe: the value is the default of a setting read by its quoted
	// name through any helper: api_url("SERPER_BASE_URL", "https://...")
	// (crewAI's tools), kwargs.pop("base_url", "https://..."). The name may
	// stand on the line above. Like urlKeyRe it counts for a vendor host or an
	// API-looking URL only: os.getenv('RP_ENDPOINT', 'https://reportportal...')
	// is a test report server (jan). ponytail: the name only; what the helper
	// does with the value is not read.
	envKeyRe = regexp.MustCompile(`(?i)(?:^|[(\n])\s*["'][\w-]*(?:base[_-]?ur[il]|api[_-]?base(?:[_-]?ur[il])?|endpoint|server[_-]?ur[il]|api[_-]?host)["']\s*,\s*$`)
	// urlKeyRe: a key or variable named url / uri. It is an address for a
	// vendor API host, but for other hosts only when the URL looks like an API
	// (provider_url, docsUrl, logo_uri name web pages).
	urlKeyRe = regexp.MustCompile(`(?i)(?:^|[^\w$-])["']?[\w$-]*ur[il]["']?\s*(?::\s*[\w\[\]., |&'<>]+?\s*=|:=|=>|=|:)\s*` + valueDefault + `$`)
	// docKeyRe: a url key named for a web page (docsUrl, docs_url, helpUrl,
	// signupUrl, apiKeyUrl): a link shown to a person, never a request
	// target, even on a vendor's API host (report-50 hand check).
	docKeyRe = regexp.MustCompile(`(?i)(?:docs?|models?|help|sign[_-]?up|register|registration|keys?|console|dashboard|home(?:page)?|website|learn[_-]?more|pricing|terms|privacy|logo|icon|avatar|support|status|faq|info|portal)[_-]?(?:page[_-]?)?ur[il]["']?\s*(?::\s*[\w\[\]., |&'<>]+?\s*=|:=|=>|=|:)\s*` + valueDefault + `$`)
	// fmtFnRe: string builders that wrap a URL without sending it
	// (BaseURL: fmt.Sprintf("https://...", model)): read through them.
	// new URL(...) only parses: it is read through like a builder, never a request.
	// hostFnRe: a helper named for building a host or URL (llmsFixupHost,
	// llmsApiUrl, buildBaseURL) passes its argument on (big-AGI, run 10 AA1).
	// A request helper (fetchUrl) still sends; a check (isAllowedUrl) is
	// a pass-through to a context that sends nothing.
	hostFnRe = regexp.MustCompile(`^[a-z][\w$]*(?:Host|Url|URL)$`)
	fmtFnRe  = regexp.MustCompile(`^(?:Sprintf|format|join|urljoin|url_join|resolve|encodeURI|String|str|Join|URL)$`)
	// assignRe: the text before a value assigns it to a plain name.
	assignRe   = regexp.MustCompile(`(?:^|[\n;])\s*(?:(?:export|const|let|var|static|readonly|private|public|protected|internal|final|declare|val|String|UR[IL]|Uri)\s+)*(?:[\w$]+\.)?([A-Za-z_$][\w$]*)\s*(?::\s*[\w\[\]., |<>&']+?)?\s*(?::=|=)\s*` + valueDefault + `$`)
	callNameRe = regexp.MustCompile(`((?:[\w$]+(?:\(\))?\.)*)([\w$]+)\s*$`) // httpx.AsyncClient().get( keeps its receiver (run 10 AA2)
	// reqFnRe: calls whose URL argument is requested or becomes a client's
	// address. reqVerbRe needs an HTTP-client receiver (requests.post, axios.get,
	// http.Post, self.session.get), so dict.get(k, url) is not a request.
	// reqFnRe: request functions, incl. verb-named JSON/HTTP/API helpers (`_post_search_json(url, ...)`, `getJSON(url)`; nanobot, run 10 AA2).
	reqFnRe   = regexp.MustCompile(`^(?:\w*(?:[fF]etch|[rR]equest)\w*|sign|axios|got|ky|urlopen|urlretrieve|curl_init|file_get_contents|wp_(?:safe_)?remote_(?:post|get|request|head)|WebSocket|connectOverCDP|connect_over_cdp|EventSource|Dial|create_connection|With(?:Endpoint|\w*BaseU(?:RL|rl))|\w*(?:Api|API)Endpoint|_*(?:post|get|put|patch)(?:_\w*|[A-Z]\w*)?(?:[jJ]son|JSON|[hH]ttp|HTTP|[aA]pi|API)\w*|set(?:BaseURL|BaseUrl|Endpoint)|\w*Client\w*)$`)
	reqVerbRe = regexp.MustCompile(`^(?:get|post|put|patch|delete|head|request|stream|send|ws_connect|post_form|get_response|Get|Post|PostForm|Put|Patch|Delete|Head)$`)
	reqRecvRe = regexp.MustCompile(`(?i)^(?:requests|httpx|axios|aiohttp|urllib3|session|\w+_?session|\w*client|http|https|got|ky|superagent|needle|request|\$http|resty|req|httparty|faraday|typhoeus|excon|reqwest|ureq|conn|connection)$`)
	// aiModRe: an imported module named for AI (a LangChain tool, a local
	// llm / openai wrapper): the file is AI-related.
	aiModRe = regexp.MustCompile(`(?i)langchain|llama_?index|@ai-sdk|(?:^|[/._ -])(?:llms?|openai|anthropic|genai|mcp|ai)(?:$|[/._ -])`)
)

// valuePrefix is the code before a value at col, without the value's opening
// quote, string prefix (f"", r"") or template opener ("${", f"{").
func valuePrefix(line string, col int) string {
	pre := strings.TrimRight(line[:col], "\"'`${")
	if n := len(pre) - len(strings.TrimRight(pre, "rRbBfFuU")); n > 0 && n <= 2 {
		if k := len(pre) - n; k == 0 || !isWordByte(pre[k-1]) {
			pre = pre[:k]
		}
	}
	return pre
}

// codeValue: the literal at col is a value in code (an argument, an
// assignment, a list item or a ternary branch), not a lookup-table key ("x": 1),
// not a quoted word in prose, and not a Markdown `code span` inside a Python
// or Ruby string. A bare config value (key: value, no quotes) is a value.
func codeValue(kind, line string, col int, lit string) bool {
	q := line[col]
	if q != '"' && q != '\'' && q != '`' {
		return true
	}
	if q == '`' && kind != "js" && kind != "go" {
		return false
	}
	pre := strings.TrimRight(valuePrefix(line, col), " \t")
	if pre != "" && !strings.ContainsRune("=:(,[{?|", rune(pre[len(pre)-1])) && !flurlRe.MatchString(line[col:]) { // | : a default after || (#67)
		return false
	}
	end := col + len(lit) + 2
	if end > len(line) {
		return false
	}
	post := strings.TrimLeft(line[end:], " \t")
	return strings.HasSuffix(pre, "?") || !strings.HasPrefix(post, ":") || strings.HasPrefix(post, "::")
}

func isWordByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// sentAt: the value at col of line i is sent: it is the URL argument of a
// request or client call, or the value of an address setting. A value that
// starts its line is read with the 3 lines before it (a multi-line call or
// "let url =\n  x ||\n  'https://...'").
// loose: a url / uri key counts too (vendor hosts, API-looking URLs).
func sentAt(lines []string, i int, line string, col int, loose bool) bool {
	pre := valuePrefix(line, col)
	if inLiteral(pre) { // 'LLM_DEEPSEEK_BASE_URL=https://...' in a help-text string: the "key" is text (report-50)
		return false
	}
	pre = jvmURIRe.ReplaceAllString(pre, "")
	return jvmSent(lines, i, line, col, pre) || csAddrRe.MatchString(pre) || flurlRe.MatchString(line[col:]) || sentPre(settingDefault(ctxPrefix(lines, i, pre)), loose)
}

// settingDefaultRe: a value that is a settings field's default: pydantic
// `DS_URL: str = Field(default=`, envalid `DEEPSEEK_CHAT_URL: str({ default: `,
// `getattr(settings, "ALI_URL", ` (group 1). The field is then read in another
// file as settings.DS_URL, so the value is judged by the field's name, as a
// plain module constant `DS_URL = "..."` is (#21). ponytail: the field's name
// only, no cross-file data flow; a URL-named field nobody reads counts too,
// as the plain constant does.
var settingDefaultRe = regexp.MustCompile(`(?:\bField\(\s*(?:\.\.\.\s*,\s*)?default\s*=|\b\w+\(\s*\{\s*default\s*:|\bgetattr\(\s*[\w.]+\s*,\s*["'](\w+)["']\s*,)\s*$`)

// settingDefault rewrites a settings default's prefix to the field's own
// assignment ("DS_URL: str = Field(default=" -> "DS_URL: str = ").
func settingDefault(pre string) string {
	m := settingDefaultRe.FindStringSubmatchIndex(pre)
	if m == nil {
		return pre
	}
	if m[2] >= 0 {
		return pre[:m[0]] + pre[m[2]:m[3]] + " = "
	}
	return pre[:m[0]]
}

// inLiteral: pre (the code before a value) ends inside an open string
// literal, so the value is part of a longer string, not a value of its own.
// ponytail: per-line quote state, like stripComment.
func inLiteral(pre string) bool { return openQuote(pre) >= 0 }

// openQuote: where the string literal that pre ends inside opens (-1: none).
func openQuote(pre string) int {
	var q byte
	at := -1
	for i := 0; i < len(pre); i++ {
		switch c := pre[i]; {
		case q != 0 && c == '\\':
			i++
		case q != 0 && c == q:
			q, at = 0, -1
		case q == 0 && c == '\'' && i > 0 && (pre[i-1] == '&' || pre[i-1] == '<'):
			// a Rust lifetime (&'static str, <'a>), not a quote
		case q == 0 && (c == '"' || c == '\'' || c == '`'):
			q, at = c, i
		}
	}
	return at
}

// inText: pre ends in the text of a string literal, so a call written after
// it is quoted (help text, an error message), not made. Inside the braces of
// an f-string or template literal it is code and runs
// (f"{ls_utils.get_api_url(None)}/otel", langflow). ponytail: any open brace
// in the string counts as code, so "use {client: OpenAI()}" still reads as a call.
func inText(pre string) bool {
	k := openQuote(pre)
	return k >= 0 && strings.Count(pre[k:], "{") <= strings.Count(pre[k:], "}")
}

// ctxPrefix: the code before a value on line i, pre, with the lines above it
// that it continues: a call chain, or a value on a line of its own.
func ctxPrefix(lines []string, i int, pre string) string {
	if head := blockLet(lines, i, pre); head != "" {
		return head
	}
	if head := pickedFor(lines, i, pre); head != "" {
		return head
	}
	if t := strings.TrimSpace(pre); t != "" && !ternaryArmRe.MatchString(t) {
		if top := chainTop(lines, i, pre); top < i {
			return joinChain(strings.Join(lines[top:i], "\n") + "\n" + pre)
		}
		return pre
	}
	// "? " / ": " alone: a ternary arm under its assignment (prettier's
	// const url = cond\n  ? `https://...`\n  : `...`; continue Cloudflare.ts).
	// The 3 lines above, after skipping the blank (comment-stripped) lines right
	// above the value: comments between fetch( and its URL argument hid the call
	// (bench run 8 X9).
	n, from := 0, i
	for j := i - 1; j >= 0 && n < 3; j-- {
		if n > 0 || strings.TrimSpace(lines[j]) != "" {
			n, from = n+1, j
			from = min(from, chainTop(lines, j, lines[j]))
		}
	}
	return joinChain(strings.Join(lines[from:i], "\n") + "\n" + pre)
}

// blockLetRe: an assignment from an if block (Rust, Kotlin), up to the "if".
// elseRe: the line between two arms. fmtMacroRe: a Rust format!( that only
// builds the value.
var (
	blockLetRe = regexp.MustCompile(`^(\s*(?:let(?:\s+mut)?|va[lr])\s+\w+\s*(?::[^=]+)?=\s*)if\b[^;]*\{\s*$`)
	elseRe     = regexp.MustCompile(`^\s*\}\s*else\b[^;]*\{\s*$`)
	fmtMacroRe = regexp.MustCompile(`&?\bformat!\(\s*$`)
)

// blockLet: the value after pre on line i is the only expression of an arm of
// "let base_url = if global {": the "let base_url = " it belongs to, or "".
// ponytail: arms of one line each; a match arm is not read.
func blockLet(lines []string, i int, pre string) string {
	if strings.TrimSpace(fmtMacroRe.ReplaceAllString(pre, "")) != "" {
		return ""
	}
	arm := false // the next line up is an arm's value, not its opening line
	for k := i - 1; k >= max(0, i-20); k-- {
		switch {
		case strings.TrimSpace(lines[k]) == "":
		case arm:
			arm = false
		case elseRe.MatchString(lines[k]):
			arm = true
		default:
			if m := blockLetRe.FindStringSubmatch(lines[k]); m != nil {
				return m[1]
			}
			return ""
		}
	}
	return ""
}

var (
	// addrFieldRe: a struct field that holds the address of a request, by its
	// shorthand or its key (AwsRequest { host, .. }, &Req{Host: host}).
	addrFieldRe = regexp.MustCompile(`(?i)^(?:host|host_?name|ur[il]|endpoint|base_?ur[il])$`)
	fieldKeyRe  = regexp.MustCompile(`(?:^|[{,\s])(\w+)\s*:\s*&?$`)
	fieldEndRe  = regexp.MustCompile(`^(?:\.clone\(\))?\s*(?:[,}]|$)`)
	structArgRe = regexp.MustCompile(`[(,]\s*&?(?:\w+(?:::|\.))*[A-Z]\w*\s*$`)
)

// structSent: name, at l[at:end] on line j, is the address field of a struct
// literal that is itself an argument of a request call:
// aws_fetch(client, AwsRequest { host, .. }). ponytail: 30 lines up at most.
func structSent(lines []string, j int, l string, at, end int) bool {
	if !fieldEndRe.MatchString(l[end:]) {
		return false
	}
	field := l[at:end]
	if m := fieldKeyRe.FindStringSubmatch(l[:at]); m != nil {
		field = m[1]
	} else if t := strings.TrimSpace(l[:at]); t != "" && !strings.ContainsAny(t[len(t)-1:], "{,") {
		return false
	}
	if !addrFieldRe.MatchString(field) {
		return false
	}
	pre := logLitRe.ReplaceAllString(strings.Join(append(append([]string{}, lines[max(0, j-30):j]...), l[:at]), "\n"), `""`)
	depth, inStruct := 0, false
	for k := len(pre) - 1; k >= 0; k-- {
		switch pre[k] {
		case ')', '}', ']':
			depth++
		case '(', '{', '[':
			if depth > 0 {
				depth--
				continue
			}
			if !inStruct {
				if pre[k] != '{' || !structArgRe.MatchString(pre[:k]) {
					return false
				}
				inStruct = true
				continue
			}
			m := callNameRe.FindStringSubmatch(pre[:k])
			return pre[k] == '(' && m != nil && requestCall(pre[:k], m[2])
		}
	}
	return false
}

func sentPre(pre string, loose bool) bool {
	pre = fmtMacroRe.ReplaceAllString(pre, "") // url: format!("https://api.x.com/{model}")
	if baseKeyRe.MatchString(pre) || loose && (envKeyRe.MatchString(pre) || urlKeyRe.MatchString(pre) && !docKeyRe.MatchString(pre)) {
		return true
	}
	if curlURLRe.MatchString(pre) {
		return true
	}
	depth, nested := 0, false
	for i := len(pre) - 1; i >= 0; i-- {
		switch c := pre[i]; c {
		case ')', '}', ']':
			depth++
		case '(', '{', '[':
			if depth > 0 {
				depth--
				continue
			}
			if c != '(' {
				nested = true // inside an object / list argument: only an address key counts (above)
				continue
			}
			m := callNameRe.FindStringSubmatch(pre[:i])
			if m != nil && !nested && m[2] == "unwrap_or" { // Rust: cfg.api_endpoint.as_deref().unwrap_or("https://...")
				return rustDefault(pre[:i], loose)
			}
			if u := rbURIRe.FindStringSubmatchIndex(pre[:i]); u != nil && !nested {
				return sentPre(pre[:u[2]], loose)
			}
			if m != nil && !nested && (fmtFnRe.MatchString(m[2]) || hostFnRe.MatchString(m[2]) && !requestCall(pre[:i], m[2])) {
				return sentPre(trimNew(pre[:i-len(m[0])]), loose)
			}
			if m == nil && !nested && !strings.HasSuffix(strings.TrimRight(pre[:i], " \t"), ")") {
				// A grouping paren: `fetch((process.env.GROQ_API_HOST || DEFAULT_GROQ_HOST) + path)`
				// sends what the enclosing call sends (big-AGI, run 10 AA1).
				continue
			}
			if m == nil || nested {
				return false
			}
			return requestCall(pre[:i], m[2])
		}
	}
	return false
}

// assignedName: the value at col of line i is assigned to a plain name ("" if not).
func assignedName(lines []string, i int, line string, col int) string {
	pre := urlCtorRe.ReplaceAllString(ctxPrefix(lines, i, jvmURIRe.ReplaceAllString(valuePrefix(line, col), "")), "") // const u = new URL("...")
	pre = parenDefaultRe.ReplaceAllString(pre, "$1 $2")                                                               // const h = (cfg.host || "api.elevenlabs.io").trim()
	pre = fmtMacroRe.ReplaceAllString(pre, "")                                                                        // let host = format!("bedrock-runtime.{region}...")
	if m := assignRe.FindStringSubmatch(pre); m != nil {
		return m[1]
	}
	return ""
}

var schemeRe = regexp.MustCompile(`\b(?:https?|wss?)://\$?\{$`)

// parenDefaultRe: an assignment of a default in brackets, x = (a || "...").
var parenDefaultRe = regexp.MustCompile(`([^=!<>]=)\s*\(\s*([^()=,;{}]*(?:\|\||\?\?|\bor\b)\s*)$`)
