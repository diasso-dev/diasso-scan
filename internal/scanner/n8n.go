package scanner

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// n8nVendors: the nodes of n8n's two own packages that call an AI vendor of the
// table, by the name after the package (n8n-io/n8n, read 2026-12-30, with the
// nodes it has since removed: exports keep them). Azure and Bedrock nodes have
// their own rows. ponytail: community packages and vendors without a row are left out.
var n8nVendors = map[string]string{
	"openAi": "openai", "openAiAssistant": "openai", "lmOpenAi": "openai", "lmChatOpenAi": "openai", "embeddingsOpenAi": "openai",
	"lmChatAzureOpenAi": "azure-openai", "embeddingsAzureOpenAi": "azure-openai",
	"anthropic": "anthropic", "lmChatAnthropic": "anthropic",
	"lmChatAwsBedrock": "bedrock", "embeddingsAwsBedrock": "bedrock",
	"googleGemini": "google-gemini", "lmChatGoogleGemini": "google-gemini", "embeddingsGoogleGemini": "google-gemini",
	"lmGooglePalm": "google-gemini", "lmChatGooglePalm": "google-gemini", "embeddingsGooglePalm": "google-gemini",
	"lmChatGoogleVertex": "google-vertex", "embeddingsGoogleVertex": "google-vertex",
	"mistralAi": "mistral", "lmChatMistralCloud": "mistral", "embeddingsMistralCloud": "mistral",
	"lmCohere": "cohere", "lmChatCohere": "cohere", "embeddingsCohere": "cohere", "rerankerCohere": "cohere",
	"lmOpenHuggingFaceInference": "huggingface", "embeddingsHuggingFaceInference": "huggingface",
	"alibabaCloud": "dashscope", "lmChatAlibabaCloud": "dashscope", "minimax": "minimax", "lmChatMinimax": "minimax",
	"moonshot": "moonshot", "lmChatMoonshot": "moonshot", "lmChatNvidia": "nvidia", "embeddingsNvidia": "nvidia",
	"lmChatDatabricks": "databricks", "embeddingsDatabricks": "databricks",
	"lmChatDeepSeek": "deepseek", "lmChatGroq": "groq", "lmChatXAiGrok": "xai", "perplexity": "perplexity",
	"lmChatOpenRouter": "openrouter", "lmChatVercelAiGateway": "vercel-ai-gateway",
	"ollama": "ollama", "lmOllama": "ollama", "lmChatOllama": "ollama", "embeddingsOllama": "ollama",
	"customModelEndpoint": configEndpoint, "lmChatCustomEndpoint": configEndpoint, // the address is in the credential
	"vectorStorePinecone": "pinecone", "vectorStorePineconeInsert": "pinecone", "vectorStorePineconeLoad": "pinecone",
	"vectorStoreSupabase": "supabase", "vectorStoreSupabaseInsert": "supabase", "vectorStoreSupabaseLoad": "supabase",
	"vectorStoreQdrant": "qdrant", "vectorStoreWeaviate": "weaviate", "vectorStoreMilvus": "milvus", "vectorStoreChromaDB": "chroma-cloud",
	"vectorStoreMongoDBAtlas": "mongodb-atlas", "vectorStoreAzureAISearch": "azure-search", "vectorStorePGVector": "pgvector",
	"toolSerpApi": "serpapi", "jinaAi": "jina", "deepL": "deepl", "googleTranslate": "google-translate",
	"awsTranscribe": "transcribe", "awsTextract": "textract", "awsRekognition": "rekognition",
}

// n8nName: the node's name when its type is from one of n8n's own packages.
func n8nName(typ string) (string, bool) {
	name, ok := strings.CutPrefix(typ, "@n8n/n8n-nodes-langchain.")
	if !ok {
		name, ok = strings.CutPrefix(typ, "n8n-nodes-base.")
	}
	if n8nVendors[name] == "" { // perplexityTool: the same node handed to an agent
		name = strings.TrimSuffix(name, "Tool")
	}
	return name, ok
}

