package scanner

import (
	"regexp"
	"strings"
)

// redirectedSDK: constructors that point a vendor SDK at another vendor
// (AzureOpenAI, AnthropicBedrock, AnthropicVertex, genai vertexai=True).
func redirectedSDK(m string) string {
	switch {
	case strings.Contains(m, "AzureOpenAI"), strings.Contains(m, "AzureChatOpenAI"), strings.Contains(m, "BedrockOpenAI"):
		return "openai"
	case strings.Contains(m, "AnthropicBedrock"), strings.Contains(m, "AnthropicVertex"), strings.HasPrefix(m, "Anthropic::"):
		return "anthropic"
	case strings.Contains(m, "DefaultAzureConfig"):
		return "openai"
	case strings.HasPrefix(m, "vertexai"), strings.HasPrefix(m, "VertexAIConfig"):
		return "google-gemini"
	}
	return ""
}

var (
	toolsOnlyRe = regexp.MustCompile(`^\s*\.tools\.`)
	// keyArgRe: an API key / credentials argument, or JS shorthand { apiKey }
	// (group 1).
	keyArgRe = regexp.MustCompile(`(?i)["']?\b(?:api_?key|secret_?access_?key|access_?key_?id|auth_?token|access_?token|credentials)["']?\s*[:=]\s*|[{,]\s*(apiKey|credentials)\s*[,}]`)
	envRefRe = regexp.MustCompile(`process\.env|import\.meta\.env|\benv\.|\benv\[|\bENV\[|\bENV\.fetch\b|os\.environ|getenv|Getenv|\bsettings\.`)
	lastIdRe = regexp.MustCompile(`([A-Za-z_$][\w$]*)\W*$`)
)

// keyPassedIn: the client's API key comes in at run time (a parameter, a
// stored record) rather than from the server's env, a literal or the SDK's
// default credential chain (envLines: the file's lines that read the
// environment). With a per-customer LLM key store in the repo, such a client is the customer's own provider (bring your own key).
// ponytail: one-file data flow; a key read from env in another file and
// passed down counts as passed in.
func keyPassedIn(w string, envLines []string) bool {
	m := keyArgRe.FindStringSubmatchIndex(w)
	if m == nil {
		return false // SDK default: the server's env / credential chain
	}
	v := argValue(w[m[1]:])
	if m[2] >= 0 {
		v = w[m[2]:m[3]] // shorthand: the variable is the key
	}
	if v == "" || nullishRe.MatchString(v) || strings.ContainsAny(v[:1], "\"'`") || envRefRe.MatchString(v) {
		return false
	}
	id := lastIdRe.FindStringSubmatch(v)
	if id == nil {
		return false
	}
	assign := regexp.MustCompile(`\b` + regexp.QuoteMeta(id[1]) + `\s*(?::[^=]|=[^=>])`)
	for _, l := range envLines {
		if assign.MatchString(l) {
			return false // const apiKey = process.env.X in this file
		}
	}
	return true
}

// baseURL reads the base URL argument in a constructor's argument text. set:
// one is given (not None/null). host "": it is not a literal (config / env).
// optional: the setting may be absent (os.environ.get, process.env.X,
// x && { baseURL: x }, ?? undefined), so the SDK's own host is the default.
func baseURL(w string) (host, port string, set, optional bool) {
	if m := bedrockArgRe.FindStringSubmatch(w); m != nil { // OpenAI(provider=bedrock(...)); a Bedrock API key works nowhere else
		if m[1] == "azure" || m[1] == "vertex" {
			return m[1], "", true, false
		}
		return "bedrock", "", true, false
	}
	if azureTypeRe.MatchString(w) { // ruby-openai: OpenAI::Client.new(api_type: :azure)
		return "azure", "", true, false
	}
	if lcAzureRe.MatchString(w) { // LangChain JS: new ChatOpenAI({ azureOpenAIApiKey, ... })
		return "azure", "", true, false
	}
	loc := baseArgRe.FindStringIndex(w)
	if loc == nil {
		// { apiKey, baseURL, fetch }: a variable. In a conditional spread,
		// ...(baseURL ? { baseURL } : {}), it may be unset (bench run 9 X11).
		if m := shortBaseRe.FindStringIndex(w); m != nil {
			return "", "", true, spreadIfRe.MatchString(w[:m[0]+1])
		}
		return "", "", false, false
	}
	v := argValue(w[loc[1]:])
	if v == "" || nullishRe.MatchString(v) {
		return "", "", false, false
	}
	// A templated label (`https://bedrock-mantle.${region}.api.aws`) reads as "*";
	// a fully templated host is from config.
	if m := hostPortRe.FindStringSubmatch(tmplHostRe.ReplaceAllString(v, "x0tmpl")); m != nil {
		if h := strings.ReplaceAll(strings.ToLower(m[1]), "x0tmpl", "*"); strings.Trim(h, "*.") != "" {
			// A shared host whose path names the vendor keeps the path for
			// hostTarget (opencode.ai/inference/go/..., #43).
			if u := urlRe.FindStringSubmatch(v); u != nil && strings.EqualFold(u[2], h) && pathVendor(h+u[3]) != "" {
				h += u[3]
			}
			return h, m[2], true, false
		}
	}
	// Azure's URL shapes (deployments, and the v1 API at /openai/v1), or an
	// AZURE_OPENAI_* setting: Azure OpenAI with the host from config (QA-1219
	// M4). An OLLAMA_* setting is a self-hosted Ollama server (L10).
	if strings.Contains(v, "/openai/deployments") || strings.Contains(v, "/openai/v1") || azureVarRe.MatchString(v) {
		return "azure", "", true, false
	}
	if ollamaVarRe.MatchString(v) {
		return "ollama", "", true, false
	}
	if bedrockVarRe.MatchString(v) {
		return "bedrock", "", true, false
	}
	return "", "", true, optionalRe.MatchString(v) || spreadIfRe.MatchString(w[:loc[0]])
}

