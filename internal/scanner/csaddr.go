package scanner

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// C# hands an address on through a property, a local, a switch or a method of its own before a request takes it:
//
//	public string BaseUri { get; set; } = "https://...";
//	var (response, body) = await PostJson(client, "https://...", payload);
//
// csFollow follows a value through such steps to a request (round 212: of 14 C# repos, six showed no vendor or only some
// of theirs). ponytail: one file, five steps, no types, and the code is indented. A table another file reads is not followed.

var (
	csWrapRe    = regexp.MustCompile(`(?:\bnew(?:\s+Uri)?|\bstring\.(?:Format|Concat)|\bUri\.EscapeUriString)\s*\(\s*$`)
	csGenericRe = regexp.MustCompile(`(\w)<[\w<>,?.\[\] ]+>\(`)
	csAccessRe  = regexp.MustCompile(`\s*\{\s*(?:(?:private|protected|internal)\s+)?get;[^{}]*\}\s*=`)
	// csGivenRe: an assignment up to its value, a default behind ?? or an arm of ?: included.
	csGivenRe = regexp.MustCompile(`([\w.]+)\s*(?:\?\?)?=\s*(?:[^=;{}]*?(?:\?\?|\?|:)\s*)?\(?\s*$`)
	csDeclRe  = regexp.MustCompile(`(?:^|[;{(\s])(?:var|string\??|Uri\??)\s+$`)
	// csArrowRe: a member written as an expression: string Target(bool b) => ..., Uri BaseAddress => ...
	csArrowRe  = regexp.MustCompile(`^\s*(?:(?:public|private|protected|internal|static|override|virtual|sealed|readonly|new)\s+)+[\w<>?.\[\]]+\s+(\w+)\s*(\([^()]*\))?\s*=>\s*(?:[^=;{}]*?(?:\?\?|\?|:)\s*)?\(?\s*$`)
	csReturnRe = regexp.MustCompile(`\breturn\s+(?:[^=;{}]*?(?:\?\?|\?|:)\s*)?\(?\s*$`)
	csSwitchRe = regexp.MustCompile(`[\w.()\[\]?]+\s+switch\s*\{?\s*$`)
	csMethodRe = regexp.MustCompile(`^\s*(?:\[[^\]]*\]\s*)?(?:(?:public|private|protected|internal|static|async|override|virtual|sealed|new|partial|unsafe)\s+)*(?:[\w.]+(?:<.*>)?\??(?:\[\])?|\(.*\))\s+(\w+)\s*(?:<[\w, ]+>)?\s*\(`)
	csCtorRe   = regexp.MustCompile(`^\s*(?:public|private|protected|internal)\s+(\w+)\s*\(`)
	csNoHeadRe = regexp.MustCompile(`^\s*(?:return|await|throw|else|using|var|yield|case|new|in|out|ref|goto|lock|if|for|foreach|while|switch|catch)\b|\b(?:class|record|struct|interface|enum|delegate)\s|^[^(]*=`)
	csClassRe  = regexp.MustCompile(`\b(?:class|record)\s+(\w+)`)
	csBaseRe   = regexp.MustCompile(`\)?\s*:\s*([\w.]+)$`)
	csSenderRe = regexp.MustCompile(`(?:Provider|Client|Service|Api|API|Connector|Translator|Engine|Backend)(?:Base)?$`)
	csBaseURLs = regexp.MustCompile(`\b[Bb]ase(?:Address|Uri|Url|URL)\s*(?:=>|=)\s*$`)
	csHandOnRe = regexp.MustCompile(`^(?:Post|Get|Put|Patch|Send|Download|Stream)\w*Async$`)
	csVerb1Re  = regexp.MustCompile(`^(?:Get|Post|Put|Patch|Delete|Head|PostWwwForm)$`)
	csPartRe   = regexp.MustCompile(`^\??\.\s*(?:Trim\w*|Replace|ToString|AbsoluteUri|CombineWith|Append\w*|With\w*)\b`)
	// csFlurlRe: what follows a name that holds the address: url.WithHeader(k, v).PostJsonAsync(b).
	csFlurlRe = regexp.MustCompile(`^(?:\s*\.\s*(?:With|Append|Set|Allow)\w*\((?:[^()]|\([^()]*\))*\))*\s*\.\s*(?:Get|Post|Put|Patch|Delete)\w*Async\b`)
	csNamedRe = regexp.MustCompile(`(?:^|[(,])\s*(\w+)\s*:\s*(?:new(?:\s+Uri)?\s*\(\s*)?$`)
	csWordRe  = regexp.MustCompile(`(\w+)\s*(?:=.*)?$`)
)

