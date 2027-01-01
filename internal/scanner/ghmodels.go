package scanner

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// GitHub Models in GitHub Actions. The workflow names no address: the action
// actions/ai-inference has it as a default, and "gh models" knows it. Read
// 2027-01-01 in every release of the action: v0 to v2 send to
// models.github.ai unless endpoint says otherwise, v2.1 added provider:
// copilot, v3 (and main) only has Copilot.
// ponytail: a commit without its version behind it, and inputs filled by an expression, are left out.

const (
	ghAction     = "actions/ai-inference"
	ghRetired    = "2026-07-30"
	ghRetiredSrc = "https://docs.github.com/en/github-models"
)

var (
	ghUsesRe  = regexp.MustCompile(`^(\s*(?:-\s+)?)uses:\s*["']?actions/ai-inference@([\w./-]+)["']?\s*(?:#\s*(.*))?$`)
	ghVerRe   = regexp.MustCompile(`^v?(\d+)(?:\.\d+)*(?:\s|$)`)
	ghWithRe  = regexp.MustCompile(`^(provider|endpoint|model):\s*["']?([^"'#]*?)["']?\s*(?:#.*)?$`)
	ghModelRe = regexp.MustCompile(`^[\w./:-]{2,100}$`)
	// At the start of a command: not in the middle of a sentence that is echoed.
	ghCLIRe = regexp.MustCompile(`(?:^|[|;&(]\s*|^(?:-\s+)?run:\s*)gh models (?:run|eval|generate)\b\s*([\w-]+/[\w.-]+)?`)
)

// ghModels adds the calls a workflow or a composite action makes to GitHub Models, or to Copilot through the same action.
func (s *fileScan) ghModels() {
	dir, base := path.Split(s.rel)
	ext := path.Ext(base)
	if ext != ".yml" && ext != ".yaml" || !strings.Contains("/"+dir, "/workflows/") && strings.TrimSuffix(base, ext) != "action" {
		return
	}
	for i, l := range s.raw {
		if len(s.out) >= maxPerFile {
			s.cut = true
			return
		}
		t := strings.TrimSpace(l)
		if len(l) > maxLineBytes || strings.HasPrefix(t, "#") {
			continue
		}
		if m := ghUsesRe.FindStringSubmatch(l); m != nil {
			s.ghStep(i, len(m[1]), m[2], m[3])
		} else if m := ghCLIRe.FindStringSubmatch(t); m != nil {
			s.ghCall("github-models", "gh models", i, m[1], i)
		}
	}
}

// ghStep: the step that uses the action on line i, with its keys at indent ind.
func (s *fileScan) ghStep(i, ind int, ref, comment string) {
	ver := ghVerRe.FindStringSubmatch(ref)
	if len(ref) == 40 { // a commit: the version is in the comment behind it
		ver = ghVerRe.FindStringSubmatch(comment)
	}
	if ver == nil && ref != "main" {
		return
	}
	with, modelAt := map[string]string{}, i
	in, depth := false, 0
	for j := s.ghStepStart(i, ind); j < len(s.raw); j++ {
		l := s.raw[j]
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		at := indentOf(l)
		if j > i && at < ind {
			break // the next step
		}
		if at <= ind {
			in, depth = at == ind && strings.HasPrefix(t, "with:"), 0
			continue
		}
		if !in {
			continue
		}
		if depth == 0 {
			depth = at
		}
		if m := ghWithRe.FindStringSubmatch(t); m != nil && at == depth { // deeper is the text of a prompt
			with[m[1]] = m[2]
			if m[1] == "model" {
				modelAt = j
			}
		}
	}
	vendor := "github-models"
	switch p := strings.ToLower(with["provider"]); {
	case ref == "main" || len(ver[1]) > 1 || ver[1] >= "3" || p == "copilot":
		vendor = "github-copilot"
	case p != "" && p != "github-models":
		return
	case with["endpoint"] != "" && !strings.HasPrefix(with["endpoint"], "https://models.github.ai/"):
		return // somebody else's address: the rules for addresses read it
	}
	model := with["model"]
	if !ghModelRe.MatchString(model) { // an expression, or text that is no model id: never printed
		model = ""
	}
	s.ghCall(vendor, ghAction, i, model, modelAt)
}

// ghStepStart: the first line of the step whose keys are at indent ind, as with: may stand above uses:.
func (s *fileScan) ghStepStart(i, ind int) int {
	for ; i > 0; i-- {
		if l := s.raw[i]; indentOf(l) < ind && strings.TrimSpace(l) != "" {
			return i
		}
	}
	return 0
}

func (s *fileScan) ghCall(vendor, match string, i int, model string, modelAt int) {
	s.add(Finding{File: s.rel, Line: i + 1, Provider: vendor, Kind: "vendor-call", Match: match, Purpose: "chat / text generation", apart: true})
	if model == "" {
		return
	}
	s.out = slices.DeleteFunc(s.out, func(f Finding) bool { // what the general rules made of the same text
		return f.Kind == "model" && f.Line == modelAt+1 && strings.HasSuffix(model, f.Match)
	})
	s.add(Finding{File: s.rel, Line: modelAt + 1, Provider: vendor, Kind: "model", Match: model, ownModel: true})
}

// ghEnded says that GitHub Models is gone, once for the product and once for the files outside it that call it.
func ghEnded(p *Provider, fs []Finding) (out []Shutdown) {
	files, action := map[bool]map[string]string{true: {}, false: {}}, map[bool]bool{}
	for _, f := range fs {
		if f.Provider == p.ID && (f.Kind == "vendor-call" || f.Kind == "call" || f.Kind == "endpoint") {
			files[f.Dev][f.File] = f.File
			action[f.Dev] = action[f.Dev] || f.Match == ghAction
		}
	}
	for _, dev := range []bool{false, true} {
		if len(files[dev]) == 0 || !dev && !p.Subprocessor {
			continue
		}
		s := Shutdown{Models: p.Models, Date: ghRetired, Source: ghRetiredSrc, Dev: dev,
			Text: "GitHub retired GitHub Models on " + ghRetired + ": its inference API is no longer available to any customer. Source: " + ghRetiredSrc + " (read 2027-01-01)."}
		if action[dev] {
			s.Text += " " + ghAction + " has used GitHub Copilot since version 3."
		}
		if dev {
			s.Text += outsideText(files[dev])
		}
		out = append(out, s)
	}
	return out
}
