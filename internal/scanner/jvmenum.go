package scanner

import (
	"context"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Vendor addresses kept in a Java or Kotlin enum, OPENAI("OpenAI", "https://api.openai.com/v1"), and requested
// through the enum's getter: ProviderId.OPENAI.defaultUrl(), id().defaultUrl(), provider.getBaseUrl().

// enumAddr is one constant of an enum and the ways to read the address it was made with.
type enumAddr struct {
	enum, constant string
	read           []string // "defaultUrl()", "getUrl()", "url"
	inner          bool     // OPENAI(new OpenAi("https://...")): the constant holds a client made with the address
	isRead, built  bool     // a product file reads the address; one builds an SDK client for this constant (builtIn)
}

var (
	enumHeadRe  = regexp.MustCompile(`\benum\s+(?:class\s+)?([A-Z]\w*)`)
	enumConstRe = regexp.MustCompile(`^\s*([A-Z]\w*)\s*\(`)
	enumParamRe = regexp.MustCompile(`(\w+)\s*(?::[^:]*)?$`) // the name in "final String url" and "val url: String"
	jvmFieldRe  = regexp.MustCompile(`^\s*(?:this\.)?(\w+)\s*=\s*(\w+)\s*;`)
	// jvmMethodRe: a Java method's or a Kotlin function's opening line, with its return type before or after the name.
	jvmMethodRe  = regexp.MustCompile(`^\s*(?:@\w+(?:\([^()]*\))?\s+)*(?:(?:public|protected|private|static|final|override|synchronized|default|suspend|internal)\s+)*(?:fun\s+(\w+)|[\w.]+(?:<[^()=]*>)?(?:\[\])?\s+(\w+))\s*\(`)
	jvmNotTypeRe = regexp.MustCompile(`^\s*(?:return|new|else|throw|case|await)\b`)
	lombokRe     = regexp.MustCompile(`@(?:Getter|Data|Value)\b`)
	// jvmTernaryRe: String url = !configured.isBlank() ? configured : <value>.
	jvmTernaryRe = regexp.MustCompile(`^\s*(?:(?:final|var|val|String|URI)\s+)*(\w+)\s*=\s*[^=;][^;]*[?:]\s*$`)
	// caseThrowsRe: what follows a constant in a switch arm that only throws.
	caseThrowsRe = regexp.MustCompile(`^[\w\s,.]*(?:->|:)\s*\{?\s*throw\b`)
	jvmReturnRe  = regexp.MustCompile(`\breturn\b`)
)

func jvmFile(rel string) bool { e := path.Ext(rel); return e == ".java" || e == ".kt" }

// jvmMethod: the name of the method that line l opens, or "".
func jvmMethod(l string) string {
	if m := jvmMethodRe.FindStringSubmatch(l); m != nil && !jvmNotTypeRe.MatchString(l) {
		return m[1] + m[2]
	}
	return ""
}

// splitArgs cuts the text after an open bracket into its arguments, up to the bracket that closes it. Literals
// become "", so a comma or a bracket in one does not count.
func splitArgs(s string) (args []string, closed bool) {
	s = logLitRe.ReplaceAllString(s, `""`)
	depth, from := 0, 0
	for k := 0; k < len(s); k++ {
		switch s[k] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			if depth == 0 {
				return append(args, strings.TrimSpace(s[from:k])), true
			}
			depth--
		case ',':
			if depth == 0 {
				args, from = append(args, strings.TrimSpace(s[from:k])), k+1
			}
		}
	}
	return append(args, strings.TrimSpace(s[from:])), false
}

