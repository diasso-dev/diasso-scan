package scanner

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// cljLines drops Clojure ; comments (outside "strings"); docstrings stay.
func cljLines(raw []string) []string {
	out := make([]string, len(raw))
	for i, l := range raw {
		q := false
		for j := 0; j < len(l); j++ {
			if c := l[j]; c == '\\' {
				j++
			} else if c == '"' {
				q = !q
			} else if c == ';' && !q {
				l = l[:j]
				break
			}
		}
		out[i] = l
	}
	return out
}

var (
	scriptOpenRe  = regexp.MustCompile(`(?i)<script\b[^>]*>`)
	scriptCloseRe = regexp.MustCompile(`(?i)</script\s*>`)
	nbCellRe      = regexp.MustCompile(`^\s*"cell_type"\s*:\s*"(\w+)"`)
	nbSourceRe    = regexp.MustCompile(`^\s*"source"\s*:\s*(\[|".*")\s*,?\s*$`)
	nbLineRe      = regexp.MustCompile(`^\s*(".*")\s*,?\s*$`)
)

// scriptLines keeps only the code of a component or notebook, blanking the
// rest so line numbers still point into the file (bench bug 7): Svelte / Vue /
// Astro <script> blocks and Astro frontmatter; notebook code cells, each JSON
// string decoded on its own line. ponytail: line-based (one tag or one source
// string per line, the layout nbformat and component files use); nbCells reads
// a notebook written another way.
func scriptLines(name string, raw []string) []string {
	ext := strings.ToLower(path.Ext(name))
	if ext != ".svelte" && ext != ".vue" && ext != ".astro" && ext != ".ipynb" {
		return raw
	}
	out := make([]string, len(raw))
	if ext == ".ipynb" {
		code, src := false, false
		for i, l := range raw {
			switch {
			case src && strings.HasPrefix(strings.TrimSpace(l), "]"):
				src = false
			case src:
				if m := nbLineRe.FindStringSubmatch(l); m != nil {
					out[i] = nbString(m[1])
				}
			case nbCellRe.MatchString(l):
				code = nbCellRe.FindStringSubmatch(l)[1] == "code"
			case code && nbSourceRe.MatchString(l):
				if v := nbSourceRe.FindStringSubmatch(l)[1]; v == "[" {
					src = true
				} else {
					out[i] = nbString(v)
				}
			}
		}
		return out
	}
	in, front := false, false
	for i, l := range raw {
		if ext == ".astro" && strings.TrimSpace(l) == "---" && (i == 0 || front) {
			front = !front
			continue
		}
		if front {
			out[i] = l
			continue
		}
		rest := l
		if !in {
			loc := scriptOpenRe.FindStringIndex(rest)
			if loc == nil {
				continue
			}
			in, rest = true, rest[loc[1]:]
		}
		if loc := scriptCloseRe.FindStringIndex(rest); loc != nil {
			in, rest = false, rest[:loc[0]]
		}
		out[i] = rest
	}
	return out
}

// nbPackedRe: a cell's source on one line: a string with line breaks in it, or a list.
var nbPackedRe = regexp.MustCompile(`"source"[ \t]*:[ \t]*(?:"[^\n]*\\n|\[[ \t]*")`)

// nbCells reads a notebook as JSON, for one that is not laid out one source
// string per line (a whole notebook or a cell on one line). at[i] is the line
// of the file that lines[i] is on. Not a notebook, or cut off: nothing.
func nbCells(data []byte) (lines []string, at []int) {
	dec := json.NewDecoder(bytes.NewReader(data))
	row, seen := 1, int64(0) // the line that byte seen is on
	var walk func(depth int) bool
	walk = func(depth int) bool {
		t, err := dec.Token()
		d, open := t.(json.Delim)
		if err != nil || depth > 8 { // worksheets, sheet, cells, cell: a notebook is not deeper
			return false
		}
		if !open {
			return true
		}
		var kind any
		var src json.RawMessage
		var end int64
		for dec.More() {
			if d == '[' {
				if !walk(depth + 1) {
					return false
				}
				continue
			}
			key, err := dec.Token()
			if err != nil {
				return false
			}
			var skip json.RawMessage
			switch key {
			case "cells", "worksheets":
				if !walk(depth + 1) {
					return false
				}
				continue
			case "cell_type":
				err = dec.Decode(&kind)
			case "source", "input": // input: nbformat 3
				err = dec.Decode(&src)
				end = dec.InputOffset()
			default:
				err = dec.Decode(&skip)
			}
			if err != nil {
				return false
			}
		}
		if _, err := dec.Token(); err != nil {
			return false
		}
		if kind != "code" {
			return true
		}
		start := end - int64(len(src))
		for part := json.NewDecoder(bytes.NewReader(src)); ; {
			t, err := part.Token()
			if err != nil {
				return true // the end of src
			}
			s, ok := t.(string)
			if !ok {
				continue
			}
			off := start + part.InputOffset()
			row += bytes.Count(data[seen:off], []byte("\n"))
			seen = off
			for _, l := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
				if c := strings.TrimSpace(l); strings.HasPrefix(c, "!") || strings.HasPrefix(c, "%") {
					l = "" // shell and magic lines, as in nbString
				}
				lines, at = append(lines, l), append(at, row)
			}
		}
	}
	if !walk(0) {
		return nil, nil
	}
	return lines, at
}

