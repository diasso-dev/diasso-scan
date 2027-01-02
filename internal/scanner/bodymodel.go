package scanner

import (
	"regexp"
	"strings"
)

// bodyModelRe: the model in a request body that is written out as text: "{\"model\": \"gpt-4o\", ...}", the same in a raw
// string, and a form field, name=\"model\"\r\n\r\nwhisper-1\r\n. Java, Kotlin, Go, PHP and Swift write the first too.
var bodyModelRe = regexp.MustCompile(`\\?"model\\?"\s*:\s*\\?"([^"\\\s]+)\\?"|name=\\?"model\\?"(?:\\r\\n)+([^"\\\s]+)`)

var rawStrRe = regexp.MustCompile(`R"\w*\(`)

// bodyModels: where those names are on the line.
func bodyModels(line string) (at [][2]int) {
	if !strings.Contains(line, "model") {
		return nil
	}
	for _, m := range bodyModelRe.FindAllStringSubmatchIndex(line, -1) {
		if m[4] >= 0 || line[m[0]] == '\\' || rawStrRe.MatchString(line[:m[0]]) { // a plain "model": "x" is read as a literal
			at = append(at, [2]int{max(m[2], m[4]), max(m[3], m[5])})
		}
	}
	return at
}
