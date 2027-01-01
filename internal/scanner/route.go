package scanner

import (
	"regexp"
	"strings"
)

// Where a client really sends, when the class name alone says otherwise: an
// SDK of one vendor switched to another cloud or address (v0.5.19, after the
// "OpenAI models on Bedrock" report). Each rule here moves a client only on a
// literal in the repo; a setting made on the server is not visible.

// claudeCode is the defEP of a Claude Agent SDK run: CLAUDE_CODE_USE_BEDROCK /
// CLAUDE_CODE_USE_VERTEX or ANTHROPIC_BASE_URL says where it goes.
const claudeCode = "claude-code"

var (
	// cloudSwitchRe: a setting that moves an SDK to a cloud, switched on.
	// CLAUDE_CODE_USE_FOUNDRY is left out: Anthropic runs those models itself.
	cloudSwitchRe = hinted(`\b(CLAUDE_CODE_USE_BEDROCK|CLAUDE_CODE_USE_VERTEX|GOOGLE_GENAI_USE_VERTEXAI)\b["'\])]*\s*[,:=]?[ =]*["']?(?:1|true|True|TRUE)\b`)
	cloudSwitch   = map[string][2]string{
		"CLAUDE_CODE_USE_BEDROCK":   {claudeCode, "bedrock"},
		"CLAUDE_CODE_USE_VERTEX":    {claudeCode, "google-vertex"},
		"GOOGLE_GENAI_USE_VERTEXAI": {"google-gemini", "google-vertex"},
	}
	// compareRe: the setting is tested, not set (x.CLAUDE_CODE_USE_BEDROCK === "1").
	compareRe = regexp.MustCompile(`["'\])]*\s*(?:[=!]==?|\bis\b|\bin\b)`)
	condRe    = regexp.MustCompile(`^\s*(?:\}\s*)?(?:if|elif|else|case|when|switch|match|try|except|catch)\b`)
	// k8sEnvRe: a Kubernetes env entry, its value on the next line.
	k8sNameRe  = regexp.MustCompile(`^\s*-?\s*(?:name|key):\s*["']?([A-Z][A-Z0-9_]+)["']?\s*$`)
	k8sValueRe = regexp.MustCompile(`^\s*value:\s*(\S.*)$`)

	cloudClassRe = regexp.MustCompile(`^(?:Async)?(?:\w*(Bedrock)\w*|\w*(Azure)\w*|\w*(Vertex|GoogleCloud|GCP)\w*|(Sagemaker|SageMaker)\w*|(Oci|OCI)\w*)$`)
	// multiCloudSDK: makers whose own SDK ships client classes for the clouds
	// (cohere.BedrockClientV2, MistralAzure, AI21VertexClient).
	multiCloudSDK = map[string]bool{"cohere": true, "mistral": true, "ai21": true}
	// goGenaiHelperRe: google.golang.org/genai functions that build a value.
	goGenaiHelperRe = regexp.MustCompile(`^(?:Text|Ptr|New(?:Content|Part|ModelContent|UserContent)\w*)$`)
	openaiAzureRe   = regexp.MustCompile(`\bopenai\.api_type\s*=\s*["']azure`)
	azureTypeRe     = regexp.MustCompile(`\bapi_type["']?\s*(?:=>|[:=])\s*(?::azure\b|["']azure)`)
	heliconeRe      = regexp.MustCompile(`https?://(oai|anthropic)\.(?:helicone\.ai|hconeai\.com)`)
	spreadArgRe     = regexp.MustCompile(`(?:\*\*|\.\.\.)\s*([A-Za-z_$][\w$]*)\s*[,)}]|^\(\s*([A-Za-z_$][\w$]*)\s*\)`)
	goBaseOptRe     = regexp.MustCompile(`\boption\.WithBaseURL\(`)
	goAssignRe      = regexp.MustCompile(`^\s*(?:var\s+)?(\w+)\s*(?::=|=)\s*$`)
	liteProviderRe  = regexp.MustCompile(`\bcustom_llm_provider\s*=\s*["'](\w+)["']`)
	gatewayModelRe  = regexp.MustCompile("\\bmodel\\s*:\\s*[\"'`][a-z][\\w-]*/[\\w.:-]+[\"'`]")
	springBaseRe    = regexp.MustCompile(`^spring\.ai\.(openai|anthropic)\.(?:chat\.)?base-?url$`)
	clientNameRe    = regexp.MustCompile(`Client|^Mistral`)
	cloudClientRe   = regexp.MustCompile(`\b(?:New|Async)?\w*(?:Bedrock|Azure|Vertex|Sagemaker|Oci)Client\w*\(|\bMistral(?:Azure|GoogleCloud|GCP)\(`)
	rsAzureRe       = regexp.MustCompile(`\bAzureConfig\s*::`)
)

