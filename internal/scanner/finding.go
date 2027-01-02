// Package scanner inventories the AI / LLM vendors a code repository sends data
// to, with file:line evidence, for the AI section of security questionnaires.
//
// It reads files only; it never executes code, never calls a vendor and never
// outputs file contents. A finding carries the matched token (module name, env
// var NAME, host, model id), never the line, so a secret on the same line
// cannot leak into the report.
package scanner

// Schema is the version of the JSON inventory format.
const Schema = "diasso.ai-inventory/v1"

// Finding is one piece of evidence at file:line.
type Finding struct {
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Provider string   `json:"provider,omitempty"`
	Kind     string   `json:"kind"` // import|dependency|env|endpoint|host|vendor-call|call|model|region|flag|prompt-logging
	Match    string   `json:"match"`
	Purpose  string   `json:"purpose,omitempty"`
	Model    string   `json:"model,omitempty"`
	Region   string   `json:"region,omitempty"`
	Flags    []string `json:"flags,omitempty"`
	Data     []string `json:"data_categories,omitempty"`
	Dev      bool     `json:"dev_only,omitempty"` // eval / examples / scripts / docs / CI code

	carrier   string    // vendor-call: the SDK (openai, anthropic, google-gemini) redirected to Provider
	apart     bool      // vendor-call: a client of swarm_models, which sends for itself: the openai SDK's calls in the file are not its calls
	tmpl      bool      // from an env template (.env.example): names a vendor, sends nothing
	cands     []string  // candidate providers (calls, models, flags)
	family    string    // model family
	aiOnly    bool      // keep only if the file references an AI provider or library
	routed    bool      // "vendor/model" id: under a gateway the gateway receives the data
	liteProxy bool      // model: the model: key of a litellm_params block, a LiteLLM proxy's route
	liteRoute bool      // model: a LiteLLM "provider/model" id in a repo that imports LiteLLM, which sends to that provider
	text      bool      // model: inside a longer string or under a placeholder / example key (help text)
	lcRoute   bool      // model: a LangChain "provider:model" id in a repo that calls init_chat_model, which sends to that provider
	ownModel  bool      // model: handed to a class that names its vendor (agno.go), so nothing else in the repo moves it
	toEnglish bool      // call, endpoint: it goes to OpenAI's /v1/audio/translations
	libNote   string    // model: not in the code, the default of a library's class called without one; the sentence for the note
	liveKit   bool      // model: the default of LiveKit's openai.TTS(), which depends on the release (settleLiveKit)
	liveVoice string    // vendor-call: the ending voice named in LiveKit's openai.TTS() (liveKitNamed)
	voice     string    // model: the half of Mastra's OpenAIVoice it is the default of; voice-use: the half a file uses (settleVoices)
	spring    string    // the half of Spring AI's voice models it is about, or "named" (settleSpring)
	needUse   bool      // model: counts only if the package uses that half
	lcDefault bool      // model: not in the code, the default of LangChain's OpenAI() called without a model
	pydRoute  bool      // model: a Pydantic AI "provider:model" id in a repo that imports pydantic_ai, which sends to that provider (#40)
	msRoute   bool      // model: a Mastra model-router "provider/model" id in a repo that imports @mastra/core (#67)
	setRoute  bool      // model: the default of a setting that names its vendor, and the code reads that setting (settings.go)
	setKey    string    // model: the VS Code setting it is the default of, until a file that reads it is found
	entry     string    // model: the vendor the entry around it names (entry.go)
	entryURL  bool      // model: entry comes from the entry's address
	site      bool      // host: a vendor's login, console or docs host (auth.openai.com), not its API
	espKw     bool      // vendor-call: a ..._provider setting (kept only in a repo that gives Esperanto its vendor from a variable)
	lcKw      bool      // vendor-call: a model_provider="x" keyword outside an init_chat_model call (kept only in a repo that calls it)
	cfgClass  bool      // vendor-call: a vendor-named provider class whose address and key come from admin config (#41, #48)
	lcVal     bool      // model: a quoted code value (an argument, assignment or list item), not a lookup key or prose
	named     bool      // call: a literal in the call itself names the vendor ("anthropic:claude-...")
	lite      bool      // call: LiteLLM-style; only its own model id names the vendor, never an import in the file (#63)
	byCall    bool      // model: liteRoute in a repo without LiteLLM, through CrewAI or DSPy
	liteVar   bool      // call: LiteLLM-style, neither the model nor the vendor stands in it
	open      bool      // call: LiteLLM-style, the model comes from a variable and the file names no address for it
	loaded    bool      // model: named in a call that loads the weights here (from_pretrained, SentenceTransformer)
	set       bool      // model: a Claude name that isn't on Anthropic's list, and the code sets it as the model (setsModel)
	compared  bool      // model: the code only looks for this name in a model it is given (comparedModel), it sends nothing here
	setting   bool      // model: the default of a model setting (model: str = "gpt-4o", --model default="gpt-4o")
	fileOnly  bool      // call shape attributed only within its own file
	multi     bool      // generic call shared by several vendors: placed within its own file only
	traced    bool      // call: its receiver was traced to a constructor in the same file
	recv      string    // traced: the vendor that constructor belongs to ("" = not a known vendor's client)
	byok      bool      // vendor-call: the API key is passed in at run time, not the server's own (env / SDK default)
	envRead   bool      // env: code reads the variable (process.env.X, os.environ[...]), the server's own key
	assign    string    // endpoint not yet sent: the name it is assigned to (sent if that name reaches a request)
	xname     string    // host: the constant or function ("dgUrl(") that holds this vendor's address, not requested in its own file (sentElsewhere)
	xregion   string    // host: the region it gets back when another file requests it
	xenum     *enumAddr // host: the Java or Kotlin enum constant that holds this vendor's address (sentByEnum)
	xform     string    // host: the PHP form field this vendor's address is the default of (sentByForm)
	pairRoute bool      // model: a default model constant next to a constant that names its vendor (pairModels)
	aiSig     bool      // unlisted endpoint: an AI payload or path at its call site
	defEP     string    // vendor-call: the SDK ("openai", "anthropic") of a client whose code names no address: the model id or the deployment's base URL says where it goes (resolve)
	agentRun  bool      // vendor-call: an OpenAI Agents SDK run (dropped when the repo gives its agents another model provider)
	factory   string    // call: its receiver came from this function, imported from the repo's own code (clientFor)
	moved     bool      // import: the SDK's client in this file goes to another address the code names, so no call belongs to its vendor
	sdkResp   bool      // vendor-call: AI SDK openai("model") with no store setting in the file (Responses API from @ai-sdk/openai 2.x)
	own       string    // vendor-call: the class is imported from the repo's own code (kept only if a "wrap-class" of that name exists)
	pkg       string    // sdk-base: the folder of the package the setting belongs to (packageDir)
	local     bool      // import: the file builds only a local store of this vendor (Milvus Lite, embedded Qdrant)
}

