package scanner

import (
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// resolver attributes calls, models and flags to providers using what else is
// in the same file, then the repo. Unattributable findings are dropped
// (precision over recall).
type resolver struct {
	all []Finding

	// where a carrier SDK (openai, anthropic, google-genai) really goes (redirects)
	redir     map[string]map[string]string // file -> carrier -> first target, "*" = several
	direct    map[string]map[string]bool   // file -> carrier used directly
	imported  map[string]map[string]bool   // file -> carrier imports left in place
	repoRedir map[string]string            // carrier -> first target in the repo

	aiFiles map[string]bool   // files that reference an AI provider or library
	gwFile  map[string]string // file -> gateway
	gwRepo  string            // the gateway that is the product's only LLM client

	// the vendors that can place a call or a model (anchors)
	fileSet  map[string][]string // per file: anything naming a vendor except model ids
	fileCode map[string][]string // per file: imports, constructors, endpoints only
	repoSet  map[string]bool     // per repo: the same three
	repoAny  map[string]bool     // per repo, anything: for model ids only
	repoProd map[string]bool     // repoSet without dev code: places product calls
	resold   map[string]string   // "maker/model" id -> the reseller product code asks for it

	// the repo uses LiteLLM, init_chat_model, a "provider/model" splitter, Pydantic AI
	liteRepo, lcRepo, lcSplit, pydRepo, espRepo bool
	liteCall                                    bool            // product code calls LiteLLM
	liteVar                                     bool            // a product LiteLLM, CrewAI or DSPy call gets its model from somewhere else
	liteOpen                                    bool            // a product LiteLLM call takes its model from a variable
	mastraFile                                  map[string]bool // per file: a repo-wide rule took chatbox's model registry ids
}

// carriers: SDKs whose client can be pointed at another vendor.
var carriers = map[string]bool{"openai": true, "anthropic": true, "google-gemini": true}

func resolve(all []Finding) []Finding {
	r := &resolver{all: placeDefaults(settleSpring(settleVoices(all)))}
	r.factories()
	r.ownClasses()
	r.otherAgents()
	r.redirects()
	r.findAIFiles()
	r.gateways()
	r.anchors()
	r.libraries()
	var out []Finding
	for _, f := range r.all {
		if r.place(&f) && r.keep(f) {
			out = append(out, f)
		}
	}
	return sortUnique(out)
}

func (r *resolver) factories() {
	// A call on a client built by a function in another file of the repo goes
	// to the one vendor that function builds ("*": several, nothing moves).
	factories := map[string]string{}
	for _, f := range r.all {
		if f.Kind == "client-factory" && !f.Dev {
			if v := factories[f.Match]; v == "" || v == f.recv {
				factories[f.Match] = f.recv
			} else {
				factories[f.Match] = "*"
			}
		}
	}
	responsesSDK := false // @ai-sdk/openai 2.x or later declared: openai("model") uses the Responses API
	for _, f := range r.all {
		responsesSDK = responsesSDK || f.Kind == "ai-sdk-responses"
	}
	for i, f := range r.all {
		if v := factories[f.factory]; f.Kind == "call" && f.factory != "" && v != "" && v != "*" {
			r.all[i].traced, r.all[i].recv = true, v
		}
		if f.sdkResp && responsesSDK {
			r.all[i].Flags = append(r.all[i].Flags, "responses-store-default")
		}
	}
}

// ownClasses drops the calls on the app's own class with an SDK's name.
func (r *resolver) ownClasses() {
	// The app's own class with an SDK's name is that vendor's client only when
	// the repo declares it as a subclass of the SDK's class (Flowise's
	// ChatXAI extends @langchain/xai's ChatXAI, bench v0.3.0 V1).
	// ponytail: matched by class name repo-wide, not by import path; two own
	// classes of one name, one wrapping and one not, both count.
	wraps := map[string]bool{}
	for _, f := range r.all {
		wraps[f.Match] = wraps[f.Match] || f.Kind == "wrap-class"
	}
	kept := r.all[:0]
	for _, f := range r.all {
		if f.own == "" || wraps[f.own] {
			kept = append(kept, f)
		}
	}
	r.all = kept
}

// otherAgents drops the default OpenAI call of the Agents SDK when agents get another model provider.
func (r *resolver) otherAgents() {
	// ponytail: repo-wide. Any agent given another model provider drops every
	// Agents SDK run's OpenAI call; a repo mixing both keeps OpenAI "mentioned".
	agentsOther := false
	for _, f := range r.all {
		agentsOther = agentsOther || f.Kind == "agents-model" && !f.Dev
	}
	if agentsOther {
		kept := r.all[:0]
		for _, f := range r.all {
			if !f.agentRun {
				kept = append(kept, f)
			}
		}
		r.all = kept
	}

}

func (r *resolver) redirects() {
	// 1. A carrier SDK import (openai, anthropic, google-genai) belongs to the
	// vendor its client is redirected to, only when the same file shows the
	// redirect (base URL, AzureOpenAI, AnthropicBedrock, vertexai=True) and no
	// direct use of the SDK's own vendor. Declared dependencies never move.
	r.redir = map[string]map[string]string{}
	r.direct = map[string]map[string]bool{}
	r.repoRedir = map[string]string{}
	for _, f := range r.all {
		switch {
		case f.apart: // says nothing about the SDK's own client in the file
		case f.Kind == "vendor-call" && f.carrier != "":
			if r.redir[f.File] == nil {
				r.redir[f.File] = map[string]string{}
			}
			switch t := r.redir[f.File][f.carrier]; {
			case t == "":
				r.redir[f.File][f.carrier] = f.Provider
			case t != f.Provider:
				r.redir[f.File][f.carrier] = "*" // several targets: ambiguous, nothing moves
			}
			if r.repoRedir[f.carrier] == "" {
				r.repoRedir[f.carrier] = f.Provider
			}
		case f.Kind == "vendor-call" || f.Kind == "endpoint":
			set2(r.direct, f.File, f.Provider)
		}
	}
	for i := range r.all {
		f := &r.all[i]
		if t := r.redir[f.File][f.Provider]; f.Kind == "import" && t != "" && t != "*" && !r.direct[f.File][f.Provider] {
			if carriers[f.Provider] {
				f.Provider = t
			} else { // createMistral({ baseURL: "https://other.host" }): Mistral stays mentioned, but the calls in the file aren't its own
				f.moved = t != configEndpoint
			}
		}
	}

	r.imported = map[string]map[string]bool{}
	for _, f := range r.all {
		if f.Kind == "import" && carriers[f.Provider] {
			set2(r.imported, f.File, f.Provider)
		}
	}
}

func set2(m map[string]map[string]bool, a, b string) {
	if m[a] == nil {
		m[a] = map[string]bool{}
	}
	m[a][b] = true
}

func (r *resolver) findAIFiles() {
	// Files that reference any AI provider or AI library (for app-level
	// signals). Eval / example / CI code does not count.
	r.aiFiles = map[string]bool{}
	for _, f := range r.all {
		if (f.Provider != "" || f.Kind == "ai-file") && !f.Dev && !f.aiOnly {
			r.aiFiles[f.File] = true
		}
	}

}

func (r *resolver) gateways() {
	// A "vendor/model" id under a gateway belongs to the gateway (same file
	// first, then repo): the model's maker never receives the data. Repo-wide
	// only when the gateway, set up in product code, is the product's only LLM
	// client: next to other vendors (a model factory) or only in examples, a
	// model id or AI SDK call elsewhere does not say which one it goes to.
	r.gwFile = map[string]string{}
	otherLLM := false
	for _, f := range r.all {
		if f.Dev || f.Provider == "" {
			continue
		}
		// Table vendors only: an unlisted host ("endpoint:...") is any outbound
		// request (blob storage, the app's own API), not a second LLM client.
		if p := byID[f.Provider]; p != nil && (p.Kind == "llm" || p.Kind == "self-hosted") && !contains(gateways, f.Provider) &&
			(f.Kind == "import" || f.Kind == "vendor-call" || f.Kind == "endpoint") {
			otherLLM = true
		}
	}
	for _, f := range r.all {
		for _, g := range gateways {
			if f.Provider == g && f.Kind != "model" && f.Kind != "host" {
				if r.gwFile[f.File] == "" {
					r.gwFile[f.File] = g
				}
				if r.gwRepo == "" && !f.Dev && !otherLLM {
					r.gwRepo = g
				}
			}
		}
	}
	for i := range r.all {
		if !r.all[i].routed {
			continue
		}
		if g := r.gwFile[r.all[i].File]; g != "" {
			r.all[i].Provider = g
		} else if r.gwRepo != "" {
			r.all[i].Provider = r.gwRepo
		}
		if r.all[i].Provider != "" && r.all[i].Kind == "call" {
			r.all[i].cands, r.all[i].traced, r.all[i].multi = []string{r.all[i].Provider}, false, false
		}
	}

}

func (r *resolver) anchors() {
	// 2. Anchors, in line order. Per file: anything naming a vendor except model
	// ids. Per repo: only imports, constructors and endpoints; a model id, an
	// env name or a declared dependency never attributes code elsewhere.
	r.fileSet = map[string][]string{}
	r.repoSet, r.repoAny, r.repoProd = map[string]bool{}, map[string]bool{}, map[string]bool{}
	r.fileCode = map[string][]string{}
	for _, f := range r.all {
		// A host string is not a client: it never places a call or a model.
		// Nor does a model_provider= keyword: it names one call's vendor, not a client in the file.
		if f.Provider == "" || f.Kind == "flag" || f.Kind == "model" || f.Kind == "host" || kindOf(f.Provider) == "framework" || f.aiOnly || f.local || f.lcKw || f.espKw || f.moved {
			continue
		}
		if !contains(r.fileSet[f.File], f.Provider) {
			r.fileSet[f.File] = append(r.fileSet[f.File], f.Provider)
		}
		r.repoAny[f.Provider] = true
		if f.Kind == "import" || f.Kind == "vendor-call" || f.Kind == "endpoint" {
			r.repoSet[f.Provider] = true
			r.repoProd[f.Provider] = r.repoProd[f.Provider] || !f.Dev
			if !contains(r.fileCode[f.File], f.Provider) {
				r.fileCode[f.File] = append(r.fileCode[f.File], f.Provider)
			}
		}
	}
	r.resold = map[string]string{}
	for _, f := range r.all {
		if f.Kind == "model" && f.Provider == "" && !f.Dev && !f.text && strings.Contains(f.Match, "/") {
			if id := r.reseller(f.File, famByName[f.family]); id != "" {
				r.resold[f.Match] = id
			}
		}
	}
}

// libraries notes the model loaders that turn a "provider/model" id into a request.
func (r *resolver) libraries() {
	r.mastraFile = map[string]bool{} // per file: a repo-wide rule took chatbox's model registry ids
	for _, f := range r.all {
		r.mastraFile[f.File] = r.mastraFile[f.File] || f.Kind == "import" && f.Provider == "mastra" && !f.Dev
		r.pydRepo = r.pydRepo || f.Kind == "import" && !f.Dev && strings.HasPrefix(f.Match, "pydantic_ai")
		r.liteRepo = r.liteRepo || (f.Kind == "import" || f.Kind == "dependency") && f.Provider == "litellm" && !f.Dev || f.Kind == "lite-pin" && !f.Dev
		r.liteCall = r.liteCall || f.Kind == "call" && f.lite && !f.Dev
		r.liteVar = r.liteVar || f.Kind == "call" && f.liteVar && !f.Dev
		r.liteOpen = r.liteOpen || f.Kind == "call" && f.open && !f.Dev
		r.lcRepo = r.lcRepo || f.Kind == "call" && !f.Dev && (f.Match == "init_chat_model" || f.Match == "initChatModel")
		r.espRepo = r.espRepo || f.Kind == "esp-open" && !f.Dev
		r.lcSplit = r.lcSplit || f.Kind == "lc-split" && !f.Dev
	}
}

// pickIn: the vendor that receives a call with these candidates. The vendor
// itself wins over gateways: carrier imports pointed elsewhere were already
// re-attributed, so a vendor still in the file is used directly.
func (r *resolver) pickIn(repoSet map[string]bool, file string, cands []string, vendor string) string {
	if vendor != "" && contains(r.fileSet[file], vendor) {
		return vendor
	}
	for _, c := range cands {
		if contains(r.fileSet[file], c) {
			return c
		}
	}
	if vendor != "" && repoSet[vendor] {
		return vendor
	}
	for _, c := range cands {
		if repoSet[c] {
			return c
		}
	}
	return ""
}

var famByName = func() map[string]family {
	m := map[string]family{}
	for _, fm := range families {
		m[fm.name] = fm
	}
	return m
}()

// resolveModel uses anchors only: a model name alone never picks a vendor.
func (r *resolver) resolveModel(file, fam string, repo map[string]bool) string {
	fm := famByName[fam]
	if fm.def == "" { // open weights: same file only
		for _, c := range fm.cands {
			if contains(r.fileSet[file], c) {
				return c
			}
		}
		return ""
	}
	if id := r.reseller(file, fm); id != "" {
		return id
	}
	return r.pickIn(repo, file, fm.cands, fm.def)
}

// reseller: the reseller this file's code sends to, when the file names nobody else for the model.
func (r *resolver) reseller(file string, fm family) string {
	names := func(c string) bool { return contains(r.fileSet[file], c) }
	if fm.def == "" || names(fm.def) || slices.ContainsFunc(fm.cands, names) {
		return ""
	}
	for _, id := range r.fileCode[file] {
		if contains(resellers, id) {
			return id
		}
	}
	return ""
}

// firstLLMIn: the first AI vendor of a file. One that only hears or speaks comes last: a voice agent names it first,
// and the prompt goes to the model.
func firstLLMIn(set map[string][]string, file string) string {
	voice := ""
	for _, id := range set[file] {
		if kindOf(id) != "llm" {
			continue
		}
		if !voiceOnly[id] {
			return id
		}
		if voice == "" {
			voice = id
		}
	}
	return voice
}

var voiceOnly = map[string]bool{"assemblyai": true, "azure-speech": true, "cartesia": true, "deepgram": true, "elevenlabs": true, "fishaudio": true,
	"google-speech": true, "google-tts": true, "heygen": true, "simli": true, "soniox": true, "speechify": true, "speechmatics": true, "transcribe": true}

// redirected: an OpenAI / Anthropic-shaped call in a file whose client
// points at another vendor (repo-wide fallback: redirectedRepo).
func (r *resolver) redirected(f *Finding) string {
	if f.lite && f.named {
		return "" // LiteLLM sends it itself, whatever client stands next to it in the file
	}
	for _, c := range []string{"openai", "anthropic"} {
		if !contains(f.cands, c) {
			continue
		}
		if t := r.redir[f.File][c]; t != "" && t != "*" && !r.direct[f.File][c] && !r.imported[f.File][c] {
			return t
		}
	}
	return ""
}

// place gives the finding its vendor. It returns false for one that says nothing.
func (r *resolver) place(f *Finding) bool {
	if f.lcKw && !r.lcRepo || f.espKw && !r.espRepo {
		return false
	}
	switch f.Kind {
	case "model":
		r.placeModel(f)
		return !f.lcDefault || f.Provider == "openai"
	case "call":
		r.placeCall(f)
	case "region":
		r.placeRegion(f)
	case "flag", "prompt-field":
		if f.Provider == "" {
			f.Provider = firstLLMIn(r.fileSet, f.File)
		} else if f.tmpl && f.Match != "trace-hide-ignored" || f.Dev || !r.repoAny[f.Provider] { // a vendor's own setting says how, never that the vendor is used; a test's says nothing, a template's only that its spelling is wrong for everyone who copies it
			return false
		}
	}
	return true
}

func (r *resolver) pointedElsewhere(file string) bool {
	for _, to := range r.redir[file] {
		if byID[to] != nil {
			return true
		}
	}
	return false
}

// onlyLite: the product has no client of its own for another AI vendor.
func (r *resolver) onlyLite(vendor string) bool {
	for id, prod := range r.repoProd {
		if k := kindOf(id); prod && id != vendor && (k == "llm" || k == "self-hosted") {
			return false
		}
	}
	return true
}

// routerRepo: the product also sends to a router, which takes "maker/model" ids too.
func (r *resolver) routerRepo() bool {
	sends := func(id string) bool { return r.repoProd[id] }
	return slices.ContainsFunc(gateways, sends) || slices.ContainsFunc(resellers, sends)
}

// onlyHost: no other vendor or local runtime that serves models is in the file.
func (r *resolver) onlyHost(file, id string) bool {
	for _, v := range r.fileSet[file] {
		if k := kindOf(v); v != id && (k == "llm" || k == "self-hosted") {
			return false
		}
	}
	return true
}

// embedRe: embedding and ranking models on the hosts' lists that code often runs on its own machine, under the same name.
var embedRe = regexp.MustCompile(`(?i)bert|\bbge-|\bgte-|\be5-|embed|rank|\buae-`)

// hostElsewhere: the product's only host of other makers' models, when its list of ended models has this exact id. The model
// then stands in another file than the client: a constant, the default of a request schema.
// ponytail: repo-wide, the import between the two files is not followed. A second host anywhere, even only its key, and
// nobody gets the model. A model still on offer stays unplaced, we have no list of those.
func (r *resolver) hostElsewhere(id string) string {
	if embedRe.MatchString(id) {
		return ""
	}
	for _, host := range endedHosts {
		if !r.repoProd[host] || !r.onlyLite(host) || !endedAt(host, id) {
			continue
		}
		for v := range r.repoAny {
			// a declared openai package, or OPENAI_API_KEY, is no second host: the client for this one is often built with it
			if k := kindOf(v); v != host && !carriers[v] && (k == "llm" || k == "self-hosted") {
				return ""
			}
		}
		return host
	}
	return ""
}

func (r *resolver) placeModel(f *Finding) {
	if f.ownModel {
		return
	}
	if f.setRoute {
		f.Provider = famByName[f.family].def
	}
	// A LiteLLM "provider/model" id in product code or shipped settings
	// of a repo that imports LiteLLM is where LiteLLM sends the prompt
	// (aider's cohere_chat/command-a-03-2025 in model-settings.yml, its
	// calls are litellm.completion(**kwargs); v0.4.2 R2). ponytail: what
	// the app can reach, like a provider registry, not what a deployment
	// picks; bare ids (gpt-4o) stay model mentions.
	// Help text and placeholders are not settings (strix's "e.g.
	// 'anthropic/claude-opus-4-7'"); openai/ is LiteLLM's route to any
	// OpenAI-compatible server, so it names OpenAI only for an OpenAI
	// model (TrendRadar's openai/deepseek-chat is DeepSeek's API).
	// A proxy config needs no litellm import, and its bare ids go to their maker.
	// An entry with its own address (MoneyPrinterTurbo's default_base_url of a reseller) is no LiteLLM route.
	ownAddr := f.entryURL && f.entry != liteVendor(f.Match)
	// CrewAI and DSPy take the same ids without LiteLLM in the repo. There only the default of a model setting counts.
	byCall := !r.liteRepo && f.setting && r.liteVar && !r.routerRepo()
	if pre, rest, _ := strings.Cut(f.Match, "/"); ((r.liteRepo || byCall) && rest != "" || f.liteProxy) && !ownAddr && !f.Dev && !f.text &&
		(!strings.HasSuffix(pre, "openai") || modelFamily(rest) == "openai" || f.liteProxy && rest == "*") {
		if id := liteVendor(f.Match); id != "" {
			f.Provider, f.liteRoute, f.byCall = id, true, byCall && !f.liteProxy
		} else if f.liteProxy && f.family == "" && f.Provider != "" {
			f.liteRoute = true
		}
	}
	// A bare id that is the default of a model setting is what a LiteLLM call
	// with a variable gets (BowerBot's model: str = "gpt-4.1"), as long as no
	// other AI client in the product could be the one that reads it.
	if id := liteVendor(f.Match); f.setting && r.liteRepo && r.liteOpen && id != "" && !f.liteRoute && !f.Dev && !f.text && r.onlyLite(id) {
		f.Provider, f.liteRoute = id, true
	}
	if f.pairRoute && r.liteRepo && r.liteCall && !f.Dev && !f.text {
		f.Provider, f.liteRoute = famByName[f.family].def, true
	}
	// The same for LangChain: a "provider:model" id in product code of a
	// repo that calls init_chat_model / initChatModel is what it hands
	// to the model loader (chat-langchain kept them in a ModelConfig
	// table and passed .id; outside feedback 12-22). "provider/model"
	// only with a load_chat_model helper that splits on "/". Lookup
	// keys, prose, help text and dev paths stay mentions.
	if id := lcVendor(f.Match, r.lcSplit); r.lcRepo && id != "" && !f.liteRoute && !f.Dev && !f.text && f.lcVal &&
		(f.Provider == "" || f.Provider == id) {
		f.Provider, f.lcRoute = id, true
	}
	// Pydantic AI takes the same "provider:model" ids (Agent("anthropic:claude-...")).
	if id := pydVendor(f.Match); r.pydRepo && id != "" && !f.liteRoute && !f.lcRoute && !f.Dev && !f.text && f.lcVal &&
		(f.Provider == "" || f.Provider == id) {
		f.Provider, f.pydRoute = id, true
	}
	// Mastra's model router takes "provider/model" ids (model: 'openai/gpt-4.1')
	// in the file that builds the agent.
	if id := mastraVendor(f.Match); r.mastraFile[f.File] && id != "" && !f.liteRoute && !f.lcRoute && !f.pydRoute && !f.Dev && !f.text && f.lcVal &&
		(f.Provider == "" || f.Provider == id) {
		f.Provider, f.msRoute = id, true
	}
	// Oracle's OCI takes the same maker-prefixed ids as Bedrock.
	if f.Provider == "bedrock" && contains(r.fileSet[f.File], "oci-genai") && !contains(r.fileSet[f.File], "bedrock") {
		f.Provider = "oci-genai"
	}
	if (f.Provider == "" || f.routed && !f.liteRoute && !f.lcRoute && !f.pydRoute && !f.msRoute) && r.placeEntry(f) {
		return
	}
	if f.Provider == "" {
		f.Provider = r.resolveModel(f.File, f.family, r.repoAny)
		if f.Provider == "bedrock" && strings.HasPrefix(f.Match, famByName[f.family].def+"/") {
			f.Provider = "" // anthropic/claude-...: a reseller's id, Bedrock writes anthropic.claude-...
		}
		// The same "openai/gpt-4o-mini" in a settings file: the maker's own API does not take the id with its name in front.
		if id := r.resold[f.Match]; id != "" && f.Provider == famByName[f.family].def && !contains(r.fileSet[f.File], f.Provider) {
			f.Provider = id
		}
		if k := kindOf(f.Provider); f.loaded && k == "llm" && f.Provider != "huggingface" || (f.family == "together" || f.family == "groq") && !r.onlyHost(f.File, f.family) {
			f.Provider = "" // weights loaded here, or a name any host in the file could serve
			return
		}
		if f.Provider == "" && f.lcVal && !f.Dev && !f.text && !f.loaded && famByName[f.family].def == "" {
			if f.Provider = r.hostElsewhere(f.Match); f.Provider != "" {
				return
			}
		}
		// Model id only: the family's vendor is "mentioned", never when
		// the file already uses another LLM vendor, or points an SDK at a
		// known vendor of any kind (You.com serves kimi-k3).
		if fm := famByName[f.family]; f.Provider == "" && fm.def != "" && firstLLMIn(r.fileSet, f.File) == "" && !r.pointedElsewhere(f.File) {
			f.Provider = fm.def
		}
	}
}

func (r *resolver) placeCall(f *Finding) {
	// A vendor set up only in examples / scripts / evals never places a
	// product call made elsewhere (a "google/..." id is not OpenRouter's
	// because an example uses OpenRouter).
	rs := r.repoSet
	if !f.Dev {
		rs = r.repoProd
	}
	var fromModel string
	if f.family != "" {
		fromModel = r.resolveModel(f.File, f.family, rs)
	}
	switch t := r.redirected(f); {
	case t != "":
		f.Provider = t
	case f.traced: // the receiver was built from this vendor's client (or another one)
		f.Provider = ""
		if contains(f.cands, f.recv) {
			f.Provider = f.recv
		}
	case f.fileOnly || f.multi && len(f.cands) > 1: // the client's own import / constructor / endpoint in this file
		f.Provider = ""
		for _, c := range append([]string{fromModel}, f.cands...) {
			if contains(f.cands, c) && contains(r.fileCode[f.File], c) {
				f.Provider = c
				break
			}
		}
	case len(f.cands) == 1:
		f.Provider = f.cands[0]
	case fromModel != "" && (f.cands == nil || contains(f.cands, fromModel)):
		f.Provider = fromModel
	case f.cands == nil && f.lite: // litellm.completion(**kwargs): the request's model picks the vendor (#63)
		f.Provider = ""
	case f.cands == nil: // an env name in the file is not enough to place a call
		f.Provider = firstLLMIn(r.fileCode, f.File)
		if f.Provider == "" && r.gwRepo != "" { // AI SDK call routed by a repo-wide gateway
			f.Provider = r.gwRepo
		}
	default:
		f.Provider = r.pickIn(rs, f.File, f.cands, "")
		if f.Provider == "" {
			f.Provider = redirectedRepo(r.repoRedir, f.cands)
		}
	}
	if f.Provider != fromModel && f.Provider != r.gwRepo && !contains(r.fileSet[f.File], f.Provider) && !rs[f.Provider] && len(f.cands) != 1 && !f.named {
		f.Provider = ""
	}
	// A single-vendor call shape (invoke_model, replicate.run) still needs
	// an import, constructor or endpoint of that vendor in the repo, unless
	// the call itself names it (init_chat_model("anthropic:claude-...")).
	if len(f.cands) == 1 && !rs[f.Provider] && !f.named {
		f.Provider = ""
	}
}

func (r *resolver) placeRegion(f *Finding) {
	f.Provider = r.pickIn(r.repoSet, f.File, f.cands, "")
	if f.named && r.repoSet[f.cands[0]] { // the setting's name says which vendor
		f.Provider = f.cands[0]
	} else if !contains(r.fileSet[f.File], f.Provider) {
		f.Provider = ""
	}
}

// keep: a finding that says something about the product.
func (r *resolver) keep(f Finding) bool {
	// An AI SDK / LiteLLM call whose vendor is unknown is still an AI call
	// site: keep it so its tool and data flags feed the questionnaire.
	app := appLevel[f.Kind] || (f.Kind == "call" && f.cands == nil)
	if f.Provider == "" && !app {
		return false
	}
	if f.aiOnly && f.Provider != "" && !r.aiFiles[f.File] {
		return false // catch-all unlisted host outside AI-related code
	}
	if f.Provider == "" && f.Dev && !repoLevel[f.Kind] {
		return false // app-level facts from eval / example / CI code are not the product
	}
	if f.Provider == "" && (f.aiOnly || f.Kind == "prompt-logging" || f.Kind == "call") && !r.aiFiles[f.File] {
		return false // only AI-related files
	}
	return true
}

// sortUnique sorts by file, line, provider, kind and match, and drops exact duplicates.
func sortUnique(out []Finding) []Finding {
	sort.SliceStable(out, func(a, b int) bool {
		x, y := out[a], out[b]
		if x.File != y.File {
			return x.File < y.File
		}
		if x.Line != y.Line {
			return x.Line < y.Line
		}
		if x.Provider != y.Provider {
			return x.Provider < y.Provider
		}
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		return x.Match < y.Match
	})
	// Drop exact duplicates.
	dedup := []Finding{}
	for i, f := range out {
		if i > 0 {
			p := out[i-1]
			if p.File == f.File && p.Line == f.Line && p.Provider == f.Provider && p.Kind == f.Kind && p.Match == f.Match && p.Model == f.Model { // two nodes of a one-line n8n export differ only in the model
				dedup[len(dedup)-1].compared = dedup[len(dedup)-1].compared && f.compared // m === "x" ? "x" : y
				continue
			}
		}
		dedup = append(dedup, f)
	}
	return dedup
}

// redirectedRepo: the repo-wide redirect target for a carrier-shaped call.
func redirectedRepo(repoRedir map[string]string, cands []string) string {
	for _, c := range []string{"openai", "anthropic"} {
		if contains(cands, c) && repoRedir[c] != "" {
			return repoRedir[c]
		}
	}
	return ""
}

// placeDefaults moves an OpenAI / Anthropic client whose code names no address
// to where the repo says it goes: to Amazon Bedrock when its model ids exist
// only there ("us.openai.gpt-5.6-sol"), or to the one vendor the repo's env
// template or deploy config sets as the SDK's base URL (OPENAI_BASE_URL). A
// setting counts for the package it sits in and the packages below it: the
// .env.example of tools/compare says nothing about the product next to it.
// A plain id of the SDK's own vendor in the same file ("gpt-5.5") keeps the
// client where it is: Bedrock does not take it.
// ponytail: a base URL set only on the server is not in the repo; such a client
// with a plain or no model id still reads as the SDK's vendor.
func placeDefaults(all []Finding) []Finding {
	type key struct{ file, sdk string }
	onBedrock, own := map[key]bool{}, map[key]bool{} // file "" = the repo's product code
	base := map[key]string{}                         // file, or package folder with a trailing "/", sdk -> target, "*" = several
	configBase := func(file, sdk string) string {    // the closest package with a setting wins
		for dir := path.Dir(file); ; dir = path.Dir(dir) {
			if t := base[key{dir + "/", sdk}]; t != "" || dir == "." {
				return t
			}
		}
	}
	bedrockClient := false
	kept := all[:0]
	for _, f := range all {
		switch {
		case f.Kind == "sdk-base":
			k := key{f.pkg + "/", f.Match}
			if f.fileOnly { // set in code: only for the clients of that file
				k.file = f.File
			}
			if t := base[k]; (!f.Dev || f.fileOnly) && (t == "" || t == f.Provider) {
				base[k] = f.Provider
			} else if !f.Dev || f.fileOnly {
				base[k] = "*"
			}
			continue // internal
		case f.Kind == "model" && !f.text:
			for _, sdk := range []string{"openai", "anthropic"} {
				set := own
				if f.Provider == "bedrock" && strings.Contains(f.Match, sdk+".") {
					set = onBedrock
				} else if f.Provider != "" || f.family != sdk || f.routed {
					continue
				}
				set[key{f.File, sdk}] = true
				if !f.Dev {
					set[key{"", sdk}] = true
				}
			}
		case !f.Dev && f.Provider == "bedrock" && (f.Kind == "vendor-call" || f.Kind == "import" || f.Kind == "endpoint"):
			bedrockClient = true
		}
		kept = append(kept, f)
	}
	all = kept
	moved := map[key]string{}
	for i := range all {
		f := &all[i]
		sdk := f.defEP
		if sdk == "" {
			continue
		}
		file, repo := key{f.File, sdk}, key{"", sdk}
		to, why := "", "with a Bedrock model id"
		t := base[key{f.File, sdk}]
		if t == "" {
			t = configBase(f.File, sdk)
		}
		if sdk == claudeCode || sdk == "google-gemini" || strings.HasPrefix(sdk, "spring-") {
			maker := strings.TrimPrefix(sdk, "spring-")
			if sdk == claudeCode {
				maker = "anthropic"
				if t == "" {
					t = configBase(f.File, maker) // ANTHROPIC_BASE_URL
				}
			}
			if p := byID[t]; p != nil && p.Kind == "llm" && t != maker && f.Provider == maker {
				f.Provider, f.carrier, f.Match = t, maker, f.Match+", moved there by the repo's config"
				moved[key{f.File, maker}] = t
			}
			continue
		}
		switch {
		case own[file]:
			if p := byID[t]; p != nil && p.Kind == "llm" && t != "bedrock" {
				to = t
			}
		case onBedrock[file], onBedrock[repo] && !own[repo] && !bedrockClient && !f.Dev:
			to = "bedrock"
		default:
			if p := byID[t]; p != nil && p.Kind == "llm" {
				to = t
			}
		}
		if to == "" || to == sdk || f.Provider != sdk && f.Provider != configEndpoint {
			continue
		}
		if to != "bedrock" || !onBedrock[file] && !onBedrock[repo] {
			why = "base URL set in the repo's config"
		}
		f.Match = strings.TrimSuffix(strings.TrimSuffix(f.Match, " base URL set by configuration"), " (endpoint may be overridden by config)") + ", " + why
		f.Provider, f.carrier, f.Flags, f.agentRun = to, sdk, remove(f.Flags, "endpoint-override"), false
		moved[file] = to
	}
	for i := range all { // functions that hand out that client (calls in other files)
		if f := &all[i]; f.Kind == "client-factory" && (f.recv == "openai" || f.recv == "anthropic" || f.recv == "google-gemini" || f.recv == configEndpoint) {
			for _, sdk := range []string{"openai", "anthropic", "google-gemini"} {
				if to := moved[key{f.File, sdk}]; to != "" && (f.recv == sdk || f.recv == configEndpoint) {
					f.recv = to
				}
			}
		}
	}
	return all
}