var (
	// optionalRe: a base-URL value that may be unset. os.environ["X"] and a
	// plain variable are not: the vendor stays "not determined".
	shortBaseRe = regexp.MustCompile(`[{,]\s*base(?:URL|Url)\s*[,}]`)
	optionalRe  = regexp.MustCompile(`^(?:(?:process\.env|import\.meta\.env)\.\w+|process\.env\[[^\]]+\]|(?:os\.environ\.get|os\.getenv|getenv|os\.Getenv)\([^,()]*\))\s*$|(?:\?\?|\|\|)\s*(?:undefined|null)\s*$|\bor\s+None\s*$`)
	spreadIfRe  = regexp.MustCompile(`(?:&&|\?)\s*\{\s*$`)
	azureVarRe  = regexp.MustCompile(`(?i)\bazure_openai_\w`)
	// azureDeployPathRe: the deployment path, also without the /openai prefix
	// when the configured URL carries it but with Azure's ?api-version= query
	// (NextChat: `deployments/${deployName}/chat/completions?api-version=`, #32).
	azureDeployPathRe = hinted("[\"'/]openai/deployments/[^/\"'\\s]+/(?:chat/)?completions\\b|[\"'`/]deployments/[^/\"'\\s]+/(?:chat/)?completions\\?api-version=")
	azureHintRe       = regexp.MustCompile(`(?i)\bname["']?\s*:\s*["']azure|["']api-key["']\s*:`)
	ollamaVarRe       = regexp.MustCompile(`(?i)\bollama_\w`)
	bedrockVarRe      = regexp.MustCompile(`(?i)\b(?:aws_)?bedrock_?(?:\w+_)?(?:base_?|mantle_?|runtime_?)*(?:url|endpoint)\b`)
	// bedrockArgRe: the OpenAI SDK's own provider for another cloud (group 1), or
	// a Bedrock API key.
	bedrockArgRe = regexp.MustCompile(`\bprovider["']?\s*[:=]\s*(?:OpenAI::Providers\.)?(bedrock|azure|vertex)\w*\(|\bAWS_BEARER_TOKEN_BEDROCK\b`)
	// constBaseRe: a base URL given as a plain name (group 1).
	constBaseRe = regexp.MustCompile(`(?i)\bbase_?url\b["']?\s*[:=]\s*([a-z_$][\w$]*)\s*(?:[,)}\n]|$)`)
	// sdkBaseRe: a config file or env template sets the base URL the OpenAI
	// (group 1) or Anthropic (group 2) SDK reads by itself, to a literal host
	// (3, port 4). A commented line sets nothing. ponytail: one line; a Kubernetes
	// name / value pair over two lines is not read.
	sdkBaseRe = hinted(`^\s*(?:-\s+|export\s+|ENV\s+)?["']?(?:(OPENAI_(?:API_)?BASE(?:_URL)?)|(ANTHROPIC_BASE_URL))["']?\s*[:=]\s*["']?(?:\$\{\w+:-)?https?://([^/\s"':}]+)(?::(\d+))?`)
	// ownBaseVarRe: a base-URL value read from the carrier vendor's own override
	// setting (config.OPENAI_BASE_URL, settings.ANTHROPIC_API_BASE,
	// options?.openaiBaseUrl), by carrier: false = OpenAI, true = Anthropic.
	// ponytail: a name match; a deployment that points OPENAI_BASE_URL elsewhere is still read as OpenAI, as with
	// process.env.OPENAI_BASE_URL (optionalRe).
	ownBaseVarRe = map[bool]*regexp.Regexp{
		false: regexp.MustCompile(`(?i)\bbase_?url\b["']?\s*[:=]\s*[\w.?\[\]"']*\bOPENAI_?(?:API_?)?BASE(?:_?URL)?\b`),
		true:  regexp.MustCompile(`(?i)\bbase_?url\b["']?\s*[:=]\s*[\w.?\[\]"']*\bANTHROPIC_?(?:API_?)?BASE(?:_?URL)?\b`),
	}
)

