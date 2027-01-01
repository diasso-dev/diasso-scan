package scanner

import (
	"regexp"
	"strings"
)

// A model belongs to the vendor of the entry it stands in: { "base_url":
// "https://api.cerebras.ai/v1", "default_model": "llama-3.3-70b" }, not to the
// vendor another entry of the same file names.

var (
	entryAddrRe   = regexp.MustCompile(`(?i)^(?:base|api)[_-]?(?:url|uri|base|endpoint|host)$|^(?:default[_-]?)?(?:api[_-]?)?base[_-]?(?:url|uri)$|^endpoint$`)
	entryVendorRe = regexp.MustCompile(`(?i)^(?:model[_-]?|llm[_-]?|ai[_-]?)?(?:provider|vendor)(?:[_-]?(?:id|name|key))?$`)
	entryNameRe   = regexp.MustCompile(`(?i)^(?:id|name|slug)$`)
	entryPartRe   = regexp.MustCompile(`(?i)^(?:defaults?|options|settings|config|api|client|connection)$`)
	entryFirstRe  = regexp.MustCompile(`(?i)provider\w*\.(\w+)$`)
	// what stands before a literal: groq_model: ", GROQ_MODEL") || ", getenv("GROQ_MODEL", "
	ownKeyRe      = regexp.MustCompile(`([A-Za-z][\w-]*)["']?[\])]?\s*(?::\s*(?:str|string)\s*)?(?::|=|,|\|\||\?\?|\bor\b)\s*$`)
	ownKeyModelRe = regexp.MustCompile(`(?i)^(?:default[_-]?)?([a-z]+)[_-]?(?:default[_-]?)?model(?:[_-]?(?:id|name))?$`)
)

// entryVendors: the names an entry uses for a vendor. A maker's name is in it
// too; resolve gives that one a model only when nothing else has it.
var entryVendors = func() map[string]string {
	m := map[string]string{}
	for name, id := range litePrefix {
		m[plainName(name)] = id
	}
	for _, id := range []string{"cerebras", "together", "fireworks", "groq", "openrouter", "sambanova", "deepinfra", "modelscope", "siliconflow", "zhipu", "nvidia"} {
		if byID[id] != nil {
			m[plainName(id)] = id
			m[plainName(id)+"ai"] = id
		}
	}
	// "openai" and "anthropic" often name the format of the API, "local",
	// "meta" and "github" a place or a maker.
	for _, name := range []string{"openai", "textcompletionopenai", "anthropic", "azure", "azureai", "azuretext", "metallama", "github", "llamafile", "lmstudio", "snowflake", "cloudflare"} {
		delete(m, name)
	}
	return m
}()

func plainName(s string) string {
	return strings.NewReplacer("-", "", "_", "", ".", "", " ", "").Replace(strings.ToLower(s))
}

// entryFrame is one open bracket.
type entryFrame struct {
	open  byte
	key   string // the key the bracket is the value of
	at    string // the key being read
	first bool   // nothing read yet
	addr  string // the vendor its address names
	name  string // the vendor its provider key names
	weak  string // the vendor its id or name names
	held  []heldModel
}

type heldModel struct {
	f     *Finding
	model bool // a key on the way up says "model"
	item  bool // its own key is id, name or value
	arg   bool // a plain argument of this call
	up    int
}

// entryModels notes for each model id of the file the vendor its own entry
// names. It reads brackets and quotes only.
// ponytail: a string ends with its line, so a bracket in a longer text can
// close or open an entry too early; then the model is placed as before.
func (s *fileScan) entryModels() {
	models := map[int][]*Finding{}
	for i := range s.out {
		if f := &s.out[i]; f.Kind == "model" && !f.text && !f.loaded && !f.liteProxy && (f.Provider == "" || f.routed) {
			models[f.Line] = append(models[f.Line], f)
		}
	}
	if len(models) == 0 {
		return
	}
	stack := []*entryFrame{{}}
	for i, l := range s.lines {
		if len(s.raw[i]) > maxLineBytes {
			continue
		}
		stack = entryLine(stack, l, models[i+1])
	}
	for len(stack) > 1 {
		stack = closeEntry(stack)
	}
}

