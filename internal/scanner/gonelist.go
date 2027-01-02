package scanner

import (
	"regexp"
	"strings"
)

// Apps that moved off a model often keep its name in a list, to replace one that a user saved long ago:
// RETIRED_MODELS = new Set(['tts-1']), DEPRECATED_MODEL_UPGRADES = { 'gpt-4o': 'gpt-6-luna' }. Or a row per model, to warn who
// still has it chosen: Retirement("gpt-4o", JAN_14, "gpt-6-luna"). Those names are not sent.

var (
	// A list, set or table on the right of a plain name. Not a call: retiredModel = client.create({...}) sends its model.
	goneListRe = regexp.MustCompile(`^\s*(?:(?:export|const|let|var|val|internal|pub(?:\([^)]*\))?|public|private|static|readonly|final)\s+)*(\w+)\s*(?::[^=]*)?=\s*` +
		`&?(?:new\s+(?:Set|Map)(?:<[^()]*>)?\(|(?:frozenset|set|tuple|dict|Object\.freeze)\(|map\[string\][\w\[\]]*\{|\[\]string\{|(?:mutable)?(?:set|list|map)Of(?:<[^()]*>)?\(|[\[{(])`)
	// A row that names a model and its last day. The class has to be called after that, so DeprecatedModelClient("gpt-4o") is not one.
	goneRowRe  = regexp.MustCompile(`(?:^|[\s(\[{,])((?:[A-Z]\w*)?(?:Retirement|Deprecation|Discontinuation|(?:Retired|Deprecated|Discontinued|Obsolete|Removed|Sunset)Model)(?:Info|Entry)?)\(`)
	goneWordRe = regexp.MustCompile(`retire|deprecat|discontinu|obsolete|removed|sunset`)
	goneNameRe = regexp.MustCompile(`(?i)retired|deprecated|discontinued|obsolete|removed|sunset`)
	// The models in NON_DEPRECATED_MODELS and DEPRECATED_PARAMS_BY_MODEL are still in use.
	keptNameRe = regexp.MustCompile(`(?i)un_?(?:retired|deprecated|removed)|no[nt]_?(?:retired|deprecated|discontinued|obsolete|removed|sunset)|(?:by|per|for)_?model|param`)
)

// goneModels: for each line of such a list or row, where on the line it starts and ends. ponytail: a list that is a
// property of an object or class (this.retiredModels = [...]) is read as before. In a list of tuples, like Rust's
// ("openai", "gpt-4o", "gpt-6-luna"), and in a row, the new name gets no date either: nothing says which one is new.
func goneModels(lines []string) map[int][][2]int {
	gone := map[int][][2]int{}
	for i := 0; i < len(lines); i++ {
		low := strings.ToLower(lines[i])
		if !goneWordRe.MatchString(low) {
			continue
		}
		if m := goneListRe.FindStringSubmatchIndex(lines[i]); m != nil {
			name := strings.ToLower(lines[i][m[2]:m[3]])
			if strings.Contains(name, "model") && goneNameRe.MatchString(name) && !keptNameRe.MatchString(name) {
				if last, _, ok := closeAt(lines, i, m[1]-1); ok { // m[1]-1: the bracket that opens it
					markGone(gone, lines, i, m[1]-1)
					i = last
				}
				continue
			}
		}
		for _, m := range goneRowRe.FindAllStringSubmatchIndex(lines[i], -1) {
			if keptNameRe.MatchString(lines[i][m[2]:m[3]]) {
				continue
			}
			// DeprecatedModel("gpt-4o").ask(text) is an object that is used, not a row.
			last, end, ok := closeAt(lines, i, m[1]-1)
			if !ok {
				continue
			}
			rest := strings.TrimSpace(lines[last][end+1:])
			if rest == "" && last+1 < len(lines) {
				rest = strings.TrimSpace(lines[last+1])
			}
			if !strings.HasPrefix(rest, ".") && !strings.HasPrefix(rest, "?.") && !strings.HasPrefix(rest, "!!") {
				markGone(gone, lines, i, m[1]-1)
			}
		}
	}
	return gone
}

// closeAt: the line and column where the bracket at column from of line i closes. Never closed = not ok, and then
// nothing in it is skipped.
func closeAt(lines []string, i, from int) (line, col int, ok bool) {
	for depth := 0; i < len(lines); i, from = i+1, 0 {
		if end := listEnd(lines[i], from, &depth); depth == 0 {
			return i, end, true
		}
	}
	return 0, 0, false
}

func markGone(gone map[int][][2]int, lines []string, i, from int) {
	for depth := 0; i < len(lines); i, from = i+1, 0 {
		end := listEnd(lines[i], from, &depth)
		gone[i] = append(gone[i], [2]int{from, end})
		if depth == 0 {
			return
		}
	}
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
	for _, span := range l.gone[l.i] {
		if at >= span[0] && at < span[1] {
			before := strings.TrimRight(l.line[:at], " \t")
			return !strings.HasSuffix(before, ":") && !strings.HasSuffix(before, "=>") && !strings.HasSuffix(before, "\" to")
		}
	}
	return false
}