// cloudClass: the cloud a client class is named for, or "".
func cloudClass(name string) string {
	m := cloudClassRe.FindStringSubmatch(name)
	if m == nil || name[0] < 'A' || name[0] > 'Z' {
		return ""
	}
	for k, id := range []string{"bedrock", "azure-openai", "google-vertex", "sagemaker", "oci-genai"} {
		if m[k+1] != "" {
			return id
		}
	}
	return ""
}

// cloudAliases: OpenAI / Anthropic cloud client classes imported under another
// name: "from openai import AzureOpenAI as OpenAI" is an Azure client.
func cloudAliases(kind string, lines []string, sdk map[string]string) map[string]string {
	if kind != "py" && kind != "js" {
		return nil
	}
	var out map[string]string
	for _, l := range lines {
		if !strings.Contains(l, " as ") || !strings.Contains(l, "import") {
			continue
		}
		for _, m := range importAsRe.FindAllStringSubmatch(l, -1) {
			if id := cloudClass(m[1]); id != "" && m[1] != m[2] && redirectCtor[m[1]] && sdk[m[2]] != "" {
				if out == nil {
					out = map[string]string{}
				}
				out[m[2]] = id
			}
		}
	}
	return out
}

// switchedOn: line i turns a cloud setting on. In code, only when nothing on
// the line or right above it makes that conditional: a switch behind an "if"
// is a choice the app offers, not where it always sends.
func switchedOn(code bool, line string, lines []string, i int) (sdk, to string, ok bool) {
	loc := cloudSwitchRe.FindStringSubmatchIndex(cloudSwitchRe.in(line, ""))
	if loc == nil {
		return
	}
	pre := line[:loc[0]]
	if code {
		if c := compareRe.FindStringIndex(line[loc[3]:]); c != nil && c[0] == 0 || strings.ContainsAny(pre, "?") || strings.Contains(pre, "&&") || condRe.MatchString(line) {
			return
		}
		ind := indentOf(line)
		for k := i - 1; k >= 0 && k >= i-15 && ind > 0; k-- {
			if strings.TrimSpace(lines[k]) == "" || indentOf(lines[k]) >= ind {
				continue
			}
			if condRe.MatchString(lines[k]) || strings.HasSuffix(strings.TrimSpace(lines[k]), "? {") || strings.Contains(lines[k], "&& {") {
				return
			}
			ind = indentOf(lines[k])
		}
	}
	s := cloudSwitch[line[loc[2]:loc[3]]]
	return s[0], s[1], true
}

func indentOf(s string) int { return len(s) - len(strings.TrimLeft(s, " \t")) }

// k8sEnv joins a Kubernetes "- name: X" / "value: y" pair into "X: y".
func k8sEnv(lines []string, i int) string {
	if m := k8sNameRe.FindStringSubmatch(lines[i]); m != nil && i+1 < len(lines) {
		if v := k8sValueRe.FindStringSubmatch(lines[i+1]); v != nil {
			return m[1] + ": " + v[1]
		}
	}
	return ""
}