// nbString decodes one notebook source string; shell and magic lines (!pip,
// %pip) are not Python.
func nbString(q string) string {
	var s string
	if json.Unmarshal([]byte(q), &s) != nil {
		return ""
	}
	s = strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", " ")
	if t := strings.TrimSpace(s); strings.HasPrefix(t, "!") || strings.HasPrefix(t, "%") {
		return ""
	}
	return s
}

// decodeText returns UTF-8 text: a UTF-16 file with a byte order mark (some
// Windows editors) is decoded, a UTF-8 BOM dropped (QA-1219 M2). Anything
// else is returned as is.
func decodeText(b []byte) []byte {
	if len(b) >= 2 && (b[0] == 0xFF && b[1] == 0xFE || b[0] == 0xFE && b[1] == 0xFF) {
		u := make([]uint16, (len(b)-2)/2)
		for i := range u {
			if b[0] == 0xFF {
				u[i] = uint16(b[2+2*i]) | uint16(b[3+2*i])<<8
			} else {
				u[i] = uint16(b[2+2*i])<<8 | uint16(b[3+2*i])
			}
		}
		return []byte(string(utf16.Decode(u)))
	}
	return bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
}

// binaryText: NUL bytes in the first 8 KB, unless the file is valid UTF-8
// with at most one NUL per 4 KB read (a literal '\x00' joined into a string,
// QA A8).
func binaryText(data []byte) bool {
	head := data[:min(len(data), 8192)]
	nul := bytes.Count(head, []byte{0})
	return nul > 0 && (nul > len(head)/4096 || !utf8.Valid(data))
}

// jsonStringsOutside marks the bytes of s that sit outside every JSON string on
// the line. Quotes are counted from the start of the line and a backslash-
// escaped quote does not open or close one; a JSON string cannot span lines, so
// a line is the whole scope. It is what tells a "name": "value" pair in
// package.json from the same text inside a script or a description (#20).
func jsonStringsOutside(s string) []bool {
	outside := make([]bool, len(s))
	open, escaped := false, false
	for i := 0; i < len(s); i++ {
		outside[i] = !open
		switch {
		case escaped:
			escaped = false
		case open && s[i] == '\\':
			escaped = true
		case s[i] == '"':
			open = !open
		}
	}
	return outside
}

// stripBlockComments removes /* ... */ spans (JS, Go), including inline ones
// and blocks over several lines, outside string literals. ponytail: per-line
// quote state, like stripComment.
func stripBlockComments(raw []string) []string {
	out := make([]string, len(raw))
	in := false
	for i, s := range raw {
		var b strings.Builder
		var q byte
		for j := 0; j < len(s); j++ {
			c := s[j]
			switch {
			case in:
				if c == '*' && j+1 < len(s) && s[j+1] == '/' {
					in = false
					j++
					b.WriteByte(' ')
				}
				continue
			case q != 0:
				if c == '\\' && j+1 < len(s) {
					b.WriteByte(c)
					j++
					c = s[j]
				} else if c == q {
					q = 0
				}
			case c == '"' || c == '\'' || c == '`':
				q = c
			case c == '/' && j+1 < len(s) && s[j+1] == '*':
				in = true
				j++
				continue
			case c == '/' && j+1 < len(s) && s[j+1] == '/' && (j == 0 || s[j-1] != ':'):
				b.WriteString(s[j:]) // a line comment: stripComment drops it
				j = len(s)
				continue
			}
			b.WriteByte(c)
		}
		out[i] = b.String()
	}
	return out
}

// sampleCodeRe: a line of source code that only a code sample or generated
// file holds inside a JS template literal: an import / require line (plain or
// destructured, bench run 9 X10) or an install / curl command.
var sampleCodeRe = regexp.MustCompile(`(?m)^\s*(?:import\s+[^\n]*\bfrom\s+["']|import\s+["']|import\s+[\w.]+(?:\s+as\s+\w+)?;?\s*$|from\s+[\w.]+\s+import\s|(?:const|let|var)\s+(?:\w+|\{[^}\n]*\})\s*=\s*require\(|pip3?\s+install\s|npm\s+(?:i|install)\s|curl\s)`)

