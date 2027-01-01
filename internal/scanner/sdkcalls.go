package scanner

import (
	"strings"
)

// sdkCalls: a call on a name imported from a vendor SDK
// (google("gemini-2.5-pro"), cohere.Client(), @traceable) is a call to that
// SDK. Constructors that may point elsewhere are left to carrierClients and
// vendorCalls.
func (l *lineScan) sdkCalls() {
	hits, hitID := l.sdkHits()
	for h, m := range hits {
		l.sdkCall(hitID[h], m)
	}
}

// sdkHits: each call on an imported SDK name, as sdkCall's match indices, with its vendor.
func (l *lineScan) sdkHits() (hits [][]int, hitID []string) {
	if l.sdkCallRe != nil {
		for _, m := range l.sdkCallRe.FindAllStringSubmatchIndex(l.line, -1) {
			hits, hitID = append(hits, m), append(hitID, l.sdk[l.line[m[2]:m[3]]])
		}
	}
	if l.kind == "js" && strings.Contains(l.line, "import(") {
		// (await import("@ai-sdk/xai")).createXai(s): a call on the module of
		// an inline dynamic import (void's provider table).
		for _, m := range jsInlineDynRe.FindAllStringSubmatchIndex(l.line, -1) {
			if id := npmIndex[npmPkg(l.line[m[2]:m[3]])]; id != "" && kindOf(id) != "framework" && (!agentSDK(l.line[m[2]:m[3]]) || contains(agentSDKSend, l.line[m[4]:m[5]])) {
				hits, hitID = append(hits, []int{m[0], m[1], m[4], m[5], m[5], m[5]}), append(hitID, id)
			}
		}
	}
	return hits, hitID
}

// sdkUse is one call on an imported SDK name: root.chain...last(args).
type sdkUse struct {
	id                string // the SDK's vendor
	root, chain, last string // openai, openai.chat.completions.create, create
	pre               string // the line up to the call
	args              string // the call's argument window
}

func (l *lineScan) sdkCall(id string, m []int) {
	chain := l.line[m[2]:m[5]]
	c := sdkUse{id: id, root: l.line[m[2]:m[3]], chain: chain, last: chain[strings.LastIndexByte(chain, '.')+1:],
		pre: l.line[:m[0]], args: window(l.lines, l.i, m[1]-1)}
	if l.liveKit[c.root] {
		l.liveKitCall(c)
		return
	}
	if p, ok := l.plugins[c.root]; ok {
		l.pluginCall(p, c)
		return
	}
	if l.sdkHelper(c) || l.sdkCloud(c) || l.sdkModuleBase(c) || l.sdkElsewhere(c) {
		return
	}
	l.sdkClient(c)
}

// sdkHelper: a value for a request, or a local store: no vendor gets anything.
func (l *lineScan) sdkHelper(c sdkUse) bool {
	if l.kind == "go" && (c.id == "openai" || c.id == "anthropic") && goHelperRe.MatchString(c.last) {
		return true // openai.String(...), anthropic.NewUserMessage(...): a request value, no client
	}
	if l.kind == "go" && c.id == "google-gemini" && goGenaiHelperRe.MatchString(c.last) {
		return true // genai.Text(...)
	}
	if c.id == "weaviate" && localConnRe.MatchString(c.last) {
		l.localIDs[c.id] = true // weaviate.connectToLocal(): your own server
		return true
	}
	return false
}

// sdkCloud: the SDK's own client class for a cloud (AzureOpenAI, AnthropicBedrock).
func (l *lineScan) sdkCloud(c sdkUse) bool {
	to := l.cloudAs[c.root]
	if to == "" && multiCloudSDK[c.id] {
		to = cloudClass(c.last)
	}
	if to == "" && multiCloudSDK[c.id] && !clientNameRe.MatchString(c.last) && l.hasCloudClient() {
		return true // ChatMessage(...), client.WithAwsRegion(...) next to a cloud client: a value for it
	}
	if to != "" { // the SDK's own client class for a cloud
		if !l.vseen[to] && !inText(c.pre) {
			l.vseen[to] = true
			v := l.f("vendor-call", to, shorten(c.chain)+"()")
			v.carrier = c.id
			l.add(v)
		}
		return true
	}
	return false
}

// sdkModuleBase: a call on the legacy openai module whose address the file sets.
func (l *lineScan) sdkModuleBase(c sdkUse) bool {
	if c.id == "openai" && l.modBase != "" && strings.HasPrefix(c.chain, "openai.") && !redirectCtor[c.last] {
		v := l.f("vendor-call", c.id, shorten(c.chain)+"()")
		sdkRedirect(&v, l.modBase)
		if !l.vseen[v.Provider] {
			l.vseen[v.Provider] = true
			l.add(v)
		}
		return true
	}
	return false
}

