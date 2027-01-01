package scanner

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// HTTP requests written as a chain of calls: client.post(url) on one line, or
// one call per line the way rustfmt, prettier, ktlint and gofmt break it.

var (
	// chainLineRe: the line goes on with the call chain above it.
	chainLineRe = regexp.MustCompile(`^\s*[)\]}]*\??(?:\.|->|::)[A-Za-z_$]`)
	chainJoinRe = regexp.MustCompile(`\s*\n\s*(\??(?:\.|->|::)[A-Za-z_$])`)
	chainTailRe = regexp.MustCompile(`([\w)\]]\.)[ \t]*\n\s*`) // Go: c.R().\n\tPost(url)
	chainNameRe = regexp.MustCompile(`([A-Za-z_$][\w$]*)\s*$`)
	chainSepRe  = regexp.MustCompile(`\??(?:\.|->|::)$`)
	// chainStepRe: calls that hand the HTTP client or the request on (Laravel's
	// withToken(), resty's SetBody(), http.rb's auth(), reqwest's builder()).
	// Any other call in between (session.query(X).get(url)) ends the chain.
	chainStepRe = regexp.MustCompile(`^(?:new|build|builder|create|extend|clone|as_ref|lock|unwrap|expect|auth|basic_auth|bearer_auth|headers?|follow|via|accept|persistent|retry|throw|timeout|connectTimeout|(?:with|accept|as|add)[A-Z]\w*|Set[A-Z]\w*|[RC])$`)
	// curlURLRe: PHP's curl_setopt($ch, CURLOPT_URL, url).
	curlURLRe = regexp.MustCompile(`\bCURLOPT_URL\s*,\s*$`)
	// rbURIRe: Ruby's URI(url) and URI.parse(url) only parse, like URL(...).
	rbURIRe = regexp.MustCompile(`(?:^|[^\w$.:>])(URI(?:\.(?:parse|join))?)$`)
)

// chainLink: line k continues the chain of the line above it (prev: the
// closest one that is not blank).
func chainLink(prev, line string) bool {
	return chainLineRe.MatchString(line) || strings.HasSuffix(strings.TrimRight(prev, " \t\r"), ".")
}

// chainTop: the line on which the call chain that line i continues begins, or
// i. A call's arguments may span lines, so it goes up until the brackets are
// balanced too. ponytail: 25 lines at most.
func chainTop(lines []string, i int, line string) int {
	text, top := line, i
	for j := i - 1; j >= 0 && j > i-25; j-- {
		if strings.TrimSpace(lines[j]) == "" {
			continue
		}
		if !chainLink(lines[j], line) && (top == i || !openCloser(text)) {
			break
		}
		line, text, top = lines[j], lines[j]+"\n"+text, j
	}
	return top
}

// openCloser: s closes a bracket that it does not open.
func openCloser(s string) bool {
	depth := 0
	for _, c := range logLitRe.ReplaceAllString(s, `""`) {
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth < 0 {
				return true
			}
		}
	}
	return false
}

// joinChain puts the lines of a call chain on one line.
func joinChain(s string) string {
	return chainTailRe.ReplaceAllString(chainJoinRe.ReplaceAllString(s, "$1"), "$1")
}

// fetchAsRe: fetch under another name, so a caller can pass its own: const http = o.fetch ?? fetch, a parameter
// (http = fetch), an option { fetch: http = fetch }, a field this.http = fetch.bind(globalThis).
var fetchAsRe = regexp.MustCompile(`(?:^|[\s,({:.])([A-Za-z_$][\w$]*)\s*(?::\s*typeof\s+(?:globalThis\.)?fetch\s*)?=\s*(?:[\w$.?()]+\s*(?:\?\?|\|\|)\s*)?(?:(?:globalThis|window|self)\.)?fetch(?:\.bind\([\w.]*\))?\s*(?:[;,)}]|$)`)

// plainFetch writes the calls of such a name as fetch(...), which the request rules know. ponytail: by file, no scopes.
func plainFetch(lines []string) []string {
	names := map[string]bool{}
	for _, l := range lines {
		if len(l) > 2000 || !strings.Contains(l, "fetch") {
			continue
		}
		for _, m := range fetchAsRe.FindAllStringSubmatch(l, -1) {
			if !reqFnRe.MatchString(m[1]) {
				names[regexp.QuoteMeta(m[1])] = true
			}
		}
	}
	if len(names) == 0 {
		return lines
	}
	call := regexp.MustCompile(`(^|[^\w$.]|\.\.\.|\bthis\.)(?:` + strings.Join(slices.Sorted(maps.Keys(names)), "|") + `)\(`)
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = call.ReplaceAllString(l, "${1}fetch(")
	}
	return out
}

type chainPart struct {
	name string
	call bool
}