// n8nNodes reads an n8n workflow export (a JSON object with nodes and
// connections, or a list of them) as JSON: exports are often one long line,
// which the line rules skip. A disabled node never runs, so it is no evidence,
// like a comment. Node names and credentials are the user's text: never read.
// A model id typed in a Set or Code node is a mention: it may reach a call.
// A vendor that such a node's code calls by itself is a call.
func (s *fileScan) n8nNodes(ctx context.Context) {
	if !s.jsonFile {
		return
	}
	text := strings.Join(s.raw, "\n")
	if !strings.Contains(text, "n8n-nodes-") {
		return
	}
	var flows []json.RawMessage
	if json.Unmarshal([]byte(text), &flows) != nil {
		flows = []json.RawMessage{json.RawMessage(text)}
	}
	at, called, typed := 0, map[string]bool{}, []Finding{}
	for _, flow := range flows {
		var w struct {
			Nodes       []json.RawMessage
			Connections map[string]any
			Workflow    json.RawMessage // n8n.io's template download wraps the export
		}
		if json.Unmarshal(flow, &w) != nil || w.Connections == nil && json.Unmarshal(bytes.Clone(w.Workflow), &w) != nil || w.Connections == nil {
			continue
		}
		passed := n8nPassesURL(w.Nodes)
		for _, raw := range w.Nodes {
			var n map[string]any
			if json.Unmarshal(raw, &n) != nil {
				continue
			}
			typ, _ := n["type"].(string)
			params, isNode := n["parameters"].(map[string]any)
			name, ok := n8nName(typ)
			if !ok || !isNode {
				continue
			}
			at += max(0, strings.Index(text[at:], string(raw)))
			first := strings.Count(text[:at], "\n")
			at += len(raw)
			if s.n8nLines == nil {
				s.n8nLines = map[int]bool{}
			}
			if n["disabled"] == true {
				continue
			}
			line := func(part string) int {
				return first + strings.Count(string(raw[:max(0, strings.Index(string(raw), part))]), "\n")
			}
			f, isCall := Finding{File: s.rel, Line: line(`"`+typ+`"`) + 1}, n8nVendors[name] != ""
			if isCall {
				f = n8nCall(f, name, params)
			} else if name == "httpRequest" || name == "toolHttpRequest" {
				f, isCall = s.n8nHTTP(f, name, params)
			}
			if isCall {
				called[f.cands[0]] = true
				s.add(f)
				continue
			}
			for _, k := range n8nCodeKeys {
				key, kind := k[0], k[1]
				source, _ := params[key].(string)
				if source == "" || !n8nTextNodes[name] {
					continue
				}
				for _, c := range n8nCodeCalls(ctx, s.rel, kind, source, passed) {
					c.File, c.Line, c.Match = s.rel, line(`"`+key+`"`)+1, "n8n node "+name+" to "+c.Match
					called[c.cands[0]] = true
					s.add(c)
				}
			}
			var p struct{ Parameters json.RawMessage }
			json.Unmarshal(raw, &p)
			for k, l := range strings.Split(string(p.Parameters), "\n") {
				if k += line(string(p.Parameters)); !n8nTextNodes[name] {
					s.n8nLines[k] = s.n8nLines[k] || bytes.Contains(raw, []byte("\n")) // on one line, other nodes are on it too
					continue
				}
				for _, m := range n8nTyped(l, name != "set") {
					m.File, m.Line = s.rel, k+1
					typed = append(typed, m)
				}
			}
		}
	}
	for _, m := range typed { // the vendor this workflow calls with such a model, else resolve's pick
		fam := famByName[m.family]
		for _, id := range append([]string{fam.def}, fam.cands...) {
			if called[id] && m.Provider == "" && !(m.routed && id == fam.def) {
				m.Provider = id
			}
		}
		s.add(m)
	}
}

// n8nCodeKeys: the parameters that hold a node's source, and its language.
var n8nCodeKeys = [][2]string{{"jsCode", "js"}, {"functionCode", "js"}, {"pythonCode", "py"}}