// sdkElsewhere: calls another rule reads, stubs, and calls that send nothing.
func (l *lineScan) sdkElsewhere(c sdkUse) bool {
	if (c.last == "AnthropicModel" || c.last == "AnthropicProvider" || strings.HasPrefix(c.last, "OpenAI")) && handedClient(c.args, l.lines) {
		return true // Pydantic AI: the client or provider handed in says where it goes, and is read on its own line
	}
	if c.id == "openai" && (c.last == "bedrock" || c.last == "vertex") {
		return true // openai/providers/bedrock, .../vertex: an argument of OpenAI(provider=...), read there (bedrockArgRe)
	}
	// A Google client switched to Vertex AI by an argument that is too
	// plain a name to count anywhere else (Haystack api="vertex",
	// LangChain JS platformType: "gcp").
	if c.id == "google-gemini" && vertexArgRe.MatchString(c.args) && !l.vseen["google-vertex"] && !inText(c.pre) {
		l.vseen["google-vertex"] = true
		v := l.f("vendor-call", "google-vertex", shorten(c.chain)+"() on Vertex AI")
		v.carrier = "google-gemini"
		l.add(v)
	}
	// A tracing wrapper of a carrier class (new OpenAI({ posthog }) from @posthog/ai/openai) is that tracer's call too.
	if (redirectCtor[c.last] || l.carrierAs[c.last] != "") && kindOf(c.id) != "observability" || l.vseen[c.id] || strings.Contains(strings.Join(l.vmatch, " "), c.root) || (c.id == "google-gemini" && vertexRedirRe.MatchString(c.args)) || strings.Contains(c.chain, ".tools.") ||
		errClassRe.MatchString(c.last) || sdkValueRe.MatchString(c.last) || configObject(c.root, c.chain) || localStore(c.id, c.args) || inText(c.pre) {
		if localStore(c.id, c.args) && !envRefRe.MatchString(c.args) { // an env URI with a Lite default may be cloud
			l.localIDs[c.id] = true
		}
		return true
	}
	if _, _, set, _ := baseURL(c.args); !set && placeholderKey(c.args) {
		return true // a stub client with a placeholder key (#45); with a base URL, W1 (sdkRedirect) decides
	}
	return false
}

// sdkClient lists the call, with the vendor its arguments point it at.
func (l *lineScan) sdkClient(c sdkUse) {
	l.vseen[c.id] = true
	v := l.f("vendor-call", c.id, shorten(c.chain)+"()")
	if l.kind == "go" {
		l.goCloud(c, &v)
	}
	if c.last == "NewMantleClient" { // anthropic-sdk-go/bedrock
		v.carrier = "anthropic"
	}
	v.byok = keyPassedIn(c.args, l.envLines())
	if l.agentSDKFile && c.id == "anthropic" && (c.last == "query" || c.last == "ClaudeSDKClient") {
		v.defEP = claudeCode
	}
	if c.id == "google-gemini" && l.genaiFile() {
		v.defEP = c.id
	}
	if l.kind == "go" {
		l.goBaseURL(c, &v)
	}
	sdkRedirect(&v, c.args)
	// AI SDK: openai("gpt-...") is a Responses API call from @ai-sdk/openai 2.x
	// on (resolve checks the version), openai.responses(...) always. OpenAI
	// stores those unless store: false is set (QA F7).
	if l.kind == "js" && c.id == "openai" && l.aiOpenAI() && !l.storesSet() {
		switch c.chain[len(c.root):] {
		case "":
			v.sdkResp = true
		case ".responses":
			v.Flags = append(v.Flags, "responses-store-default")
		}
	}
	l.add(v)
}

// goCloud: a Go client given a cloud option (bedrock.WithConfig, vertex.With...).
func (l *lineScan) goCloud(c sdkUse, v *Finding) {
	if (c.id == "openai" || c.id == "anthropic") && c.last == "NewClient" {
		v.defEP = c.id
		cloud := ""
		if strings.Contains(c.args, "...") { // NewClient(opts...), with opts filled above (fabric's Vertex plugin)
			cloud = l.goFileCloud()
		} else {
			cloud = goOptCloud(c.args, l.sdk)
		}
		if cloud != "" {
			v.Provider, v.carrier, v.defEP = cloud, c.id, ""
			l.vseen[v.Provider] = true
		}
	}
	if c.id == "bedrock" && c.last == "NewClient" && l.goOpenAIBedrock() {
		v.carrier = "openai" // the client's own calls are Bedrock's
	}
}