// enumAddress: the string at col of line i is an argument of an enum constant (nil if not). ponytail: a constant
// over at most 6 lines, in an enum whose first line is at most 120 lines up.
func enumAddress(lines []string, i, col int) *enumAddr {
	if col < 0 {
		return nil // a templated address
	}
	pre, arg, constant, inner := valuePrefix(lines[i], col), -1, "", false
	for k := i; k >= max(0, i-5); k-- {
		if k < i {
			pre = lines[k] + "\n" + pre
		}
		if m := enumConstRe.FindStringSubmatchIndex(pre); m != nil {
			args, closed := splitArgs(pre[m[1]:])
			if closed || args[len(args)-1] != "" && !enumInnerRe.MatchString(args[len(args)-1]) { // the constant ended before, or the address is inside another call
				return nil
			}
			inner = args[len(args)-1] != ""
			constant, arg = pre[m[2]:m[3]], len(args)-1
			break
		}
	}
	head := -1
	for k := i; constant != "" && k >= max(0, i-120) && head < 0; k-- {
		if enumHeadRe.MatchString(lines[k]) {
			head = k
		} else if jvmMethod(lines[k]) != "" || strings.HasPrefix(strings.TrimSpace(lines[k]), "}") {
			return nil // past the constants
		}
	}
	if head < 0 {
		return nil
	}
	e := &enumAddr{enum: enumHeadRe.FindStringSubmatch(lines[head])[1], constant: constant}
	if e.inner = inner; inner {
		return e
	}
	name := e.enum + `\s*\(`
	body := strings.Join(lines[head:min(len(lines), head+400)], "\n")
	m := regexp.MustCompile(`\b` + name).FindStringIndex(body)
	if m == nil {
		return e.readBy(nil, "", arg, lines[max(0, head-6):min(len(lines), head+400)])
	}
	params, _ := splitArgs(body[m[1]:])
	if arg >= len(params) {
		return nil
	}
	p := enumParamRe.FindStringSubmatch(params[arg])
	if p == nil {
		return nil
	}
	return e.readBy(p, body[m[1]:], arg, lines[max(0, head-6):min(len(lines), head+400)])
}

// readBy fills in how the address is read: p is its constructor parameter (nil: Lombok writes the constructor),
// ctor the text from the parameters on, lines the enum with the annotations above it.
func (e *enumAddr) readBy(p []string, ctor string, arg int, lines []string) *enumAddr {
	field := ""
	if p == nil { // the fields in their order
		n := 0
		for _, l := range lines {
			if m := lombokFieldRe.FindStringSubmatch(l); m != nil {
				if n == arg {
					field = m[1]
					break
				}
				n++
			}
		}
	} else {
		field = p[1] // Kotlin: val url: String
		for _, l := range strings.Split(ctor, "\n") {
			if m := jvmFieldRe.FindStringSubmatch(l); m != nil && m[2] == p[1] {
				field = m[1]
				break
			}
		}
	}
	if field == "" {
		return nil
	}
	getter := "get" + strings.ToUpper(field[:1]) + field[1:] + "()"
	e.read = []string{field}
	for i, l := range lines {
		if lombokRe.MatchString(l) && !slices.Contains(e.read, getter) {
			e.read = append(e.read, getter)
		}
		if n := jvmMethod(l); n != "" {
			ret := regexp.MustCompile(`(?:\breturn\s+|\)\s*(?::\s*\w+\s*)?=\s*)(?:this\.)?` + regexp.QuoteMeta(field) + `\s*(?:;|$|\})`)
			end := i + 1 // the method's lines, not the next method's
			for end < min(len(lines), i+3) && jvmMethod(lines[end]) == "" {
				end++
			}
			if ret.MatchString(strings.Join(lines[i:end], " ")) {
				e.read = append(e.read, n+"()")
			}
		}
	}
	return e
}

// lombokFieldRe: a field that Lombok's constructor takes.
var lombokFieldRe = regexp.MustCompile(`^\s*(?:private\s+|public\s+|protected\s+)?final\s+[\w<>\[\]., ]+?\s+(\w+)\s*;`)