// constBase: the base URL argument in w is a name that this file sets once, to
// a URL literal: that URL as an argument, else "".
func constBase(w string, lines []string) string {
	m := constBaseRe.FindStringSubmatch(w)
	if m == nil {
		return ""
	}
	set := regexp.MustCompile(`^\s*(?:export\s+)?(?:(?:const|let|var)\s+)?` + regexp.QuoteMeta(m[1]) + "\\s*(?::\\s*\\w+\\s*)?=\\s*([\"'`]https?://.*)$")
	found := ""
	for _, l := range lines {
		if !strings.Contains(l, m[1]) || !strings.Contains(l, "://") {
			continue
		}
		if v := set.FindStringSubmatch(l); v != nil {
			if found != "" {
				return "" // set twice: which one is not known
			}
			found = "base_url=" + v[1]
		}
	}
	return found
}

// argValue returns one argument expression: up to the first ',' ')' '}' or
// newline outside brackets and quotes.
func argValue(s string) string {
	depth, q := 0, byte(0)
	for i := 0; i < len(s) && i < 300; i++ {
		c := s[i]
		switch {
		case q != 0:
			if c == '\\' {
				i++
			} else if c == q {
				q = 0
			}
		case c == '"' || c == '\'' || c == '`':
			q = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case (c == ')' || c == ']' || c == '}') && depth > 0:
			depth--
		case depth == 0 && c == '\n' && contLineRe.MatchString(s[i+1:]):
			// black / prettier split an "or" / "??" default chain over lines:
			// base_url=cfg.url\n or os.getenv("X")\n or "https://..." (mem0)
		case depth == 0 && (c == ',' || c == ')' || c == '}' || c == '\n'):
			return strings.TrimSpace(s[:i])
		}
	}
	return strings.TrimSpace(s[:min(len(s), 300)])
}

// vendorPageRe: a URL path that is a web page (catalog, download, blog,
// pricing, installer), never an API call. ponytail: a short list.
var vendorPageRe = regexp.MustCompile(`(?i)^/(?:library|download|blog|pricing|install\.sh)(?:[/?#]|$)`)

// ternaryArmRe: the text before a value is only a ternary arm marker.
var ternaryArmRe = regexp.MustCompile(`^[?:]$`)

// contLineRe: a line that continues the expression above it.
var contLineRe = regexp.MustCompile(`^\s*(?:or\b|\|\||\?\?)`)

var (
	// javaClientRe: Java / Kotlin SDK clients built with a builder. Group 1:
	// the official OpenAI / Anthropic Java SDKs; group 2: a LangChain4j model
	// class (OpenAiChatModel, VertexAiGeminiChatModel, BedrockChatModel);
	// group 3: a LangChain4j embedding store or web search engine (#62).
	javaClientRe     = hinted(`\b(?:(OpenAI|Anthropic)OkHttpClient(?:Async)?\.(?:builder|fromEnv)|([A-Z]\w*?)(?:Streaming)?(?:Chat|Embedding|Language|Image|Scoring|Moderation)Model\.builder|([A-Z]\w*?)(?:EmbeddingStore|WebSearchEngine)\.builder)\(`)
	lc4jImportRe     = regexp.MustCompile(`^\s*import\s+dev\.langchain4j\.`)
	springAIImportRe = regexp.MustCompile(`^\s*import\s+org\.springframework\.ai\.`)
	baseURLCallRe    = regexp.MustCompile(`\.baseUrl\(`)
	apiKeyCallRe     = regexp.MustCompile(`\.apiKey\(`)
	lc4jVendorName   = map[string]string{"VertexAiGemini": "google-vertex", "GoogleAiGemini": "google-gemini", "VoyageAi": "voyage", "ZhipuAi": "zhipu", "Qwen": "dashscope", "QianFan": "baidu-qianfan", "GitHubModels": "github-models", "WorkersAi": "cloudflare-ai", "Watsonx": "ibm-watsonx"}
	// lc4jStoreName: only stores and search engines that are always a hosted
	// service. Qdrant, Milvus, Chroma and the like can run on your own host and
	// count through their cloud host names instead.
	lc4jStoreName = map[string]string{"Pinecone": "pinecone", "AzureAiSearch": "azure-search", "Tavily": "tavily", "SearchApi": "searchapi"}
)