// envSnippet: a template literal that is a .env file shown to the user
// (Latitude's onboarding: `WATSONX_API_KEY=...\nWATSONX_URL=https://...`),
// every line a NAME=value assignment.
func envSnippet(body string) bool {
	n := 0
	for _, l := range strings.Split(body, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if !envLineRe.MatchString(l) {
			return false
		}
		n++
	}
	return n >= 2
}

var envLineRe = regexp.MustCompile(`^\s*(?:export\s+)?[A-Z][A-Z0-9_]*=\S`)

// blankSampleCode blanks multi-line JS template literals that hold sample
// code (a snippet shown in docs or a dashboard, a scaffold written to disk):
// the program never runs it, so its imports and calls are not evidence.
// Prompt templates (no import line) are kept. ponytail: a small lexer that
// tracks quotes and line comments, not ${...} nesting; a backtick inside an
// interpolation ends the literal early, which only keeps lines (no blanking).
func blankSampleCode(lines []string) []string {
	out := append([]string(nil), lines...)
	in, si, sj := false, 0, 0 // inside a template literal opened at line si, column sj
	for i, s := range lines {
		var q byte
		for j := 0; j < len(s); j++ {
			c := s[j]
			switch {
			case c == '\\':
				j++
			case in:
				if c != '`' {
					continue
				}
				in = false
				if i == si {
					continue
				}
				body := lines[si][sj+1:] + "\n" + strings.Join(lines[si+1:i], "\n") + "\n" + s[:j]
				if !sampleCodeRe.MatchString(body) && !envSnippet(body) {
					continue
				}
				out[si] = lines[si][:sj+1]
				for k := si + 1; k < i; k++ {
					out[k] = ""
				}
				out[i] = strings.Repeat(" ", j) + s[j:]
			case q != 0:
				if c == q {
					q = 0
				}
			case c == '"' || c == '\'':
				q = c
			case c == '/' && j+1 < len(s) && s[j+1] == '/':
				j = len(s)
			case c == '`':
				in, si, sj = true, i, j
			}
		}
	}
	return out
}

// apiContractRe: the version key an OpenAPI / Swagger / AsyncAPI document
// starts with. Such a contract describes an API; its servers block is a host
// mention, not a client calling it.
var apiContractRe = regexp.MustCompile(`^\s*["']?(?:openapi|swagger|asyncapi)["']?\s*[:=]\s*["']?\d`)

// apiContract: the version key sits among the file's first 30 lines (after a
// license header or comments at most).
func apiContract(raw []string) bool {
	for _, l := range raw[:min(len(raw), 30)] {
		if apiContractRe.MatchString(l) {
			return true
		}
	}
	return false
}

// blankDocstrings blanks Python string statements (module, class or function
// docstrings, bare string expressions): a docstring's usage example is not a
// call. It tracks every string opener and closer on a line (triple single
// or double quotes with any r/u/b/f prefix), outside comments and other
// strings, so the closing quotes of an assigned multi-line string (PROMPT = """ ... """ on its own
// line) never open a fake docstring (QA-1219 H1). Assigned and argument
// strings keep their text; code after a closing quote is kept. ponytail: a
// small lexer, not a tokenizer: brackets count for "starts a statement", a
// backslash line continuation does not.
func blankDocstrings(raw []string) []string {
	out := make([]string, len(raw))
	delim, blank, depth := "", false, 0 // open triple-quoted string; blanked; bracket depth
	for i, s := range raw {
		b := []byte(s)
		for j := 0; j < len(b); j++ {
			c := b[j]
			if delim != "" {
				switch {
				case c == '\\':
					if blank {
						b[j] = ' '
						if j+1 < len(b) {
							b[j+1] = ' '
						}
					}
					j++
				case strings.HasPrefix(s[j:], delim):
					if blank {
						copy(b[j:j+3], "   ")
					}
					delim, blank = "", false
					j += 2
				case blank:
					b[j] = ' '
				}
				continue
			}
			switch {
			case c == '#':
				j = len(b) // a comment: stripComment drops it
			case c == '(' || c == '[' || c == '{':
				depth++
			case (c == ')' || c == ']' || c == '}') && depth > 0:
				depth--
			case c == '"' || c == '\'':
				if q := s[j:min(j+3, len(s))]; q == `"""` || q == "'''" {
					p := j // the string's start, prefix included
					for p > 0 && strings.IndexByte("rRuUbBfF", s[p-1]) >= 0 {
						p--
					}
					delim, blank = q, depth == 0 && strings.TrimSpace(s[:p]) == ""
					if blank {
						for k := p; k < j+3; k++ {
							b[k] = ' '
						}
					}
					j += 2
					continue
				}
				for j++; j < len(b) && b[j] != c; j++ { // a one-line string
					if b[j] == '\\' {
						j++
					}
				}
			}
		}
		out[i] = string(b)
	}
	return out
}

