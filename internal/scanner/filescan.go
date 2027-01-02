package scanner

import (
	"context"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// fileScan reads one file: newFileScan works out what the rules need to know
// about the file as a whole, scanLine (linescan.go) runs the rules line by line.
type fileScan struct {
	rel, kind string
	raw       []string // the file as read
	lines     []string // raw without comments, docstrings and URL logins; what the rules read
	bind      []string // lines, with a Python import written over several lines joined on its first

	out   []Finding
	calls int  // generic AI calls found so far (maxCallsPerFn)
	cut   bool // maxPerFile or maxCallsPerFn was hit

	code     bool              // py, js, go, rb, rs: gets the full rules
	packages map[string]string // gem, nuget, mix, swiftpm: package name -> vendor

	// where a host counts as sent (decideSendable)
	jsonFile, canSend, jsonBase, camundaREST, locale, dataOnly bool

	gone     map[int][][2]int // lists of models the app no longer sends (goneModels)
	n8nLines map[int]bool     // n8n workflow export: the lines where the line rules still read model ids (n8nNodes)

	section string // pyproject.toml: only dependency tables/arrays count
	inDeps  bool

	// what the file imports (readImports)
	liteFile     bool // litellm / crewai / dspy
	pydFile      bool // Pydantic AI
	aiSDKFile    bool // the "ai" package
	aiFile       bool // an AI-named module
	agentSDKFile bool // the Claude Agent SDK
	bifrostFile  bool // Go: Bifrost's provider constants (bench run 9 X16)
	piFile       bool // JS: the pi-ai LLM library (field test 1219 #2)
	agentsFile   bool // the OpenAI Agents SDK
	parallelFile bool // the Parallel Python SDK
	rbLLMFile    bool // RubyLLM
	provDir      bool // sits in a folder of AI provider classes
	rsUses       map[string]bool
	jvmSeen      map[string]bool // Java, Kotlin: SDK packages already listed, a file imports a dozen types of one
	genaiFile    func() bool     // one of the Google SDKs that can switch to Vertex AI by environment

	// names bound in the file (readSDKNames)
	sdk                                          map[string]string // names this file imports from a vendor SDK
	traces                                       traces
	carrierAs                                    map[string]string // alias -> the OpenAI / Anthropic client class it names (OpenAI as _VertexOpenAI)
	carrierAsRe                                  *regexp.Regexp
	cloudAs                                      map[string]string     // alias -> cloud: AzureOpenAI as OpenAI
	modBase                                      string                // the legacy openai module's address, set in this file
	liveKit                                      map[string]bool       // names bound to LiveKit's OpenAI plugin
	plugins                                      map[string]pluginName // names bound to another plugin of LiveKit or to Pipecat's
	own                                          map[string]bool       // class names this file imports from the repo's own code
	params                                       map[string][]string   // positional parameters of the callees this file defines
	localIDs                                     map[string]bool       // vector DBs built only as a local store in this file (Z1)
	proxyModel                                   map[int]string        // line -> model id of a LiteLLM proxy config
	sdkCallRe, sdkDecoRe, sdkFactoryRe, sdkRefRe *regexp.Regexp

	// the rules worth trying in this file, and answers worked out once (pickRules)
	fileVC                                                                                []vendorCall
	fileSig                                                                               []int
	fileGC                                                                                []genericCall
	libs                                                                                  libClients
	hasCloudClient, goOpenAIBedrock, azureOther, azureOpen, storesSet, aiOpenAI, goShared func() bool
	envLines                                                                              func() []string
	goFileCloud, goFileBase                                                               func() string
}

// scanFile returns the file's findings; cut reports that maxPerFile was hit.
func scanFile(ctx context.Context, rel, kind string, raw []string) (out []Finding, cut bool) {
	s := &fileScan{rel: rel, kind: kind, raw: raw, localIDs: map[string]bool{}, jvmSeen: map[string]bool{},
		code: codeKind(kind)}
	if !s.readText() {
		return s.out, s.cut
	}
	if cFile(rel) && !cWorthReading(s.raw, s.lines) {
		return s.out, s.cut
	}
	s.decideSendable()
	s.readImports()
	s.readSDKNames()
	s.configKeys()
	s.pickRules()
	s.n8nNodes(ctx)
	if s.code {
		s.gone = goneModels(s.lines)
	}
	for i, line := range s.lines {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, false // the scan was cancelled: ScanContext drops everything
		}
		if len(s.out) >= maxPerFile || s.calls >= maxCallsPerFn {
			s.cut = true
			break
		}
		if len(s.raw[i]) > maxLineBytes && s.kind != "npm" { // minified / generated; a minified package.json is still a manifest
			continue
		}
		s.scanLine(i, line)
	}
	if s.kind == "py" {
		s.swarmsAgents()
		s.agnoModels()
	}
	if s.kind == "py" || s.kind == "config" {
		s.esperanto()
	}
	if s.kind == "py" || s.kind == "js" {
		s.elevenDefaults()
	}
	if s.kind == "js" {
		s.mastraVoices()
	}
	if s.code {
		s.clientFactories()
	}
	s.springVoice()
	s.markLocal()
	s.settingModels()
	s.ghModels()
	s.entryModels()
	s.markTranslations()
	if s.kind == "rb" {
		s.rubyAddress()
	}
	out = settleSent(s.out, s.lines)
	if s.code && priceFile(rel) {
		if out = talksToModel(out, s.lines); out == nil {
			return nil, false
		}
	}
	return out, s.cut
}