// lc4jVendor: the vendor of a LangChain4j model class, without its ChatModel ending ("" = not known).
func lc4jVendor(class string) string {
	if id := lc4jVendorName[class]; id != "" {
		return id
	}
	if strings.HasPrefix(class, "Bedrock") {
		return "bedrock" // BedrockAnthropicMessageChatModel
	}
	return classVendor(class)
}

// builderChain: the text of a builder from line i up to its .build().
func builderChain(lines []string, i int) string {
	var chain strings.Builder
	for j := i; j < len(lines) && j < i+30; j++ {
		chain.WriteString(lines[j] + "\n")
		if strings.Contains(lines[j], ".build()") || strings.HasSuffix(strings.TrimSpace(lines[j]), ";") {
			break
		}
	}
	return chain.String()
}

// javaClient is the vendor-call for a Java SDK client builder. A .baseUrl(...)
// in the builder chain (up to .build()) redirects it like any SDK base URL. An
// OpenAI / Anthropic client in a file that also holds another AI vendor's host
// is that vendor's compatible client (camunda's Mistral factory builds an
// OpenAIOkHttpClient for api.mistral.ai), which the host rule already lists.
// ponytail: one-file view; a builder handed to a helper that sets the base URL
// in another file keeps the SDK's vendor.
func javaClient(f func(kind, prov, match string) Finding, m []string, lines []string, i int) (Finding, bool) {
	id := strings.ToLower(m[1])
	if m[2] != "" || m[3] != "" {
		lc4j, spring := false, false
		for _, l := range lines {
			lc4j = lc4j || lc4jImportRe.MatchString(l)
			spring = spring || springAIImportRe.MatchString(l)
		}
		if !lc4j && !spring {
			return Finding{}, false
		}
		if m[3] != "" {
			id = lc4jStoreName[m[3]]
		} else {
			id = lc4jVendor(m[2])
		}
		if id == "" {
			return Finding{}, false
		}
		// Spring AI's builders carry the same class names
		// (VertexAiGeminiChatModel.builder(), Chat2DB). Its OpenAI and Anthropic
		// models take the base URL on another builder (OpenAiApi.builder()
		// .baseUrl(...)), so this one does not say where the data goes: those two
		// are left to the endpoint rules.
		if !lc4j && (m[3] != "" || id == "openai" || id == "anthropic") {
			return Finding{}, false
		}
	}
	v := f("vendor-call", id, strings.TrimSuffix(m[0], "("))
	chain := builderChain(lines, i)
	if b := javaBackendRe.FindStringSubmatch(chain); b != nil && id == "anthropic" {
		v.Provider, v.carrier = map[string]string{"Bedrock": "bedrock", "Vertex": "google-vertex"}[b[1]], id
		v.Match += " with a " + b[0]
		return v, true
	}
	if loc := baseURLCallRe.FindStringIndex(chain); loc != nil {
		w := "baseUrl=" + chain[loc[1]:]
		// A class that speaks one maker's own API keeps the maker when its key goes
		// along (sdkRedirect). OpenAI's and Anthropic's API is what others copy:
		// ruoyi-ai calls MiniMax with an AnthropicChatModel.
		if k := apiKeyCallRe.FindStringIndex(chain); k != nil && id != "openai" && id != "anthropic" {
			w += "\napiKey=" + chain[k[1]:]
		}
		sdkRedirect(&v, w)
		return v, true
	}
	if id == "openai" || id == "anthropic" {
		for _, l := range lines {
			for _, h := range hostPortRe.FindAllStringSubmatch(l, -1) {
				if t := hostTarget(strings.ToLower(h[1]), h[2]); t != id && byID[t] != nil && byID[t].Kind == "llm" {
					return Finding{}, false
				}
			}
		}
	}
	return v, true
}

