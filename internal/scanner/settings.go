package scanner

import (
	"context"
	"encoding/json"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

// The model as the default of a setting, where the vendor is named next to it:
// a VS Code extension's settings, a GitHub Action's inputs, and the
// vendor-and-model pairs WordPress's AI client takes.

var (
	setModelRe    = regexp.MustCompile(`(?i)model(?:[_-]?(?:name|id|family))?$`)
	setProviderRe = regexp.MustCompile(`(?i)(?:provider|vendor)$`)
	setAddrRe     = regexp.MustCompile(`(?i)(?:base|api)[_-]?(?:url|uri)$|endpoint$|(?:^|[._-])url$`)
	setOpenRe     = regexp.MustCompile(`(?i)compatible|azure`)
	actionInputRe = regexp.MustCompile(`^["']?([\w-]+)["']?:\s*$`)
	actionValueRe = regexp.MustCompile(`^default:\s*["']?([^"'\s#]+)`)
	wpClientRe    = hinted(`\bAiClient\b|\bwp_ai_client_prompt\b|\busing_model_preference\b`)
	wpPairRe      = regexp.MustCompile(`(?:\barray\(|\[)\s*["'](openai|anthropic|google)["']\s*,\s*["']([\w.-]+)["']\s*,?\s*[)\]]`)
)

// makerWord: how a setting names the maker of these models.
var makerWord = map[string]string{"openai": "openai", "anthropic": "anthropic", "google-gemini": "google", "mistral": "mistral", "xai": "xai", "deepseek": "deepseek", "cohere": "cohere"}

// settingMaker: the vendor whose own API has this plain model id ("gpt-4o"), and its word.
func settingMaker(id string) (vendor, word string) {
	if f, ok := classifyModel(id); ok && f.Provider == "" && !f.routed {
		vendor = famByName[f.family].def
	}
	return vendor, makerWord[vendor]
}

// elsewhere: an address setting's default that is not this vendor's API.
func elsewhere(addr, vendor string) bool {
	m := urlRe.FindStringSubmatch(addr)
	return m != nil && hostTarget(strings.ToLower(m[2]), "") != vendor
}

func (s *fileScan) settingModels() {
	switch base := strings.ToLower(path.Base(s.rel)); {
	case s.kind == "npm":
		s.vsCodeModels()
	case base == "action.yml" || base == "action.yaml":
		s.actionModel()
	case strings.HasSuffix(base, ".php"):
		s.wpModels()
	case strings.HasSuffix(base, ".py"):
		s.pairModels()
	}
}

// modelAt: the model finding on line ln (from 1).
func (s *fileScan) modelAt(ln int, id string) *Finding {
	for i := range s.out {
		if f := &s.out[i]; f.Kind == "model" && f.Line == ln && f.Match == id {
			return f
		}
	}
	return nil
}

// vsCodeModels holds the default of a "...model" setting that says whose model
// it is: by the default of the provider setting next to it, else by its own
// text. readSettings then looks for the code that reads it.
func (s *fileScan) vsCodeModels() {
	all := strings.Join(s.raw, "\n")
	if !strings.Contains(all, `"contributes"`) || !strings.Contains(all, `"configuration"`) {
		return
	}
	type props = map[string]map[string]any
	type section struct {
		Properties props `json:"properties"`
	}
	var pkg struct {
		Contributes struct {
			Configuration json.RawMessage `json:"configuration"`
		} `json:"contributes"`
	}
	if json.Unmarshal([]byte(all), &pkg) != nil {
		return
	}
	var secs []section
	if json.Unmarshal(pkg.Contributes.Configuration, &secs) != nil {
		var one section
		if json.Unmarshal(pkg.Contributes.Configuration, &one) != nil {
			return
		}
		secs = []section{one}
	}
	str := func(p map[string]any, k string) string { v, _ := p[k].(string); return v }
	for _, sec := range secs {
		for key, p := range sec.Properties {
			id := str(p, "default")
			vendor, word := settingMaker(id)
			group := key[:strings.LastIndexByte(key, '.')+1]
			if word == "" || group == "" || !setModelRe.MatchString(key) {
				continue
			}
			text := str(p, "description") + " " + str(p, "markdownDescription")
			ok := strings.Contains(strings.ToLower(text), word) && !setOpenRe.MatchString(text)
			for k, q := range sec.Properties {
				if !strings.HasPrefix(k, group) {
					continue
				}
				if setProviderRe.MatchString(k) {
					ok = strings.HasPrefix(strings.ToLower(str(q, "default")), word)
					if !ok {
						break
					}
				}
				if setAddrRe.MatchString(k) && elsewhere(str(q, "default"), vendor) {
					ok = false
					break
				}
			}
			if ln := s.defaultLine(key, id); ok && ln > 0 {
				if f := s.modelAt(ln, id); f != nil {
					f.setKey = key
				}
			}
		}
	}
}

// defaultLine: the line with this default, at or below the setting's name.
func (s *fileScan) defaultLine(key, id string) int {
	in := false
	for i, l := range s.raw {
		if at := strings.Index(l, `"`+key+`"`); at >= 0 {
			in, l = true, l[at:]
		}
		if in && strings.Contains(l, `"default"`) {
			if strings.Contains(l, `"`+id+`"`) {
				return i + 1
			}
			return 0
		}
	}
	return 0
}

// readSettings keeps a setting's model as asked for when product code names the
// setting: "poml.lm.model", or "poml" and "lm.model" in one file, the way
// getConfiguration("poml").get("lm.model") takes them.
// ponytail: the names in one file, not the call itself (Checkmarx keeps them as constants).
func readSettings(ctx context.Context, held []*Finding, src []srcFile) {
	if len(held) == 0 {
		return
	}
	for _, s := range src {
		if ctx.Err() != nil {
			return
		}
		if s.kind != "js" || devPath(s.rel) {
			continue
		}
		data, err := os.ReadFile(s.p)
		if err != nil {
			continue
		}
		text := strings.NewReplacer("'", `"`, "`", `"`).Replace(strings.Join(codeLines("js", string(decodeText(data))), "\n"))
		has := func(name string) bool { return strings.Contains(text, `"`+name+`"`) }
		for _, f := range held {
			f.setRoute = f.setRoute || has(f.setKey)
			for i, c := range f.setKey {
				f.setRoute = f.setRoute || c == '.' && has(f.setKey[:i]) && has(f.setKey[i+1:])
			}
		}
	}
}

// actionModel: a GitHub Action that takes a vendor's key and has that vendor's
// model as the default of its model input.
func (s *fileScan) actionModel() {
	type input struct {
		name, def string
		line      int
	}
	var ins []input
	in, depth := false, 0
	for i, l := range s.lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		ind := indentOf(l)
		if ind == 0 {
			in, depth = strings.HasPrefix(t, "inputs:"), 0
			continue
		}
		if !in {
			continue
		}
		if depth == 0 {
			depth = ind
		}
		if m := actionInputRe.FindStringSubmatch(t); ind == depth && m != nil {
			ins = append(ins, input{name: strings.ToLower(strings.ReplaceAll(m[1], "-", "_"))})
		} else if m := actionValueRe.FindStringSubmatch(t); m != nil && ind > depth && len(ins) > 0 {
			ins[len(ins)-1].def, ins[len(ins)-1].line = m[1], i+1
		}
	}
	for _, m := range ins {
		vendor, word := settingMaker(m.def)
		if word == "" || !setModelRe.MatchString(m.name) {
			continue
		}
		key, other := false, false
		for _, k := range ins {
			key = key || strings.Contains(k.name, word) && (strings.HasSuffix(k.name, "key") || strings.HasSuffix(k.name, "token"))
			other = other || setAddrRe.MatchString(k.name) && elsewhere(k.def, vendor) || setProviderRe.MatchString(k.name) && k.def != "" && !strings.HasPrefix(strings.ToLower(k.def), word)
		}
		if f := s.modelAt(m.line, m.def); f != nil && key && !other {
			f.setRoute = true
		}
	}
}