const csSteps = 5

func csFile(rel string) bool { return strings.EqualFold(path.Ext(rel), ".cs") }

// csSeen is what one address has been followed through: the places with the steps that were left there, the methods it
// was given to, and the file's method heads by name. ponytail: 300 places per address, then it counts as not sent.
type csSeen struct {
	at     map[[2]int]int
	passed map[string]int
	heads  map[string][]int
}

func csSent(lines []string, i, col int) bool {
	s := &csSeen{at: map[[2]int]int{}, passed: map[string]int{}}
	return csFollow(lines, s, i, col, csSteps)
}

// headsOf: the lines on which a method called name begins.
func (s *csSeen) headsOf(lines []string, name string) []int {
	if s.heads == nil {
		s.heads = map[string][]int{}
		for j, l := range lines {
			if h := csHead(l); h != "" && len(l) <= 2000 {
				s.heads[h] = append(s.heads[h], j)
			}
		}
	}
	return s.heads[name]
}

// csPrefix: the code before the value at col of line i, from where its statement begins.
func csPrefix(lines []string, i, col int) string {
	pre := strings.TrimRight(valuePrefix(lines[i], col), "@$\"")
	for k, n := i-1, 0; k >= 0 && n < 12; k-- {
		t := strings.TrimSpace(lines[k])
		if t == "" {
			continue
		}
		if strings.ContainsAny(t[len(t)-1:], ";{}]") || strings.HasPrefix(t, "#") {
			break
		}
		pre, n = lines[k]+"\n"+pre, n+1
	}
	pre = csAccessRe.ReplaceAllString(csGenericRe.ReplaceAllString(joinChain(pre), "$1("), " =")
	for m := csWrapRe.FindStringIndex(pre); m != nil; m = csWrapRe.FindStringIndex(pre) {
		pre = pre[:m[0]]
	}
	return pre
}

// csArg: the call that pre ends in an argument of: the code up to its name's end, the argument's place, and its name
// if it is given by name.
func csArg(pre string) (call string, arg int, named string, ok bool) {
	s := logLitRe.ReplaceAllString(pre, `""`)
	depth := 0
	for k := len(s) - 1; k >= 0; k-- {
		switch s[k] {
		case ')', '}', ']':
			depth++
		case ',':
			if depth == 0 {
				arg++
			}
		case '{', '[':
			if depth == 0 {
				return "", 0, "", false
			}
			depth--
		case '(':
			if depth > 0 {
				depth--
				continue
			}
			if callNameRe.FindString(s[:k]) == "" { // a grouping paren
				arg = 0
				continue
			}
			if m := csNamedRe.FindStringSubmatch(s[k:]); m != nil {
				named = m[1]
			}
			return strings.TrimRight(s[:k], " \t\n"), arg, named, true
		}
	}
	return "", 0, "", false
}

// csRequests: the call requests its argument number arg. The address comes first, or second behind the method
// (new HttpRequestMessage(HttpMethod.Post, url)).
func csRequests(call string, arg int) bool {
	name := callNameRe.FindStringSubmatch(call)[2]
	chain := callChain(call)
	if csVerb1Re.MatchString(name) && len(chain) > 0 && chain[0].name == "UnityWebRequest" {
		return arg == 0
	}
	if csRequest(name, chain) {
		return arg == 0
	}
	if len(chain) > 0 && !chain[0].call && chain[0].name != "new" && chain[0].name != "this" && chain[0].name != "base" && !csRecvRe.MatchString(chain[0].name) {
		return false
	}
	return (strings.HasSuffix(name, "WebRequest") || name == "HttpRequestMessage" || name == "RestRequest" || name == "RestClient") && arg <= 1
}