// goCloudOptRe / goCloud: openai-go's option packages for another cloud.
var (
	goCloudOptRe = regexp.MustCompile(`\b(\w+)\.With[A-Z]\w*\(`)
	goCloud      = map[string]bool{"bedrock": true, "azure-openai": true, "google-vertex": true}
	// goHelperRe: openai-go / anthropic-sdk-go functions that build a request value.
	goOpenAIBedrockRe = regexp.MustCompile(`"github\.com/openai/openai-go(?:/v\d+)?/bedrock"`)
	goHelperRe        = regexp.MustCompile(`^(?:(?:Chat|Embedding|Image|Speech|Audio|Moderation|Responses)?Model|String|Int|Float|Bool|Time|F|Ptr|Opt|Raw|File|Null|(?:User|System|Assistant|Developer|Tool)Message\w*|\w+ContentPart\w*|New\w*(?:Message|Block|Param|Content|Part|Union|Source)\w*)$`)
	// clientArgRe: Pydantic AI's AnthropicModel(..., provider=p), AnthropicProvider(anthropic_client=c).
	// Group 1: the provider is a name.
	clientArgRe = regexp.MustCompile(`\b(?:openai|anthropic)_client\s*=|\bprovider\s*=\s*(?:[A-Z]\w*Provider\(|([A-Za-z_]\w*)\s*[,)\n])`)
	// javaBackendRe: the Anthropic Java SDK's backend for another cloud (group 1).
	javaBackendRe = regexp.MustCompile(`\b(Bedrock|Vertex)\w*Backend\b`)
)

// handedClient: a Pydantic AI model or provider built around a client or
// provider class that this file names. gateway_provider('openai') is not one.
func handedClient(w string, lines []string) bool {
	m := clientArgRe.FindStringSubmatch(w)
	if m == nil || m[1] == "" {
		return m != nil
	}
	set := regexp.MustCompile(`\b` + regexp.QuoteMeta(m[1]) + `\s*=\s*[A-Z]\w*Provider\(`)
	for _, l := range lines {
		if set.MatchString(l) {
			return true
		}
	}
	return false
}

// carrierCall is the vendor-call finding for an OpenAI / Anthropic client.
func carrierCall(f func(kind, prov, match string) Finding, name, host, port string, set bool) Finding {
	sdk := "openai"
	if strings.Contains(name, "Anthropic") {
		sdk = "anthropic"
	}
	v := f("vendor-call", sdk, name+"()")
	switch {
	case !set:
	case host == "":
		v.Provider, v.Match = configEndpoint, name+"() base URL set by configuration"
	case host == "azure":
		v.Provider, v.Match = "azure-openai", name+"() base URL .../openai/... (Azure)"
	case host == "ollama":
		v.Provider, v.Match = "ollama", name+"() base URL from an OLLAMA_* setting"
	case host == "vertex":
		v.Provider, v.Match = "google-vertex", name+"() set up for Google Vertex AI"
	case host == "bedrock":
		v.Provider, v.Match = "bedrock", name+"() set up for Amazon Bedrock"
	default:
		v.Provider, v.Match = hostTarget(host, port), name+"() base URL "+host
	}
	if v.Provider != sdk {
		v.carrier = sdk
	}
	if !set || host == "" {
		v.defEP = sdk
	}
	return v
}

// sdkRedirect: any other vendor SDK client built with a base URL
// (createMistral({ baseURL }), NVIDIAEmbeddings(base_url=self.base_url),
// new GoogleGenAI({ httpOptions: { baseUrl: host } })) sends to that address,
// like an OpenAI / Anthropic carrier: a known host is that vendor, a local
// host is local, a value from config is "not determined" (report-50: SDKs
// pointed at Vertex, LM Studio, a local LiteRT server, a maker's gateway).
// An optional setting (process.env.X, ?? undefined) keeps the SDK's vendor.
func sdkRedirect(v *Finding, w string) {
	host, port, set, optional := baseURL(w)
	if !set || optional {
		return
	}
	id, what := configEndpoint, "set by configuration"
	switch host {
	case "":
		if cloudSigned[v.Provider] || kindOf(v.Provider) == "self-hosted" { // an Ollama / vLLM client from config: still that server (#60)
			return // createAzure / createAmazonBedrock / createVertex({ baseURL: config }): the customer's own cloud endpoint, still that cloud (bench v0.3.0 V2, v0.4.2 R1)
		}
		// The vendor's own key goes along (apiKey: config.key), so a base URL
		// from config overrides the vendor's address (a proxy, a region): the
		// vendor stays (v0.4.2 R1: n8n's Gemini credential host defaults to
		// generativelanguage.googleapis.com). A dummy key ('', 'no-key') or none,
		// or a URL built in place (`${origin}/gateway/...`), points elsewhere (W1).
		// ponytail: the key is not traced; another service's key under apiKey
		// keeps the SDK's vendor.
		if vendorKey(w) && !builtURLRe.MatchString(w) {
			return
		}
	case "azure": // the Azure URL shape names Azure only for an OpenAI SDK; a gateway path elsewhere (/gateway/openai/v1)
		if v.Provider == "openai" || v.Provider == "azure-openai" {
			id, what = "azure-openai", ".../openai/... (Azure)"
		}
	case "ollama":
		id, what = "ollama", "from an OLLAMA_* setting"
	case "bedrock":
		id, what = "bedrock", "from a Bedrock setting"
	case "vertex":
		id, what = "google-vertex", "from its provider argument"
	default:
		id, what = hostTarget(host, port), host
	}
	if id != v.Provider {
		v.carrier, v.Provider, v.Match = v.Provider, id, v.Match+" base URL "+what
	}
}

