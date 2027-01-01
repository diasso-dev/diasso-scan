package scanner

import (
	"strings"
)

func callFlags(w, base string) []string {
	var fl []string
	if base != "" {
		fl = append(fl, base)
	}
	if m := storeRe.FindStringSubmatch(w); m != nil {
		fl = append(fl, "store:"+strings.ToLower(m[1]))
	}
	if userRe.MatchString(w) {
		fl = append(fl, "end-user-id")
	}
	if streamRe.MatchString(w) {
		fl = append(fl, "streaming")
	}
	for _, m := range toolsRe.FindAllStringSubmatch(w, -1) {
		if !nullishRe.MatchString(m[1]) { // tools=None is not tool calling
			fl = append(fl, "tool-calling")
			break
		}
	}
	if m := filePurpose.FindStringSubmatch(w); m != nil {
		fl = append(fl, "file-upload:"+m[1])
	}
	if fileInputRe.MatchString(w) {
		fl = append(fl, "file-or-image-input")
	}
	if tenantRe.MatchString(w) {
		fl = append(fl, "tenant-scoped")
	}
	if noApproval.MatchString(w) {
		fl = append(fl, "no-approval")
	}
	return fl
}

// dataCategories guesses what is sent from identifier names in the call's
// arguments (string literals removed first so "role": "user" does not count).
func dataCategories(w string) []string {
	ids := replaceLiterals(w, `""`)
	var out []string
	for _, c := range dataCats {
		if c.re.MatchString(ids) {
			out = append(out, c.label)
		}
	}
	return out
}