// n8nCodeCalls: the vendors a node's source calls, one finding each, read with
// the rules for a source file. Its models are typed ones (n8nTyped). As with an
// HTTP Request node, a host outside the table is left out. An address counts when
// the source sends a request itself, or when passed says another node may do it.
func n8nCodeCalls(ctx context.Context, rel, kind, source string, passed bool) (out []Finding) {
	if !strings.Contains(source, "://") && !strings.Contains(source, "import") && !strings.Contains(source, "require(") {
		return nil // no address and no library: most Code nodes only reshape data
	}
	found, _ := scanFile(ctx, rel, kind, strings.Split(source, "\n"))
	seen, sends := map[string]bool{}, passed || n8nSendRe.MatchString(source)
	for _, f := range found {
		id := f.Provider
		if id == "" && len(f.cands) == 1 {
			id = f.cands[0]
		}
		if f.Kind != "endpoint" && f.Kind != "vendor-call" && f.Kind != "call" || f.Kind == "endpoint" && !sends || byID[id] == nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, Finding{Kind: "call", Match: f.Match, Region: f.Region, named: true, cands: []string{id}})
	}
	return out
}

// n8nSendRe: a request made in a node's source.
var n8nSendRe = regexp.MustCompile(`(?i)(?:\bfetch|request\w*|\$http|\baxios|\bhttpx|\burlopen|\bgot)\s*[.(]`)

// n8nPassesURL: an HTTP Request node of the workflow takes its whole address
// from the data, so an address a Code node returns can be requested.
// ponytail: it doesn't follow which Code node the address comes from.
func n8nPassesURL(nodes []json.RawMessage) bool {
	for _, raw := range nodes {
		var n struct {
			Type       string
			Disabled   bool
			Parameters struct{ URL any }
		}
		if json.Unmarshal(raw, &n) != nil || n.Disabled {
			continue
		}
		if name, ok := n8nName(n.Type); ok && (name == "httpRequest" || name == "toolHttpRequest") && strings.HasPrefix(n8nValue(n.Parameters.URL), "{{") {
			return true
		}
	}
	return false
}

// readsModels: false on the lines of an n8n export that n8nNodes answers for,
// and on those that are no evidence (a disabled node, pinned output).
func (l *lineScan) readsModels() bool { return l.n8nLines == nil || l.n8nLines[l.i] }

// n8nCall is the finding for one node: the vendor its type names, or the
// address in its own base URL option, and the model if the node names one.
func n8nCall(f Finding, name string, params map[string]any) Finding {
	f.Kind, f.Provider, f.Match, f.named = "call", n8nVendors[name], "n8n node "+name, true
	switch {
	case strings.HasPrefix(name, "lm"):
		f.Purpose = "chat / text generation"
	case strings.HasPrefix(name, "embeddings"):
		f.Purpose = "embeddings"
	case strings.HasPrefix(name, "reranker"):
		f.Purpose = "reranking"
	}
	opts, _ := params["options"].(map[string]any)
	base := n8nValue(opts["baseURL"]) + n8nValue(opts["endpointUrl"])
	if strings.Contains(base, "{{") {
		sdkRedirect(&f, "baseURL: config")
	} else if base != "" {
		sdkRedirect(&f, "baseURL: "+strconv.Quote(userinfoRe.ReplaceAllString(base, "$1")))
	}
	model := ""
	for _, k := range []string{"model", "modelId", "modelName", "chatModel", "imageModel", "decisionModel"} {
		if model == "" {
			model = n8nValue(params[k])
		}
	}
	// Without a model, n8n uses the default of that node version: not in the file, so not named.
	if m, ok := f.n8nModel(model); ok {
		// A model that OpenAI or Anthropic does not serve: the credential, which
		// is not in the export, holds another address.
		if id := f.Provider; base == "" && (id == "openai" || id == "anthropic") && (m.family != id || m.routed) {
			f.Provider, f.Match = configEndpoint, f.Match+" base URL set by its credential"
		}
	}
	// Placed by resolve like any call. It never says where the repo's code sends its own calls.
	f.cands, f.Provider = []string{f.Provider}, ""
	return f
}

// n8nModel puts the model a node names on its finding.
func (f *Finding) n8nModel(text string) (Finding, bool) {
	if strings.Contains(text, "{{") {
		f.Match += ", model set by an expression"
		return Finding{}, false
	}
	m, ok := classifyModel(strings.TrimPrefix(text, "models/"))
	f.Model = m.Match
	return m, ok
}

