package scanner

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

// paramNames: the positional parameters of the classes and functions this
// file defines: a Python class's annotated fields (a dataclass), a def's or
// a JS function's parameters, a Kotlin class's constructor properties. A URL passed in the slot of one named for an
// address (endpoint, base_url, defaultApiHost) is an address setting, as if
// passed by that key (bench run 7 W1: deer-flow's
// ManagedModelProvider("anthropic", "Anthropic", "https://api.anthropic.com")).
// ponytail: same-file definitions only, no inheritance; a class's fields are
// read up to its first def, a parameter list over 20 lines at most.
var (
	pyClassRe = regexp.MustCompile(`^class\s+(\w+)\b[^:]*:\s*$`)
	pyFieldRe = regexp.MustCompile(`^\s+(\w+)\s*:\s*[^\s=]`)
	pyBasesRe = regexp.MustCompile(`^\s*class\s+(\w+)\s*\(([^)]*)\)\s*:`)
	fnDefRe   = regexp.MustCompile(`^\s*(?:export\s+)?(?:async\s+)?(?:def|function)\s+(\w+)\s*\(`)
	// ktClassRe / ktPropRe: data class SearchProvider(val type: Type, val endpointUrl: String).
	ktClassRe = hinted(`^\s*(?:(?:public|private|internal|open|data|value)\s+)*class\s+(\w+)\s*\(`)
	ktPropRe  = regexp.MustCompile(`^\s*(?:@\w+\s+)*(?:(?:private|protected|internal|public|override|vararg|va[lr])\s+)*(\w+)\s*:`)
)

func paramNames(kind string, lines []string) map[string][]string {
	out := map[string][]string{}
	cls := ""
	for i, l := range lines {
		if kind == "py" {
			if m := pyClassRe.FindStringSubmatch(l); m != nil {
				cls = m[1]
				continue
			}
			if t := strings.TrimSpace(l); cls != "" && t != "" {
				if m := pyFieldRe.FindStringSubmatch(l); m != nil && !strings.HasPrefix(t, "def ") {
					out[cls] = append(out[cls], m[1])
				} else if t[0] != '@' && t[0] != '"' && t[0] != '\'' {
					cls = ""
				}
			}
		}
		var m []int
		if strings.Contains(l, "def") || strings.Contains(l, "function") {
			m = fnDefRe.FindStringSubmatchIndex(l)
		}
		kt := m == nil && kind == "go" // fileKind files Kotlin under "go"
		if kt {
			m = ktClassRe.FindStringSubmatchIndex(ktClassRe.in(l, ""))
		}
		if m == nil {
			continue
		}
		text := strings.Join(lines[i:min(len(lines), i+20)], "\n")[m[1]:]
		var names []string
		depth, start := 0, 0
		for k := 0; k < len(text) && depth >= 0; k++ {
			switch c := text[k]; {
			case c == '(' || c == '[' || c == '{' || c == '<':
				depth++
			case c == ')' || c == ']' || c == '}' || c == '>' && (k == 0 || text[k-1] != '=' && text[k-1] != '-'):
				depth--
			}
			if depth < 0 || depth == 0 && text[k] == ',' {
				p := leadIdentRe.FindString(strings.TrimLeft(text[start:k], " \t\n*"))
				if v := ktPropRe.FindStringSubmatch(text[start:k]); kt && v != nil {
					p = v[1]
				}
				if p != "self" && p != "cls" {
					names = append(names, p)
				}
				start = k + 1
			}
		}
		out[l[m[2]:m[3]]] = names
	}
	return out
}

// argParam: the parameter name for the value whose code before it, on its
// line, is pre: a positional argument of a call to a callee in params ("" if
// not, or if the argument is passed by keyword or inside a list or object).
func argParam(params map[string][]string, pre string) string {
	pre = literalRe.ReplaceAllString(pre, `""`)
	depth, idx := 0, 0
	for k := len(pre) - 1; k >= 0; k-- {
		switch c := pre[k]; c {
		case ')', ']', '}':
			depth++
		case '[', '{':
			if depth == 0 {
				return ""
			}
			depth--
		case '=':
			if depth == 0 && idx == 0 {
				return "" // a keyword argument: its key decides (baseKeyRe)
			}
		case ',':
			if depth == 0 {
				idx++
			}
		case '(':
			if depth > 0 {
				depth--
				continue
			}
			m := callNameRe.FindStringSubmatch(pre[:k])
			if m == nil || idx >= len(params[m[2]]) {
				return ""
			}
			return params[m[2]][idx]
		}
	}
	return ""
}

// valueDefault: what may stand between a key and its value: an env / config
// read with this value as its default, or the other side of || ?? or ?:.
const valueDefault = `(?:<%=\s*)?(?:(?:[^=!<>,;{}()]|\([^()=]*\))*?(?:\|\||\?\?|\bor\b|\belse\b|\?|:)\s*|[\w.$]*(?:getenv|Getenv|LookupEnv|get|fetch)\(\s*["'][^"']*["']\s*,\s*)?`