func entryLine(stack []*entryFrame, l string, models []*Finding) []*entryFrame {
	last := "" // the name or text just read, a key if ":" or "=" follows
	for j := 0; j < len(l); {
		top := stack[len(stack)-1]
		switch c := l[j]; {
		case c == '{' || c == '(' || c == '[':
			stack = append(stack, &entryFrame{open: c, key: top.at, first: true})
			top.first, last = false, ""
			j++
		case c == '}' || c == ')' || c == ']':
			for k := len(stack) - 1; k > 0; k-- { // one without its opening bracket is skipped
				if closes(stack[k].open, c) {
					for len(stack) > k {
						stack = closeEntry(stack)
					}
					break
				}
			}
			last = ""
			j++
		case c == '"' || c == '\'' || c == '`':
			end := j + 1
			for end < len(l) && l[end] != c {
				if l[end] == '\\' {
					end++
				}
				end++
			}
			end = min(end, len(l))
			last = l[j+1 : max(j+1, end)]
			top.value(last)
			for _, f := range models {
				if f.Match == last && f.entry == "" {
					top.hold(f, l[:j])
				}
			}
			top.first = false
			j = end + 1
		case c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			end := j + 1
			for end < len(l) && (l[end] == '_' || l[end] == '$' || l[end] == '.' || l[end] == '-' && top.open == 0 || l[end] >= '0' && l[end] <= '9' || l[end] >= 'a' && l[end] <= 'z' || l[end] >= 'A' && l[end] <= 'Z') {
				end++
			}
			last = l[j:end]
			if top.open == '(' && top.first {
				if m := entryFirstRe.FindStringSubmatch(last); m != nil {
					top.name = entryVendors[plainName(m[1])]
				}
			}
			if strings.Contains(last, ".") { // provider: Providers.Groq
				top.value(last[strings.LastIndexByte(last, '.')+1:])
			}
			top.first = false
			j = end
		case c == ':' && top.open != '[' || c == '=' && top.open != '{' && top.open != '[':
			if last != "" {
				top.at, last = last, ""
			}
			j++
		case c == ',' || c == ';':
			top.at, last = "", ""
			j++
		default:
			j++
		}
	}
	if top := stack[len(stack)-1]; top.open == 0 {
		top.at = ""
	}
	return stack
}

func closes(open, c byte) bool {
	return open == '{' && c == '}' || open == '(' && c == ')' || open == '[' && c == ']'
}

// value reads a text as the value of the frame's current key.
func (e *entryFrame) value(v string) {
	if e.open != '{' && e.open != '(' || e.at == "" {
		return
	}
	switch {
	case entryAddrRe.MatchString(e.at):
		if m := urlRe.FindStringSubmatch(v); m != nil && e.addr == "" {
			e.addr = hostTarget(strings.ToLower(m[2]), "")
		}
	case entryVendorRe.MatchString(e.at):
		id := entryVendors[plainName(v)]
		if n := plainName(v); n == "azure" || n == "azureopenai" { // as the provider's own value it can only be this one
			id = "azure-openai"
		}
		if id != "" && e.name == "" {
			e.name = id
		}
	case entryNameRe.MatchString(e.at):
		if id := entryVendors[plainName(v)]; id != "" && e.weak == "" {
			e.weak = id
		}
	}
}

// hold keeps a model until its entry is closed. A setting named for a vendor
// ("groq_model") says it by itself.
func (e *entryFrame) hold(f *Finding, before string) {
	if m := ownKeyRe.FindStringSubmatch(before); m != nil {
		if v := ownKeyModelRe.FindStringSubmatch(m[1]); v != nil && entryVendors[strings.ToLower(v[1])] != "" {
			f.entry = entryVendors[strings.ToLower(v[1])]
			return
		}
	}
	e.held = append(e.held, heldModel{f: f, model: saysModel(e.at), item: entryNameRe.MatchString(e.at) || strings.EqualFold(e.at, "value"), arg: e.at == ""})
}

// saysModel: the key holds a model, or the name of an Azure deployment, which is often the model's.
func saysModel(key string) bool {
	return strings.Contains(strings.ToLower(key), "model") || strings.Contains(plainName(key), "azuredeployment")
}

// closeEntry takes the last frame off and gives its models their vendor, or
// hands them to the bracket around it.
func closeEntry(stack []*entryFrame) []*entryFrame {
	e, stack := stack[len(stack)-1], stack[:len(stack)-1]
	up := stack[len(stack)-1]
	if e.open == '{' && up.open == '{' && up.addr == "" && entryPartRe.MatchString(e.key) {
		up.addr = e.addr // defaults: { baseUrl: "..." }
	}
	first := e.open == '(' && e.name != ""
	for _, h := range e.held {
		switch {
		case e.addr != "" && (h.model || h.item):
			h.f.entry, h.f.entryURL = e.addr, true
			continue
		case e.name != "" && (h.model || h.item || first && h.arg):
			h.f.entry = e.name
			continue
		case e.weak != "" && h.model:
			h.f.entry = e.weak
			continue
		case e.open == '{' && h.model && entryVendors[plainName(e.key)] != "": // groq: { model: "..." }
			h.f.entry = entryVendors[plainName(e.key)]
			continue
		}
		h.model, h.arg = h.model || saysModel(e.key), false
		if h.up++; h.up <= 4 {
			up.held = append(up.held, h)
		}
	}
	return stack
}

// placeEntry gives a model the vendor of its own entry. It reports whether
// that settles it. An address says where the call goes. A name counts only
// for a vendor the code uses elsewhere (Azure needs no other sign: only the
// value "azure" of a provider key gives it), and a maker's name only when no other
// host of the file can have the model.
func (r *resolver) placeEntry(f *Finding) bool {
	id := f.entry
	if id == "" || f.routed && !f.entryURL {
		return false
	}
	if f.entryURL {
		f.Provider = id
		if byID[id] == nil && !r.repoAny[id] {
			f.Provider = "" // a host we don't know: nobody else gets its model
		}
		return true
	}
	if !r.repoAny[id] && id != "azure-openai" || id == famByName[f.family].def && r.resolveModel(f.File, f.family, r.repoAny) != "" {
		return false
	}
	f.Provider = id
	return true
}