// codeKind: the languages that get the full rules.
func codeKind(kind string) bool {
	return kind == "py" || kind == "js" || kind == "go" || kind == "rb" || kind == "rs"
}

func (s *fileScan) add(f Finding) { s.out = append(s.out, f) }

// readText fills lines and bind. It returns false when the file has nothing
// left for the rules to read. Comments and docstrings are not evidence:
// "# TODO zero_data_retention=True", "x = 1; /* new Anthropic() */", a
// docstring's usage example.
func (s *fileScan) readText() bool {
	s.lines = make([]string, len(s.raw))
	switch s.kind {
	case "pin":
		for _, l := range s.raw {
			if litePinRe.MatchString(l) {
				s.add(Finding{File: s.rel, Kind: "lite-pin"})
				return false // read by resolve; never output
			}
		}
		return false
	case "nuget":
		s.lines, s.packages = nugetNames(s.raw), nugetProviders
	case "mix":
		s.lines, s.packages = mixNames(s.raw), mixProviders
	case "swiftpm":
		s.lines, s.packages = swiftNames(s.raw), swiftProviders
	case "pubspec":
		// Keep the usual YAML scan for host and environment references.
		for i, name := range pubspecNames(s.raw) {
			if id := dartProviders[name]; id != "" {
				if len(s.out) >= maxPerFile {
					s.cut = true
					return false
				}
				s.add(Finding{File: s.rel, Line: i + 1, Kind: "dependency", Provider: id, Match: name})
			}
		}
		s.kind = "config"
		copy(s.lines, s.raw)
	case "gem":
		s.packages = gemProviders
		s.lines = gemNames(s.raw, strings.HasSuffix(strings.ToLower(s.rel), ".lock"))
	case "jvm":
		if e := path.Ext(s.rel); e == ".edn" || e == ".clj" { // deps.edn, project.clj: ; comments
			s.raw = cljLines(s.raw)
		}
		s.lines = jvmNames(s.raw)
	case "js":
		s.lines = blankSampleCode(stripBlockComments(s.raw))
	case "go":
		s.lines = stripBlockComments(s.raw)
		if e := path.Ext(s.rel); e == ".clj" || e == ".cljs" || e == ".cljc" {
			s.lines = cljLines(s.raw)
		}
	case "rs":
		s.lines = rustLines(s.raw)
	case "cargo":
		s.lines = cargoNames(s.raw)
	case "py":
		s.lines = blankDocstrings(s.raw)
	case "rb":
		s.lines = rubyLines(s.raw)
	default:
		copy(s.lines, s.raw)
		if dockerfile(strings.ToLower(path.Base(s.rel))) {
			s.lines = dockerEnv(s.raw)
		}
	}
	// composer.json: the top-level require object names the packages the app
	// ships; require-dev and composer.lock list tooling and transitive ones.
	if s.kind == "composer" {
		for _, d := range composerDeps(s.raw) {
			if id := composerProviders[d.name]; id != "" {
				s.add(Finding{File: s.rel, Line: d.line, Kind: "dependency", Provider: id, Match: d.name})
			}
		}
	}
	for i, l := range s.lines {
		switch s.kind {
		case "js", "go", "gomod", "rs":
			s.lines[i] = stripComment(l, false)
		case "npm":
		default:
			s.lines[i] = stripComment(l, true)
		}
	}
	for i, l := range s.lines { // user:password@ or token@ in a URL never reaches a rule
		if strings.Contains(l, "@") && strings.Contains(l, "://") {
			s.lines[i] = userinfoRe.ReplaceAllString(l, "$1")
		}
	}
	if s.kind == "js" {
		s.lines = plainFetch(s.lines)
	}
	// bind: the lines the import rules read names from. A Python import written
	// over several lines is one line there; every other rule reads lines, so a
	// finding keeps the line its text is on.
	s.bind = s.lines
	if s.kind == "py" {
		s.bind = joinPyImports(s.lines)
	}
	return true
}

