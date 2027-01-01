package scanner

import (
	"regexp"
	"strings"
)

var (
	// pickArmRe: the value after it is an arm of a choice (c ? a : b; a if c else b).
	pickArmRe = regexp.MustCompile(`(?:[?:]|\belse)\s*$`)
	// pickNextRe / pickOpenRe: a line that goes on with the choice above it, and one that the next line goes on with.
	pickNextRe = regexp.MustCompile(`^\s*(?:[?:)]|&&|\|\||(?:if|else|and|or)\b)`)
	pickOpenRe = regexp.MustCompile(`(?:[^=!<>]=|[(?:]|&&|\|\|)\s*$`)
	// pickCondRe: a condition's "?", not the one of a?.b, a ?? b or an optional key (a?: string).
	pickCondRe = regexp.MustCompile(`[^?\s]\s*\?(?:[^?.:]|$)`)
	pickIfRe   = regexp.MustCompile(`\bif\b.*\belse\s*$`)
	pickKeyRe  = regexp.MustCompile(`^\s*["']?[\w$-]+["']?\s*:`)
	groupRe    = regexp.MustCompile(`[^=!<>]=\s*\(\s*$`)
)

// pickedFor: the value after pre on line i is an arm of a choice, or stands in brackets of its own: the "baseURL = "
// or "baseURL: " the choice is made for, else "". Without this a comparison in the condition hides the name:
// const baseURL = provider === "openai" ? "https://api.openai.com/v1" : ... (oblien/openship).
// ponytail: 30 lines up at most, and a condition with a function body in it is not read.
func pickedFor(lines []string, i int, pre string) string {
	text := pre
	if t := strings.TrimSpace(pre); t != "" && !pickArmRe.MatchString(t) {
		return ""
	}
	for k, next := i-1, pre; k >= max(0, i-30) && len(text) < 4000; k-- {
		if strings.TrimSpace(lines[k]) == "" {
			continue
		}
		if strings.TrimSpace(next) != "" && !pickNextRe.MatchString(next) && !pickOpenRe.MatchString(lines[k]) {
			break
		}
		text, next = lines[k]+"\n"+text, lines[k]
	}
	// Strings keep their length, so a place in s is the same place in text.
	s := logLitRe.ReplaceAllStringFunc(text, func(q string) string { return q[:1] + strings.Repeat("_", len(q)-2) + q[len(q)-1:] })
	if loc := groupRe.FindStringIndex(s); loc != nil { // base_url = (\n  "https://..."
		return strings.TrimRight(text[:loc[1]], " \t\r\n(") + " "
	}
	depth := 0
	for k := len(s) - 1; k >= 0; k-- {
		switch c := s[k]; c {
		case ')', ']', '}':
			depth++
			continue
		case '(', '[', '{':
			if depth > 0 {
				depth--
				continue
			}
			if c == '(' && groupRe.MatchString(s[:k+1]) {
				continue
			}
		case ';', ',':
			if depth > 0 {
				continue
			}
		case '=':
			if depth > 0 || k+1 < len(s) && strings.IndexByte("=>~", s[k+1]) >= 0 || k > 0 && strings.IndexByte("=!<>", s[k-1]) >= 0 {
				continue
			}
			if !picks(s[k+1:]) {
				return ""
			}
			return text[:k+1] + " "
		default:
			continue
		}
		// The start of an argument or an entry: only a key has a name.
		if m := pickKeyRe.FindStringIndex(s[k+1:]); m != nil && picks(s[k+1+m[1]:]) {
			return text[:k+1+m[1]] + " "
		}
		return ""
	}
	return ""
}

// picks: s, from the name up to the value, has the condition of a choice.
func picks(s string) bool {
	s = strings.ReplaceAll(s, "\n", " ")
	return pickCondRe.MatchString(s) || pickIfRe.MatchString(s)
}
