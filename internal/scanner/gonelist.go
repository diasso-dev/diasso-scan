package scanner

import (
	"regexp"
	"strings"
)

// Apps that moved off a model often keep its name in a list, to replace one that a user saved long ago:
// RETIRED_MODELS = new Set(['tts-1']), DEPRECATED_MODEL_UPGRADES = { 'gpt-4o': 'gpt-6-luna' }. Those names are not sent.

var (
	// A list, set or table on the right of a plain name. Not a call: retiredModel = client.create({...}) sends its model.
	goneListRe = regexp.MustCompile(`^\s*(?:(?:export|const|let|var|pub(?:\([^)]*\))?|public|private|static|readonly|final)\s+)*(\w+)\s*(?::[^=]*)?=\s*` +
		`&?(?:new\s+(?:Set|Map)(?:<[^()]*>)?\(|(?:frozenset|set|tuple|dict|Object\.freeze)\(|map\[string\][\w\[\]]*\{|\[\]string\{|[\[{(])`)
	goneNameRe = regexp.MustCompile(`(?i)retired|deprecated|discontinued|obsolete|removed|sunset`)
	// The models in NON_DEPRECATED_MODELS and DEPRECATED_PARAMS_BY_MODEL are still in use.
	keptNameRe = regexp.MustCompile(`(?i)un_?(?:retired|deprecated|removed)|no[nt]_?(?:retired|deprecated|discontinued|obsolete|removed|sunset)|(?:by|per|for)_?model|param`)
)

// goneModels: for each line of such a list, where on the line it starts and ends. ponytail: a list that is a property
// of an object or class (this.retiredModels = [...]) is read as before. In a list of tuples, like Rust's
// ("openai", "gpt-4o", "gpt-6-luna"), the new name gets no date either: nothing says which one is new.
func goneModels(lines []string) map[int][2]int {
	var gone map[int][2]int
	for i := 0; i < len(lines); i++ {
		low := strings.ToLower(lines[i])
		if !strings.Contains(low, "model") || !goneNameRe.MatchString(low) {
			continue
		}
		m := goneListRe.FindStringSubmatchIndex(lines[i])
		if m == nil {
			continue
		}
		name := strings.ToLower(lines[i][m[2]:m[3]])
		if !strings.Contains(name, "model") || !goneNameRe.MatchString(name) || keptNameRe.MatchString(name) {
			continue
		}
		if gone == nil {
			gone = map[int][2]int{}
		}
		first, from, depth := i, m[1]-1, 0 // m[1]-1: the bracket that opens it
		for ; i < len(lines); i++ {
			end := listEnd(lines[i], from, &depth)
			gone[i] = [2]int{from, end}
			if depth == 0 {
				break
			}
			from = 0
		}
		if depth != 0 { // never closed: not read right, so nothing in it is skipped
			for ; first < len(lines); first++ {
				delete(gone, first)
			}
		}
	}
	return gone
}

// listEnd counts the brackets of line from from on, and returns where depth gets back to 0, or the line's end.
// Brackets inside a string don't count.
func listEnd(line string, from int, depth *int) int {
	quote := byte(0)
	for k := from; k < len(line); k++ {
		switch c := line[k]; {
		case quote != 0:
			if c == '\\' {
				k++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case strings.IndexByte("([{", c) >= 0:
			*depth++
		case strings.IndexByte(")]}", c) >= 0:
			if *depth--; *depth == 0 {
				return k
			}
		}
	}
	return len(line)
}

// goneModel: the string at column at of this line is an old name in such a list. A value behind a key
// ('gpt-4o': 'gpt-6-luna') is the model the app sends instead, so it counts.
func (l *lineScan) goneModel(at int) bool {
	span, ok := l.gone[l.i]
	if !ok || at < span[0] || at >= span[1] {
		return false
	}
	before := strings.TrimRight(l.line[:at], " \t")
	return !strings.HasSuffix(before, ":") && !strings.HasSuffix(before, "=>")
}