// callChain: the names before the last one in the call chain that pre ends
// with, nearest first: Http::withToken(k)->post gives withToken (a call), Http.
func callChain(pre string) (out []chainPart) {
	s := logLitRe.ReplaceAllString(pre, `""`)
	m := chainNameRe.FindStringIndex(s)
	for m != nil {
		s = strings.TrimRight(s[:m[0]], " \t")
		sep := chainSepRe.FindStringIndex(s)
		if sep == nil {
			break
		}
		s = s[:sep[0]]
		call := false
		for strings.HasSuffix(s, ")") { // the call's arguments
			depth, k := 0, len(s)-1
			for ; k >= 0; k-- {
				if s[k] == ')' {
					depth++
				} else if s[k] == '(' {
					if depth--; depth == 0 {
						break
					}
				}
			}
			if k < 0 {
				return out
			}
			s, call = s[:k], true
		}
		if m = chainNameRe.FindStringSubmatchIndex(s); m != nil {
			out = append(out, chainPart{s[m[2]:m[3]], call})
		}
	}
	return out
}

// requestCall: the call pre ends with (its open paren cut off) requests its
// URL argument, or makes it a client's address.
func requestCall(pre, name string) bool {
	if reqFnRe.MatchString(name) {
		return true
	}
	chain := callChain(pre)
	if jvmRequest(name, chain) || csRequest(name, chain) {
		return true
	}
	if len(chain) == 0 {
		return false
	}
	switch name {
	case "url": // OkHttp: Request.Builder().url(...)
		for k := range chain[:len(chain)-1] {
			if chain[k].name == "Builder" && chain[k+1].name == "Request" {
				return true
			}
		}
		return false
	case "baseUrl": // Laravel: Http::baseUrl(...), Http::withToken(k)->baseUrl(...)
		return chain[len(chain)-1].name == "Http"
	}
	if !reqVerbRe.MatchString(name) {
		return false
	}
	for _, c := range chain {
		if reqRecvRe.MatchString(strings.TrimPrefix(c.name, "$")) || c.call && c.name == "R" { // resty: c.R().Post(url)
			return true
		}
		if !(c.call || c.name == "new" || c.name == "await") || !chainStepRe.MatchString(c.name) && c.name != "await" {
			return false
		}
	}
	return false
}

// A function that returns the vendor's URL, called where a request takes its URL:
// fetch(runtimeUrl(region), ...), or const url = runtimeUrl(region); fetch(url).
var (
	returnEndRe = regexp.MustCompile(`\breturn\s*\(?\s*$`)
	// fnHeadRe: a function's opening line: def, function, func, fun, fn, or a JS
	// method or arrow function (name in the first group that matched).
	fnHeadRe   = regexp.MustCompile(`\b(?:fn|def|func|fun|function)\s+(?:\([^)]*\)\s*)?([\w$]+)\s*[(<]`)
	jsMethodRe = regexp.MustCompile(`^\s*(?:(?:public|private|protected|static|async|override)\s+)*([\w$]+)\s*\([^()]*\)\s*(?::[^={]+)?\{`)
	arrowFnRe  = regexp.MustCompile(`\b(?:const|let|var)\s+([\w$]+)\s*(?::[^=]+)?=\s*(?:async\s+)?(?:\([^()]*\)|[\w$]+)\s*(?::[^=]+)?=>`)
	arrowEndRe = regexp.MustCompile(`=>\s*\(?\s*$`)
	notMethod  = map[string]bool{"if": true, "for": true, "while": true, "switch": true, "catch": true, "with": true, "function": true}
)

// fnHead: the name of the function a line opens, or "".
func fnHead(l string) string {
	for _, re := range []*regexp.Regexp{fnHeadRe, arrowFnRe, jsMethodRe} {
		if m := re.FindStringSubmatch(l); m != nil && !notMethod[m[1]] {
			return m[1]
		}
	}
	return ""
}

// returnedAndSent: pre, the code before a URL on line i, returns it from a
// function whose result reaches a request or a base-URL argument in this file.
// ponytail: one file, and the enclosing function is found by indentation.
func returnedAndSent(lines []string, i int, pre string) bool {
	name := returnedBy(lines, i, pre)
	return name != "" && callSent(lines, i, name)
}

// returnedBy: the function that returns the value whose code before it is pre ("" if none).
func returnedBy(lines []string, i int, pre string) (name string) {
	switch {
	case arrowEndRe.MatchString(pre):
		name = fnHead(pre)
	case returnEndRe.MatchString(pre):
		name = fnHead(pre)
		for k, ind := i-1, indentOf(lines[i]); name == "" && k >= max(0, i-60) && ind > 0; k-- {
			if strings.TrimSpace(lines[k]) == "" || indentOf(lines[k]) >= ind {
				continue
			}
			ind, name = indentOf(lines[k]), fnHead(lines[k])
		}
	}
	return name
}

