package scanner

import (
	"strings"
)

// vendorCalls: vendor-specific constructors (one finding per provider per line).
func (l *lineScan) vendorCalls() {
	aws := ""
	if l.kind == "py" {
		aws = awsClient(l.lines, l.i, l.line)
	}
	for _, vc := range l.fileVC {
		if !vc.hint.may(l.line, l.low) && (aws == "" || !vc.hint.may(aws, foldLine(aws))) {
			continue
		}
		loc := vc.re.FindStringIndex(l.line)
		switch {
		case l.vseen[vc.id]:
		case loc != nil:
			l.vendorCall(vc, loc)
		case aws != "" && vc.re.MatchString(aws):
			l.vseen[vc.id] = true
			l.add(l.f("vendor-call", vc.id, aws))
		}
	}
}

// carrierClients: OpenAI / Anthropic clients go to their own vendor unless a
// base URL points them elsewhere: a known host is that vendor, any other host
// or a base URL from config is an unlisted endpoint.
func (l *lineScan) carrierClients() {
	locs := carrierCtorRe.FindAllStringSubmatchIndex(carrierCtorRe.in(l.line, l.low), -1)
	if l.carrierAsRe != nil {
		locs = append(locs, l.carrierAsRe.FindAllStringSubmatchIndex(l.line, -1)...)
	}
	for _, loc := range locs {
		l.carrierClient(loc)
	}
}

// vendorCall: one vendor-specific constructor or call matched at loc.
func (l *lineScan) vendorCall(vc vendorCall, loc []int) {
	if l.kind == "go" && (declRe.MatchString(l.line[:loc[0]]) || methodDeclRe.MatchString(l.line[:loc[0]])) || fnDeclRe.MatchString(l.line[:loc[0]]) || strings.HasSuffix(strings.TrimRight(l.line[:loc[0]], " "), "class") {
		return // class BedrockModel(models.Model), public record ElasticsearchVectorStore(...), function OpenAI(props) (Dub's SVG icon): the app declares its own type or function
	}
	m := l.line[loc[0]:loc[1]]
	if (l.jsonFile || l.code && inText(l.line[:loc[0]])) && strings.HasSuffix(m, "(") {
		// A code call inside a JSON string is data (Cognee's conformance cases,
		// field test 1219 #9); quoted in a string in code it is help or error
		// text (browser-use). ponytail: per-line quote state (inText).
		return
	}
	l.vseen[vc.id] = true
	l.vmatch = append(l.vmatch, m)
	v := l.f("vendor-call", vc.id, shorten(strings.TrimSpace(strings.TrimSuffix(m, "("))))
	if l.locale { // help text in a translation file ("localhost:11434", mealie #38): a mention
		v.Kind = "host"
		l.add(v)
		return
	}
	// A member call on an own import (Zero's env.AI.run, with env from
	// its own ../env module) is a call on that object, not an own class.
	ctor := strings.TrimPrefix(m, "new ")
	n := leadIdentRe.FindString(ctor)
	if rest := ctor[len(n):]; l.own[n] && (!strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, ".new")) {
		// nanobot's own MemoryClient, a block's own ExaSearchResults model
		// (report-50): resolve keeps it only if the class wraps the SDK's.
		v.own = n
	}
	v.carrier = redirectedSDK(m)
	if l.code && strings.HasSuffix(m, "(") {
		w := window(l.lines, l.i, loc[1]-1)
		if localStore(vc.id, w) {
			l.localIDs[vc.id] = l.localIDs[vc.id] || !envRefRe.MatchString(w) // an env URI with a Lite default may be cloud
			return
		}
		if _, _, set, _ := baseURL(w); !set && placeholderKey(w) {
			return // a stub client with a placeholder key (#45); with a base URL, W1 (sdkRedirect) decides
		}
		v.byok = keyPassedIn(w, l.envLines())
		if vc.id == "google-gemini" {
			if vertexRedirRe.MatchString(w) {
				return // vertexai=True: read as Vertex AI
			}
			v.defEP = vc.id
		}
		if v.carrier == "" {
			sdkRedirect(&v, w)
		}
		// Semantic Kernel's OpenAI connector with an endpoint talks to
		// any OpenAI-compatible server (Ollama, LM Studio), #59.
		if loc := skEndpointRe.FindStringIndex(w); loc != nil && strings.HasPrefix(m, "AddOpenAI") {
			sdkRedirect(&v, "base_url="+w[loc[1]:])
		}
	}
	l.add(v)
}