// Provider is the per-vendor summary.
type Provider struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Kind           string     `json:"kind"`
	Subprocessor   bool       `json:"subprocessor"`
	Tier           string     `json:"tier"`             // called-in-code | mentioned | unlisted-endpoint | customer-key
	Reason         string     `json:"reason,omitempty"` // why a mentioned provider is not confirmed
	Note           string     `json:"note,omitempty"`
	Purposes       []string   `json:"purposes"`
	Models         []string   `json:"models"`
	Shutdowns      []Shutdown `json:"model_shutdowns,omitempty"`
	Regions        []string   `json:"regions"`
	Endpoints      []string   `json:"endpoints"`
	DataCategories []string   `json:"data_categories"`
	Flags          []string   `json:"flags"`
	Files          []string   `json:"files"`
	Evidence       int        `json:"evidence_count"`
}

// Inventory is the whole result, written as ai-subprocessors.json.
type Inventory struct {
	Schema        string         `json:"schema"`
	Repo          string         `json:"repo,omitempty"`
	Commit        string         `json:"commit,omitempty"`
	Disclaimer    string         `json:"disclaimer"`
	FilesScanned  int            `json:"files_scanned"`
	CodeFiles     int            `json:"code_files_analysed"`
	SkippedByType int            `json:"files_skipped_by_type"`                  // files not read because of their type (docs, images, other formats)
	Unanalysed    map[string]int `json:"unanalysed_source_files,omitempty"`      // language -> source files the scanner cannot read
	SkippedBinary int            `json:"files_skipped_binary,omitempty"`         // source files skipped because their content looks binary (a NUL byte)
	Unreadable    int            `json:"files_unreadable,omitempty"`             // files and directories the scan could not read (permissions)
	SizeLimited   int            `json:"files_size_limited,omitempty"`           // files skipped or cut short by the size limits, all of them (truncated lists 100)
	Truncated     []string       `json:"truncated,omitempty"`                    // files skipped, unreadable or cut short by the size limits
	ToolVersion   string         `json:"tool_version,omitempty"`                 // scanner version that wrote this file (set by the CLI)
	RulesVersion  int            `json:"rules_version,omitempty"`                // detection rules version (see RulesVersion); 0 = before v0.2.0
	ExternalAI    []string       `json:"ai_dependencies_outside_repo,omitempty"` // AI packages whose code is not in the repo (a local folder outside it, an LLM crate without rules)
	Providers     []Provider     `json:"providers"`
	Findings      []Finding      `json:"findings"`
}

// Tiers. Only a provider called in code is a subprocessor: a vendor SDK
// client constructed, or a vendor SDK / HTTP call made, in product code. A
// vendor host written anywhere else (a comparison, a lookup table, a
// translation file) is a "host" finding: mentioned only. The other tiers are
// listed for the user to check.
const (
	TierCalled    = "called-in-code"
	TierMentioned = "mentioned"         // model id, env name, host string, import or dependency only; or only in dev code
	TierUnlisted  = "unlisted-endpoint" // a client call to a host not in the table, or a base URL from config
	// TierCustomerKey: the repo stores per-customer LLM keys and only ever
	// builds this vendor's client with a key passed in at run time: the
	// customer's own provider (bring your own key), not your subprocessor.
	TierCustomerKey = "customer-key"
)

const disclaimer = clientConfirms + " Generated from source code. Code shows what the application requests from each vendor (endpoints, models, flags); it cannot show what the vendor does with the data, contract terms (DPA, zero-data-retention agreements) or account-level settings. Treat every answer as a draft."

// OutputNames are the files Write produces; the walker skips them so a re-run
// does not inventory its own report.
var OutputNames = []string{"ai-subprocessors.json", "AI-SUBPROCESSORS.md", "ai-questionnaire-draft.md", "ai-subprocessors-changes.md", CycloneDXName}