// spreadArgs adds to a constructor's argument text the object this file builds
// for it: cfg = {"base_url": ...}; OpenAI(**cfg), new OpenAI(options).
func spreadArgs(w string, lines []string) string {
	for _, m := range spreadArgRe.FindAllStringSubmatch(w, -1) {
		set := regexp.MustCompile(`^\s*(?:export\s+)?(?:(?:const|let|var)\s+)?` + regexp.QuoteMeta(m[1]+m[2]) + `\s*(?::\s*[^=]+)?=\s*(?:dict\(|\{)`)
		for i, l := range lines {
			if loc := set.FindStringIndex(l); loc != nil {
				w += "\n" + window(lines, i, loc[1]-1)
				break
			}
		}
	}
	return w
}

// moduleBase: the address the legacy openai module is set to in this file
// (openai.api_base = "...", openai.api_type = "azure"), as a constructor
// argument; "" when the module keeps OpenAI's own.
func moduleBase(lines []string) string {
	base := ""
	for _, l := range lines {
		if openaiAzureRe.MatchString(l) {
			return `base_url="/openai/v1"` // baseURL reads Azure's path as Azure with its host from config
		}
		if loc := openaiModBaseRe.FindStringIndex(l); loc != nil {
			if base != "" {
				return "" // set twice: which one a call uses is not known
			}
			base = "base_url=" + l[loc[1]:]
		}
	}
	if host, _, set, _ := baseURL(base); !set || host == "" {
		return ""
	}
	return base
}

// goOptCloud: the cloud whose option package builds an argument in opts, as in
// openai.NewClient(bedrock.WithRegion(...)), or "".
func goOptCloud(opts string, sdk map[string]string) string {
	for _, o := range goCloudOptRe.FindAllStringSubmatch(opts, -1) {
		if goCloud[sdk[o[1]]] {
			return sdk[o[1]]
		}
	}
	return ""
}

// goBase: the base URL a Go OpenAI / Anthropic client is given: an option in
// its arguments (option.WithBaseURL("...")), or, for go-openai, the BaseURL
// field of the config built on line i. A name is looked up in the file.
func goBase(opts, last, pre string, lines []string, i int) string {
	if loc := goBaseOptRe.FindStringIndex(opts); loc != nil {
		return goBaseValue(argValue(opts[loc[1]:]), lines, i)
	}
	if a := goAssignRe.FindStringSubmatch(pre); a != nil && last == "DefaultConfig" {
		return goConfigBase(a[1], lines, i)
	}
	return ""
}

// goConfigBase: the address that the function around line i sets on the
// go-openai config cfg, built on that line. An address set behind an if counts
// only when every branch, the else included, sets one: otherwise the config
// may keep OpenAI's own. Branches that disagree give the first literal, and
// the others are listed as endpoints. ponytail: 200 lines, gofmt's indentation, no
// switch, and a config handed to another function is not followed.
func goConfigBase(cfg string, lines []string, i int) string {
	set := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(cfg) + `\.BaseURL\s*=\s*(.+)$`)
	ind := indentOf(lines[i])
	end := i + 1
	for end < min(len(lines), i+200) && !(strings.HasPrefix(lines[end], "}") || strings.HasPrefix(lines[end], "func ")) {
		end++
	}
	base := ""
	chain, all, hasElse := "", true, false // the if chain being read: its first address, whether each branch so far set one, a final else
	branch := false
	for j := i + 1; j < end; j++ {
		l := lines[j]
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		if indentOf(l) <= ind {
			switch {
			case strings.HasPrefix(t, "if "):
				chain, all, hasElse, branch = "", true, false, false
			case strings.HasPrefix(t, "} else"):
				all, branch = all && branch, false
				hasElse = !strings.HasPrefix(t, "} else if")
			case t == "}":
				if all && branch && hasElse && chain != "" {
					base = chain
				}
				chain = ""
			}
		}
		m := set.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		v := goBaseValue(m[1], lines, j)
		if indentOf(l) <= ind {
			base = v // on every path
			continue
		}
		branch = branch || indentOf(l) == ind+1 || strings.HasPrefix(l, " ")
		if chain == "" {
			chain = v
		}
	}
	return base
}