// decideSendable works out where in this file a host counts as sent.
func (s *fileScan) decideSendable() {
	// A host can be "sent" (a request or client config) only in code and
	// config, never in JSON data (translations, fixtures) or a locale dir.
	s.jsonFile = s.kind == "config" && strings.HasSuffix(strings.ToLower(s.rel), ".json")
	s.canSend = s.code || s.kind == "config" && !s.jsonFile
	// JSON is data, except a base-URL key in a plugin / provider manifest
	// (openclaw.plugin.json, provider_descriptors.json): it configures the
	// client (report-50). A front-end preset (model.json) stays data.
	s.jsonBase = s.kind == "config" && strings.HasSuffix(strings.ToLower(s.rel), ".json") && manifestRe.MatchString(strings.ToLower(path.Base(s.rel)))
	// A Camunda REST connector template (task type io.camunda:http-json): its
	// url input is a request the engine sends (bench run 9 X18). ponytail:
	// Camunda's template shape only; every vendor URL in a "value" counts.
	s.camundaREST = s.kind == "config" && strings.HasSuffix(strings.ToLower(s.rel), ".json") && strings.Contains(strings.Join(s.raw, "\n"), `"io.camunda:http-json:`)
	s.locale = localePath(s.rel)
	if s.locale || s.kind == "config" && apiContract(s.raw) || s.kind == "py" && migrationPath(s.rel) {
		s.canSend, s.jsonBase, s.camundaREST, s.dataOnly = false, false, false, true
	}
}

// readImports notes which AI libraries the file imports.
func (s *fileScan) readImports() {
	s.genaiFile = sync.OnceValue(func() bool { return genaiEnvRe.MatchString(strings.Join(s.bind, "\n")) })
	s.agentsFile = s.kind == "py" && agentsPyFile(s.bind)                              // uses the OpenAI Agents SDK
	s.parallelFile = s.kind == "py" && parallelPyFile(s.bind)                          // uses the Parallel Python SDK
	s.rbLLMFile = s.kind == "rb" && rbLLMFileRe.MatchString(strings.Join(s.raw, "\n")) // a comment may be the only place that says so
	if s.kind == "rs" {
		s.rsUses = rustUses(s.lines)
	}
	for _, l := range s.lines {
		s.agentSDKFile = s.agentSDKFile || strings.Contains(l, "claude_agent_sdk") || strings.Contains(l, "@anthropic-ai/claude-agent-sdk")
		s.liteFile = s.liteFile || s.kind == "py" && liteImportRe.MatchString(liteImportRe.in(l, ""))
		if s.kind == "js" {
			for _, m := range jsImportRe.FindAllStringSubmatch(jsImportRe.in(l, ""), -1) {
				s.aiSDKFile = s.aiSDKFile || npmPkg(m[1]) == "ai"
				s.aiFile = s.aiFile || aiModRe.MatchString(m[1])
				s.agentsFile = s.agentsFile || npmIndex[npmPkg(m[1])] == "openai-agents"
				s.piFile = s.piFile || piPkgRe.MatchString(m[1])
			}
		}
		if s.kind == "py" {
			if m := pyImportRe.FindStringSubmatch(pyImportRe.in(l, "")); m != nil {
				s.aiFile = s.aiFile || aiModRe.MatchString(m[1]+" "+m[2])
				s.pydFile = s.pydFile || strings.HasPrefix(m[1]+m[2], "pydantic_ai")
			}
		}
		if s.kind == "go" {
			if m := goImportRe.FindStringSubmatch(goImportRe.in(l, "")); m != nil {
				s.aiFile = s.aiFile || aiModRe.MatchString(m[1])
				s.bifrostFile = s.bifrostFile || m[1] == "github.com/maximhq/bifrost/core/schemas"
			}
		}
	}
	s.provDir = s.code && aiProviderDir(s.rel)
	if s.aiFile || s.provDir {
		s.out = append(s.out, Finding{File: s.rel, Kind: "ai-file"}) // marks the file AI-related; never output
	}
}