// OpenAI Agents SDK. Python's module is "agents", so a file counts only when it
// imports from agents and names an SDK-only symbol. ponytail: a local package
// named agents that exports Runner or function_tool would match too.
var (
	agentsPyImportRe = regexp.MustCompile(`^\s*from\s+agents(?:\.[\w.]+)?\s+import\b`)
	agentsPyNamesRe  = regexp.MustCompile(`\b(?:Runner|function_tool|RunContextWrapper|input_guardrail|output_guardrail)\b`)
	// agentsRunRe: the call that sends the agent's input to the model. JS run()
	// must look like a call (await / return / assignment), not a definition.
	agentsRunRe = map[string]*regexp.Regexp{
		"py": regexp.MustCompile(`\b(Runner\.run(?:_sync|_streamed)?)\(`),
		"js": regexp.MustCompile(`(?:\bawait|\breturn|=)\s*(run)\(|\b([rR]unner\w*(?:\(\))?\.run)\(`),
	}
	// agentsModelRe: the agents get a non-OpenAI model or client (LiteLLM, an
	// AI SDK model, a custom client or provider): the client's own host decides.
	agentsModelRe = regexp.MustCompile(`\bLitellmModel\(|\bset_default_openai_client\(|\bsetDefaultOpenAIClient\(|\bOpenAI(?:ChatCompletions|Responses)Model\(|\baisdk\(|\bmodel_provider\s*=|\bmodelProvider\s*:`)
	// camundaValueRe: a template property's "value": key, plain or a FEEL
	// expression ("=\"https://...\"").
	camundaValueRe = regexp.MustCompile(`"value"\s*:\s*"?=?\\?$`)
	// modelListPathRe: a vendor's list-models path, nothing after /models.
	modelCatalogFileRe = regexp.MustCompile(`(?i)^(?:/[\w.-]+)*/(?:[\w-]*models|catalog|api)\.json$`)
	modelListPathRe    = regexp.MustCompile(`(?i)^(?:/api)?/v\d+(?:beta)?/models/?$`)
	// assignEndRe: the value starts right after an assignment or key (X = ..., x: ...).
	assignEndRe = regexp.MustCompile(`(?:[^=!<>]=|:)\s*$`)
	// aiPathRe: a chat / generation-shaped request path.
	aiPathRe = regexp.MustCompile(`(?i)/chat/completions\b|/v1/messages\b|/backend-api/|/(?:generate|stream)(?:$|[/?#])`)
	// aiSigPathRe / aiPayloadRe: an AI request at an unlisted host's call site
	// (completion, embedding, inference paths; model / messages / prompt keys).
	aiSigPathRe = regexp.MustCompile(`(?i)/(?:chat/)?completions?\b|/embeddings?\b|/v\d+/messages\b|/(?:generate|stream|infer|inference|rerank|chat|listen|transcribe|transcriptions?|speech|tts|stt|text-to-speech|speech-to-text)(?:$|[/?#"'\x60])|:(?:generateContent|predict|streamGenerateContent)\b`)
	// aiIdentRe: an LLM client, class or LLM tracer next to the request
	// (createOpenAI(), class X(OpenAILLM), ArizeTracerOptions). aiHostRe: a
	// host named for AI.
	aiIdentRe = regexp.MustCompile(`\w*(?:LLM|Tracer|(?i:openai|anthropic|gemini|chatmodel|languagemodel))\w*`)
	// aiClientUseRe (W3, aiIdentNear): an LLM client named where it is used: a
	// call (openaiCompatible({), a member (ModelProviderType.OpenAI), a value
	// (adapterFamily: 'openai', "type": "openai_chat_completion") or a quoted
	// key ('openai-responses': {). Not a declared name or a bare key
	// (OPENAI_MODEL = ..., function OpenAISettings(), OpenAI: 'openai.png'), and
	// not a tracer: an OTel TracerProvider sits next to collector endpoints.
	// declNameRe drops the declared names first.
	aiClientUseRe = regexp.MustCompile(`[\w$]*(?:LLM|(?i:openai|anthropic|gemini|chatmodel|languagemodel))[\w$]*\s*\(|[\w$\])]\.[\w$]*(?:LLM|(?i:openai|anthropic|gemini|chatmodel|languagemodel))|[:=]\s*["'\x60]?[\w$-]*(?:LLM|(?i:openai|anthropic|gemini|chatmodel|languagemodel))[\w$-]*(?:["'\x60]|\s*[,;)}]|\s*$)|["'\x60][\w-]*(?:LLM|(?i:openai|anthropic|gemini|chatmodel|languagemodel))[\w-]*["'\x60]\s*:`)
	// modelDefRe: a model table (contextWindow: 131072, max_tokens=) or a
	// ModelProvider( / ProviderProfile( / ProviderSpec( registration next to an
	// address (openclaw extensions, hermes-agent plugins, nanobot; run 10 AA4).
	modelDefRe = regexp.MustCompile(`\b(?:contextWindow|context_window|contextLength|context_length|maxTokens|max_tokens|maxOutputTokens|max_output_tokens)["']?\s*[:=]\s*\d|\b(?:ModelProvider|ProviderProfile|ProviderSpec)\s*\(`)
	// endpointCtorRe: an API endpoint object built from a URL (hermes-agent's
	// ApiEndpoint("https://api.arcee.ai/api/v1", env_vars=...)) is an address.
	endpointCtorRe = regexp.MustCompile(`\b\w*(?:Api|API)Endpoint\(\s*$`)
	aiDialectURLRe = regexp.MustCompile(`(?i)(?:^|[./-])(?:openai|anthropic|gemini)(?:[./-]|$)`)
	declNameRe     = regexp.MustCompile(`\b(?:function|def|class|interface|type|const|let|var)\s+[\w$]+`)
	aiHostRe       = regexp.MustCompile(`(?i)\.ai$|(?:^|[.-])(?:llms?|gpt|ai|genai|inference)(?:[.-]|$)`)
	aiPayloadRe    = regexp.MustCompile(`["']?\b(?:messages|prompt|max_tokens|maxTokens|max_completion_tokens|max_new_tokens|system_prompt|systemPrompt|stop_sequences|model|model_name|modelName|modelId)\b["']?\s*\]?\s*[:=]|[{,]\s*(?:model|messages|prompt)\s*[,}]`)
	// nonAIHostRe: search, scrape and code-host APIs, status pages, docs sites
	// (docs.cohere.com, inference-docs.cerebras.ai as a modelsUrl; bench v0.3.0
	// V5), chat and social platforms (a WeCom channel, a LinkedIn OAuth URL;
	// bench run 7 W4), consumer search engines scraped as HTML (www.baidu.com/s;
	// cloud run 9 Z3; the search hosts only: aistudio.baidu.com serves an LLM
	// API). Not AI vendors, so never an "Unlisted AI endpoint" (see
	// the supported web vendors in the README). ponytail: a list of names.
	nonAIHostRe = regexp.MustCompile(`^status\.|^(?:[a-z0-9-]+-)?docs\.|(?:^|\.)(?:qq\.com|linkedin\.com|dingtalk\.com|feishu\.cn|larksuite\.com|slack\.com|discord\.com|telegram\.org|google\.com|github\.com|githubusercontent\.com|bing\.com|bing\.microsoft\.com|duckduckgo\.com|tavily\.com|firecrawl\.dev|search\.brave\.com|serper\.dev|searchapi\.io|serply\.io|exa\.ai|you\.com|ydc-index\.io|parallel\.ai|[rs]\.jina\.ai|anysearch\.com|keenable\.ai|fastcrw\.com|linkup\.so|wikipedia\.org|(?:upload|commons)\.wikimedia\.org|registry\.npmjs\.org|registry\.yarnpkg\.com|pypi\.org|files\.pythonhosted\.org|crates\.io|proxy\.golang\.org|sum\.golang\.org|repo1\.maven\.org|rubygems\.org|api\.nuget\.org|packagist\.org|repo\.packagist\.org)$|^(?:www\.|m\.)?(?:baidu|sogou|so)\.com$|^(?:www\.)?yandex\.(?:com|ru)$|^search\.(?:yahoo|naver)\.com$`)
	authPathRe  = regexp.MustCompile(`(?i)/(?:oauth2?|deviceauth|token|authorize|userinfo|revoke|introspect|jwks|\.well-known|login)(?:[/?#]|$)`)
	urlCtorRe   = regexp.MustCompile(`(?:\bnew\s+)?\bURL\(\s*$`)
)