// carrierClient: one OpenAI / Anthropic client built on this line.
func (l *lineScan) carrierClient(loc []int) {
	name, shown := l.line[loc[2]:loc[3]], ""
	if o := l.carrierAs[name]; o != "" { // judged as the class it names, shown as written
		name, shown = o, name
	}
	if l.own[name] || strings.HasSuffix(name, "Provider") && l.sdk[name] == "" || fnDeclRe.MatchString(l.line[:loc[0]]) || inText(l.line[:loc[0]]) {
		return // import OpenAI from './models/openai', function OpenAI(props): the app's own class or function
	}
	if id := l.cloudAs[l.line[loc[2]:loc[3]]]; id != "" {
		return // from openai import AzureOpenAI as OpenAI: read with the SDK calls below
	}
	w := window(l.lines, l.i, loc[1]-1)
	if rest := l.line[loc[1]-1:]; strings.HasPrefix(rest, w) && strings.HasPrefix(rest[len(w):], ".with_options(") {
		w += rest[len(w):] // OpenAI().with_options(base_url="..."): the copy is what sends
	}
	w = spreadArgs(w, l.lines)
	if strings.Contains(l.line[loc[3]:loc[1]], "::") { // Ruby: OpenAI::Client.new(...) or without parentheses
		name += "::Client.new"
		if l.line[loc[1]-1] != '(' {
			w = l.line[loc[1]:]
		}
	}
	if rest := l.line[loc[1]-1:]; strings.HasPrefix(rest, w) && toolsOnlyRe.MatchString(rest[len(w):]) {
		return // createAnthropic().tools.x(): a tool definition, no request
	}
	if strings.HasSuffix(name, "Provider") && handedClient(w, l.lines) {
		return // the client handed in is read on its own line
	}
	to := carrierBase(name, w, l.lines)
	if to.set && to.host == "" && !to.optional && !customCarrier(name) && ownDefault(name, l.rel, l.lines, l.i) {
		to.optional = true
	}
	if !to.set && placeholderKey(w) {
		return // OpenAI({ apiKey: 'unused' }) with no base URL: a stub (#45); with one, W1 redirects it
	}
	byok := keyPassedIn(w, l.envLines())
	swarms := shown != "" && l.sdk[shown] == "" // not an alias of the SDK's class: one of swarm_models
	if to.optional && !customCarrier(name) {
		// createAnthropic({ baseURL: process.env.X }): the SDK's own
		// vendor unless the setting is present.
		v := carrierCall(l.f, name, "", "", false)
		v.Match += " (endpoint may be overridden by config)"
		v.Flags, v.byok = []string{"endpoint-override"}, byok
		if shown != "" {
			v.apart, v.Match = swarms, shown+strings.TrimPrefix(v.Match, name)
		}
		l.add(v)
	}
	v := carrierCall(l.f, name, to.host, to.port, to.set)
	v.byok = byok
	if shown != "" {
		v.apart, v.Match = swarms, shown+strings.TrimPrefix(v.Match, name)
	}
	l.add(v)
}

// clientBase is the address an OpenAI / Anthropic client is built with.
type clientBase struct {
	host, port    string
	set, optional bool // optional: the SDK's own vendor when the setting is absent
}

// customCarrier: client classes that always need an address.
func customCarrier(name string) bool { return name == "OpenAILike" || name == "createOpenAICompatible" }