// readSDKNames collects the names the file binds to vendor SDKs.
func (s *fileScan) readSDKNames() {
	if s.code {
		s.own = ownNames(s.rel, s.kind, s.bind)
		s.params = paramNames(s.kind, s.lines)
		for _, c := range wrapClasses(s.kind, s.lines) {
			s.out = append(s.out, Finding{File: s.rel, Kind: "wrap-class", Match: c}) // read by resolve; never output
		}
		imports := s.bind
		if s.kind == "js" {
			imports = joinJSImports(s.bind)
		}
		s.sdk = sdkNames(s.kind, imports)
		s.carrierAs, s.carrierAsRe = carrierAliases(s.kind, imports, s.sdk)
		s.cloudAs = cloudAliases(s.kind, imports, s.sdk)
		if s.kind == "py" {
			s.liveKit = liveKitNames(s.bind)
			s.bindPlugins()
		}
		if s.kind == "py" && s.sdk["openai"] == "openai" {
			s.modBase = moduleBase(s.lines)
		}
		if len(s.sdk) > 0 {
			var alt []string
			for n := range s.sdk {
				alt = append(alt, regexp.QuoteMeta(n))
			}
			sort.Strings(alt)
			s.sdkCallRe = regexp.MustCompile(`\b(` + strings.Join(alt, "|") + `)((?:\.\w+)*)\(`)
			s.sdkDecoRe = regexp.MustCompile(`^\s*@(` + strings.Join(alt, "|") + `)\b`)
			// A factory returns or stores the vendor class to build the client
			// later (kotaemon _get_lc_class: "return ChatAnthropic").
			s.sdkFactoryRe = regexp.MustCompile(`^\s*(?:return\s+|[\w.]+\s*(?::\s*[^=]+)?=\s*)(` + strings.Join(alt, "|") + `)\s*$`)
			if s.kind == "py" {
				s.sdkRefRe = regexp.MustCompile(`(?:^\s*|[(,]\s*)(` + strings.Join(alt, "|") + `)((?:\.\w+)*\.a?(?:call|create))\s*[,)]`)
			}
		}
	}
}

// configKeys reads the settings that name a vendor by themselves: LiteLLM
// proxy models and callbacks, Spring AI and LangChain4j keys.
func (s *fileScan) configKeys() {
	s.proxyModel = map[int]string{}
	if s.kind == "config" { // Spring AI / LangChain4j credential properties (springAuto)
		s.proxyModel = liteProxyModels(s.lines)
		for i := range s.lines { // in line order: a map's own order changes from run to run
			id := s.proxyModel[i]
			// "anthropic/*" and ids of no known family: the prefix alone names the vendor
			pre, rest, _ := strings.Cut(id, "/")
			if mf, ok := classifyModel(id); ok && strings.Contains(s.lines[i], "{") && !strings.Contains(s.lines[i], `"`+id) && !strings.Contains(s.lines[i], "'"+id) {
				mf.File, mf.Line, mf.liteProxy = s.rel, i+1, true // {model: x, ...}: not a value the model rule below reads
				s.add(mf)
			} else if !ok && litePrefix[pre] != "" && (rest == "*" || modelCharset.MatchString(id) && !tokenish.MatchString(id) && !keyRe.MatchString(id)) {
				if rest != "*" && !looksRouted(rest) {
					id = pre + "/..." // could be a pasted key: never printed
				}
				s.add(Finding{File: s.rel, Line: i + 1, Kind: "model", Provider: litePrefix[pre], Match: id, liteProxy: true})
			}
		}
		for _, k := range springKeys(s.lines) {
			if k.voice != "" {
				s.add(Finding{File: s.rel, Kind: k.voice, spring: k.id}) // read by settleSpring; never output
				continue
			}
			if k.base != "" {
				b := Finding{File: s.rel, Line: k.line + 1, Kind: "sdk-base", Provider: k.base, Match: "spring-" + k.id}
				s.add(b) // read by resolve; never output
				continue
			}
			s.add(Finding{File: s.rel, Line: k.line + 1, Kind: "config-key", Provider: k.id, Match: k.key})
		}
	}
	if py := s.kind == "py"; py || s.kind == "config" {
		if all := strings.Join(s.lines, "\n"); strings.Contains(all, "callback") && strings.Contains(all, "litellm") {
			for _, c := range liteCallbacks(s.lines, py) {
				c.File = s.rel
				s.add(c)
			}
		}
	}
}