func agentsPyFile(lines []string) bool {
	imp, names := false, false
	for _, l := range lines {
		imp = imp || agentsPyImportRe.MatchString(l)
		names = names || agentsPyNamesRe.MatchString(l)
	}
	return imp && names
}

// Parallel Python SDK ("parallel-web" on PyPI, imported as "parallel"). Because
// "parallel" is a common module name (including an unrelated PyPI package and
// local helpers), only count a file when it imports from parallel and names
// Parallel or AsyncParallel.
var (
	parallelPyImportRe = regexp.MustCompile(`^\s*(?:from\s+parallel(?:\.[\w.]+)?\s+import\b|import\s+parallel\b)`)
	parallelPyNamesRe  = regexp.MustCompile(`\b(?:Async)?Parallel\b`)
	parallelPyCallRe   = regexp.MustCompile(`\b((?:parallel\.)?(?:Async)?Parallel)\(`)
)

func parallelPyFile(lines []string) bool {
	imp, names := false, false
	for _, l := range lines {
		imp = imp || parallelPyImportRe.MatchString(l)
		names = names || parallelPyNamesRe.MatchString(l)
	}
	return imp && names
}

// trimNew drops trailing blanks and a trailing "new" keyword (fetch(new URL(...))).
func trimNew(s string) string {
	s = strings.TrimRight(s, " \t")
	if t := strings.TrimSuffix(s, "new"); t != s && (t == "" || !isWordByte(t[len(t)-1])) {
		return strings.TrimRight(t, " \t")
	}
	return s
}

// redirectCtor: constructors whose vendor depends on their arguments or that
// point an SDK at another vendor; never anchored by sdkNames.
var redirectCtor = map[string]bool{
	"OpenAI": true, "AsyncOpenAI": true, "Anthropic": true, "AsyncAnthropic": true, "ChatOpenAI": true, "ChatAnthropic": true,
	"OpenAIEmbeddings": true, "createOpenAI": true, "createAnthropic": true, "OpenAILike": true, "createOpenAICompatible": true,
	"AzureOpenAI": true, "AsyncAzureOpenAI": true, "AzureChatOpenAI": true, "AzureOpenAIEmbeddings": true,
	"AnthropicBedrock": true, "AsyncAnthropicBedrock": true, "AnthropicBedrockMantle": true, "AsyncAnthropicBedrockMantle": true, "BedrockOpenAI": true, "AsyncBedrockOpenAI": true, "AnthropicVertex": true, "AsyncAnthropicVertex": true,
	"NewClientWithConfig": true, "DefaultAzureConfig": true, // go-openai: the config decides (DefaultConfig vs DefaultAzureConfig)
	"OpenAIProvider": true, "AnthropicProvider": true, // Pydantic AI: base_url decides (carrierCtorRe)
}

