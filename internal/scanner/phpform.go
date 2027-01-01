package scanner

import (
	"context"
	"os"
	"path"
	"regexp"
	"strings"
)

// A vendor address that is the default of a settings form's field, as Moodle's AI providers have it:
// $mform->setDefault('endpoint', $config['endpoint'] ?? 'https://api.openai.com/v1/chat/completions').
// Another file of the same plugin reads the field and sends to it.

var (
	phpFormRe = regexp.MustCompile(`->setDefault\(\s*["'](\w+)["']\s*,[^;]*$`)
	phpFuncRe = regexp.MustCompile(`\bfunction\s+(\w+)\s*\(`)
	phpVarRe  = regexp.MustCompile(`(\$\w+(?:->\w+)*)\s*=[^=>][^;]*$`)
)

// phpSendTo: what stands in front of an address where PHP code requests it.
const phpSendTo = `(?:["'](?:base_uri)["']\s*=>|\bCURLOPT_URL\s*(?:=>|,)|\bcurl_init\(|->(?:post|put|request|send)\(|\bwp_(?:safe_)?remote_(?:post|request)\(|\bnew\s+Request\()[^;]*?`

// pluginDir: the folder of the plugin a file is in, the one above classes/ or src/.
func pluginDir(rel string) string {
	for _, d := range []string{"/classes/", "/src/"} {
		if i := strings.LastIndex(rel, d); i >= 0 {
			return rel[:i+1]
		}
	}
	return path.Dir(rel) + "/"
}

// sentByForm settles the addresses held as a form field's default: one whose field the same plugin sends to is an
// endpoint, called where it is defined.
func sentByForm(ctx context.Context, held []*Finding, src []srcFile) {
	if len(held) == 0 {
		return
	}
	for _, s := range src {
		if ctx.Err() != nil {
			return
		}
		if path.Ext(s.rel) != ".php" || devPath(s.rel) {
			continue
		}
		var lines []string
		for _, f := range held {
			if f.Kind != "host" || !strings.HasPrefix(s.rel, pluginDir(f.File)) {
				continue
			}
			if lines == nil {
				data, err := os.ReadFile(s.p)
				if err != nil {
					break
				}
				lines = codeLines(s.kind, string(decodeText(data)))
			}
			if fieldSent(lines, f.xform) {
				f.Kind, f.Region = "endpoint", f.xregion
			}
		}
	}
}

// fieldSent: the file requests the address in $settings['key'] or $config->key: in place, from a variable, or
// through the method that returns it. ponytail: one file, one step.
func fieldSent(lines []string, key string) bool {
	read := `(?:\[\s*["']` + key + `["']\s*\]|->` + key + `\b)`
	readRe, text := regexp.MustCompile(read), strings.Join(lines, "\n")
	sent := func(value string) bool { return regexp.MustCompile(phpSendTo + value).MatchString(text) }
	for i, l := range lines {
		at := readRe.FindStringIndex(l)
		if at == nil {
			continue
		}
		pre := l[:at[0]]
		if sent(read) {
			return true
		}
		if m := phpVarRe.FindStringSubmatch(pre); m != nil && sent(regexp.QuoteMeta(m[1])+`\b`) {
			return true
		}
		if !jvmReturnRe.MatchString(pre) {
			continue
		}
		for k := i; k >= max(0, i-30); k-- {
			if m := phpFuncRe.FindStringSubmatch(lines[k]); m != nil {
				if sent(`(?:->|::)` + m[1] + `\(`) {
					return true
				}
				break
			}
		}
	}
	return false
}
