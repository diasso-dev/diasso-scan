package scanner

import (
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// isAnchor: evidence that confirms a vendor receives data. A constructor or
// call to a known SDK, or a known vendor host, in product code. Tracing
// vendors switch on from env alone, so their env names in product code or
// committed (non-template) config also count.
func isAnchor(f Finding) bool {
	if f.Dev || f.Provider == "" {
		return false
	}
	switch f.Kind {
	case "vendor-call", "endpoint", "call":
		return true
	case "model":
		return f.liteRoute || f.lcRoute || f.pydRoute || f.msRoute || f.setRoute
	case "env":
		return kindOf(f.Provider) == "observability" && !f.tmpl
	}
	return false
}

// repoLevel kinds come from the presence of a file, not from product code.
var repoLevel = map[string]bool{"lockfile": true, "codeowners": true, "dependency-updater": true}

// appLevel kinds describe the application, not a vendor; they are kept
// without a provider.
var appLevel = map[string]bool{
	"prompt-logging": true, "prompt-field": true, "consumer-endpoint": true, "hardcoded-key": true,
	"lockfile": true, "codeowners": true, "dependency-updater": true, "outbound-host": true, "db-key-column": true,
}

func init() {
	for _, s := range appSignals {
		appLevel[s.kind] = true
	}
}

func summarize(fs []Finding) []Provider {
	m := map[string]*Provider{}
	anchored, prod := map[string]bool{}, map[string]bool{}
	seen := map[string][]string{} // kinds of evidence, for the "mentioned" reason
	// Customer key, decided per vendor from structure: the repo has a
	// per-customer LLM key store, and every client of this vendor in product
	// code is built with a key passed in at run time. Any sign of the server's
	// own use (a client built with its env key or the SDK default, code that
	// reads the vendor's env key, a request to its host) keeps it a
	// subprocessor: that is the default.
	keyStore, ctor, ownUse := false, map[string]bool{}, map[string]bool{}
	cfgOnly := map[string]bool{} // every product client of the vendor is a config-addressed provider class
	for _, f := range fs {
		if f.Provider != "" {
			anchored[f.Provider] = anchored[f.Provider] || isAnchor(f)
			prod[f.Provider] = prod[f.Provider] || !f.Dev
		}
		keyStore = keyStore || (f.Kind == "llm-key-store" && !f.Dev)
		if f.Dev || f.Provider == "" {
			continue
		}
		if f.Kind == "vendor-call" {
			cfgOnly[f.Provider] = f.cfgClass && (!ctor[f.Provider] || cfgOnly[f.Provider])
		}
		ctor[f.Provider] = ctor[f.Provider] || f.Kind == "vendor-call"
		if f.Kind == "env" && f.envRead || f.Kind == "vendor-call" && !f.byok || f.Kind == "endpoint" {
			ownUse[f.Provider] = true
		}
	}
	// Models called outside the product (scripts, notebooks, examples): a call there stops working on the same day.
	// Only a file with a client call of the same vendor counts, not a list of names.
	devCall, devModels := map[string]bool{}, map[string]map[string]string{}
	for _, f := range fs {
		if f.Dev && (f.Kind == "vendor-call" || f.Kind == "call" || f.Kind == "endpoint") {
			devCall[f.Provider+" "+f.File] = true
		}
	}
	for _, f := range fs {
		m := f.Model
		if f.Kind == "model" {
			m = f.Match
		}
		if !f.Dev || m == "" || f.compared || f.Provider == "" || !devCall[f.Provider+" "+f.File] {
			continue
		}
		if devModels[f.Provider] == nil {
			devModels[f.Provider] = map[string]string{}
		}
		if devModels[f.Provider][m] == "" {
			devModels[f.Provider][m] = f.File
		}
	}
	sent := map[string]bool{} // models that product code does more with than compare
	for _, f := range fs {
		if !f.Dev && !f.compared && (f.Kind == "model" || f.Kind == "call") {
			sent[f.Provider+" "+either(f.Kind == "call", f.Model, f.Match)] = true
		}
	}
	set, devSet := map[string]bool{}, map[string]bool{} // short Claude names the code sets as the model, see datedModels
	for _, f := range fs {
		if f.set || f.Kind == "call" && f.Model != "" {
			in := set
			if f.Dev {
				in = devSet
			}
			in[f.Provider+" "+either(f.Kind == "call", f.Model, f.Match)] = true
		}
	}
	devFile := map[string]bool{}
	springOnly := map[string]bool{} // all stated purposes come from Spring AI's voice models: what the model names say counts too
	for _, f := range fs {
		if f.Provider == "" {
			continue
		}
		p := m[f.Provider]
		if p == nil {
			p = newProvider(f.Provider)
			m[f.Provider] = p
		}
		seen[f.Provider] = addU(seen[f.Provider], evidenceWord(f))
		p.Evidence++
		p.Files = addU(p.Files, f.File)
		devFile[f.File] = devFile[f.File] || f.Dev
		if f.Dev && prod[f.Provider] {
			continue // details come from product code when there is any
		}
		if f.Purpose != "" {
			p.Purposes = addU(p.Purposes, f.Purpose)
			if only, seen := springOnly[f.Provider]; !seen || only {
				springOnly[f.Provider] = f.spring != ""
			}
		}
		if f.Kind == "model" {
			p.Models = addU(p.Models, f.Match)
			if f.libNote != "" && !strings.Contains(p.Note, "It uses its default there, "+f.Match) {
				p.Note = strings.TrimSpace(p.Note + " " + f.libNote)
			}
			if f.lcDefault && !strings.Contains(p.Note, lcOpenAIModel) {
				p.Note = strings.TrimSpace(p.Note + " LangChain's OpenAI() is called without a model at " + f.File + ":" + strconv.Itoa(f.Line) + ". It uses its default there, " + lcOpenAIModel + ".")
			}
		}
		if f.Model != "" && f.Kind == "call" {
			p.Models = addU(p.Models, f.Model)
		}
		if f.Region != "" {
			p.Regions = addU(p.Regions, f.Region)
		}
		if f.Kind == "endpoint" {
			p.Endpoints = addU(p.Endpoints, f.Match)
		}
		for _, d := range f.Data {
			p.DataCategories = addU(p.DataCategories, d)
		}
		for _, fl := range f.Flags {
			p.Flags = addU(p.Flags, fl)
		}
		if f.Kind == "flag" {
			p.Flags = addU(p.Flags, f.Match)
		}
	}
	out := []Provider{}
	for id, p := range m {
		switch {
		case anchored[id] && keyStore && kindOf(id) == "llm" && ctor[id] && !ownUse[id]:
			p.Tier = TierCustomerKey
			p.Reason = "client built only with a key passed in at run time, and the code stores per-customer LLM keys"
		case anchored[id] && cfgOnly[id] && kindOf(id) == "llm" && !ownUse[id]:
			p.Tier = TierCustomerKey
			p.Reason = "a provider class named for this vendor, with the address and key from admin configuration: the customer's own account"
		case anchored[id] && strings.HasPrefix(id, "endpoint:"):
			p.Tier = TierUnlisted
		case anchored[id]:
			p.Tier = TierCalled
		default:
			p.Tier = TierMentioned
			sort.Strings(seen[id])
			p.Reason = strings.Join(seen[id], ", ") + " only; no client call found in product code"
			if !prod[id] {
				p.Reason = "only in eval / example / script / CI code"
			}
		}
		p.Subprocessor = p.Tier == TierCalled && p.Kind != "framework" && p.Kind != "self-hosted" && !IsLocal(id)
		if id == "deepgram" && p.Subprocessor && !contains(p.Flags, "train-opt-out") && !contains(p.Flags, "train-opt-out-var") {
			p.Flags = addU(p.Flags, "train-default")
		}
		if p.Subprocessor && slices.ContainsFunc(p.Models, keptModel) {
			p.Flags = addU(p.Flags, "model-kept-30d")
		}
		if contains(p.Flags, "endpoint-override") {
			p.Note = strings.TrimSpace(p.Note + " Endpoint may be overridden by config: a base-URL setting can send these calls elsewhere; check where it points in each environment.")
		}
		if len(p.Purposes) == 0 {
			p.Purposes = []string{defaultPurpose(p)}
		} else if springOnly[id] {
			rest := *p
			rest.Models = slices.DeleteFunc(slices.Clone(p.Models), func(m string) bool { return springVoiceRange[m] != "" })
			if d := defaultPurpose(&rest); !strings.Contains(d, "not determined") {
				p.Purposes = addU(p.Purposes, d)
			}
		}
		for _, s := range []*[]string{&p.Purposes, &p.Models, &p.Regions, &p.Endpoints, &p.DataCategories, &p.Flags, &p.Files} {
			if *s == nil {
				*s = []string{}
			}
			sort.Strings(*s)
		}
		if p.Subprocessor {
			p.Shutdowns = shutdowns(id, slices.DeleteFunc(datedModels(p.Models, func(m string) bool { return set[id+" "+m] }),
				func(m string) bool { return prod[id] && !sent[id+" "+m] }))
			for _, m := range p.Models { // said once, about the product
				if !prod[id] || sent[id+" "+m] {
					delete(devModels[id], m)
				}
			}
		}
		maps.DeleteFunc(devModels[id], func(m, _ string) bool { return shortClaudeID(m) != "" && !devSet[id+" "+m] })
		p.Shutdowns = append(p.Shutdowns, devShutdowns(id, devModels[id])...)
		if id == "openai" {
			liveKitNamed(p.Shutdowns, fs)
			p.Shutdowns = append(p.Shutdowns, translationsEnded(p, fs)...)
		}
		if id == "assemblyai" {
			p.Shutdowns = append(p.Shutdowns, voiceAgentEnded(p, fs)...)
		}
		if id == "github-models" {
			p.Shutdowns = append(p.Shutdowns, ghEnded(p, fs)...)
		}
		sort.SliceStable(p.Files, func(a, b int) bool { return !devFile[p.Files[a]] && devFile[p.Files[b]] }) // product files first (#46)
		out = append(out, *p)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Subprocessor != out[b].Subprocessor {
			return out[a].Subprocessor
		}
		return out[a].Name < out[b].Name
	})
	return out
}