var (
	// vertexArgRe: api="vertex" (Haystack's GoogleGenAIChatGenerator), platformType: "gcp" (LangChain JS ChatGoogle).
	lcAzureRe = regexp.MustCompile(`\bazureOpenAI(?:ApiKey|ApiInstanceName|ApiDeploymentName|Endpoint|BasePath|ADTokenProvider)\s*[:,}]`)
	// genaiEnvRe: the Google SDKs that read GOOGLE_GENAI_USE_VERTEXAI.
	genaiEnvRe    = regexp.MustCompile(`\bfrom\s+google\s+import\s+genai\b|\bgoogle\.genai\b|@google/genai\b|google\.golang\.org/genai\b|\blangchain_google_genai\b`)
	vertexArgRe   = regexp.MustCompile(`\bBackendVertexAI\b|\bapi\s*=\s*["']vertex["']|\bplatformType:\s*["']gcp["']`)
	vertexRedirRe = regexp.MustCompile(`\bvertexai\s*[:=]\s*(?:True|true)\b|\bapi\s*=\s*["']vertex["']|\bplatformType:\s*["']gcp["']|\bBackendVertexAI\b|\bvertexai_config\s*=|\bVertexAIConfig\(`)
	jsImportSpec  = regexp.MustCompile(`^\s*import\s+(.+?)\s+from\s*["']([^"']+)["']`)
	jsRequireSpec = regexp.MustCompile(`^\s*(?:const|let|var)\s+(.+?)\s*=\s*require\(\s*["']([^"']+)["']`)
	jsDynSpec     = regexp.MustCompile(`^\s*(?:const|let|var)\s+(.+?)\s*=\s*(?:await|yield\*?)\s+.*?\bimport\(\s*["']([^"']+)["']\s*\)`) // yield*: Effect.promise(() => import("x")) (kilocode)
	// jsDynMemberSpec: a lazily loaded module kept on the object, this.fal = await import("@fal-ai/client") (promptfoo).
	jsDynMemberSpec = regexp.MustCompile(`^\s*this\.([A-Za-z_$][\w$]*)\s*=\s*await\s+import\(\s*["']([^"']+)["']\s*\)`)
	// jsLoadSpec: names destructured from an awaited loader that is given the
	// package name: ({ GoogleGenAI } = await loadOptionalPackage("@google/genai", ...)) (hyperframes).
	jsLoadSpec = regexp.MustCompile(`^\s*(?:(?:const|let|var)\s+|\(\s*)\{([^}]*)\}\s*=\s*await\s+[\w.$]*(?:[lL]oad|[rR]equire|[iI]mport)[\w$]*\(\s*["']([^"']+)["']`)
	// jsInlineDynRe: a call on the module of an inline dynamic import (group 1 the package, group 2 the function).
	jsInlineDynRe = regexp.MustCompile(`\(\s*await\s+import\(\s*["']([^"']+)["']\s*\)\s*\)\.([A-Za-z_$][\w$]*)\(`)
	goImportSpec  = hinted(`^\s*(?:import\s+)?(?:(\w+)\s+)?"([^"]+)"`)
	identRe       = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)
	sdkConstRe    = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$`) // UPPER_SNAKE with an underscore: a constant, never a class (AI, URL stay)
	// apiURLRe: a URL that looks like an API (api / mcp host, or an /api,
	// /mcp, /v1 path), not a docs or console page.
	mcpPathRe  = regexp.MustCompile(`^/mcp(?:/|$)`)
	apiURLRe   = regexp.MustCompile(`(?i)^(?:api|mcp|inference)[.-]|/(?:api|mcp|v\d+)(?:/|$)`)
	tmplHostRe = hinted(`\$?\{[^{}\s"'\x60]{1,60}\}|%[sv]`) // ${region}, {region}, Go %s
)

var (
	leadIdentRe = regexp.MustCompile(`^[A-Za-z_$][\w$]*`)
	// errClassRe: an SDK exception built to raise or test (anthropic.BadRequestError(...)): no request.
	errClassRe = regexp.MustCompile(`(?:Error|Exception)$`)
	// sdkDataBaseRe: an SDK base class that is a data, event or callback type,
	// not a client (ContentDeltaEvent, ResultCallback, AssistantEventHandler):
	// a class that extends it is no call.
	// ponytail: by the name's last word; a data type named otherwise still
	// counts. Upgrade: a per-SDK list of client classes.
	sdkDataBaseRe = regexp.MustCompile(`(?:Event|Delta|Chunk|Params?|Response|Request|Results?|Message|Content|Block|Part|Choice|Usage|Config|Options|Settings|Types?|Dict|Schema|Enum|Callback|Handler|Listener|Protocol|Mixin)$`)
	// localStoreRe: an embedded vector store on local disk or in memory
	// (QdrantClient(path=...), ":memory:", Milvus Lite's uri="....db"): no hosted service.
	localStoreRe = regexp.MustCompile(`\bpath\s*=|:memory:|\.db["']`)
	localConnRe  = regexp.MustCompile(`^connect_?[tT]o_?(?:[lL]ocal|[eE]mbedded)$|^use_async_with_(?:local|embedded)$`)
	ownPyFromRe  = regexp.MustCompile(`^\s*from\s+(\.*[\w.]*)\s+import\s+(.*)$`)
	ownJSSpecRe  = regexp.MustCompile(`^(?:\.{1,2}/|[@~#]/|src/)`)
)

func localStore(id, w string) bool {
	return (id == "qdrant" || id == "milvus") && localStoreRe.MatchString(w)
}

// ownNames: names a file imports from the repo's own code (a relative import,
// a JS path alias, or a Python package named like one of the file's folders
// that is not a vendor SDK). A class there that shares a vendor SDK's name
// (MemoryClient, OpenAI, ExaSearchResults) is the app's own, not the SDK's.
func ownNames(rel, kind string, lines []string) map[string]bool {
	out := map[string]bool{}
	dirs := map[string]bool{}
	for _, d := range strings.Split(path.Dir(rel), "/") {
		dirs[d] = true
	}
	for i := 0; i < len(lines); i++ {
		switch kind {
		case "py":
			m := ownPyFromRe.FindStringSubmatch(lines[i])
			if m == nil || !(strings.HasPrefix(m[1], ".") || dirs[strings.Split(m[1], ".")[0]] && longestPrefix(pyIndex, m[1], '.') == "") {
				continue
			}
			names := m[2]
			for strings.HasPrefix(strings.TrimSpace(names), "(") && !strings.Contains(names, ")") && i+1 < len(lines) {
				i++
				names += " " + lines[i]
			}
			for _, part := range strings.Split(strings.Trim(strings.TrimSpace(names), "()"), ",") {
				if fs := strings.Fields(strings.Trim(part, "() ")); len(fs) > 0 {
					out[fs[len(fs)-1]] = true
				}
			}
		case "js":
			m := jsImportSpec.FindStringSubmatch(lines[i])
			if m == nil || !ownJSSpecRe.MatchString(m[2]) {
				continue
			}
			for _, part := range strings.Split(strings.NewReplacer("{", ",", "}", ",", "* as ", "", "type ", "").Replace(m[1]), ",") {
				if fs := strings.Fields(part); len(fs) > 0 {
					out[fs[len(fs)-1]] = true
				}
			}
		}
	}
	return out
}

var jsClassRe = hinted(`\bclass\s+([A-Za-z_$][\w$]*)\s+extends\s+([A-Za-z_$][\w$]*)`)

// wrapClasses: classes this file declares as subclasses of a class from an
// outside package that either has the same name (ChatXAI extends
// LCChatXAI, imported as `ChatXAI as LCChatXAI` from '@langchain/xai') or
// comes from a known AI SDK or framework (MongoDBAtlasVectorSearch extends
// LangChain's VectorStore). A pydantic model or the app's own base class is
// not a wrapper. JS / TS only: a Python subclass line (class ChatXAI(Base):)
// already matches the vendor's constructor pattern in its own file.
// ponytail: one-line imports only, like sdkNames; a multi-line import list
// hides the base class and the wrapper is missed.
func wrapClasses(kind string, lines []string) []string {
	if kind != "js" {
		return nil
	}
	type imp struct {
		orig  string
		known bool
	}
	ext := map[string]imp{} // local name -> imported name, from an outside package
	var out []string
	for _, line := range lines {
		if !startsWord(line, "import") {
			// no import: only the class check below
		} else if m := jsImportSpec.FindStringSubmatch(line); m != nil && !ownJSSpecRe.MatchString(m[2]) && !strings.HasPrefix(m[1], "type ") {
			known := npmIndex[npmPkg(m[2])] != ""
			for _, part := range strings.Split(strings.NewReplacer("{", ",", "}", ",", "* as ", "").Replace(m[1]), ",") {
				if fs := strings.Fields(part); len(fs) > 0 && fs[0] != "type" {
					ext[fs[len(fs)-1]] = imp{fs[0], known}
				}
			}
		}
		if m := jsClassRe.FindStringSubmatch(jsClassRe.in(line, "")); m != nil {
			if b, ok := ext[m[2]]; ok && (b.orig == m[1] || b.known) {
				out = append(out, m[1])
			}
		}
	}
	return out
}

// sdkNames maps the identifiers a file binds from vendor SDK imports to their
// provider. Framework packages are skipped (a LangChain prompt class is not a
// vendor), except framework classes that name a vendor (llama_index Replicate);
// so are type-only modules.
// joinJSImports puts a named import written over several lines (prettier's
// "import {\n  A,\n  B,\n} from 'x'") on one line (bench run 9, lightdash).
// So is a lazy load whose call is split over lines (up to 10).
// ponytail: up to 50 lines per import; line numbers are not kept.
// sdkNames, carrierAliases and cloudAliases read a JS file through it.
func joinJSImports(lines []string) []string {
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if !startsWord(l, "import", "const", "let", "var") {
			// none of the three below
		} else if jsOpenImportRe.MatchString(l) {
			for end := i + 50; i+1 < len(lines) && i < end && !strings.Contains(l, "}"); {
				i++
				l += " " + strings.TrimSpace(lines[i])
			}
		} else if jsOpenAssignRe.MatchString(l) && i+1 < len(lines) { // const { createX } =\n require("x") as ...: the formatter's line break (n8n)
			i++
			l += " " + strings.TrimSpace(lines[i])
		} else if jsOpenDynRe.MatchString(l) { // const sdk = await loadPeer(\n "x",\n () => import("x"),\n); (mem0-ts)
			for end := i + 10; i+1 < len(lines) && i < end && !jsDynSpec.MatchString(l) && !strings.HasPrefix(strings.TrimSpace(lines[i]), ")"); {
				i++
				l += " " + strings.TrimSpace(lines[i])
			}
		}
		out = append(out, l)
	}
	return out
}