var (
	// n8nBodyRe: the model key of a request body, JSON or a JavaScript object ({ model: 'gpt-4o', ...}): the text after it.
	n8nBodyRe  = regexp.MustCompile("[{,]\\s*[\"']?model(?:_id)?[\"']?\\s*:\\s*([\"'`]?)([^\"'`,}\\n]*)")
	n8nQueryRe = regexp.MustCompile(`[?&]model(?:_id)?=([^&#]+)`)
	n8nPathRe  = regexp.MustCompile(`/(?:models|deployments)/([^/:?#]+)`)
	n8nExprRe  = regexp.MustCompile(`\{\{.*?\}\}`)
	n8nTypedRe = regexp.MustCompile("[\"'`]=?([\\w./:@-]{3,100})[\"'`]")

	n8nTextNodes = map[string]bool{"set": true, "code": true, "function": true, "functionItem": true, "toolCode": true}
)

// n8nHTTP: an HTTP Request node whose address is a vendor's API. ok is false
// for any other host, and for an address with no host written in it.
func (s *fileScan) n8nHTTP(f Finding, name string, params map[string]any) (_ Finding, ok bool) {
	addr := n8nExprRe.ReplaceAllString(userinfoRe.ReplaceAllString(n8nValue(params["url"]), "$1"), "x0tmpl")
	m := urlRe.FindStringSubmatchIndex(addr)
	if m == nil || m[0] != 0 {
		return f, false
	}
	u := &urlRead{sure: true, host: strings.ReplaceAll(strings.ToLower(addr[m[4]:m[5]]), "x0tmpl", "*"), path: addr[m[6]:]}
	l := &lineScan{fileScan: s, i: f.Line - 1}
	if !l.urlVendor(u) || u.id == "" || !u.sure || vendorPageRe.MatchString(u.path) {
		return f, false
	}
	f.Kind, f.Match, f.Region, f.named, f.cands = "call", "n8n node "+name+" to "+u.host, u.region, true, []string{u.id}
	model := ""
	set := func(v string) {
		if model == "" {
			model = v
		}
	}
	for _, k := range []string{"bodyParameters", "bodyParametersUi", "parametersBody", "queryParameters", "queryParametersUi", "parametersQuery"} {
		group, _ := params[k].(map[string]any)
		for _, list := range group { // one key: parameters, parameter or values
			items, _ := list.([]any)
			for _, it := range items {
				if p, _ := it.(map[string]any); p["name"] == "model" || p["name"] == "model_id" {
					set(n8nValue(p["value"]))
				}
			}
		}
	}
	for _, k := range []string{"jsonBody", "bodyParametersJson", "body", "jsonQuery", "queryParametersJson"} {
		if b := n8nBodyRe.FindStringSubmatch(n8nValue(params[k])); b != nil && b[1] == "" {
			set("{{") // a variable
		} else if b != nil {
			set(b[2])
		}
	}
	for _, re := range []*regexp.Regexp{n8nQueryRe, n8nPathRe} {
		if q := re.FindStringSubmatch(u.path); q != nil {
			set(strings.ReplaceAll(q[1], "x0tmpl", "{{"))
		}
	}
	f.n8nModel(model)
	return f, true
}

// n8nTyped: the quoted model ids on one line of a Set or Code node's
// parameters. Code is one JSON string there; its comments are no evidence.
func n8nTyped(line string, code bool) (out []Finding) {
	line = strings.NewReplacer(`\\`, `\`, `\"`, `"`, `\n`, "\n", `\t`, "\t").Replace(line)
	lines := []string{line}
	if code {
		key, body, _ := strings.Cut(line, `Code":`)
		py := strings.HasSuffix(key, "python")
		if lines = strings.Split(strings.TrimLeft(body, ` "`), "\n"); !py {
			lines = stripBlockComments(lines)
		}
		for i := range lines {
			lines[i] = stripComment(lines[i], py)
		}
	}
	for _, l := range lines {
		for _, q := range n8nTypedRe.FindAllStringSubmatch(l, -1) {
			if m, ok := classifyModel(strings.TrimPrefix(q[1], "models/")); ok {
				m.text = true // never a call by itself, whatever libraries the repo uses
				out = append(out, m)
			}
		}
	}
	return out
}

// n8nValue: a parameter's text, plain or in a resource locator ({"__rl": true,
// "value": ...}). "=" starts an expression; one without {{ }} is fixed text.
func n8nValue(v any) string {
	if rl, ok := v.(map[string]any); ok {
		v = rl["value"]
	}
	t, _ := v.(string)
	return strings.TrimSpace(strings.TrimPrefix(t, "="))
}
