package scanner

import (
	"regexp/syntax"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// Cheap checks in front of the costly regexes. None of them decides anything:
// each only skips a regex that cannot match (speed_test.go compares them).

// startsWord: the line's first text is one of words, as in `^\s*(?:const|let)`.
func startsWord(l string, words ...string) bool {
	l = strings.TrimLeft(l, "\t\n\f\r ") // what \s means to regexp
	for _, w := range words {
		if strings.HasPrefix(l, w) {
			return true
		}
	}
	return false
}

// mayLoad: the line can be a require, a dynamic import or a loader call that
// binds names (jsRequireSpec, jsDynSpec, jsDynMemberSpec, jsLoadSpec).
func mayLoad(l string) bool {
	return startsWord(l, "const", "let", "var", "this.", "(") &&
		(strings.Contains(l, "equire") || strings.Contains(l, "mport") || strings.Contains(l, "oad"))
}

// nextLiteral finds the first string literal of s at or after from, by the
// same rules as literalRe: up to 160 characters, no backslash, one line.
func nextLiteral(s string, from int) (start, end int, ok bool) {
	for i := from; i < len(s); i++ {
		q := s[i]
		if q != '"' && q != '\'' && q != '`' {
			continue
		}
		k := i + 1
		for n := 0; k < len(s) && s[k] != q && s[k] != '\\' && s[k] != '\n' && n < 160; n++ {
			if s[k] < utf8.RuneSelf {
				k++
				continue
			}
			_, w := utf8.DecodeRuneInString(s[k:])
			k += w
		}
		if k < len(s) && s[k] == q {
			return i, k + 1, true
		}
	}
	return 0, 0, false
}

// replaceLiterals is literalRe.ReplaceAllString(s, with) for a plain with.
func replaceLiterals(s, with string) string {
	start, end, ok := nextLiteral(s, 0)
	if !ok {
		return s
	}
	var b strings.Builder
	at := 0
	for ; ok; start, end, ok = nextLiteral(s, end) {
		b.WriteString(s[at:start])
		b.WriteString(with)
		at = end
	}
	b.WriteString(s[at:])
	return b.String()
}

// need: the literals every match of a rule contains, all of them and not just
// the rarest. "import" is on every other line of a TypeScript file, "import"
// with "mcp" is not.
type need struct {
	lit      string
	fold     bool   // compare lit with the lowercased line
	all, any []need // every one of all, at least one of any
}

func (n need) in(line, low string) bool {
	if n.fold {
		line = low
	}
	if n.lit != "" {
		return strings.Contains(line, n.lit)
	}
	for _, x := range n.all {
		if !x.in(line, low) {
			return false
		}
	}
	for _, x := range n.any {
		if x.in(line, low) {
			return true
		}
	}
	return len(n.any) == 0
}

func (n need) folds() bool {
	return n.fold || slices.ContainsFunc(n.all, need.folds) || slices.ContainsFunc(n.any, need.folds)
}

// needOf returns false when re can match without any fixed text.
func needOf(re *syntax.Regexp) (need, bool) {
	switch re.Op {
	case syntax.OpLiteral:
		n := need{lit: string(re.Rune), fold: re.Flags&syntax.FoldCase != 0}
		if n.fold {
			n.lit = strings.ToLower(n.lit)
			if strings.ContainsFunc(n.lit, func(r rune) bool { return r >= utf8.RuneSelf }) {
				return need{}, false // foldLine does not cover its folds
			}
		}
		return n, true
	case syntax.OpCapture, syntax.OpPlus:
		return needOf(re.Sub[0])
	case syntax.OpRepeat:
		if re.Min >= 1 {
			return needOf(re.Sub[0])
		}
	case syntax.OpConcat:
		var n need
		for _, sub := range re.Sub {
			if x, ok := needOf(sub); ok && len(x.lit) != 1 { // one letter rules out nothing
				n.all = append(n.all, x)
			}
		}
		return n, len(n.all) > 0
	case syntax.OpAlternate:
		var n need
		for _, sub := range re.Sub {
			x, ok := needOf(sub)
			if !ok {
				return need{}, false
			}
			n.any = append(n.any, x)
		}
		return n, true
	}
	return need{}, false
}

// familyHints[i] is the hint of families[i].
var familyHints []litHint

// ruleHints: the hints of vendorCalls, then appSignals, then genericCalls.
func ruleHints() []litHint {
	var out []litHint
	for _, vc := range vendorCalls {
		out = append(out, vc.hint)
	}
	out = append(out, appSignalHints...)
	for _, g := range genericCalls {
		out = append(out, g.hint)
	}
	return out
}

// litIndex finds which of many literals a text holds in one pass: the
// literals are kept by their first two bytes.
type litIndex struct {
	at   [1 << 16]uint16 // two bytes -> index in sets, 0 for none
	sets [][]ruleLit
	one  []ruleLit // one-byte literals
}

type ruleLit struct {
	lit  string
	rule int
}

func (x *litIndex) add(l ruleLit) {
	if len(l.lit) < 2 {
		x.one = append(x.one, l)
		return
	}
	k := int(l.lit[0])<<8 | int(l.lit[1])
	if x.at[k] == 0 {
		if x.sets == nil {
			x.sets = [][]ruleLit{nil}
		}
		x.at[k] = uint16(len(x.sets))
		x.sets = append(x.sets, nil)
	}
	x.sets[x.at[k]] = append(x.sets[x.at[k]], l)
}

// mark sets hit[rule] for every rule with a literal in text.
func (x *litIndex) mark(text string, hit []bool) {
	for _, l := range x.one {
		hit[l.rule] = hit[l.rule] || strings.Contains(text, l.lit)
	}
	for i := 1; i < len(text); i++ {
		n := x.at[int(text[i-1])<<8|int(text[i])]
		if n == 0 {
			continue
		}
		for _, l := range x.sets[n] {
			if !hit[l.rule] && strings.HasPrefix(text[i-1:], l.lit) {
				hit[l.rule] = true
			}
		}
	}
}

// ruleLits: always is true for the rules without a hint, plain and fold hold
// the literals of the others.
type ruleLits struct {
	always      []bool
	plain, fold litIndex
}

var ruleIndex = sync.OnceValue(func() *ruleLits { return indexHints(ruleHints()) })

func indexHints(hints []litHint) *ruleLits {
	x := &ruleLits{}
	for i, h := range hints {
		x.always = append(x.always, !h.ok)
		for _, l := range h.lits {
			if h.fold {
				x.fold.add(ruleLit{l, i})
			} else {
				x.plain.add(ruleLit{l, i})
			}
		}
	}
	return x
}

// rulesIn: for each rule of ruleHints, whether text (low:
// foldLine(text)) holds one of its literals: litHint.any, asked once for all rules.
func rulesIn(text, low string) []bool { return ruleIndex().in(text, low) }

func (x *ruleLits) in(text, low string) []bool {
	hit := slices.Clone(x.always)
	x.plain.mark(text, hit)
	x.fold.mark(low, hit)
	return hit
}

var hostIndex = sync.OnceValue(func() *ruleLits {
	var hints []litHint
	for _, r := range hostRules {
		hints = append(hints, r.re.hint)
	}
	return indexHints(hints)
})

// hostRulesIn is rulesIn for hostRules.
func hostRulesIn(h, low string) []bool { return hostIndex().in(h, low) }

// envNamesIn: the env names of envIndex in s, in order. Every one is a single
// word, so each word of s is looked up.
func envNamesIn(s string) (out []string) {
	for i := 0; i < len(s); i++ {
		from := i
		for i < len(s) && (s[i] == '_' || s[i] >= '0' && s[i] <= '9' || s[i] >= 'A' && s[i] <= 'Z' || s[i] >= 'a' && s[i] <= 'z') {
			i++
		}
		if i > from && envIndex[s[from:i]] != "" {
			out = append(out, s[from:i])
		}
	}
	return out
}