// wpModels: array( 'openai', 'gpt-4o-mini-tts' ) in a file that uses WordPress's AI client.
func (s *fileScan) wpModels() {
	all := strings.Join(s.lines, "\n")
	if !wpClientRe.MatchString(wpClientRe.in(all, "")) {
		return
	}
	for _, m := range wpPairRe.FindAllStringSubmatchIndex(all, -1) {
		id := all[m[4]:m[5]]
		if _, word := settingMaker(id); word != all[m[2]:m[3]] {
			continue
		}
		if f := s.modelAt(1+strings.Count(all[:m[4]], "\n"), id); f != nil {
			f.setRoute = true
		}
	}
}

// pairConstRe: a constant of the module, NAME = "value".
var pairConstRe = regexp.MustCompile(`^([A-Z][A-Z0-9_]*)\s*(?::\s*[\w.\[\]]+\s*)?=\s*["']([^"'\s]+)["']\s*$`)

// pairModels: DEFAULT_COMPLETION_MODEL = "gpt-4.1" with DEFAULT_MODEL_PROVIDER = "openai" in the same file
// (GraphRAG). resolve counts it when product code calls LiteLLM, which takes the two as "provider/model".
// ponytail: only when every provider constant of the file names the same vendor.
func (s *fileScan) pairModels() {
	provider := ""
	type constant struct {
		name, value string
		line        int
	}
	var cs []constant
	for i, l := range s.lines {
		if m := pairConstRe.FindStringSubmatch(strings.TrimRight(l, " \t")); m != nil {
			cs = append(cs, constant{m[1], m[2], i + 1})
			if setProviderRe.MatchString(m[1]) {
				if provider != "" && provider != m[2] {
					return
				}
				provider = m[2]
			}
		}
	}
	if provider == "" {
		return
	}
	for _, c := range cs {
		vendor, word := settingMaker(c.value)
		if word == "" || word != provider || !setModelRe.MatchString(c.name) {
			continue
		}
		if slices.ContainsFunc(cs, func(a constant) bool {
			return (setAddrRe.MatchString(a.name) || strings.HasSuffix(a.name, "_BASE")) && elsewhere(a.value, vendor)
		}) {
			continue
		}
		if f := s.modelAt(c.line, c.value); f != nil {
			f.pairRoute = true
		}
	}
}