// aiEvaluateRe: experimental_evaluate imported from "ai" (group 1: its alias).
var aiEvaluateRe = regexp.MustCompile(`^\s*import\s+(?:\w+\s*,\s*)?\{[^}]*\bexperimental_evaluate(?:\s+as\s+([\w$]+))?\s*[,}].*?\bfrom\s*["']ai["']`)

var (
	jsOpenAssignRe = regexp.MustCompile(`^\s*(?:const|let|var)\s+[^=]+=\s*$`)
	jsOpenImportRe = regexp.MustCompile(`^\s*import\s+(?:\w+\s*,\s*)?\{[^}]*$`)
	jsOpenDynRe    = regexp.MustCompile(`^\s*(?:const|let|var)\s+[^=]+=\s*await\s+(?:import|[\w.$]*(?:[lL]oad|[rR]equire|[iI]mport)[\w$]*)\(\s*$`) // await import( / loadPeer( / requireOptional(
	introspectRe   = regexp.MustCompile(`\b(?:signature|getfullargspec|getattr|hasattr|isinstance|issubclass|callable|iscoroutinefunction|wraps|patch(?:\.object)?)\(\s*$`)
	sdkHelperRe    = regexp.MustCompile(`_tool$|Context$|Http[A-Za-z]*Client$`) // tool decorators, call contexts, the SDK's HTTP client helper (DefaultAsyncHttpxClient)
	// sdkValueRe: what the OpenAI / Anthropic SDKs export next to their clients
	// to fill in an argument (openai.NotGiven(), toFile(), zodResponseFormat()).
	// It is used with an Azure or Bedrock client just the same.
	sdkValueRe = regexp.MustCompile(`^(?:Timeout|NotGiven|Omit|Default(?:Async|Aio)?Http\w*Client|file_from_path|fileFromPath|toFile|zod(?:Response(?:s?Function|Format)|TextFormat|Function|OutputFormat)|betaZod\w+|betaTool|betaMemoryTool|jsonSchemaOutputFormat|betaJSONSchemaOutputFormat|transform_?[sS]chema)$`)
)

