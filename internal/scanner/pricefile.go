package scanner

import (
	"path"
	"regexp"
	"strings"
)

// A source file named for prices or costs (prices.py, model-pricing.ts,
// cost_report.go) is mostly a table of what every vendor charges, or it reads
// a price list or the company's own bill. None of that sends user data to a
// model, so such a file counts only when it talks to one itself (round 128:
// a client in prices.py gave "no AI vendor calls found").

var (
	priceFileRe = regexp.MustCompile(`(?:^|[^a-z])(?:model|token|llm)?[_.-]?(?:prices?|pricing|costs?)(?:[_.-]\w+)?\.(?:[cm]?[jt]s|py|go)$|prices?\.(?:[cm]?[jt]s|py|go)$`)
	// modelPathRe: the path of a request that sends content to a model. Not
	// the vendors' billing paths (organization/costs, usage_report/messages)
	// and not a model list (/v1/models).
	modelPathRe = regexp.MustCompile(`/(?:chat/completions|completions|responses|embeddings|v1/messages|images/generations|audio/(?:speech|transcriptions|translations))\b|:(?:streamG|g)enerateContent\b|:(?:batchE|e)mbedContents?\b|/(?:converse|invoke)(?:-\w+)*\b`)
	// listOnlyRe: a client that asks what there is, not a model.
	listOnlyRe   = regexp.MustCompile(`\.models\.(?:list|retrieve|get)\(|\.(?:costs|usage)\.\w+\(`)
	addrNameRe   = regexp.MustCompile(`([A-Za-z_]\w*)["']?\s*(?::\s*\w+\s*)?:?=\s*f?["'\x60]https?://`)
	modelSetRe   = regexp.MustCompile(`(?i)model\w*["']?\s*(?::\s*\w+\s*)?:?[:=]|model["']\s*,.*\bdefault\s*=`)
	priceFieldRe = regexp.MustCompile(`(?i)(?:^|[\s{(,"'])(?:input|output|prompt|completion|cached?|price|cost)\w*["']?\s*[:=]\s*["']?\$?\d`)
)

func priceFile(rel string) bool { return priceFileRe.MatchString(strings.ToLower(path.Base(rel))) }

// talksToModel keeps what a price file says about the vendors it calls, and
// returns nil when it calls none. lines have no comments.
func talksToModel(fs []Finding, lines []string) []Finding {
	client, call, lib := false, false, false
	callLine, sent := map[int]bool{}, map[int]bool{}
	for _, f := range fs {
		switch f.Kind {
		case "vendor-call":
			// LiteLLM's list of its own routes: "/openai/deployments/{model}/chat/completions"
			// in quotes is a name, `${endpoint}/openai/...` is a request.
			if l := lines[max(f.Line, 1)-1]; strings.HasPrefix(f.Match, "/") && (strings.Contains(l, `"`+f.Match) || strings.Contains(l, "'"+f.Match)) {
				continue
			}
			client, callLine[f.Line] = true, true
		case "call":
			if strings.Contains(f.Purpose, "vector") { // prices.upsert( is a database row unless a client is here
				continue
			}
			call, callLine[f.Line] = true, true
		case "import":
			lib = true
		case "endpoint":
			if modelRequest(lines, f.Line-1) {
				sent[f.Line] = true
			}
		}
	}
	if client && !call {
		for _, l := range lines {
			if listOnlyRe.MatchString(l) {
				client = false
				break
			}
		}
	}
	if !client && !(call && lib) && len(sent) == 0 {
		return nil
	}
	kept := fs[:0]
	for _, f := range fs {
		switch f.Kind {
		case "host":
			continue
		case "endpoint":
			if !sent[f.Line] {
				continue
			}
		case "model":
			if f.Line > 0 && !callLine[f.Line] && !modelSetRe.MatchString(lines[f.Line-1]) || pricedRow(lines, f.Line-1) {
				continue
			}
		}
		kept = append(kept, f)
	}
	return kept
}

// modelRequest: the address on line i has a model path, or the name it is
// given stands in front of one on another line.
func modelRequest(lines []string, i int) bool {
	if i < 0 || i >= len(lines) {
		return false
	}
	if modelPathRe.MatchString(lines[i]) {
		return true
	}
	m := addrNameRe.FindStringSubmatch(lines[i])
	if m == nil {
		return false
	}
	name := regexp.MustCompile(`\b` + m[1] + `\b`)
	for _, l := range lines {
		if modelPathRe.MatchString(l) && name.MatchString(l) {
			return true
		}
	}
	return false
}

// pricedRow: the model on line i has a price on that line or in the three
// after it: {"model": "gpt-4o", "input": 2.5}.
func pricedRow(lines []string, i int) bool {
	for j := max(i, 0); j < len(lines) && j <= i+3; j++ {
		if priceFieldRe.MatchString(lines[j]) {
			return true
		}
	}
	return false
}
