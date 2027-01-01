package scanner

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestSemgrepRules builds the vendor table as Semgrep rules. To write the file:
//
//	SEMGREP_RULES_OUT=semgrep/ai-vendors.yaml go test ./internal/scanner -run TestSemgrepRules
//
// ponytail: imports and hosts only, matched by regex. The tiers, end dates and placeholder-key checks stay in the scanner.
func TestSemgrepRules(t *testing.T) {
	out, n := semgrepRules()
	if n < 150 {
		t.Fatalf("only %d vendors have a rule", n)
	}
	ids := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^  - id: (.+)$`).FindAllStringSubmatch(out, -1) {
		if ids[m[1]] {
			t.Errorf("rule id %s is there twice", m[1])
		}
		ids[m[1]] = true
	}
	for _, want := range []string{"ai-vendor-groq-python", "ai-vendor-groq-js", "ai-vendor-deepseek-host"} {
		if !ids[want] {
			t.Errorf("no rule %s", want)
		}
	}
	if p := os.Getenv("SEMGREP_RULES_OUT"); p != "" {
		if err := os.WriteFile(p, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func semgrepRules() (string, int) {
	var b strings.Builder
	b.WriteString("# AI vendors in code, from https://github.com/diasso-dev/diasso-scan (MIT). Made from internal/scanner/rules.go, don't edit.\nrules:\n")
	quote := func(list []string) string {
		q := make([]string, len(list))
		for i, s := range list {
			q[i] = regexp.QuoteMeta(s)
		}
		return strings.Join(q, "|")
	}
	n := 0
	for _, p := range providers {
		if p.Local || p.Kind == "framework" || p.Kind == "self-hosted" {
			continue
		}
		rule := func(suffix, langs, re, msg string) {
			fmt.Fprintf(&b, "  - id: ai-vendor-%s-%s\n    languages: [%s]\n    severity: INFO\n    message: %s\n    pattern-regex: %s\n    metadata: {category: maintainability, confidence: MEDIUM, vendor: %s, kind: %s}\n",
				p.ID, suffix, langs, strconv.Quote(msg), "'"+strings.ReplaceAll(re, "'", "''")+"'", strconv.Quote(p.Name), p.Kind)
			if langs == "regex" {
				b.WriteString("    paths: {include: ['*.py', '*.js', '*.jsx', '*.ts', '*.tsx', '*.mjs', '*.cjs', '*.go', '*.java', '*.kt', '*.rb', '*.php', '*.cs', '*.rs', '*.swift']}\n")
			}
		}
		pkg := p.Name + " package. If the client gets another base URL, the data goes to that company."
		if len(p.Py) > 0 {
			rule("python", "python", `(?m)^[ \t]*(?:from|import)[ \t]+(?:`+quote(p.Py)+`)(?![\w])`, pkg)
		}
		if len(p.NPM) > 0 {
			rule("js", "js, ts", `(?:\bfrom\s*|\bimport\s*\(?\s*|\brequire\s*\(\s*)["'](?:`+quote(p.NPM)+`)(?:/[^"']*)?["']`, pkg)
		}
		if len(p.Hosts) > 0 {
			rule("host", "regex", `(?<![\w.-])(?:`+strings.Join(p.Hosts, "|")+`)(?![\w-])`, p.Name+" API address.")
		}
		if len(p.Py)+len(p.NPM)+len(p.Hosts) > 0 {
			n++
		}
	}
	return b.String(), n
}