// csFollow: the value that starts at col of line i reaches a request.
func csFollow(lines []string, seen *csSeen, i, col, steps int) bool {
	at := [2]int{i, col}
	if steps <= seen.at[at] || len(seen.at) >= 300 || inLiteral(valuePrefix(lines[i], col)) {
		return false
	}
	seen.at[at] = steps
	pre := csPrefix(lines, i, col)
	if csBaseURLs.MatchString(pre) {
		return true
	}
	if m := csArrowRe.FindStringSubmatch(pre); m != nil {
		return csUsed(lines, seen, m[1], m[2] != "", 0, len(lines), i, steps-1)
	}
	if strings.HasSuffix(strings.TrimSpace(pre), "=>") {
		return csSwitched(lines, seen, i, steps)
	}
	head, end := csMethod(lines, i)
	if csReturnRe.MatchString(pre) {
		return head >= 0 && csUsed(lines, seen, csHead(lines[head]), true, 0, len(lines), -1, steps-1)
	}
	if call, arg, named, ok := csArg(pre); ok {
		if g := csGivenRe.FindStringSubmatchIndex(pre); g != nil && head >= 0 && csHead(lines[head]) == callNameRe.FindStringSubmatch(call)[2] {
			return csUsed(lines, seen, pre[g[2]:g[3]], false, head, end, i, steps-1) // the default of a parameter
		}
		return csRequests(call, arg) || csBaseCall(lines, i, call) || csPassed(lines, seen, call, arg, named, steps)
	}
	g := csGivenRe.FindStringSubmatchIndex(pre)
	if g == nil {
		return false
	}
	name := pre[g[2]:g[3]]
	if head < 0 || !csLocal(lines, head, i, name, pre[:g[2]]) { // a field, a constant or a property
		return csUsed(lines, seen, name[strings.LastIndexByte(name, '.')+1:], false, 0, len(lines), i, steps-1)
	}
	again := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(name) + `\s*=[^=]`)
	for k := i + 1; k < end; k++ { // it gets another value at the same level: what follows is not ours
		if m := again.FindString(lines[k]); m != "" && indentOf(lines[k]) <= indentOf(lines[i]) && !goNamed(lines[k][len(m)-1:], name) {
			end = k
		}
	}
	return csUsed(lines, seen, name, false, i+1, end, i, steps-1)
}

// csLocal: name, assigned on line i, is a variable or parameter of the method that begins on line head.
func csLocal(lines []string, head, i int, name, before string) bool {
	if strings.Contains(name, ".") {
		return false
	}
	return csDeclRe.MatchString(before) || regexp.MustCompile(`[\w>?\]]\s+`+name+`\s*[;=,)]`).MatchString(strings.Join(lines[head:i], "\n"))
}

// csOwnVar: the value at col of line i is given to a variable of its method, which ends there: another method's
// variable of the same name is another one.
func csOwnVar(lines []string, i, col int) bool {
	pre := csPrefix(lines, i, col)
	g := csGivenRe.FindStringSubmatchIndex(pre)
	head, _ := csMethod(lines, i)
	return g != nil && head >= 0 && csLocal(lines, head, i, pre[g[2]:g[3]], pre[:g[2]])
}

// csUsed: name (called, if it is a method) is sent on a line of from..to, or handed on to something that is.
func csUsed(lines []string, seen *csSeen, name string, method bool, from, to, def, steps int) bool {
	if name == "" {
		return false
	}
	re := regexp.MustCompile(`(^|[^\w."])((?:\w+\??\.)*)` + regexp.QuoteMeta(name) + `\b`)
	for j := from; j < to; j++ {
		l := lines[j]
		if j == def || len(l) > 2000 || !strings.Contains(l, name) || method && csHead(l) == name {
			continue
		}
		for _, m := range re.FindAllStringSubmatchIndex(l, 8) {
			rest := l[m[1]:]
			if inText(l[:m[4]]) || method != strings.HasPrefix(rest, "(") {
				continue
			}
			if !method && csFlurlRe.MatchString(rest) {
				return true
			}
			if !method && strings.HasPrefix(strings.TrimPrefix(rest, "?"), ".") && !csPartRe.MatchString(rest) {
				continue // only a fact about it: target.Length
			}
			if csFollow(lines, seen, j, m[4], steps) {
				return true
			}
		}
	}
	return false
}