// goBaseValue: a base URL expression near line i as a constructor argument: a
// literal, alone or in fmt.Sprintf(...), or a name that the function around
// the line or the file's constants set to one; "" when the file does not say.
func goBaseValue(v string, lines []string, i int) string {
	if strings.Contains(v, "://") {
		return "base_url=" + v
	}
	if v = strings.TrimSpace(v); !identRe.MatchString(v) {
		return ""
	}
	set := regexp.MustCompile(`^\s*(?:var\s+)?` + v + `(?:\s+string)?\s*:?=\s*(.*://.*)$`)
	for k := i; k >= max(0, i-200) && !strings.HasPrefix(lines[k], "func "); k-- {
		if m := set.FindStringSubmatch(lines[k]); m != nil {
			return "base_url=" + m[1]
		}
	}
	return constBase("base_url="+v+")", lines)
}

// Azure gives every AI service of an account one host,
// <name>.cognitiveservices.azure.com: Azure OpenAI answers there, and so do
// Document Intelligence, Speech and Vision.
var (
	azureSharedRe = regexp.MustCompile(`(?i)^[a-z0-9*-]+\.cognitiveservices\.azure\.com$`)
	azurePathRe   = regexp.MustCompile(`(?i)^/(?:(openai)|(formrecognizer|documentintelligence)|(computervision|vision)|[a-z])`)
	// azureOtherRe: a client or import of one of the other services.
	azureOtherRe = regexp.MustCompile(`DocumentIntelligence|DocumentAnalysis|FormRecognizer|(?i:\bformrecognizer\b|\bdocument[._-]?intelligence)|\bSpeech(?:Translation)?Config\b|\b(?:Speech|ImageAnalysis|ComputerVision|ContentSafety|TextAnalytics|TextTranslation|Face)\w*Client\b|(?i:cognitiveservices[./-](?:speech|vision))`)
	azureOpenRe  = regexp.MustCompile(`(?i)openai`)
)

// azureShared: whose service a URL on that shared host on line i calls: by its
// path, else by the closest client named at most 8 lines above, else by the
// only one of them that the file names (hasOther, hasOpen). sure false: the file names both or
// neither, so Azure OpenAI is a mention only. id "": another Azure service.
func azureShared(urlPath string, lines []string, i int, hasOther, hasOpen func() bool) (id string, sure bool) {
	if m := azurePathRe.FindStringSubmatch(urlPath); m != nil {
		switch {
		case m[1] != "":
			return "azure-openai", true
		case m[2] != "":
			return "azure-docintel", true
		case m[3] != "":
			return "azure-vision", true
		}
		return "", true
	}
	for j := i; j >= max(0, i-8); j-- {
		if azureOtherRe.MatchString(lines[j]) {
			return "", true
		}
		if azureOpenRe.MatchString(lines[j]) {
			return "azure-openai", true
		}
	}
	other, open := hasOther(), hasOpen()
	if other && !open {
		return "", true
	}
	return "azure-openai", open && !other
}

var (
	liteParamsRe = regexp.MustCompile(`^\s*(?:-\s+)?["']?litellm_params["']?:\s*(?:&\w+\s*)?$`)
	liteModelRe  = regexp.MustCompile(`^\s*["']?model["']?:\s*["']?([^\s"']+)`)
	liteFlowRe   = hinted(`["']?litellm_params["']?:\s*\{([^{}]*)\}?`)
	liteBaseRe   = regexp.MustCompile(`^\s*["']?(?:api_base|base_url)["']?:\s*\S`)
)

