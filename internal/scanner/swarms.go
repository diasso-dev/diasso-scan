package scanner

import (
	"regexp"
	"strings"
)

// swarms (Python) hands an Agent's model_name to LiteLLM, or to RouteHub, which
// takes the same names: Agent(model_name="gpt-4o-mini") calls OpenAI (AutoHedge).
// ponytail: only Agent. HeavySwarm and the like take model names under names of
// their own, and an Agent without a model gets the default of the installed
// version. A repo's own package called swarms is read as this one.

var (
	swarmsImportRe = regexp.MustCompile(`^\s*from\s+swarms(?:\.structs(?:\.agent)?)?\s+import\s+(.*)`)
	swarmsModRe    = regexp.MustCompile(`^\s*import\s+swarms(?:\s+as\s+(\w+))?\s*$`)
	swarmsLLMRe    = regexp.MustCompile(`^\s*from\s+(?:swarm_models|swarms(?:\.models)?)(?:\.\w+)?\s+import\s+(.*)`)
	swarmsArgRe    = regexp.MustCompile(`^\s*(\w+)\s*=([^=].*)`)
)

// swarmsClient: the classes of swarm_models that are an OpenAI client under
// another name. swarms had them itself before 5.7. OpenAIChat is LangChain's
// ChatOpenAI and takes the same openai_api_base (read 2027-01-01 in swarms
// 2.0.0, 4.0.0 and 5.0.0 and swarm-models 0.0.1, 0.1.0, 0.2.0 and 0.3.2).
var swarmsClient = map[string]string{"OpenAIChat": "ChatOpenAI", "OpenAIChatLLM": "ChatOpenAI", "OpenAIFunctionCaller": "OpenAI"}

// swarmsClients: what the file calls them -> the client class each one is.
func swarmsClients(bind []string) map[string]string {
	as := map[string]string{}
	for _, l := range bind {
		if !strings.Contains(l, "swarm") {
			continue
		}
		if m := swarmsLLMRe.FindStringSubmatch(l); m != nil {
			for _, part := range strings.Split(strings.Trim(strings.TrimSpace(m[1]), "()"), ",") {
				if fs := strings.Fields(part); len(fs) > 0 && swarmsClient[fs[0]] != "" {
					as[fs[len(fs)-1]] = swarmsClient[fs[0]]
				}
			}
		}
	}
	return as
}

// swarmsNames: what the file calls swarms' Agent.
func swarmsNames(bind []string) (names []string) {
	for _, l := range bind {
		if !strings.Contains(l, "swarms") {
			continue
		}
		if m := swarmsModRe.FindStringSubmatch(l); m != nil {
			mod := "swarms"
			if m[1] != "" {
				mod = m[1]
			}
			names = append(names, mod+".Agent")
		}
		if m := swarmsImportRe.FindStringSubmatch(l); m != nil {
			for _, part := range strings.Split(strings.Trim(strings.TrimSpace(m[1]), "()"), ",") {
				if fs := strings.Fields(part); len(fs) > 0 && fs[0] == "Agent" {
					names = append(names, fs[len(fs)-1])
				}
			}
		}
	}
	return names
}

// swarmsAgents adds a call for each Agent whose model swarms sends itself.
func (s *fileScan) swarmsAgents() {
	names := swarmsNames(s.bind)
	if len(names) == 0 {
		return
	}
	for i, n := range names {
		names[i] = regexp.QuoteMeta(n)
	}
	src := strings.Join(s.raw, "\n")
	code := pyCodeOnly(src)
	for _, m := range regexp.MustCompile(`(?:^|[^\w.])(?:`+strings.Join(names, "|")+`)\(`).FindAllStringIndex(code, maxCallsPerFn) {
		if len(s.out) >= maxPerFile {
			s.cut = true
			return
		}
		args := pyKeywordArgs(src, code, m[1])
		model, base := args["model_name"], args["llm_base_url"]
		if model == "" {
			model = args["model"]
		}
		if llm := args["llm"]; model == "" || llm != "" && llm != "None" {
			continue // llm=client: that client sends it, on its own line
		}
		c := Finding{File: s.rel, Line: 1 + strings.Count(code[:m[1]], "\n"), Kind: "call", Match: "Agent (swarms)", Purpose: "chat / text generation", lite: true}
		w := "model=" + model
		if base != "" && base != "None" {
			w += ", base_url=" + base
			if host, _, _, _ := baseURL(w); host == "" {
				continue // an address we can't read: it may be anybody's
			}
		}
		c.liteTarget(w)
		c.open = c.cands == nil && base == ""
		s.add(c)
		s.add(Finding{File: s.rel, Kind: "lite-pin"}) // swarms brings LiteLLM; read by resolve, never output
	}
}

// pyCodeOnly returns src with the text of strings and comments blanked, byte
// for byte, so that brackets, commas and names left in it are code. The quotes
// stay. ponytail: the code in an f-string's braces is blanked too.
func pyCodeOnly(src string) string {
	b := []byte(src)
	for i := 0; i < len(b); i++ {
		switch c := b[i]; c {
		case '#':
			for ; i < len(b) && b[i] != '\n'; i++ {
				b[i] = ' '
			}
		case '"', '\'':
			delim := src[i : i+1]
			if t := strings.Repeat(delim, 3); strings.HasPrefix(src[i:], t) {
				delim = t
			}
			for i += len(delim); i < len(b) && !strings.HasPrefix(src[i:], delim); i++ {
				if b[i] == '\n' && len(delim) == 1 {
					break // never closed: the string ends with its line
				}
				if b[i] == '\\' && i+1 < len(b) {
					b[i] = ' '
					i++
				}
				if b[i] != '\n' {
					b[i] = ' '
				}
			}
			i += len(delim) - 1
		}
	}
	return string(b)
}

// pyKeywordArgs: the keyword arguments of the call whose arguments start at
// from, as written in src. code is pyCodeOnly(src). ponytail: 64 KB a call, so
// a file of brackets that never close stays cheap.
func pyKeywordArgs(src, code string, from int) map[string]string {
	args := map[string]string{}
	code = code[:min(len(code), from+64<<10)]
	for i, start, depth := from, from, 0; i < len(code); i++ {
		switch code[i] {
		case '(', '[', '{':
			depth++
			continue
		case ')', ']', '}':
			depth--
		case ',':
		default:
			continue
		}
		if depth > 0 || depth == 0 && code[i] != ',' {
			continue
		}
		if m := swarmsArgRe.FindStringSubmatchIndex(strings.ReplaceAll(code[start:i], "\n", " ")); m != nil {
			args[code[start+m[2]:start+m[3]]] = strings.TrimSpace(src[start+m[4] : i])
		}
		if start = i + 1; depth < 0 {
			break
		}
	}
	return args
}