// pyOpenImportRe: an import whose name list goes on over the next lines, in
// parentheses that do not close on the line or behind a backslash.
var pyOpenImportRe = regexp.MustCompile(`^\s*(?:from\s+[\w.]+\s+)?import(?:\s*\([^)]*|\s[^()]*\\\s*)$`)

// joinPyImports puts a Python import written over several lines ("from x
// import (\n    A,\n    B,\n)", what black and ruff produce for a long
// import, or a backslash continuation) on its first line and blanks the
// lines it took, so the import rules read its names as one line at the same
// index. Returns a copy: lines (already comment-stripped) stay as they are.
// ponytail: up to 50 lines an import, like joinJSImports.
func joinPyImports(lines []string) []string {
	lines = append([]string(nil), lines...)
	for i := 0; i < len(lines); i++ {
		if !pyOpenImportRe.MatchString(lines[i]) {
			continue
		}
		paren := strings.Contains(lines[i], "(")
		l := strings.TrimRight(lines[i], "\\ \t")
		k := i
		for end := i + 50; k+1 < len(lines) && k < end; {
			k++
			part := strings.TrimSpace(lines[k])
			cont := strings.HasSuffix(part, "\\")
			l += " " + strings.TrimSpace(strings.TrimSuffix(part, "\\"))
			lines[k] = ""
			if paren && strings.Contains(part, ")") || !paren && !cont {
				break
			}
		}
		lines[i] = l
		i = k
	}
	return lines
}

// stripComment drops a trailing comment outside string literals: '#' after
// whitespace (hash=true: Python, YAML, TOML, requirements) or '//' not after
// ':' (JS, Go). ponytail: per-line quote state; a comment marker inside a
// multi-line string is cut, which only loses evidence.
func stripComment(s string, hash bool) string {
	var q byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == '\\' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'' || c == '`':
			q = c
		case hash && c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return s[:i]
		case !hash && c == '/' && i+1 < len(s) && s[i+1] == '/' && (i == 0 || s[i-1] != ':'):
			return s[:i]
		}
	}
	return s
}

func keyType(k string) string {
	for _, p := range []struct{ pre, name string }{{"sk-ant-", "Anthropic"}, {"sk-", "OpenAI-format"}, {"gsk_", "Groq"}, {"AIza", "Google"}, {"r8_", "Replicate"}, {"hf_", "Hugging Face"}, {"pcsk_", "Pinecone"}, {"xai-", "xAI"}} {
		if strings.HasPrefix(k, p.pre) {
			return p.name + " API key literal (" + p.pre + "...)"
		}
	}
	return "API key literal"
}

var userinfoRe = regexp.MustCompile("(?i)\\b((?:https?|wss?)://)[^/?#\\s\"'`@]+@")

func shorten(s string) string {
	if len(s) > 60 {
		return s[:60] + "..."
	}
	return s
}

func literals(s string) []string {
	lits, _ := literalsAt(s)
	return lits
}

// literalsAt: the string literals in s and the offset of each, at its
// opening quote.
func literalsAt(s string) (lits []string, at []int) {
	if !strings.ContainsAny(s, "\"'`") {
		return nil, nil
	}
	for start, end, ok := nextLiteral(s, 0); ok; start, end, ok = nextLiteral(s, end) {
		if end-start >= 4 { // two characters or more between the quotes
			lits, at = append(lits, s[start+1:end-1]), append(at, start)
		}
	}
	return lits, at
}

// window returns the call's argument text: from the opening paren at col to
// the matching close, at most 30 lines. ponytail: paren counting ignores
// parens inside strings; the 30-line cap bounds the damage.
func window(lines []string, i, col int) string {
	var b strings.Builder
	depth := 0
	for j := i; j < len(lines) && j < i+30 && b.Len() < 2048; j++ {
		s := lines[j]
		if j == i {
			s = s[min(col, len(s)):] // never past the line, whatever string col was taken from
		}
		for k, r := range s {
			switch r {
			case '(', '{', '[':
				depth++
			case ')', '}', ']':
				depth--
				if depth <= 0 {
					b.WriteString(s[:k+1])
					return b.String()
				}
			}
		}
		b.WriteString(s)
		b.WriteByte('\n')
	}
	return b.String()
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func remove(s []string, v string) []string {
	var out []string
	for _, x := range s {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func addU(s []string, v string) []string {
	if contains(s, v) {
		return s
	}
	return append(s, v)
}