// sentByEnum settles the addresses held in enums: one that a product file reads and requests is an endpoint,
// called where it is defined. ponytail: the enum by its name, no packages.
func sentByEnum(ctx context.Context, held []*Finding, src []srcFile) {
	if len(held) == 0 {
		return
	}
	for _, s := range src {
		if ctx.Err() != nil {
			return
		}
		if !jvmFile(s.rel) || devPath(s.rel) {
			continue
		}
		data, err := os.ReadFile(s.p)
		if err != nil {
			continue
		}
		text := string(decodeText(data))
		var lines []string
		for _, f := range held {
			if f.Kind != "host" || !strings.Contains(text, f.xenum.enum) {
				continue
			}
			if lines == nil {
				lines = codeLines(s.kind, text)
			}
			e := f.xenum
			if e.inner {
				if e.askedIn(lines, f.Provider) {
					f.Kind, f.Region = "endpoint", f.xregion
				}
				continue
			}
			e.isRead = e.isRead || e.readIn(lines)
			e.built = e.built || e.builtIn(lines, f.Provider)
			if e.isRead && e.built || e.sentIn(lines) {
				f.Kind, f.Region = "endpoint", f.xregion
			}
		}
	}
}

// readRe: the address is read, from the value in group 1.
func (e *enumAddr) readRe() *regexp.Regexp {
	quoted := make([]string, len(e.read))
	for k, r := range e.read {
		quoted[k] = regexp.QuoteMeta(r)
	}
	return regexp.MustCompile(`((?:\w+(?:\(\))?\.)*\w+(?:\(\))?)\.(?:` + strings.Join(quoted, "|") + `)(?:[^\w(]|$)`)
}

// readIn: the file reads the address through a value that can be this constant.
func (e *enumAddr) readIn(lines []string) bool {
	re := e.readRe()
	for _, l := range lines {
		if len(l) > 2000 || !slices.ContainsFunc(e.read, func(r string) bool { return strings.Contains(l, "."+r) }) {
			continue
		}
		for _, m := range re.FindAllStringSubmatchIndex(l, 8) {
			if recv := l[m[2]:m[3]]; recv != "this" && !inText(l[:m[0]]) && e.holds(recv, lines) {
				return true
			}
		}
	}
	return false
}

// builtIn: the file names this constant and builds the vendor's SDK client, or OpenAI's for a vendor that copies
// its API, with an address from a setting (JabRef's ChatModelFactory). ponytail: the constant and the client are
// not tied to each other beyond the file.
func (e *enumAddr) builtIn(lines []string, vendor string) bool {
	client := false
	for i, l := range lines {
		m := javaClientRe.FindStringSubmatch(l)
		if m == nil || client {
			continue
		}
		id := strings.ToLower(m[1])
		if m[2] != "" {
			id = lc4jVendor(m[2])
		}
		if id != vendor && (id != "openai" || vendor == "anthropic") {
			continue
		}
		chain := builderChain(lines, i)
		if loc := baseURLCallRe.FindStringIndex(chain); loc != nil {
			host, _, set, _ := baseURL("baseUrl=" + chain[loc[1]:])
			client = set && host == ""
		}
	}
	if !client {
		return false
	}
	text := strings.Join(lines, "\n")
	for _, at := range regexp.MustCompile(`\b`+e.constant+`\b`).FindAllStringIndex(text, -1) {
		if !inText(text[strings.LastIndexByte(text[:at[0]], '\n')+1:at[0]]) && !caseThrowsRe.MatchString(text[at[1]:]) {
			return true
		}
	}
	return false
}

// sentIn: the file reads the address through a value that can be this constant, and requests it.
func (e *enumAddr) sentIn(lines []string) bool {
	re := e.readRe()
	for j, l := range lines {
		if len(l) > 2000 || !slices.ContainsFunc(e.read, func(r string) bool { return strings.Contains(l, "."+r) }) {
			continue
		}
		for _, m := range re.FindAllStringSubmatchIndex(l, 8) {
			if !inText(l[:m[0]]) && e.holds(l[m[2]:m[3]], lines) && jvmValueSent(lines, j, m[0]) {
				return true
			}
		}
	}
	return false
}