func carrierBase(name, w string, lines []string) clientBase {
	host, port, set, optional := baseURL(w)
	if set && host == "" {
		if c := constBase(w, lines); c != "" {
			host, port, set, optional = baseURL(c)
		}
	}
	if set && host == "" && !optional && ownBaseVarRe[strings.Contains(name, "Anthropic")].MatchString(w) {
		optional = true // baseURL: config.OPENAI_BASE_URL: the vendor's own override setting, unset = the vendor (bench run 8 X2)
	}
	if set && host == "" && azureHintRe.MatchString(w) { // createOpenAICompatible({ name: "azure-foundry", headers: { "api-key": k } }) (bench R2)
		host = "azure"
	}
	if customCarrier(name) {
		set = true // no default host
	}
	return clientBase{host, port, set, optional}
}

func (l *lineScan) azurePath() {
	// Azure OpenAI's deployment path exists only on Azure: appended to an
	// endpoint from config it is Azure OpenAI whatever the host (cloud run 9 Z7).
	if l.code && !l.vseen["azure-openai"] && !strings.Contains(l.line, "://") { // a full URL goes through the host table
		if m := azureDeployPathRe.FindString(azureDeployPathRe.in(l.line, l.low)); m != "" {
			l.vseen["azure-openai"] = true
			l.add(l.f("vendor-call", "azure-openai", m))
		}
	}
}

func (l *lineScan) piAI() {
	// pi-ai: getModel("anthropic", "claude-...") picks the provider pi-ai
	// sends the prompt to. A provider from a variable names nothing.
	if l.piFile {
		for _, m := range piGetModelRe.FindAllStringSubmatch(l.line, -1) {
			if id := piProviders[m[1]]; id != "" && !l.vseen[id] {
				l.vseen[id] = true
				l.add(l.f("vendor-call", id, "getModel(\""+m[1]+"\") (pi-ai)"))
			}
		}
	}
}

// otherClients: client shapes that have their own reader.
func (l *lineScan) otherClients() {
	if m := javaClientRe.FindStringSubmatch(javaClientRe.in(l.line, l.low)); m != nil {
		if v, ok := javaClient(l.f, m, l.lines, l.i); ok && !l.vseen[v.Provider] {
			l.vseen[v.Provider] = true
			l.add(v)
		}
	}
	if loc := openaiModBaseRe.FindStringIndex(openaiModBaseRe.in(l.line, l.low)); loc != nil {
		host, port, set, _ := baseURL("base_url=" + l.line[loc[1]:])
		if set {
			l.add(carrierCall(l.f, "openai.base_url", host, port, set))
		}
	}
	// oai.helicone.ai and anthropic.helicone.ai pass the request on to that
	// maker: both companies get the prompt.
	if m := heliconeRe.FindStringSubmatchIndex(l.line); m != nil && l.canSend {
		if id := map[string]string{"oai": "openai", "anthropic": "anthropic"}[l.line[m[2]:m[3]]]; !l.vseen[id] {
			l.vseen[id] = true
			l.add(l.f("vendor-call", id, l.line[m[2]:m[1]]+" (through Helicone)"))
		}
	}
	for _, v := range l.libs.find(l.line, l.lines, l.i, l.f) {
		if !l.vseen[v.Provider] {
			l.vseen[v.Provider] = true
			l.add(v)
		}
	}
	if l.parallelFile {
		if m := parallelPyCallRe.FindStringSubmatch(l.line); m != nil {
			l.add(l.f("vendor-call", "parallel", m[1]+"()"))
		}
	}
	if l.agentsFile {
		if m := agentsRunRe[l.kind].FindStringSubmatch(l.line); m != nil {
			v := l.f("vendor-call", "openai", strings.Join(m[1:], "")+"() (OpenAI Agents SDK)")
			v.agentRun, v.defEP = true, "openai"
			l.add(v)
		}
		if m := agentsModelRe.FindString(l.line); m != "" {
			l.add(l.f("agents-model", "", m)) // read by resolve; never output
		}
	}
}