// pickRules keeps the rules whose literals occur somewhere in the file.
func (s *fileScan) pickRules() {
	// Only the rules whose literals occur somewhere in the file are tried on
	// its lines: a line is part of the file, so a rule absent from the file
	// matches none of them. (llm-key-store reads a line with its string
	// literals blanked; its literals hold no quote, so they are in the line.)
	joined := strings.Join(s.lines, "\n")
	jlow := foldLine(joined)
	// What a rule asks of the whole file is worked out once, on first use: asked
	// again on every line, a 500 KB file of client calls took half a minute.
	inFile := func(re *regexp.Regexp) func() bool {
		return sync.OnceValue(func() bool { return re.MatchString(joined) })
	}
	s.hasCloudClient, s.goOpenAIBedrock = inFile(cloudClientRe), inFile(goOpenAIBedrockRe)
	s.azureOther, s.azureOpen = inFile(azureOtherRe), inFile(azureOpenRe)
	s.goShared = inFile(goSharedRe)
	s.storesSet, s.aiOpenAI = inFile(storeSetRe), sync.OnceValue(func() bool { return aiSDKOpenAI(s.lines) })
	s.envLines = sync.OnceValue(func() (out []string) {
		for _, l := range s.lines {
			if envRefRe.MatchString(l) {
				out = append(out, l)
			}
		}
		return out
	})
	s.goFileCloud = sync.OnceValue(func() string { return goOptCloud(joined, s.sdk) })
	s.goFileBase = sync.OnceValue(func() string { // the first option.WithBaseURL(...) of the file
		if loc := goBaseOptRe.FindStringIndex(joined); loc != nil {
			return joined[loc[0]:min(len(joined), loc[1]+400)]
		}
		return ""
	})
	if s.code {
		s.libs = libClientsOf(s.rel, joined)
	}
	hit := rulesIn(joined, jlow) // in the order of ruleHints
	sigs := hit[len(vendorCalls):]
	calls := sigs[len(appSignals):]
	for i, vc := range vendorCalls {
		if hit[i] {
			s.fileVC = append(s.fileVC, vc)
		}
	}
	for k := range appSignals {
		if sigs[k] {
			s.fileSig = append(s.fileSig, k)
		}
	}
	for i, g := range genericCalls {
		if calls[i] {
			s.fileGC = append(s.fileGC, g)
		}
	}
	// The AI SDK's experimental_evaluate (dub's link check). "evaluate" is a
	// common name (Playwright's page.evaluate, mathjs), so only the name this
	// file imports it under from "ai" counts, and never as a method call.
	if s.kind == "js" && strings.Contains(joined, "experimental_evaluate") {
		for _, l := range joinJSImports(s.lines) {
			if m := aiEvaluateRe.FindStringSubmatch(l); m != nil {
				name := "experimental_evaluate"
				if m[1] != "" {
					name = m[1]
				}
				s.fileGC = append(s.fileGC, genericCall{re: regexp.MustCompile(`(?:^|[^.\w$])` + regexp.QuoteMeta(name) + `\(`), purpose: "evaluation", aiSDK: true})
			}
		}
	}
	if s.libs.jvmCohere {
		s.fileGC = append(s.fileGC, jvmCohereCalls(joined)...)
	}
}

// clientFactories: functions that build a vendor client, for calls in other
// files (importedFactory).
func (s *fileScan) clientFactories() {
	var fnAt []string // per line, the closest function defined on it or above
	for _, v := range s.out {
		if v.Kind != "vendor-call" || v.own != "" {
			continue
		}
		if fnAt == nil {
			fnAt = make([]string, len(s.lines))
			name := ""
			for k, l := range s.lines {
				if m := funcDefRe.FindStringSubmatch(l); m != nil {
					name = m[1] + m[2] + m[3] // a Go function has no name here: no rule looks one up
				}
				fnAt[k] = name
			}
		}
		if name := fnAt[v.Line-1]; name != "" {
			s.out = append(s.out, Finding{File: s.rel, Kind: "client-factory", Match: name, recv: v.Provider})
		}
	}
}

// markLocal marks the imports of a vector DB the file only opens locally.
func (s *fileScan) markLocal() {
	// Z1: a file whose only client of a vector DB is a local one (Milvus Lite,
	// embedded Qdrant) gives that vendor no place for its generic calls.
	for _, v := range s.out {
		if v.Kind == "vendor-call" || v.Kind == "endpoint" {
			delete(s.localIDs, v.Provider) // a cloud client next to the local one
		}
	}
	for i := range s.out {
		s.out[i].local = s.out[i].Kind == "import" && s.localIDs[s.out[i].Provider]
	}
}