// holds: recv can be this constant: it names it, the file gives it this constant, or it has the enum's type and
// the file gives it no constant.
func (e *enumAddr) holds(recv string, lines []string) bool {
	last := recv[strings.LastIndexByte(recv, '.')+1:]
	if strings.HasSuffix(recv, e.enum+"."+last) || last == strings.ToUpper(last) {
		return last == e.constant
	}
	name, call := strings.CutSuffix(last, "()")
	name = regexp.QuoteMeta(name)
	text := strings.Join(lines, "\n")
	set := `\b` + name + `\s*(?::\s*\w+\s*)?=\s*(?:\w+\.)*`
	typed := `\b` + e.enum + `\??\s+` + name + `\b|\b` + name + `\s*:\s*` + e.enum + `\b`
	if call {
		set = `\b` + name + `\(\)\s*(?::\s*\w+\s*)?(?:=\s*|\{\s*return\s+)(?:\w+\.)*`
		typed = `\b` + e.enum + `\s+` + name + `\(\)|\b` + name + `\(\)\s*:\s*` + e.enum + `\b`
	}
	given := regexp.MustCompile(set+e.enum+`\.([A-Z]\w*)\b`).FindAllStringSubmatch(text, -1)
	for _, g := range given {
		if g[1] == e.constant {
			return true
		}
	}
	return len(given) == 0 && regexp.MustCompile(typed).MatchString(text)
}

// jvmValueSent: the value at col of line j is a request's address, by itself, through a local, or through the
// method that returns it.
func jvmValueSent(lines []string, j, col int) bool {
	if sentAt(lines, j, lines[j], col, false) {
		return true
	}
	end, method := j, ""
	for k := j; k >= max(0, j-60) && method == ""; k-- {
		method = jvmMethod(lines[k])
	}
	for end+1 < min(len(lines), j+80) && jvmMethod(lines[end+1]) == "" {
		end++
	}
	pre := valuePrefix(lines[j], col)
	returned := jvmReturnRe.MatchString(pre) && !strings.Contains(pre[strings.LastIndex(pre, "return"):], "(")
	v := assignedName(lines, j, lines[j], col)
	if m := jvmTernaryRe.FindStringSubmatch(pre); v == "" && m != nil {
		v = m[1]
	}
	if v != "" {
		if nameSentIn(v, j, lines, false, j, end+1, true) >= 0 {
			return true
		}
		back := regexp.MustCompile(`\breturn\s+(?:[^;"]*[?:]\s*)?` + regexp.QuoteMeta(v) + `\b`)
		returned = slices.ContainsFunc(lines[j:end+1], back.MatchString)
	}
	return returned && method != "" && callSent(lines, -1, method)
}

var (
	enumInnerRe = regexp.MustCompile(`^new\s+[A-Z]\w*\($`)
	// jvmAskRe: a call given the path of a model API and the model: executeRequest(key, "chat/completions", MODEL, ...).
	jvmAskRe = regexp.MustCompile(`\b(\w+)\([^;"{}]*"/?(?:v1/)?(?:chat/completions|completions|embeddings|responses|images/generations)"\s*,\s*(?:"([^"]+)"|(?:\w+\.)*([A-Z][A-Z0-9_]+)\b)`)
	jvmLogRe = regexp.MustCompile(`(?i)^(?:trace|debug|info|warn|error|log|print\w*|format)$`)
)

// askedIn: the file names this constant and gives the vendor's path and one of its models to a call (Neo4j APOC's
// OpenAI procedures). ponytail: the way from there through the handler to the request is not followed.
func (e *enumAddr) askedIn(lines []string, vendor string) bool {
	text := strings.Join(lines, "\n")
	if !regexp.MustCompile(`\b` + e.enum + `\.` + e.constant + `\b`).MatchString(text) {
		return false
	}
	for _, m := range jvmAskRe.FindAllStringSubmatch(text, -1) {
		id := m[2]
		if m[3] != "" {
			if c := regexp.MustCompile(`\b` + m[3] + `\s*(?::\s*String\s*)?=\s*"([^"]+)"`).FindStringSubmatch(text); c != nil {
				id = c[1]
			}
		}
		if maker, _ := settingMaker(id); maker == vendor && !jvmLogRe.MatchString(m[1]) {
			return true
		}
	}
	return false
}