// pySubmodule resolves a vendor module imported one level down from the
// namespace a line names. The Google Gen AI SDK is imported as
// "from google import genai" and Vertex as "from google.cloud import
// aiplatform": the namespace alone binds no vendor, so look up the pair.
func pySubmodule(ns, name string) string {
	return longestPrefix(pyIndex, ns+"."+name, '.')
}

// awsSageMaker: langchain_aws also ships SageMaker's client (SagemakerEndpoint,
// langchain_aws.llms.sagemaker_endpoint). An import of only those names, or
// of that module, is SageMaker's, not Bedrock's.
func awsSageMaker(id, mod string, names ...string) string {
	if id != "bedrock" {
		return id
	}
	if strings.Contains(mod, "sagemaker") {
		return "sagemaker"
	}
	for _, n := range names {
		if !strings.HasPrefix(strings.ToLower(n), "sagemaker") {
			return id
		}
	}
	if len(names) > 0 {
		return "sagemaker"
	}
	return id
}

// configSegments are the SDK namespaces that hold configuration, type and
// error objects: genai.types.GenerateContentConfig, types.HttpOptions,
// errors.APIError. Building one sends nothing, so it is not a call to the
// vendor. Imports are filtered separately, by dataModule over dataSegments.
var configSegments = map[string]bool{"types": true, "config": true, "errors": true}

// dataSegments are the namespaces that hold an SDK's data classes, on top of
// the configuration names above: qdrant_client.models.FieldCondition,
// weaviate.classes.config.Property. A call through the name a file binds is
// configuration, and a module imported from one of these binds data classes
// rather than a client.
//
// It is a separate set from configSegments on purpose. The chain check in
// configObject() must not learn "models": replicate.models.list() and
// weaviate.schema.get() are requests, and the first step of those chains is
// the data-class name.
var dataSegments = map[string]bool{
	"types": true, "config": true, "errors": true,
	"models": true, "classes": true, "schema": true,
}

// dataModule reports whether a dotted module path is a data namespace: its
// last segment is one of dataSegments, or any segment is "types", so that a
// class imported from below a types namespace (openai.types.chat, or
// anthropic.types.beta) is a data class too, not a client (#44).
func dataModule(mod string) bool {
	for _, seg := range strings.Split(mod, ".") {
		if seg == "types" {
			return true
		}
	}
	if i := strings.LastIndexByte(mod, '.'); i >= 0 {
		mod = mod[i+1:]
	}
	return dataSegments[mod]
}

// configObject reports whether a call builds one of those objects. The
// namespace is either the name the file binds (from google.genai import
// types: types.GenerateContentConfig) or the first step of the chain (from
// google import genai: genai.types.GenerateContentConfig).
func configObject(name, chain string) bool {
	rest := strings.TrimPrefix(strings.TrimPrefix(chain, name), ".")
	segs := strings.Split(rest, ".")
	// The bound-name gate is load-bearing: client.models.list() must stay a
	// request, and "client" is not a data namespace, so it never gets here.
	if dataSegments[name] {
		for _, seg := range segs {
			// A data namespace anywhere below the bound name: classes.config,
			// models.filters. Or a class name: models.FieldCondition,
			// classes.batch.BatchObject. A request function is neither.
			if dataSegments[seg] || (seg != "" && seg[0] >= 'A' && seg[0] <= 'Z') {
				return true
			}
		}
		return false
	}
	return configSegments[segs[0]]
}