// Key-named database columns (bench Q1): a Django CharField / TextField in a
// models file, a SQLAlchemy Column, a Prisma String field. ponytail: the field
// name is the only signal (api_key, apiKey, x_api_token, openai_secret_key;
// a bare token or client_secret is a login or OAuth value, left out); the
// report lists them under AI-32 only when the repo uses an AI vendor.
var (
	djangoColRe  = regexp.MustCompile(`^\s*(\w+)\s*=\s*models\.(?:CharField|TextField|BinaryField)\(`)
	sqlaColRe    = regexp.MustCompile(`^\s*(\w+)\s*(?::\s*Mapped\[[^\]]*\])?\s*=\s*(?:\w+\.)?(?:Column|mapped_column)\(`)
	prismaColRe  = regexp.MustCompile(`^\s*(\w+)\s+String\??(?:\s|$)`)
	sqlColRe     = regexp.MustCompile(`(?i)^\s*"?(\w+)"?\s+(?:text|bytea|varchar|character\s+varying|n?char|blob|clob|string|json|jsonb)\b`)
	pgExtRe      = regexp.MustCompile(`(?i)\bCREATE\s+EXTENSION\s+(?:IF\s+NOT\s+EXISTS\s+)?"?vector\b`)
	keyColNameRe = regexp.MustCompile(`(?i)(?:api_?key|api_?token|secret_?key)$`)
)