// csSwitched: the value on line i is an arm of a switch expression, whose own value is sent.
func csSwitched(lines []string, seen *csSeen, i, steps int) bool {
	for k := i - 1; k >= max(0, i-60); k-- {
		if strings.TrimSpace(lines[k]) == "" || indentOf(lines[k]) >= indentOf(lines[i]) {
			continue
		}
		if t := strings.TrimSpace(lines[k]); t == "{" {
			continue
		}
		m := csSwitchRe.FindStringIndex(lines[k])
		return m != nil && csFollow(lines, seen, k, m[0], steps)
	}
	return false
}

// csBaseCall: the address goes to the base class of a class that is named for what it talks to.
func csBaseCall(lines []string, i int, call string) bool {
	m := csBaseRe.FindStringSubmatch(call)
	if m == nil {
		return false
	}
	if m[1] != "base" {
		c := csClassRe.FindStringSubmatch(call)
		return c != nil && (csSenderRe.MatchString(c[1]) || csSenderRe.MatchString(m[1]))
	}
	for k := i; k >= 0; k-- {
		if c := csClassRe.FindStringSubmatch(lines[k]); c != nil {
			return csSenderRe.MatchString(c[1])
		}
	}
	return false
}

// csPassed: the value is an argument of a method of this file that sends that parameter. A method of a base class in
// another file counts by its name: await PostJsonAsync("https://...").
func csPassed(lines []string, seen *csSeen, call string, arg int, named string, steps int) bool {
	fn := callNameRe.FindStringSubmatch(call)
	heads, key := seen.headsOf(lines, fn[2]), fmt.Sprint(fn[2], " ", arg, " ", named)
	if steps <= seen.passed[key] {
		return false
	}
	seen.passed[key] = steps
	for _, j := range heads {
		text := strings.Join(lines[j:min(len(lines), j+20)], "\n")
		_, text, _ = strings.Cut(text[strings.Index(text, fn[2]):], "(")
		p := csParam(text, arg, named)
		if _, end := csMethod(lines, j+1); p != "" && csUsed(lines, seen, p, false, j+1, end, -1, steps-1) {
			return true
		}
	}
	return len(heads) == 0 && (fn[1] == "" || fn[1] == "this." || fn[1] == "base.") && csHandOnRe.MatchString(fn[2])
}

// csParam: the name of parameter number arg, or the one called named, in a method's head from behind its "(".
func csParam(text string, arg int, named string) string {
	depth, start, n := 0, 0, 0
	for k := 0; k < len(text); k++ {
		switch text[k] {
		case '(', '[', '<', '{':
			depth++
		case ')', ']', '>', '}':
			depth--
		}
		if depth < 0 || depth == 0 && text[k] == ',' {
			if m := csWordRe.FindStringSubmatch(strings.TrimSpace(text[start:k])); m != nil && (named == "" && n == arg || named != "" && m[1] == named) {
				return m[1]
			}
			start, n = k+1, n+1
		}
		if depth < 0 {
			break
		}
	}
	return ""
}

// csHead: the name of the method or constructor whose head begins on line l, or "".
func csHead(l string) string {
	if !strings.Contains(l, "(") || csNoHeadRe.MatchString(l[:strings.IndexByte(l, '(')]) {
		return ""
	}
	if m := csCtorRe.FindStringSubmatch(l); m != nil {
		return m[1]
	}
	if m := csMethodRe.FindStringSubmatch(l); m != nil {
		return m[1]
	}
	return ""
}

// csMethod: the line on which the method around line i begins, and the one behind its end (-1, -1: none).
func csMethod(lines []string, i int) (head, end int) {
	ind := 1 << 30
	for k := min(i, len(lines)-1); k >= 0; k-- {
		t := strings.TrimSpace(lines[k])
		if t == "" || t == "{" || t[0] == '#' || indentOf(lines[k]) >= ind {
			continue
		}
		if k < i {
			ind = indentOf(lines[k])
		}
		if csClassRe.MatchString(t) {
			break
		}
		if csHead(lines[k]) == "" {
			continue
		}
		for end = k + 1; end < len(lines); end++ {
			if t := strings.TrimSpace(lines[end]); t != "" && t[0] != '#' && indentOf(lines[end]) <= indentOf(lines[k]) && t[0] != '{' && t[0] != ')' {
				break
			}
		}
		return k, end
	}
	return -1, -1
}
