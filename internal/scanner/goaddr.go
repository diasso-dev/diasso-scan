package scanner

import (
	"regexp"
	"strings"
)

// Go hands an address on together with an error, and often parsed:
//
//	base := fmt.Sprintf("https://...", model)
//	u, err := url.Parse(base)
//	return u.String(), nil
//
// goSent follows a value through such steps, each inside its own function, to
// a request (round 133: flexprice's Gemini call was only "mentioned").
// ponytail: one file, five steps, no types. A struct field and a url.URL{}
// literal are not followed.

var (
	goBuildRe  = regexp.MustCompile(`\b(?:url\.(?:Parse|ParseRequestURI|JoinPath)|fmt\.Sprintf|strings\.TrimRight|strings\.TrimSuffix)\(\s*$|\bfmt\.Sprintf\(\s*"%s[^"]*"\s*,\s*$`)
	goGivenRe  = regexp.MustCompile(`(?m)(?:^|[;{])\s*(?:if\s+)?(?:(?:var|const)\s+)?(\w+)(?:\s*,\s*\w+)?(?:\s+string)?\s*:?=\s*$`)
	goReturnRe = regexp.MustCompile(`\breturn\s+$`)
	goSendRe   = regexp.MustCompile(`\w*[cC]lient\.(?:Send|Do)\((?:\s*\w+\s*,)?\s*&?(?:\w+\.)?\w*Request\{`)
	// goGetterRe: a method that gives a request its address through an interface.
	goGetterRe = regexp.MustCompile(`(?i)request_?url$`)
	goURLKeyRe = regexp.MustCompile(`(?:^|[{,\s])URL:\s*$`)
)

const goSteps = 5

func goSent(lines []string, i, col int) bool { return goFollow(lines, i, col, goSteps) }

// goFollow: the value that starts at col of line i reaches a request.
func goFollow(lines []string, i, col, steps int) bool {
	own := valuePrefix(lines[i], col)
	if steps == 0 || inLiteral(own) {
		return false
	}
	pre := ctxPrefix(lines, i, own)
	for m := goBuildRe.FindStringIndex(pre); m != nil; m = goBuildRe.FindStringIndex(pre) {
		pre = pre[:m[0]]
	}
	if goReturnRe.MatchString(pre) {
		name := ""
		for k := i; k >= 0 && name == ""; k-- {
			if strings.HasPrefix(lines[k], "func ") {
				name = fnHead(lines[k])
			}
		}
		return name != "" && (goGetterRe.MatchString(name) || goUsed(lines, name, "(", 0, len(lines), -1, steps-1))
	}
	m := goGivenRe.FindStringSubmatch(pre)
	if m == nil {
		return goPassed(lines, pre, steps)
	}
	if m[1] == "_" {
		return false
	}
	if indentOf(lines[i]) == 0 || !goInFunc(lines, i) { // a constant of the file
		return goUsed(lines, m[1], "", 0, len(lines), i, steps-1)
	}
	end := i + 1
	for end < len(lines) && !strings.HasPrefix(lines[end], "}") {
		// The name gets another value at the same level: what follows is not ours.
		if a := goAnyAssign(lines[end]); a == m[1] && indentOf(lines[end]) <= indentOf(lines[i]) && !goNamed(lines[end][strings.Index(lines[end], "=")+1:], m[1]) {
			break
		}
		end++
	}
	return goUsed(lines, m[1], "", i+1, end, i, steps-1)
}

// goUsed: name (with "(" behind it: a call of it) is sent on a line of
// from..to, or handed on to something that is.
func goUsed(lines []string, name, after string, from, to, def, steps int) bool {
	re := regexp.MustCompile(`(^|[^\w."])((?:[a-z]\w*\.)?)` + name + `\b`)
	for j := from; j < to; j++ {
		l := lines[j]
		if j == def || len(l) > 2000 || !strings.Contains(l, name) || strings.HasPrefix(l, "func ") && fnHead(l) == name {
			continue
		}
		for _, m := range re.FindAllStringSubmatchIndex(l, 8) {
			rest := l[m[1]:]
			if after == "(" {
				if !strings.HasPrefix(rest, "(") { // the function itself, or a longer name
					continue
				}
			} else if m[4] != m[5] || strings.HasPrefix(rest, ".") && !strings.HasPrefix(rest, ".String()") && !strings.HasPrefix(rest, ".JoinPath(") {
				continue // a field of something else, or only a part of the address
			}
			at := m[4]
			if inText(l[:at]) {
				continue
			}
			if sentAt(lines, j, l, at, false) || goURLKeyRe.MatchString(l[:at]) && goSendRe.MatchString(strings.Join(lines[max(0, j-6):j+1], "\n")) || goFollow(lines, j, at, steps) {
				return true
			}
		}
	}
	return false
}

// goPassed: the value after pre is an argument of a function of this file, and
// that function sends the parameter.
func goPassed(lines []string, pre string, steps int) bool {
	depth, arg := 0, 0
	pre = logLitRe.ReplaceAllString(pre, `""`)
	for k := len(pre) - 1; k >= 0; k-- {
		switch pre[k] {
		case ')', '}', ']':
			depth++
		case ',':
			if depth == 0 {
				arg++
			}
		case '{', '[':
			if depth == 0 {
				return false
			}
			depth--
		case '(':
			if depth > 0 {
				depth--
				continue
			}
			m := callNameRe.FindStringSubmatch(pre[:k])
			return m != nil && goParamSent(lines, m[2], arg, steps)
		}
	}
	return false
}

func goParamSent(lines []string, fn string, arg, steps int) bool {
	for j, l := range lines {
		if !strings.HasPrefix(l, "func ") || fnHead(l) != fn {
			continue
		}
		body, head := j, l
		for body+1 < len(lines) && body < j+12 && !strings.HasSuffix(strings.TrimSpace(lines[body]), "{") {
			body++
			head += " " + lines[body]
		}
		_, params, _ := strings.Cut(head, fn+"(")
		p := strings.Split(params, ",")
		if arg >= len(p) {
			return false
		}
		w := strings.Fields(p[arg])
		if len(w) == 0 || !goWordRe.MatchString(w[0]) {
			return false
		}
		end := body + 1
		for end < len(lines) && !strings.HasPrefix(lines[end], "}") {
			end++
		}
		return goUsed(lines, w[0], "", body+1, end, -1, steps-1)
	}
	return false
}

var goWordRe = regexp.MustCompile(`^[a-zA-Z]\w*$`)

func goInFunc(lines []string, i int) bool {
	for k := i; k >= 0; k-- {
		if strings.HasPrefix(lines[k], "func ") {
			return true
		}
		if k < i && (strings.HasPrefix(lines[k], "}") || strings.HasPrefix(lines[k], ")")) {
			return false
		}
	}
	return false
}

var goAnyAssignRe = regexp.MustCompile(`^\s*(\w+)(?:\s*,\s*\w+)?\s*:?=[^=]`)

func goAnyAssign(l string) string {
	if m := goAnyAssignRe.FindStringSubmatch(l); m != nil {
		return m[1]
	}
	return ""
}

func goNamed(l, name string) bool {
	return regexp.MustCompile(`\b` + name + `\b`).MatchString(l)
}