// keyColumn returns "api_key (Django field)" for a key-named column, or "".
func keyColumn(rel, kind, line string) string {
	var m []string
	orm := ""
	switch {
	case kind == "py" && strings.Contains(rel, "models"):
		if m = djangoColRe.FindStringSubmatch(line); m != nil {
			orm = "Django"
		}
	case strings.HasSuffix(rel, ".prisma"):
		if m = prismaColRe.FindStringSubmatch(line); m != nil {
			orm = "Prisma"
		}
	case kind == "sql":
		if m = sqlColRe.FindStringSubmatch(line); m != nil {
			orm = "SQL"
		}
	}
	if m == nil && kind == "py" {
		if m = sqlaColRe.FindStringSubmatch(line); m != nil {
			orm = "SQLAlchemy"
		}
	}
	if m == nil || !keyColNameRe.MatchString(m[1]) {
		return ""
	}
	return m[1] + " (" + orm + " field)"
}

// IsLocal: a table entry that runs in your own infrastructure (pgvector).
func IsLocal(id string) bool { return byID[id] != nil && byID[id].Local }

// newProvider starts a summary from the table or a synthetic endpoint id.
func newProvider(id string) *Provider {
	if d := byID[id]; d != nil {
		return &Provider{ID: d.ID, Name: d.Name, Kind: d.Kind, Note: d.Note}
	}
	host := strings.TrimPrefix(id, "endpoint:")
	if id == configEndpoint {
		return &Provider{ID: id, Name: "OpenAI-compatible endpoint set by configuration", Kind: "llm",
			Note: "The client's base URL is set by configuration (a variable, setting or env var), so the code does not show which vendor receives the data. Name the vendor(s) it is set to in each environment."}
	}
	if c, ok := catalogHosts[host]; ok {
		return &Provider{ID: id, Name: c.Name + " (" + host + ", named from the models.dev catalog)", Kind: "llm",
			Note: "An AI client is pointed at this host. The scanner's own table does not list it; the public models.dev catalog names its operator as " + c.Name + ". Confirm the company."}
	}
	return &Provider{ID: id, Name: "Unlisted AI endpoint " + host, Kind: "llm",
		Note: "An OpenAI / Anthropic-compatible client is pointed at this host, which is not in the scanner's vendor table. Name the company that operates it."}
}

