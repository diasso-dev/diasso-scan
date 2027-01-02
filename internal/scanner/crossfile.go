package scanner

import (
	"context"
	"os"
	"path"
	"regexp"
	"strings"
)

type srcFile struct {
	p, rel, kind string
	dev          bool
}

var (
	jsNamedRe = regexp.MustCompile(`(?:\bimport\s+(?:[\w$]+\s*,\s*)?|\b(?:const|let|var)\s+)(?:\{([^{}]*)\}|\*\s+as\s+([\w$]+)|([\w$]+))\s*(?:\bfrom\s*|=\s*require\(\s*)["']([^"'\n]+)["']`)
	pyNamedRe = regexp.MustCompile(`(?m)^[ \t]*from[ \t]+([\w.]+)[ \t]+import[ \t]+(?:\(([^)]*)\)|([^\n(]+))`)
	goNamedRe = regexp.MustCompile(`(?m)^\s*(?:import\s+)?([\w]+\s+)?"([^"\n]+)"\s*$`)
)

// sentElsewhere settles the vendor addresses a file defines or builds and does
// not request itself: one that another product file imports and requests is an
// endpoint, called where it is defined. ponytail: an import is matched by the
// last part of its path and the name, one hop; a re-export through a barrel
// file, an object of addresses (HOSTS.deepgram) and a class are not followed.
func sentElsewhere(ctx context.Context, held []*Finding, src []srcFile) {
	if len(held) == 0 {
		return
	}
	for _, s := range src {
		if ctx.Err() != nil || s.dev {
			continue
		}
		var text string
		var lines []string
		for _, f := range held {
			if f.Kind != "host" || f.File == s.rel || fileKind(f.File) != s.kind || cFile(f.File) != cFile(s.rel) {
				continue
			}
			name, call := strings.CutSuffix(f.xname, "(")
			if text == "" {
				data, err := os.ReadFile(s.p)
				if err != nil {
					break
				}
				text = string(decodeText(data)) + "\n"
			}
			if !strings.Contains(text, name) {
				continue
			}
			if lines == nil {
				lines = codeLines(s.kind, text)
			}
			if cFile(s.rel) { // a header's constant in a file that includes it
				if cIncludes(text, path.Base(f.File)) && cNameSent(lines, name, 2) {
					f.Kind, f.Region = "endpoint", f.xregion
				}
				continue
			}
			for _, local := range importedAs(s, f.File, name, strings.Join(lines, "\n")) {
				if call && callSent(lines, -1, local) || !call && nameSent(local, -1, lines, true) >= 0 {
					f.Kind, f.Region = "endpoint", f.xregion
				}
			}
		}
	}
}

// codeLines: a source file's lines without comments and docstrings.
func codeLines(kind, text string) []string {
	raw := strings.Split(text, "\n")
	switch kind {
	case "js":
		raw = blankSampleCode(stripBlockComments(raw))
	case "go":
		raw = stripBlockComments(raw)
	case "py":
		raw = blankDocstrings(raw)
	default:
		return nil // Rust and Ruby name their modules another way
	}
	out := make([]string, len(raw))
	for i, l := range raw {
		out[i] = stripComment(l, kind == "py")
	}
	return out
}

// importedAs: what file s calls name, defined in def, in its own code:
// "DG", an alias, "config.DG"; none when s does not import it.
func importedAs(s srcFile, def, name, text string) (out []string) {
	stem := strings.TrimSuffix(path.Base(def), path.Ext(def))
	if stem == "index" || stem == "__init__" {
		stem = path.Base(path.Dir(def))
	}
	pick := func(list, sep string) {
		for _, it := range strings.Split(list, ",") {
			w := strings.Fields(strings.ReplaceAll(it, sep, " "))
			if len(w) == 0 || w[0] != name && w[0] != stem {
				continue
			}
			local := w[len(w)-1]
			if w[0] != name { // from app import config: config.DG
				local += "." + name
			}
			out = append(out, local)
		}
	}
	switch s.kind {
	case "js":
		for _, m := range jsNamedRe.FindAllStringSubmatch(text, -1) {
			base := path.Base(m[4])
			if e := path.Ext(base); e == ".js" || e == ".ts" || e == ".mjs" || e == ".jsx" || e == ".tsx" {
				base = strings.TrimSuffix(base, e)
			}
			if base != stem {
				continue
			}
			if ns := m[2] + m[3]; ns != "" {
				out = append(out, ns+"."+name)
			} else {
				pick(m[1], ":")
			}
		}
	case "py":
		for _, m := range pyNamedRe.FindAllStringSubmatch(text, -1) {
			if last := m[1][strings.LastIndexByte(m[1], '.')+1:]; last == stem || !regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`\b`).MatchString(m[2]+m[3]) {
				pick(m[2]+m[3], "\\")
			}
		}
	case "go":
		if path.Dir(s.rel) == path.Dir(def) {
			return []string{name}
		}
		for _, m := range goNamedRe.FindAllStringSubmatch(text, -1) {
			if path.Base(m[2]) == path.Base(path.Dir(def)) {
				if as := strings.TrimSpace(m[1]); as != "" {
					out = append(out, as+"."+name)
				} else {
					out = append(out, path.Base(m[2])+"."+name)
				}
			}
		}
	}
	return out
}

// topLevel: the name given a value on line i belongs to the file, not to a
// function in it: its line, or the const ( / var ( that opens its block,
// is not indented.
func topLevel(lines []string, i int, name string) bool {
	for k := i; k >= 0 && k > i-4; k-- {
		if strings.Contains(lines[k], name) {
			i = k
			break
		}
	}
	for k := i; k >= 0; k-- {
		if strings.TrimSpace(lines[k]) != "" && indentOf(lines[k]) == 0 {
			t := strings.Join(strings.Fields(lines[k]), " ")
			return k == i || t == "const (" || t == "var ("
		}
	}
	return false
}