var (
	// cloudSigned: SDKs that sign requests for one cloud (Azure key, AWS SigV4,
	// Google auth), so any base URL from config is still that cloud.
	cloudSigned = map[string]bool{"azure-openai": true, "bedrock": true, "google-vertex": true, "ibm-watsonx": true}
	// builtURLRe: a base URL built in place from a template or f-string.
	builtURLRe = regexp.MustCompile("(?i)\\bbase_?url\\b[\"']?\\s*[:=]\\s*(?:`|f[\"'])")
)

// vendorKey: the client gets a key that is not a literal (”, 'no-key') or null.
// placeholderKeyRe: a key or Authorization argument whose value is a literal
// placeholder ('Token YOUR_API_KEY_FROM_FRONTEND', apiKey: 'unused',
// apiKey: 'd', "sk-...", "<your key>"). A request or client built with one
// is a stub, a mention at most (big-AGI, windmill, lightdash; #45).
// ponytail: a word list; a placeholder spelled another way still counts.
var placeholderKeyRe = regexp.MustCompile("(?i)[\"']?\\b(?:authorization|x-api-key|api[_-]?key|apikey|auth[_-]?token|access[_-]?token|token)\\b[\"']?\\s*(?:=>|[:=])\\s*[\"'`]" +
	"(?:(?:bearer|token|basic)\\s+)?(?:your[\\w-]*|<[^>\"'`]*>|unused|dummy[\\w-]*|placeholder[\\w-]*|x{3,}|\\*{3,}|\\.{3}|not[_-]?needed|no[_-]?key[\\w-]*|d|sk-(?:\\.{3}|x+|[\\w-]*(?:dummy|placeholder|no-key|not-needed)[\\w-]*))[\"'`]")

func placeholderKey(w string) bool { return placeholderKeyRe.MatchString(w) }

func vendorKey(w string) bool {
	m := keyArgRe.FindStringSubmatchIndex(w)
	if m == nil {
		return false
	}
	if m[2] >= 0 {
		return true // { apiKey } shorthand
	}
	v := argValue(w[m[1]:])
	return v != "" && !nullishRe.MatchString(v) && !strings.ContainsAny(v[:1], "\"'`")
}

// configEndpoint: a client whose base URL is a variable, env var or setting.
// The id is not a host name (bench N2: "endpoint:config" read as a host
// called "config"); v0.1.5 baselines used that id (see Diff).
const configEndpoint = "endpoint:(configured)"

// hostTarget maps a base-URL host to a vendor: the host table, then local or
// private hosts, else an unlisted endpoint.
func hostTarget(host, port string) string {
	if id := pathVendor(host); id != "" { // host + path from baseURL
		return id
	}
	if id, _ := matchHost(strings.ReplaceAll(host, "*", "x0tmpl")); id != "" {
		return id
	}
	private := host == "localhost" || host == "0.0.0.0" || host == "host.docker.internal" || !strings.Contains(host, ".") ||
		strings.HasPrefix(host, "127.") || strings.HasPrefix(host, "10.") || strings.HasPrefix(host, "192.168.") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".svc") || strings.HasSuffix(host, ".cluster.local")
	switch {
	case private && (port == "11434" || strings.Contains(host, "ollama")):
		return "ollama"
	case private:
		return "local"
	}
	return "endpoint:" + host
}