// evidenceWord names a kind of evidence in the "mentioned" reason.
func evidenceWord(f Finding) string {
	switch f.Kind {
	case "model":
		return "model ids"
	case "env":
		if f.tmpl {
			return "env template names"
		}
		return "env var names"
	case "import":
		return "imports"
	case "dependency":
		return "declared dependencies"
	case "config-key":
		return "config keys"
	case "flag":
		return "settings"
	case "host":
		return "host strings (not a request)"
	}
	return f.Kind + " findings"
}

// servicePurpose: AI services that are not chat LLMs.
var servicePurpose = map[string]string{"llamacloud": "document parsing / extraction / indexing", "elevenlabs": "text-to-speech / speech AI",
	"azure-docintel": "document parsing / OCR", "azure-vision": "image analysis",
	"e2b": "code sandbox for AI agents (receives the code and files it runs)", "daytona": "code sandbox for AI agents (receives the code and files it runs)", "maritime": "agent hosting (receives the agent's requests and data)", "cursor": "coding agent (receives the task prompt and repository access)",
	"mathpix": "PDF and image OCR (receives the documents)", "google-documentai": "document parsing / OCR", "google-translate": "text translation",
	"dialogflow": "chat and voice agents (receives the user's messages)", "rekognition": "image and video analysis", "roboflow": "image analysis"}

func defaultPurpose(p *Provider) string {
	switch p.Kind {
	case "vector-db":
		return "vector storage of embeddings"
	case "observability":
		return "LLM tracing / logging of prompts and outputs"
	case "framework":
		return "orchestration library (runs in your process)"
	case "self-hosted":
		return "self-hosted model inference"
	case "web":
		return "web search / page reading (receives queries and page addresses)"
	}
	if sp, ok := servicePurpose[p.ID]; ok {
		return sp
	}
	for _, m := range p.Models {
		switch {
		case strings.Contains(m, "embed"):
			return "embeddings"
		case strings.Contains(m, "whisper"):
			return "speech-to-text"
		case strings.Contains(m, "dall-e"), strings.Contains(m, "image"):
			return "image generation"
		}
	}
	return "LLM API (purpose not determined from code)"
}