// liteProxyModels: line -> model id, for the lines of a LiteLLM proxy config that
// say where a request goes (model: under litellm_params:). An OpenAI-shaped id with its own
// api_base is any compatible server, so that server's host is the evidence.
// litellm_params: {model: x, api_base: y} on one line counts too.
func liteProxyModels(lines []string) map[int]string {
	out := map[int]string{}
	own := func(id string) bool { // with an api_base: any OpenAI-compatible server
		pre, _, ok := strings.Cut(id, "/")
		return !ok || strings.HasSuffix(pre, "openai")
	}
	for i, l := range lines {
		if m := liteFlowRe.FindStringSubmatch(liteFlowRe.in(l, "")); m != nil {
			id, base := "", false
			for _, kv := range strings.Split(m[1], ",") {
				if mm := liteModelRe.FindStringSubmatch(kv); mm != nil && id == "" {
					id = mm[1]
				}
				base = base || liteBaseRe.MatchString(kv)
			}
			if id != "" && !(base && own(id)) {
				out[i] = id
			}
			continue
		}
		if !liteParamsRe.MatchString(l) {
			continue
		}
		in := len(l) - len(strings.TrimLeft(l, " -"))
		at, id, base := -1, "", false
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if t == "" || t[0] == '#' {
				continue
			}
			if len(lines[j])-len(strings.TrimLeft(lines[j], " ")) <= in {
				break
			}
			if m := liteModelRe.FindStringSubmatch(lines[j]); m != nil && at < 0 {
				at, id = j, m[1]
			}
			base = base || liteBaseRe.MatchString(lines[j])
		}
		if at >= 0 && !(base && own(id)) {
			out[at] = id
		}
	}
	return out
}

// liteCallback: LiteLLM's names for the tracing vendors it can copy each
// request to (_custom_logger_compatible_callbacks_literal in its __init__.py).
// Storage and metrics (s3, otel, prometheus) name no vendor.
var liteCallback = map[string]string{
	"langfuse": "langfuse", "langfuse_otel": "langfuse", "langsmith": "langsmith", "braintrust": "braintrust", "arize": "arize-phoenix",
	"arize_phoenix": "arize-phoenix", "opik": "opik", "weave_otel": "wandb-weave", "agentops": "agentops", "lunary": "lunary", "helicone": "helicone",
	"posthog": "posthog-ai", "sentry": "sentry-ai", "datadog": "datadog-llmobs", "datadog_llm_observability": "datadog-llmobs", "traceloop": "traceloop",
}

var (
	liteCbYAMLRe = regexp.MustCompile(`^(\s*)["']?((?:success_|failure_)?callbacks?)["']?:\s*(.*)$`)
	liteCbPyRe   = regexp.MustCompile(`\blitellm\.((?:success_|failure_)?callbacks?)(?:\s*\+?=\s*|\.(?:append|extend)\()(.*)$`)
	liteCbItemRe = regexp.MustCompile(`^\s*-\s+["']?([\w.]+)["']?\s*$`)
	liteCbNameRe = regexp.MustCompile(`["']([\w.]+)["']`)
	liteCbBareRe = regexp.MustCompile(`[\w.]+`)
)

// liteCallbacks: the vendors a LiteLLM setting copies requests to
// ("success_callback: langfuse").
func liteCallbacks(lines []string, py bool) (out []Finding) {
	hit := func(i int, key, name string) {
		if id := liteCallback[name]; id != "" {
			out = append(out, Finding{Line: i + 1, Kind: "vendor-call", Provider: id, Match: key + ": " + name})
		}
	}
	for i := 0; i < len(lines); i++ {
		if py {
			m := liteCbPyRe.FindStringSubmatch(lines[i])
			if m == nil {
				continue
			}
			for j, t := i, m[2]; ; t = lines[j] { // up to the closing bracket, at most 20 lines
				for _, n := range liteCbNameRe.FindAllStringSubmatch(t, -1) {
					hit(j, m[1], n[1])
				}
				if j++; strings.ContainsAny(t, "])") || !strings.Contains(m[2], "[") || j >= len(lines) || j > i+20 {
					break
				}
			}
			continue
		}
		m := liteCbYAMLRe.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		if m[3] != "" {
			for _, n := range liteCbBareRe.FindAllString(m[3], -1) {
				hit(i, m[2], n)
			}
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j]) == "" {
				continue
			}
			it := liteCbItemRe.FindStringSubmatch(lines[j])
			if it == nil || len(lines[j])-len(strings.TrimLeft(lines[j], " ")) < len(m[1]) {
				break
			}
			hit(j, m[2], it[1])
		}
	}
	return out
}