// agentSDK: the Claude Agent SDK (pip claude-agent-sdk, npm
// @anthropic-ai/claude-agent-sdk) runs Claude Code as a subprocess. Only
// query() and ClaudeSDKClient send a prompt; tool(), createSdkMcpServer(),
// HookMatcher, ClaudeAgentOptions, getSessionMessages(), forkSession() and
// resolveSettings() build definitions or read local files
// (code.claude.com/docs/en/agent-sdk/typescript, /python; AutoGPT, t3code).
// ponytail: startup() / prewarm() hand back a warm process whose own query()
// sends later; that handle is not followed.
func agentSDK(spec string) bool {
	return spec == "claude_agent_sdk" || strings.HasPrefix(spec, "claude_agent_sdk.") || npmPkg(spec) == "@anthropic-ai/claude-agent-sdk"
}

var agentSDKSend = []string{"query", "ClaudeSDKClient"}

func sdkNames(kind string, lines []string) map[string]string {
	out := map[string]string{}
	// bindNS: a namespace of the Agent SDK binds only its sending members.
	bindNS := func(spec, name, id string) bool {
		if !agentSDK(spec) {
			return false
		}
		for _, f := range agentSDKSend {
			out[name+"."+f] = id
		}
		return true
	}
	bind := func(orig, name, id string) {
		// _create_usage_metadata: an SDK's private helper, not a client (report-50).
		// A tool-definition decorator or a call-context object (beta_async_tool,
		// BetaToolsetCallContext) makes no request (Skyvern, #44). Private is
		// what the SDK calls it, not the app's alias: "TavilyClient as
		// _TavilyClient" is the client (deepagents).
		// An exported constant (HUMAN_PROMPT, CHROMIUM_FULL_VERSION) is a value: a
		// string method on it is no request.
		if identRe.MatchString(name) && !strings.HasPrefix(orig, "_") && !sdkHelperRe.MatchString(orig) && !sdkHelperRe.MatchString(name) && !sdkValueRe.MatchString(orig) && !sdkConstRe.MatchString(orig) && id != "" && kindOf(id) != "framework" {
			out[name] = id
		}
	}
	for _, line := range lines {
		switch kind {
		case "py":
			m := pyImportRe.FindStringSubmatch(pyImportRe.in(line, ""))
			if m == nil {
				continue
			}
			if m[1] != "" { // from mod import a, b as c
				ns := m[1]
				id := longestPrefix(pyIndex, ns, '.')
				if id != "" && (dataModule(ns) || strings.Contains(ns, ".tools") && !strings.HasPrefix(ns, "llama_index.tools.") || strings.Contains(ns, "._")) { // anthropic.tools.computer, anthropic._utils: helpers (#44)
					continue
				}
				_, rest, _ := strings.Cut(line, " import ")
				for _, part := range strings.Split(strings.Trim(strings.TrimSpace(rest), "()"), ",") {
					fs := strings.Fields(part)
					if len(fs) == 0 {
						continue
					}
					cid := awsSageMaker(id, ns, fs[0])
					if cid == "" {
						cid = pySubmodule(ns, fs[0])
					}
					if cid == "" {
						continue
					}
					if kindOf(cid) == "framework" {
						cid = classProvider(fs[0])
					}
					if agentSDK(ns) && !contains(agentSDKSend, fs[0]) {
						continue
					}
					bind(fs[0], fs[len(fs)-1], cid)
				}
				continue
			}
			_, rest, _ := strings.Cut(line, "import ")
			for _, part := range strings.Split(rest, ",") { // import a, b.c as d
				fs := strings.Fields(part)
				if len(fs) == 0 || (len(fs) == 1 && strings.Contains(fs[0], ".")) {
					continue // "import google.cloud" binds "google": not the vendor
				}
				if dataModule(fs[0]) { // import qdrant_client.models as qm: data classes
					continue
				}
				if bindNS(fs[0], fs[len(fs)-1], longestPrefix(pyIndex, fs[0], '.')) {
					continue
				}
				bind(fs[0][strings.LastIndexByte(fs[0], '.')+1:], fs[len(fs)-1], longestPrefix(pyIndex, fs[0], '.'))
			}
		case "js":
			var m []string
			if startsWord(line, "import") {
				m = jsImportSpec.FindStringSubmatch(line)
			} else if !mayLoad(line) {
				continue
			}
			if m == nil {
				m = jsRequireSpec.FindStringSubmatch(line)
			}
			if m == nil { // lazy load: const sdk = await import("x") or await loadPeer("x", () => import("x")) (bench S1)
				m = jsDynSpec.FindStringSubmatch(line)
			}
			if m == nil {
				if mm := jsDynMemberSpec.FindStringSubmatch(line); mm != nil {
					if id := npmIndex[npmPkg(mm[2])]; id != "" && kindOf(id) != "framework" && !bindNS(mm[2], "this."+mm[1], id) {
						out["this."+mm[1]] = id
					}
				} else if ml := jsLoadSpec.FindStringSubmatch(line); ml != nil {
					// Only a class or a factory (GoogleGenAI, createX): a loader of
					// settings or secrets binds nothing.
					for _, part := range strings.Split(ml[1], ",") {
						fs := strings.Fields(strings.ReplaceAll(part, ":", " as "))
						if len(fs) > 0 && (fs[0][0] >= 'A' && fs[0][0] <= 'Z' || strings.HasPrefix(fs[0], "create")) && !agentSDK(ml[2]) {
							bind(fs[0], fs[len(fs)-1], npmIndex[npmPkg(ml[2])])
						}
					}
				}
				continue
			}
			if strings.HasPrefix(m[1], "type ") {
				continue
			}
			id := npmIndex[npmPkg(m[2])]
			// Before the brace: a default, namespace or require import, named by
			// the app alone (const _Groq = require("groq-sdk")); inside: the SDK's names.
			own, named, _ := strings.Cut(m[1], "{")
			for k, group := range []string{own, named} {
				for _, part := range strings.Split(strings.NewReplacer("}", ",", "* as ", "").Replace(group), ",") {
					fs := strings.Fields(strings.ReplaceAll(part, ":", " as ")) // require destructuring a: b
					if len(fs) == 0 || fs[0] == "type" {
						continue
					}
					if npmPkg(m[2]) == "ai" && (fs[0] == "gateway" || fs[0] == "createGateway") {
						bind(fs[0], fs[len(fs)-1], "vercel-ai-gateway") // the AI SDK's own gateway provider
						continue
					}
					// LlamaIndex.TS: the factories and the embedding class of @llamaindex/openai
					// (its OpenAI class is a carrier: the constructor rule places it).
					if npmPkg(m[2]) == "@llamaindex/openai" && (fs[0] == "openai" || fs[0] == "openaiResponses" || fs[0] == "OpenAIEmbedding") {
						bind(fs[0], fs[len(fs)-1], "openai")
						continue
					}
					orig := fs[0]
					if k == 0 {
						orig = ""
					}
					if k == 0 && identRe.MatchString(fs[len(fs)-1]) && bindNS(m[2], fs[len(fs)-1], id) || agentSDK(m[2]) && !contains(agentSDKSend, orig) {
						continue
					}
					bind(orig, fs[len(fs)-1], id)
				}
			}
		case "go":
			m := goImportSpec.FindStringSubmatch(goImportSpec.in(line, ""))
			if m == nil || !strings.Contains(m[2], ".") {
				continue
			}
			id := goVendor(m[2])
			name := m[1]
			if name == "" {
				segs := strings.Split(m[2], "/")
				name = segs[len(segs)-1]
				if strings.HasPrefix(name, "v") && len(segs) > 1 && strings.Trim(name[1:], "0123456789") == "" {
					name = segs[len(segs)-2]
				}
				name = strings.TrimPrefix(name, "go-")
				for _, suf := range []string{"-go", "-golang", "-sdk", "-go"} { // anthropic-sdk-go, serpapi-golang, assemblyai-go-sdk
					name = strings.TrimSuffix(name, suf)
				}
			}
			if name == "option" || name == "param" || name == "shared" || name == "packages" {
				continue
			}
			bind(name, name, id)
		}
	}
	return out
}