// goBaseURL: a Go client given option.WithBaseURL.
func (l *lineScan) goBaseURL(c sdkUse, v *Finding) {
	if (c.id == "openai" || c.id == "anthropic") && v.Provider == c.id {
		opts := c.args
		if strings.Contains(c.args, "...") {
			opts = l.goFileBase()
		}
		if b := goBase(opts, c.last, c.pre, l.lines, l.i); b != "" {
			sdkRedirect(v, b)
			v.defEP = ""
			l.vseen[v.Provider] = true
		}
	}
}

func (l *lineScan) callables() {
	// An SDK request function handed to a wrapper that calls it:
	// trace_sdk_call(provider, base_url, dashscope.Generation.call, model=...),
	// asyncio.to_thread(dashscope.TextEmbedding.call, ...) (MoneyPrinterTurbo).
	// ponytail: the last name must be call / create (or their async forms);
	// other request verbs passed by reference stay unseen.
	if l.sdkRefRe != nil {
		for _, m := range l.sdkRefRe.FindAllStringSubmatchIndex(l.line, -1) {
			// inspect.signature(sdk.X.create), getattr / isinstance / patch: the
			// method is looked at, not run (opik's message adapter).
			if id := l.sdk[l.line[m[2]:m[3]]]; !l.vseen[id] && !inText(l.line[:m[2]]) && !introspectRe.MatchString(l.line[:m[2]]) {
				l.vseen[id] = true
				l.add(l.f("vendor-call", id, l.line[m[2]:m[5]]+" (passed as a callable)"))
			}
		}
	}
}

// sdkClasses: vendor classes used without a call on this line.
func (l *lineScan) sdkClasses() {
	// The app's own class that subclasses a vendor SDK class (class
	// GeminiChatModel(ChatGoogleGenerativeAI):) uses that vendor (bench run
	// 7 W2). Not a carrier class (ChatOpenAI: its base URL decides), an SDK
	// error or warning, or a data type (types.Part, openai.BaseModel).
	if m := pyBasesRe.FindStringSubmatch(l.line); l.kind == "py" && m != nil {
		for _, b := range strings.Split(m[2], ",") {
			b = strings.TrimSpace(b)
			root, _, _ := strings.Cut(b, ".")
			last := b[strings.LastIndexByte(b, '.')+1:]
			if id := l.sdk[root]; id != "" && !l.vseen[id] && identRe.MatchString(last) && last[0] >= 'A' && last[0] <= 'Z' &&
				!redirectCtor[last] && !errClassRe.MatchString(last) && !strings.HasSuffix(last, "Warning") && last != "BaseModel" && !sdkDataBaseRe.MatchString(last) &&
				root != "types" && l.plugins[root].base(id, m[1]) &&
				!strings.Contains(b, ".types.") {
				l.vseen[id] = true
				l.add(l.f("vendor-call", id, "class "+m[1]+"("+b+")"))
			}
		}
	}
	if m := l.sdkDecoRe.FindStringSubmatch(l.line); m != nil && !l.vseen[l.sdk[m[1]]] {
		l.vseen[l.sdk[m[1]]] = true
		l.add(l.f("vendor-call", l.sdk[m[1]], "@"+m[1]))
	}
	// buildProvider(config, createAnthropic): an AI SDK factory passed by
	// reference is invoked by the builder (QA T2).
	for _, m := range factoryArgRe.FindAllStringSubmatch(l.line, -1) {
		if id := l.sdk[m[1]]; id != "" && !l.vseen[id] {
			l.vseen[id] = true
			l.add(l.f("vendor-call", id, m[1]+" (factory passed to a builder)"))
		}
	}
	// A class name has a lower-case letter: "return OMIT" hands back a sentinel (pydantic-ai).
	if m := l.sdkFactoryRe.FindStringSubmatch(l.line); m != nil && !l.vseen[l.sdk[m[1]]] && m[1][0] >= 'A' && m[1][0] <= 'Z' && strings.ToUpper(m[1]) != m[1] {
		l.vseen[l.sdk[m[1]]] = true
		l.add(l.f("vendor-call", l.sdk[m[1]], m[1]+" (class returned by a client factory)"))
	}
}

func (l *lineScan) wrapperArgs() {
	// model_provider="fireworks" handed to a wrapper that forwards it to
	// init_chat_model (**kwargs): kept only in a repo that calls it (resolve).
	if m := modelProviderRe.FindStringSubmatch(modelProviderRe.in(l.line, l.low)); l.code && l.kind == "py" && m != nil && lcPrefix[m[1]] != "" && !lcCallRe.MatchString(l.line) {
		kw := l.f("vendor-call", lcPrefix[m[1]], m[0])
		kw.lcKw = true
		l.add(kw)
	}
}