// callSent: a call of name on a line other than i is a request's URL, or is
// stored in a variable that becomes one in the 80 lines below.
func callSent(lines []string, i int, name string) bool {
	re := regexp.MustCompile(`(?:\b(?:self|this|cls)\.|\$this->|\bself::|(^|[^\w$.>:]))` + regexp.QuoteMeta(name) + `\(`)
	for j, l := range lines {
		if j == i || len(l) > 2000 || !strings.Contains(l, name) || fnHead(l) == name {
			continue
		}
		for _, m := range re.FindAllStringSubmatchIndex(l, 8) {
			at := m[0]
			if m[3] >= 0 {
				at = m[3]
			}
			if inText(l[:at]) {
				continue
			}
			if sentAt(lines, j, l, at, false) {
				return true
			}
			if v := assignedName(lines, j, l, at); v != "" && nameSentIn(v, j, lines, false, j, min(len(lines), j+80), true) >= 0 {
				return true
			}
		}
	}
	return false
}

// rustRefRe: Option adapters between a field and its default.
var rustRefRe = regexp.MustCompile(`^(?:as_deref|as_ref|as_str|clone|cloned|copied|to_owned|map|filter)$`)

// rustDefault: pre ends with x.unwrap_or, so the value is x's default: an
// address when the field is named like one, else what x itself is used for.
func rustDefault(pre string, loose bool) bool {
	for _, c := range callChain(pre) {
		if rustRefRe.MatchString(c.name) {
			continue
		}
		if baseKeyRe.MatchString(c.name + " = ") {
			return true
		}
		break
	}
	m := rustExprRe.FindStringIndex(pre)
	return m != nil && sentPre(pre[:m[0]], loose)
}

// rustExprRe: a field path with Option adapters, up to the end.
var rustExprRe = regexp.MustCompile(`[A-Za-z_][\w.]*(?:\(\))?(?:\.\w+(?:\(\))?)*$`)

// tableSent: the URL on line i is an entry of a table (ENDPOINTS = { ... })
// that the file indexes where a request takes its URL, or in a function that
// returns a base URL (gpt-researcher's MiniMax endpoints). ponytail: a
// key that is not a literal is not matched: every vendor in the table can be picked.
func tableSent(lines []string, i int, pre string) bool {
	if !tableEntryRe.MatchString(pre) || docKeyRe.MatchString(pre) {
		return false
	}
	ind := indentOf(lines[i])
	for k := i - 1; k >= max(0, i-60) && ind > 0; k-- {
		if strings.TrimSpace(lines[k]) == "" || indentOf(lines[k]) >= ind {
			continue
		}
		ind = indentOf(lines[k])
		if m := tableHeadRe.FindStringSubmatch(lines[k]); m != nil {
			return tableUsed(lines, m[1], tableKeyRe.FindStringSubmatch(pre), k)
		}
		if !tableNestRe.MatchString(lines[k]) {
			return false
		}
	}
	return false
}

var (
	tableEntryRe = regexp.MustCompile(`["'\w]\s*:\s*$`)
	tableHeadRe  = regexp.MustCompile(`^\s*(?:export\s+)?(?:(?:const|let|var)\s+)?([A-Za-z_$][\w$]*)\s*(?::[^={]+(?:\{[^}]*\}[^={]*)?)?=\s*\{\s*$`)
	tableKeyRe   = regexp.MustCompile(`([\w$.-]+)["']?\s*:\s*$`)
	tableStepRe  = regexp.MustCompile(`(?:\[|\.get\()\s*["']([^"']*)["']\s*(?:,[^()]*)?[\])]$`)
	tableNestRe  = regexp.MustCompile(`^\s*(?:["'][^"']*["']|[\w$]+)\s*:\s*\{\s*$`)
)

// tableUsed: key is tableKeyRe's match for the entry the URL stands under.
func tableUsed(lines []string, name string, key []string, head int) bool {
	// NAME[key], NAME[a][b], NAME.get(a.lower()) or NAME.get(a, {}).get(b), used whole: not NAME[key].docs.
	use := regexp.MustCompile(`(?:^|[^\w$.])(` + regexp.QuoteMeta(name) + `)((?:\[[^\[\]]*(?:\[[^\[\]]*\][^\[\]]*)?\]|\.get\((?:[^()]|\((?:[^()]|\([^()]*\))*\))*\))+)\s*(?:[,;)+}]|$)`)
	for j, l := range lines {
		if j == head || len(l) > 2000 || !strings.Contains(l, name) {
			continue
		}
		for _, m := range use.FindAllStringSubmatchIndex(l, 8) {
			pre := l[:m[2]]
			if inText(pre) {
				continue
			}
			if s := tableStepRe.FindStringSubmatch(l[m[4]:m[5]]); s != nil && key != nil && s[1] != key[1] {
				continue // TABLE.get(name, {}).get("base_url") does not pick the "docs" entry
			}
			if sentAt(lines, j, l, m[2], false) || returnRe.MatchString(pre) && urlGetter(lines, j) || returnedAndSent(lines, j, pre) {
				return true
			}
		}
	}
	return false
}