// carrierAliases: OpenAI / Anthropic client classes imported under another
// name ("from openai import OpenAI as _VertexOpenAI", import { OpenAI as
// LLMClient }). The alias is the same carrier, so its base URL decides the
// vendor (carrierCtorRe path), not the SDK it came from. Only an alias that
// sdkNames bound to a vendor SDK counts, or a class of swarm_models.
func carrierAliases(kind string, lines []string, sdk map[string]string) (map[string]string, *regexp.Regexp) {
	if kind != "py" && kind != "js" {
		return nil, nil
	}
	as := map[string]string{}
	var alt []string
	for _, l := range lines {
		if !strings.Contains(l, " as ") || !strings.Contains(l, "import") {
			continue
		}
		for _, m := range importAsRe.FindAllStringSubmatch(l, -1) {
			if c := carrierCtorRe.FindStringSubmatch(m[1] + "("); c != nil && c[0] == m[1]+"(" && m[1] != m[2] && sdk[m[2]] != "" && as[m[2]] == "" {
				as[m[2]] = m[1]
				alt = append(alt, regexp.QuoteMeta(m[2]))
			}
		}
	}
	if kind == "py" {
		for name, class := range swarmsClients(lines) {
			if as[name] == "" {
				as[name] = class
				alt = append(alt, regexp.QuoteMeta(name))
			}
		}
	}
	if len(alt) == 0 {
		return nil, nil
	}
	sort.Strings(alt)
	return as, regexp.MustCompile(`\b(?:new\s+)?(` + strings.Join(alt, "|") + `)\(`)
}

var importAsRe = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)`)

// npmPkg: the package name of an import specifier. A Deno npm: specifier
// (Supabase Edge Functions: "npm:@ai-sdk/groq@1", "npm:openai@4/resources")
// loses its prefix and version (#27). jsr: specifiers are left alone.
func npmPkg(spec string) string {
	spec, deno := strings.CutPrefix(spec, "npm:")
	parts := strings.Split(spec, "/")
	name := parts[0]
	if strings.HasPrefix(spec, "@") && len(parts) > 1 {
		name += "/" + parts[1]
	}
	if at := strings.LastIndexByte(name, '@'); deno && at > 0 {
		name = name[:at]
	}
	return name
}
