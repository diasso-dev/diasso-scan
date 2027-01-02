package scanner

import "regexp"

// The code around a model name, as it looks when a program only checks which model it was given:
// model === "gpt-4o", model.includes("gpt-4o"), "gpt-4o" in model. Nothing is sent there.
var (
	comparedBeforeRe = regexp.MustCompile(`(?:[=!]==?` + // model == "x"
		`|(?i:\b(?:includes|contains|rfind|compare|starts_?with|ends_?with|has|has_?prefix|has_?suffix|index_?of|equals(?:_?ignore_?case)?|eq_ignore_ascii_case|in_array)|\binclude\?|\b(?:start|end)_with\?)\s*\(\s*\(?` + // model.includes("x"
		`|(?i:\b(?:contains|has_?prefix|has_?suffix|equal_?fold|str_(?:contains|starts_with|ends_with)|stri?pos|strn?(?:case)?cmp|strstr))\((?:[^()]|\([^()]*\))*,` + // strings.HasPrefix(model, "x"
		`)\s*$`)
	comparedAfterRe = regexp.MustCompile(`^\s*(?:[=!]==?|(?:not\s+)?in\b|\.(?:equals(?:IgnoreCase)?|Equals)\()`)
	// More than one start of a name: model.startswith(("x", "y")), any(m in model for m in ("x", "y")), and
	// ["x", "y"].some(m => model.includes(m)). A list of whole names, model in ("x", "y") or ["x", "y"].includes(model),
	// is not here: often those are the models people can choose, and the menu is in a file we don't read.
	comparedListRe = regexp.MustCompile("(?:(?i:\\b(?:starts_?with|ends_?with)\\(\\()|\\bany\\(.*\\bin\\b.*\\bfor\\b.*\\bin\\s*[\\[({])\\s*(?:(?:\"[^\"]*\"|'[^']*')\\s*,\\s*)*$")
	comparedSomeRe = regexp.MustCompile("^(?:\\s*,\\s*(?:\"[^\"]*\"|'[^']*'))*\\s*,?\\s*\\]\\.some\\(")
)

// comparedModel: the string from start to end in line, quotes included, is only compared with.
// ponytail: one line at a time. A name on its own line in a longer list, a case in a switch and a key in a table count
// as before.
func comparedModel(line string, start, end int) bool {
	before, after := line[:start], line[end:]
	return comparedBeforeRe.MatchString(before) || comparedAfterRe.MatchString(after) ||
		comparedListRe.MatchString(before) || comparedSomeRe.MatchString(after)
}
