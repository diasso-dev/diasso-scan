// Package scanner inventories the AI / LLM vendors a code repository sends data
// to, with file:line evidence, for the AI section of security questionnaires.
//
// It reads files only; it never executes code, never calls a vendor and never
// outputs file contents. A finding carries the matched token (module name, env
// var NAME, host, model id), never the line, so a secret on the same line
// cannot leak into the report.
package scanner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf16"
	"unicode/utf8"
)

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

	carrier   string   // vendor-call: the SDK (openai, anthropic, google-gemini) redirected to Provider
	tmpl      bool     // from an env template (.env.example): names a vendor, sends nothing
	cands     []string // candidate providers (calls, models, flags)
	family    string   // model family
	aiOnly    bool     // keep only if the file references an AI provider or library
	routed    bool     // "vendor/model" id: under a gateway the gateway receives the data
	liteProxy bool     // model: the model: key of a litellm_params block, a LiteLLM proxy's route
	liteRoute bool     // model: a LiteLLM "provider/model" id in a repo that imports LiteLLM, which sends to that provider
	text      bool     // model: inside a longer string or under a placeholder / example key (help text)
	lcRoute   bool     // model: a LangChain "provider:model" id in a repo that calls init_chat_model, which sends to that provider
	pydRoute  bool     // model: a Pydantic AI "provider:model" id in a repo that imports pydantic_ai, which sends to that provider (#40)
	msRoute   bool     // model: a Mastra model-router "provider/model" id in a repo that imports @mastra/core (#67)
	site      bool     // host: a vendor's login, console or docs host (auth.openai.com), not its API
	lcKw      bool     // vendor-call: a model_provider="x" keyword outside an init_chat_model call (kept only in a repo that calls it)
	cfgClass  bool     // vendor-call: a vendor-named provider class whose address and key come from admin config (#41, #48)
	lcVal     bool     // model: a quoted code value (an argument, assignment or list item), not a lookup key or prose
	named     bool     // call: a literal in the call itself names the vendor ("anthropic:claude-...")
	lite      bool     // call: LiteLLM-style; only its own model id names the vendor, never an import in the file (#63)
	fileOnly  bool     // call shape attributed only within its own file
	multi     bool     // generic call shared by several vendors: placed within its own file only
	traced    bool     // call: its receiver was traced to a constructor in the same file
	recv      string   // traced: the vendor that constructor belongs to ("" = not a known vendor's client)
	byok      bool     // vendor-call: the API key is passed in at run time, not the server's own (env / SDK default)
	envRead   bool     // env: code reads the variable (process.env.X, os.environ[...]), the server's own key
	assign    string   // endpoint not yet sent: the name it is assigned to (sent if that name reaches a request)
	aiSig     bool     // unlisted endpoint: an AI payload or path at its call site
	defEP     string   // vendor-call: the SDK ("openai", "anthropic") of a client whose code names no address: the model id or the deployment's base URL says where it goes (resolve)
	agentRun  bool     // vendor-call: an OpenAI Agents SDK run (dropped when the repo gives its agents another model provider)
	factory   string   // call: its receiver came from this function, imported from the repo's own code (clientFor)
	sdkResp   bool     // vendor-call: AI SDK openai("model") with no store setting in the file (Responses API from @ai-sdk/openai 2.x)
	own       string   // vendor-call: the class is imported from the repo's own code (kept only if a "wrap-class" of that name exists)
	pkg       string   // sdk-base: the folder of the package the setting belongs to (packageDir)
	local     bool     // import: the file builds only a local store of this vendor (Milvus Lite, embedded Qdrant)
}

// Provider is the per-vendor summary.
type Provider struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Kind           string   `json:"kind"`
	Subprocessor   bool     `json:"subprocessor"`
	Tier           string   `json:"tier"`             // called-in-code | mentioned | unlisted-endpoint | customer-key
	Reason         string   `json:"reason,omitempty"` // why a mentioned provider is not confirmed
	Note           string   `json:"note,omitempty"`
	Purposes       []string `json:"purposes"`
	Models         []string `json:"models"`
	Regions        []string `json:"regions"`
	Endpoints      []string `json:"endpoints"`
	DataCategories []string `json:"data_categories"`
	Flags          []string `json:"flags"`
	Files          []string `json:"files"`
	Evidence       int      `json:"evidence_count"`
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

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, ".next": true, ".nuxt": true,
	"__pycache__": true, ".venv": true, "venv": true, ".tox": true, "site-packages": true,
	".mypy_cache": true, ".pytest_cache": true, ".terraform": true, "target": true, ".idea": true, ".vscode": true,
	// Tests mock providers with fake model ids; they are not production data flows.
	"test": true, "tests": true, "__tests__": true, "testdata": true, "fixtures": true, "__mocks__": true, "e2e": true,
	"__e2e__": true, "__fixtures__": true, "mocks": true, "spec": true, "__snapshots__": true, "testutil": true, "testutils": true,
	"testing": true, "test-utils": true, "test_utils": true, "test-helpers": true, "testhelpers": true,
}

// rootSkipDirs are build output at the repository root, and only there: build,
// dist, out and coverage are output when they sit next to the project's own
// source, but a package directory can carry the same name (internal/build,
// pkg/out), and skipping that one drops real code from the inventory. target
// stays in skipDirs at any depth: a Rust workspace member built on its own
// writes to crates/foo/target, and a package called target is rare.
var rootSkipDirs = map[string]bool{
	"dist": true, "build": true, "out": true, "coverage": true,
}

// isPackageRoot reports whether dir holds a package manifest. In a monorepo,
// packages/app/dist sits next to packages/app/package.json and is that package's
// build output, so it is skipped like a root dist; internal/build has no manifest
// beside it and is scanned.
func isPackageRoot(dir string) bool {
	for _, m := range []string{"package.json", "pyproject.toml", "setup.py", "Cargo.toml", "go.mod", "pom.xml", "build.gradle", "build.gradle.kts", "composer.json"} {
		if _, err := os.Stat(filepath.Join(dir, m)); err == nil {
			return true
		}
	}
	return false
}

// packageDir: the closest folder at or above dir (relative to root) that holds
// a package manifest, "." when there is none below the root.
func packageDir(root, dir string) string {
	for ; dir != "."; dir = path.Dir(dir) {
		abs := filepath.Join(root, dir)
		if isPackageRoot(abs) {
			break
		}
		if _, err := os.Stat(filepath.Join(abs, "requirements.txt")); err == nil {
			break
		}
	}
	return dir
}

// isTestFile: test sources, Storybook stories and model price / cost tables
// are skipped like test directories: they name vendors and model ids without
// sending anything to them.
func isTestFile(rel string) bool {
	name := path.Base(rel)
	low := strings.ToLower(name)
	for _, suf := range []string{"_test.go", "_test.py", "_spec.rb", "_test.rb", "_test.rs", "_tests.rs"} {
		if strings.HasSuffix(low, suf) {
			return true
		}
	}
	if classTestRe.MatchString(name) && (!jvmMainRe.MatchString(rel) || strings.Contains(name, "Fixture")) || classTestDirRe.MatchString(path.Dir(rel)) && classExtRe.MatchString(name) {
		return true
	}
	// Rust: tests.rs / foo_tests.rs / test_cases_09.rs hold #[cfg(test)] modules
	// (cloud run 9 Z2); test_data.py and
	// _test_data.py build fake responses (report-50 hand check).
	return testNameRe.MatchString(low) || catalogRe.MatchString(low) || strings.HasPrefix(low, "test_") && (strings.HasSuffix(low, ".py") || strings.HasSuffix(low, ".rs")) || low == "conftest.py" ||
		low == "tests.rs" || low == "test.rs" || testDataRe.MatchString(low)
}

// declRe: text before a name that declares it rather than calls it (Java /
// C# constructors and records, Kotlin and Swift classes). Go-kind files only:
// a Python class that subclasses an SDK base is the app's own client and
// keeps its row (DB-GPT's JinaEmbeddings posts to api.jina.ai).
var declRe = regexp.MustCompile(`\b(?:record|class|struct|interface|enum|fun|func|public|private|protected|internal)\s+$`)

// cljLines drops Clojure ; comments (outside "strings"); docstrings stay.
func cljLines(raw []string) []string {
	out := make([]string, len(raw))
	for i, l := range raw {
		q := false
		for j := 0; j < len(l); j++ {
			if c := l[j]; c == '\\' {
				j++
			} else if c == '"' {
				q = !q
			} else if c == ';' && !q {
				l = l[:j]
				break
			}
		}
		out[i] = l
	}
	return out
}

// fnDeclRe: "function" / "def" right before the name declares the app's own
// function (Dub's icon component `export function OpenAI(props)`), any language.
var fnDeclRe = regexp.MustCompile(`\b(?:function|def)\s+$`)

// methodDeclRe: modifiers and a return type before the name (public static
// IKernelBuilder AddOpenAIChatCompletion(): the app's own method, #59.
var methodDeclRe = regexp.MustCompile(`\b(?:public|private|protected|internal|static)\s[\w<>\[\]?, .]*\s$`)

// classTestRe: JUnit, Kotest, xUnit, PHPUnit and XCTest classes are named
// FooTest / FooTests, and screenshot / UI-test data FooFixture(s) (openclaw's
// ModelSignInFixture.swift). Case matters: Latest.java and Contest.php are
// product code.
var classTestRe = regexp.MustCompile(`(?:Tests?|Fixtures?)(?:\+\w+)?\.(?:java|kt|cs|php|swift)$`)

// jvmMainRe: a Maven / Gradle main source set compiles into the artifact, so a
// FooTest.java there is product code (langchain4j-examples' runnable demos, #61;
// a FooFixture.kt there is still screenshot data, openclaw's Android app),
// and the folders under it are package names (#60).
var jvmMainRe = regexp.MustCompile(`(?:^|/)src/main/(?:java|kotlin|scala|groovy)/`)

// classTestDirRe: Xcode and .NET test targets (OpenClawUITests/,
// Api.UnitTests/) hold the Swift / C# tests that classTestRe's file names miss
// (openclaw's OpenClawSnapshotUITests+Chat.swift). Only for classExtRe files.
var (
	classTestDirRe = regexp.MustCompile(`(?:^|/)[\w.+-]*Tests(?:/|$)`)
	classExtRe     = regexp.MustCompile(`\.(?:java|kts?|cs|php|swift)$`)
)

var manifestRe = regexp.MustCompile(`plugin|manifest|provider`)

var envListRe = regexp.MustCompile(`["'][A-Z][A-Z0-9]*_[A-Z0-9_]+["']`)

var testDataRe = regexp.MustCompile(`(?:^|[_.-])test_?data\.\w+$|test[_-]?utils?\.\w+$`) // + providerTestUtils.ts, test_utils.py (bench v0.3.0 V6); ponytail: substring, so latestutils.ts is a test too

// testNameRe: foo.test.ts, foo.spec.js, foo.servertest.ts, foo.gatewaye2e.ts,
// foo.stories.tsx; model-prices.json, model_pricing.py, modelCosts.ts.
var testNameRe = regexp.MustCompile(`\.(?:\w*test|spec|\w*e2e|stories|story|fixtures?|golden)\.[a-z]+$|(?:^|[^a-z])(?:model|token|llm)?[_.-]?(?:prices?|pricing|costs?)(?:[_.-]\w+)?\.(?:json|ya?ml|csv|ts|js|py|go)$`)

// devConfigRe: test runner and CI config files, and Django development /
// test settings (Zulip's dev_settings.py, bench run 9 X12). local_settings.py
// is often the production override, so it is not here.
// catalogRe: model price lists and model catalogs (defaultPrices.ts,
// model-catalog.json): a table of every model a vendor sells, used to show
// costs, not what the product calls (QA F3).
var catalogRe = regexp.MustCompile(`prices?\.(?:json|ya?ml|csv|[cm]?[jt]s|py|go)$|(?:model|llm)s?[_.-]?catalog[\w.-]*\.(?:json|ya?ml|[cm]?[jt]s|py|go)$`)

// sampleSeedRe: sample payloads and seed scripts (samples.ts, seed-ai-spans.mts):
// made-up data, not the product's own calls (QA F1, F3).
var sampleSeedRe = regexp.MustCompile(`^(?:samples?|seed(?:s|er|ers|ing)?)(?:[._-]|$)`)

// devDirRe: ai_evals, llm-evals, evaluation, integration_tests, community-nodes.
// catalogDirRe: a parent that makes a "community" folder an integration catalog.
var (
	devDirRe     = regexp.MustCompile(`(?:^|[_-])evals?(?:$|[_-])|^evaluations?$|[_-]tests$|^integration[_-]?tests?$|^community[_-]?(?:pieces|nodes|integrations|plugins|connectors|extensions|tools)$`)
	catalogDirRe = regexp.MustCompile(`^(?:pieces|nodes|integrations|plugins|connectors|extensions|tools|providers)$`)
)

var devConfigRe = regexp.MustCompile(`^(?:pytest\.ini|tox\.ini|noxfile\.py|\.coveragerc|\.gitlab-ci\.ya?ml|\.travis\.ya?ml|azure-pipelines\.ya?ml|bitbucket-pipelines\.ya?ml|cloudbuild\.ya?ml|\.pre-commit-config\.ya?ml|(?:docker-)?compose[._-](?:test|ci|e2e)\w*\.ya?ml|jest\.config\.\w+|vitest\.config\.\w+|playwright\.config\.\w+|(?:dev|development|test)_settings\.py|settings_(?:dev|development|test)\.py)$`)

// pi-ai (@earendil-works/pi-ai, formerly @mariozechner/pi-ai): a
// multi-provider LLM library whose getModel(provider, model) names the
// vendor. ponytail: the providers in our table; a literal provider only.
var (
	piPkgRe      = regexp.MustCompile(`^@(?:earendil-works|mariozechner)/pi-ai(?:/|$)`)
	piGetModelRe = regexp.MustCompile("\\bgetModel\\(\\s*[\"'`]([\\w-]+)[\"'`]")
	piProviders  = map[string]string{"anthropic": "anthropic", "openai": "openai", "openai-codex": "openai", "google": "google-gemini", "google-vertex": "google-vertex",
		"amazon-bedrock": "bedrock", "azure-openai-responses": "azure-openai", "mistral": "mistral", "groq": "groq", "cerebras": "cerebras", "xai": "xai",
		"openrouter": "openrouter", "deepseek": "deepseek", "zai": "zhipu", "vercel-ai-gateway": "vercel-ai-gateway", "huggingface": "huggingface", "fireworks": "fireworks"}
)

// bifrostProviders: Bifrost's schemas.ModelProvider constants (a Go LLM
// gateway library; the provider is the admin's pick, so each one the code
// names is a provider it can send prompts to). ponytail: the import's default
// name "schemas" only, and the providers in our table.
var (
	bifrostProviders = map[string]string{"OpenAI": "openai", "Azure": "azure-openai", "Anthropic": "anthropic", "Bedrock": "bedrock",
		"Cohere": "cohere", "Vertex": "google-vertex", "Gemini": "google-gemini", "Mistral": "mistral", "Groq": "groq",
		"OpenRouter": "openrouter", "Perplexity": "perplexity", "Cerebras": "cerebras", "XAI": "xai", "Ollama": "ollama"}
	bifrostProviderRe = regexp.MustCompile(`\bschemas\.(OpenAI|Azure|Anthropic|Bedrock|Cohere|Vertex|Gemini|Mistral|Groq|OpenRouter|Perplexity|Cerebras|XAI|Ollama)\b`)
)

// standaloneScriptRe: a uv / PEP 723 inline-metadata script (a `uv run
// --script` shebang or a `# /// script` block near the top): repo tooling run
// on its own, like a file under scripts/ (bench run 9 X13: Zulip's issue
// triage bot under tools/).
var standaloneScriptRe = regexp.MustCompile(`(?m)\A#![^\n]*\buv run\b[^\n]*--script\b|^# /// script\s*$`)

// exampleFileRe: a code file named as an example of something
// (claude-memory-simple-example.ts, chat_example.py, client.example.ts), not
// examples.ts (a product's few-shot examples) or exampleStore.ts.
// exampleVerbRe: a product action that makes an example (generate-example.ts)
// stays product. sdkPlaygroundRe: a demo app for the repo's own SDK
// (Supermemory's apps/sdk-playground); a product's playground feature
// (features/playground, an LLM playground) is the product.
var (
	exampleFileRe   = regexp.MustCompile(`[._-]example\.(?:py|[cm]?[jt]sx?|go|rb|rs)$`)
	exampleVerbRe   = regexp.MustCompile(`(?:^|[._-])(?:generate|create|build|get|fetch|make|suggest|load|save|render|update|run)[._-]example\.`)
	sdkPlaygroundRe = regexp.MustCompile(`^(?:sdks?[_-]?playgrounds?|playgrounds?[_-]sdks?)$`)
)

// mockFileRe: test doubles by file name (mock-db.ts, mocks.py, client.mock.ts,
// openai_fake.py). A product feature named mock-interview.ts or mockup.tsx is
// not one. ponytail: fixed suffix list after mock-/fake-/stub-.
var mockFileRe = regexp.MustCompile(`^(?:mock|fake|stub)s?(?:[._-](?:db|database|data|server|client|api|store|redis|llm|provider|fetch|http|responses?|utils?|helpers?))?\.\w+$|[._-](?:mock|fake|stub)s?\.\w+$`)

// traceImportRe: a folder or file named for importing (imports/,
// importers/, import-region.ts, importer.py).
var traceImportRe = regexp.MustCompile(`(?:^|/)(?:imports?|importers?)/|(?:^|/)import(?:ers?)?[._-][^/]*$`)

// devPath: code under these directories is not the product (evals, examples,
// scripts, docs, CI, coding-agent config). Its findings are kept as
// "mentioned", never confirmed.
func devPath(rel string) bool {
	switch base := strings.ToLower(path.Base(rel)); {
	case base == ".mcp.json", base == "claude_desktop_config.json": // a developer's MCP client config, not the product
		return true
	case devConfigRe.MatchString(base), sampleSeedRe.MatchString(base): // test runner and CI config (bench bug 6); samples, seeds
		return true
	case exampleFileRe.MatchString(base) && !exampleVerbRe.MatchString(base): // claude-memory-simple-example.ts (field test 1219 #3)
		return true
	case mockFileRe.MatchString(base): // airi src/libs/mock-db.ts (run 10 AA3)
		return true
	}
	dir := strings.ToLower(path.Dir(rel))
	// Below a Maven / Gradle source root the folders are package names
	// (dev/langchain4j/example/gemini), not project layout (#60).
	if m := jvmMainRe.FindStringIndex(dir + "/"); m != nil {
		dir = dir[:m[1]-1]
	}
	dirs := strings.Split(dir, "/")
	for i, d := range dirs {
		// QA A1, W2: a catalog of community integrations (each piece uses a
		// key the customer connects), eval and integration-test folders.
		if devDirRe.MatchString(d) || d == "community" && i > 0 && catalogDirRe.MatchString(dirs[i-1]) || sdkPlaygroundRe.MatchString(d) {
			return true
		}
		// An ETL source connector (Airbyte's connectors/source-openai, Estuary's
		// top-level source-anthropic, PostHog's warehouse_sources/sources/groq) reads
		// the customer's own vendor account: no customer data goes to the vendor
		// (bench run 8 X6). Destination connectors still count. A top-level
		// source-* folder counts only when it names a vendor id, so a product
		// folder like source-app stays product. ponytail: the Airbyte / Estuary /
		// PostHog naming only.
		if src, ok := strings.CutPrefix(d, "source-"); ok && (i > 0 && dirs[i-1] == "connectors" || i == 0 && byID[strings.TrimSuffix(src, "-native")] != nil) ||
			d == "sources" && i > 0 && strings.HasSuffix(dirs[i-1], "_sources") {
			return true
		}
		switch {
		// Any dot-folder (.github, .claude, .agents, .circleci, .devcontainer):
		// CI, coding-agent and editor state, never the product.
		case strings.HasPrefix(d, ".") && d != ".", d == "examples", d == "example", d == "scripts", d == "notebooks", d == "docs", d == "doc", d == "documentation",
			d == "cookbook", d == "cookbooks", d == "bench", strings.HasSuffix(d, "-bench"), strings.HasPrefix(d, "eval"), strings.HasPrefix(d, "benchmark"),
			strings.HasSuffix(d, "-docs"), strings.HasSuffix(d, "_docs"), strings.Contains(d, "fixture"),
			d == "samples", d == "sample", d == "handauthored", d == "seed", d == "seeds", d == "seeders", strings.HasPrefix(d, "storybook"),
			d == "_data", d == "_posts", d == "_includes": // static-site (Jekyll) content: a docs site's data tables, not the product
			return true
		}
	}
	return false
}

// envFile classifies .env-style files. Their VALUES are never output (they can
// be secrets); only variable names are read. template: a committed example.
func envFile(name string) (isEnv, template bool) {
	low := strings.ToLower(name)
	if !strings.HasPrefix(low, ".env") && !strings.HasSuffix(low, ".env") {
		return false, false
	}
	for _, t := range []string{"example", "sample", "template", "dist", "defaults"} {
		if strings.Contains(low, t) {
			return true, true
		}
	}
	return true, false
}

var envAssignRe = regexp.MustCompile(`^\s*(?:export\s+)?[A-Za-z_][A-Za-z0-9_.]*\s*[=:]\s*(.*)$`)

// envValues returns the values assigned in an env file, for the output scrub.
// tmpl: a committed template (.env.example). Its values are defaults (model
// ids, bucket names, "langfuse"); only secret-shaped ones are scrubbed, or a
// default would erase the same text from every call site and host.
func envValues(data []byte, into map[string]bool, tmpl bool) {
	for _, line := range strings.Split(string(data), "\n") {
		m := envAssignRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		v := strings.TrimSpace(m[1])
		if len(v) > 0 && (v[0] == '"' || v[0] == '\'') {
			if j := strings.IndexByte(v[1:], v[0]); j >= 0 {
				v = v[1 : j+1]
			}
		} else if j := strings.Index(v, " #"); j >= 0 {
			v = strings.TrimSpace(v[:j])
		}
		if len(v) >= 4 && (!tmpl || secretShaped(v)) {
			into[v] = true
		}
	}
}

// secretShaped: a value that could be a real credential: a provider key
// format, a long token, or 12+ characters mixing letters and digits that is
// not a model id or a path / URL.
func secretShaped(v string) bool {
	if keyRe.MatchString(v) || tokenish.MatchString(v) {
		return true
	}
	_, model := classifyModel(v)
	return len(v) >= 12 && !model && !strings.Contains(v, "/") && strings.ContainsAny(v, "0123456789") &&
		strings.IndexFunc(v, func(r rune) bool { return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' }) >= 0
}

// Limits: a hostile or generated file cannot make the scan slow or the report
// huge. ponytail: fixed caps; a skipped file is listed in Inventory.Truncated.
const (
	maxFileSize     = 512 << 10
	maxNotebookSize = 20 << 20  // whole .ipynb, outputs included; its code is capped at maxFileSize
	maxDataFileSize = 256 << 10 // .json / .yaml data (dataFile): Camunda's element templates, the largest with findings, are ~120 KB
	maxPerFile      = 2000
	maxLineBytes    = 2000 // one longer line is minified or generated: not read, except package.json (#20)
	maxCallsPerFn   = 250  // call sites per file: each reads a 2 KB argument window
	maxFindings     = 50000
	maxTruncatedLn  = 100
)

// dataFile: JSON and YAML, the formats generated catalogs and dumps come in.
// package.json is read whatever its size up to maxFileSize.
func dataFile(name string) bool {
	low := strings.ToLower(name)
	return fileKind(name) == "config" && (strings.HasSuffix(low, ".json") || strings.HasSuffix(low, ".yaml") || strings.HasSuffix(low, ".yml"))
}

// pipRequirements reports whether rel is a pip requirements file: a
// requirements*.txt or requirements*.in (pip-tools) file anywhere, or any
// .txt/.in directly inside a requirements/ folder (requirements/base.txt,
// backend/requirements/default.txt). constraints.txt names pins, not
// dependencies, and stays out wherever it sits. low is the lower-cased base
// name.
func pipRequirements(rel, low string) bool {
	if low == "constraints.txt" {
		return false
	}
	if strings.HasPrefix(low, "requirements") && (strings.HasSuffix(low, ".txt") || strings.HasSuffix(low, ".in")) {
		return true
	}
	dir := strings.ToLower(path.Base(path.Dir(rel)))
	return dir == "requirements" && (strings.HasSuffix(low, ".txt") || strings.HasSuffix(low, ".in"))
}

// fileKind decides how a file is read, from its repo-relative path so a
// requirements/ folder counts. "" = skip.
func fileKind(rel string) string {
	name := path.Base(rel)
	low := strings.ToLower(name)
	for _, o := range OutputNames {
		if name == o {
			return ""
		}
	}
	switch {
	case strings.HasSuffix(low, ".csproj"):
		return "nuget"
	case low == "mix.exs":
		return "mix"
	case low == "package.swift":
		return "swiftpm"
	case low == "pubspec.yaml":
		return "pubspec"
	case low == "gemfile", low == "gemfile.lock":
		return "gem"
	case low == "package.json":
		return "npm"
	case low == "composer.json":
		return "composer"
	case dockerfile(low):
		return "config"
	case strings.HasSuffix(low, ".yml.erb") || strings.HasSuffix(low, ".yaml.erb"): // Rails config with ERB env reads
		return "config"
	case strings.HasSuffix(low, ".d.ts") || strings.HasSuffix(low, ".d.mts") || strings.HasSuffix(low, ".d.cts"):
		return "" // generated type declarations: no calls
	case low == "go.mod":
		return "gomod"
	case low == "cargo.toml":
		return "cargo"
	case low == "pom.xml", low == "build.gradle", low == "build.gradle.kts", strings.HasSuffix(low, ".versions.toml"), low == "deps.edn", low == "project.clj":
		return "jvm"
	case pipRequirements(rel, low), low == "pipfile", low == "setup.cfg", low == "pyproject.toml":
		return "pip"
	case strings.HasSuffix(low, "constraints.txt"): // pins, not dependencies: only a LiteLLM pin is read (litePinRe)
		return "pin"
	case strings.HasSuffix(low, "-lock.json"), strings.HasSuffix(low, ".lock"), low == "pnpm-lock.yaml", low == "go.sum", strings.HasSuffix(low, ".min.js"):
		return ""
	// Committed env templates only: a developer's real .env / .env.local is
	// machine-specific (and holds secrets), so it is not inventory evidence.
	case low == ".env" || low == ".env.local" || strings.HasSuffix(low, ".local"):
		return ""
	}
	if isEnv, _ := envFile(name); isEnv {
		return "env"
	}
	switch path.Ext(low) {
	case ".py":
		return "py"
	case ".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs", ".mts", ".cts", ".svelte", ".vue", ".astro": // components: script parts only (scriptLines)
		return "js"
	case ".ipynb": // notebooks: code cells only (scriptLines)
		return "py"
	case ".go":
		return "go"
	case ".java", ".kt", ".kts", ".cs", ".php", ".swift", ".clj", ".cljs", ".cljc":
		// ponytail: no parser for these; they get the language-neutral line
		// rules (hosts, base URLs, env names, model ids, vendor calls) with Go's
		// comment handling. The upgrade is a per-language import table.
		return "go"
	case ".rb":
		return "rb"
	case ".rs":
		return "rs"
	case ".sql": // schema DDL: key columns and the pgvector extension only
		return "sql"
	case ".yaml", ".yml", ".toml", ".json", ".ini", ".cfg", ".conf", ".properties", ".tf", ".tfvars", ".hcl", ".prisma":
		return "config"
	}
	return ""
}

// Scan walks root and returns the inventory. ignore holds path.Match globs
// against the repo-relative slash path; a matching directory skips its subtree.
func Scan(root string, ignore []string) (*Inventory, error) {
	return ScanProgress(root, ignore, nil)
}

// ScanProgress is Scan that also counts, in files, every file the walk
// visits, so a caller can report progress on a large repo. files may be nil.
func ScanProgress(root string, ignore []string, files *atomic.Int64) (*Inventory, error) {
	return ScanContext(context.Background(), root, ignore, files)
}

// ScanContext is ScanProgress that stops when ctx is done and then returns
// ctx.Err() and no inventory. ctx is checked before every file and every 256
// lines inside one.
func ScanContext(ctx context.Context, root string, ignore []string, files *atomic.Int64) (*Inventory, error) {
	if files == nil {
		files = new(atomic.Int64)
	}
	var all []Finding
	var truncated []string
	note := func(s string) {
		if len(truncated) < maxTruncatedLn {
			truncated = append(truncated, s)
		}
	}
	secrets := map[string]bool{} // values from .env* files: never output
	own := ownSet{names: map[string]bool{}, domains: map[string]bool{}, sdkDirs: map[string]string{}}
	if abs, err := filepath.Abs(root); err == nil {
		own.name(filepath.Base(abs))
	}
	skipped := 0
	unanalysed := map[string]int{}
	// S2: the walk lists files in order; a bounded pool reads and scans them;
	// the merge below takes the results back in walk order, so the output does
	// not depend on scheduling. A slot carries a file's findings, notes and
	// counts; .env values and package manifests are applied in the merge too.
	type slot struct {
		repo           *Finding // repoFileKind: added before the findings cap is checked
		fs             []Finding
		notes          []string
		scanned, code  bool
		binary, unread bool
		sized          int
		env, meta      []byte // .env* data (envValues), manifest data (ownMeta)
		tmpl           bool
		name, rel, p   string
		kind           string
		isEnv, nbook   bool
	}
	var slots []*slot
	unreadNote := func(rel string, err error) string { // QA-1219 M3: never skip silently
		why := "permission denied"
		var pe *fs.PathError
		if !errors.Is(err, fs.ErrPermission) && errors.As(err, &pe) {
			why = pe.Err.Error()
		}
		return rel + ": unreadable (" + why + ")"
	}
	work := func(sl *slot) {
		if ctx.Err() != nil {
			return
		}
		rel, kind := sl.rel, sl.kind
		data, err := os.ReadFile(sl.p)
		if err != nil {
			sl.unread, sl.notes = true, append(sl.notes, unreadNote(rel, err))
			return
		}
		if data = decodeText(data); binaryText(data) {
			if kind != "" { // a source file with binary-looking content: say so, or it hides from the gate (M2)
				sl.binary, sl.notes = true, append(sl.notes, rel+": skipped, binary content")
			}
			return
		}
		if sl.isEnv {
			sl.env = data
		}
		switch strings.ToLower(sl.name) {
		case "package.json", "pyproject.toml", "setup.cfg", "setup.py":
			sl.meta = data
		}
		if kind == "" {
			return // a developer's own .env: values collected for the scrub only
		}
		sl.scanned, sl.code = true, kind == "py" || kind == "js" || kind == "go" || kind == "rb" || kind == "rs"
		lines := scriptLines(sl.name, strings.Split(string(data), "\n"))
		if sl.nbook {
			if size := len(lines) + len(strings.Join(lines, "")); size > maxFileSize {
				sl.sized++
				sl.notes = append(sl.notes, rel+": skipped, more than 512 KB of code")
				return
			}
		}
		fs, cut := scanFile(ctx, rel, kind, lines)
		if cut {
			sl.sized++
			sl.notes = append(sl.notes, rel+": cut short (more than "+strconv.Itoa(maxPerFile)+" findings or "+strconv.Itoa(maxCallsPerFn)+" AI call sites)")
		}
		// ponytail: a uv script at the repo root is the product (a single-file
		// MCP server); one in a folder is tooling. A product script in a folder of
		// a script-only repo reads as tooling; the upgrade is a repo-level check.
		dev := devPath(rel) || kind == "py" && strings.Contains(rel, "/") && standaloneScriptRe.Match(data[:min(len(data), 2048)])
		lsOff := langsmithOff(lines)
		for i := range fs {
			fs[i].Dev, fs[i].tmpl = dev, fs[i].tmpl || sl.tmpl || lsOff && fs[i].Kind == "env" && fs[i].Provider == "langsmith"
			// Importing traces from a tracing vendor reads the customer's own
			// account there (Latitude's Langfuse / LangSmith / Braintrust import
			// regions, field test 1219 #12), like an ETL source connector (X6).
			// ponytail: tracing vendors only, by path; an LLM call under imports/ counts.
			if traceImportRe.MatchString(strings.ToLower(rel)) && kindOf(fs[i].Provider) == "observability" {
				fs[i].Dev = true
			}
		}
		sl.fs = fs
	}
	jobs := make(chan *slot, 64)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for sl := range jobs {
				work(sl)
			}
		}()
	}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if err != nil {
			slots = append(slots, &slot{unread: true, notes: []string{unreadNote(rel, err)}}) // keep walking
			return nil
		}
		if rel != "." && matchAny(ignore, rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			// testHelpers, Tests too (bench run 9 X17); only test-named folders match
			// in any case, so a PascalCase product folder (components/Build) is scanned.
			if low := strings.ToLower(d.Name()); rel != "." && (skipDirs[d.Name()] || strings.Contains(low, "test") && skipDirs[low] || rootSkipDirs[d.Name()] && (path.Dir(rel) == "." || isPackageRoot(filepath.Dir(p)))) {
				return filepath.SkipDir
			}
			if d.Name() == "mod" && path.Base(path.Dir(rel)) == "pkg" { // a Go module cache (GOPATH/pkg/mod) is not product code
				if _, err := os.Stat(filepath.Join(p, "cache", "download")); err == nil {
					return filepath.SkipDir
				}
			}
			return nil
		}
		files.Add(1)
		sl := &slot{}
		slots = append(slots, sl)
		if k := repoFileKind(rel); k != "" {
			sl.repo = &Finding{File: rel, Kind: k, Match: d.Name()}
		}
		kind := fileKind(rel)
		isEnv, tmpl := envFile(d.Name())
		if lang := otherLang[strings.ToLower(path.Ext(d.Name()))]; lang != "" && kind != "jvm" && kind != "mix" && kind != "swiftpm" && d.Type().IsRegular() && !isTestFile(rel) && !devPath(rel) {
			unanalysed[lang]++
		}
		if (kind == "" && !isEnv) || isTestFile(rel) || !d.Type().IsRegular() {
			if kind == "" && !isEnv && d.Type().IsRegular() && !isTestFile(rel) {
				skipped++ // docs, images, unread formats: counted so the header can say so (bench item 7)
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		// A notebook's saved outputs (plots) do not count: its cap applies to
		// the code cells below (QA-1219 M1).
		nbook := strings.EqualFold(path.Ext(d.Name()), ".ipynb")
		if info.Size() > maxFileSize && !nbook || info.Size() > maxNotebookSize {
			sl.sized++
			sl.notes = append(sl.notes, rel+": skipped, larger than "+map[bool]string{false: "512 KB", true: "20 MB"}[nbook])
			return nil
		}
		// A JSON / YAML data file this big is a generated catalog or dump
		// (Corsair's API catalogs, field test 1219 #13), slow to read line by line.
		if info.Size() > maxDataFileSize && dataFile(d.Name()) {
			sl.sized++
			sl.notes = append(sl.notes, rel+": skipped, data file larger than 256 KB")
			return nil
		}
		sl.name, sl.rel, sl.p, sl.kind, sl.isEnv, sl.tmpl, sl.nbook = d.Name(), rel, p, kind, isEnv, tmpl, nbook
		jobs <- sl
		return nil
	})
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	n, code, binary, unreadable, sized := 0, 0, 0, 0, 0
	pkgs, setup := map[string]bool{}, "" // dropLocalPkgs
	for _, sl := range slots {
		if sl.repo != nil {
			all = append(all, *sl.repo)
		}
		if len(all) >= maxFindings {
			note("scan stopped: " + strconv.Itoa(maxFindings) + " findings")
			break
		}
		for _, s := range sl.notes {
			note(s)
		}
		if sl.unread {
			unreadable++
		}
		if sl.binary {
			binary++
		}
		if sl.scanned {
			n++
		}
		if sl.code {
			code++
		}
		sized += sl.sized
		if sl.name == "__init__.py" {
			pkgs[path.Dir(sl.rel)] = true
		} else if sl.name == "setup.py" {
			setup += string(sl.meta)
		}
		if sl.env != nil {
			envValues(sl.env, secrets, sl.tmpl)
		}
		if sl.meta != nil {
			ownMeta(sl.name, sl.rel, sl.meta, own)
		}
		for i := range sl.fs {
			if sl.fs[i].Kind == "sdk-base" {
				sl.fs[i].pkg = packageDir(root, path.Dir(sl.rel))
			}
		}
		all = append(all, sl.fs...)
	}
	inv := &Inventory{Schema: Schema, Disclaimer: disclaimer, FilesScanned: n, CodeFiles: code, SkippedByType: skipped,
		SkippedBinary: binary, Unreadable: unreadable, SizeLimited: sized, Truncated: truncated, RulesVersion: RulesVersion}
	if len(unanalysed) > 0 {
		inv.Unanalysed = unanalysed
	}
	kept := all[:0]
	for _, f := range all {
		if f.Kind == "external-ai" {
			inv.ExternalAI = addU(inv.ExternalAI, f.File+":"+strconv.Itoa(f.Line)+" "+f.Match)
		} else {
			kept = append(kept, f)
		}
	}
	all = kept
	inv.Findings = resolve(scrub(springAuto(sentryAuto(own.drop(dropLocalPkgs(all, pkgs, setup)))), secrets))
	inv.Providers = summarize(inv.Findings)
	for i, p := range inv.Providers {
		if own.vendor(p.ID) {
			inv.Providers[i].Note = strings.TrimSpace(p.Note + " " + ownVendorNote)
		}
	}
	return inv, nil
}

// ownVendorNote (field test 1219 #7, open class X1): Laminar's repo traces
// its own app with its own SDK. The row keeps its tier, since a repo like
// mem0 or langfuse really calls its own cloud, but the reader is told.
const ownVendorNote = "This vendor is named like the scanned repo or its package scope: if it is your own product, these calls go to your own service, not a subprocessor."

// vendor: the vendor's id, Python module or package name, or npm scope or
// name matches one of the project's own names (repo folder, npm scope, root
// package name). ponytail: names only; a fork named like a vendor gets the note too.
func (o ownSet) vendor(id string) bool {
	p := byID[id]
	if p == nil {
		return false
	}
	names := append([]string{p.ID}, p.Pip...)
	for _, m := range p.Py {
		names = append(names, strings.Split(m, ".")[0])
	}
	for _, n := range p.NPM {
		scope, name, ok := strings.Cut(strings.TrimPrefix(n, "@"), "/")
		names = append(names, scope)
		if ok {
			names = append(names, name)
		}
	}
	for _, n := range names {
		if n = alnumRe.ReplaceAllString(strings.ToLower(n), ""); len(n) >= 4 && o.names[n] {
			return true
		}
	}
	return false
}

// ownSet: the project's own names (repo folder, npm scope, root package
// name) and domains (package homepage). A request to them is the product's
// own backend, update or share service, never an AI vendor (bench bugs 1, 9).
type ownSet struct {
	names, domains map[string]bool
	sdkDirs        map[string]string // folder of a vendor SDK package built in this repo -> vendor
}

var (
	ownAIHostRe = regexp.MustCompile(`^(?:ai|llms?|genai|inference)\.`)
	ownHomeRe   = regexp.MustCompile(`(?im)^\s*["']?(?:homepage|website|home-page|url)["']?\s*[:=]\s*["'](https?://[^"'\s]+)`)
	ownNameRe   = regexp.MustCompile(`(?m)^\s*["']?name["']?\s*[:=]\s*["']@?([\w.-]+)(/[\w.-]+)?["']`)
	alnumRe     = regexp.MustCompile(`[^a-z0-9]`)
	// hostingRe: shared hosts a homepage may sit on; they are nobody's own domain.
	hostingRe = regexp.MustCompile(`^(?:github\.(?:com|io)|gitlab\.com|npmjs\.(?:com|org)|pypi\.org|readthedocs\.(?:io|org)|vercel\.app|netlify\.app|pages\.dev|huggingface\.co|google\.com|medium\.com)$`)
)

func (o ownSet) name(n string) {
	if n = alnumRe.ReplaceAllString(strings.ToLower(n), ""); len(n) >= 4 {
		o.names[n] = true
	}
}

// ownMeta reads package metadata: homepage domains anywhere, the npm scope
// anywhere, the package name at the repo root only (a monorepo's "web" or
// "server" package names nothing).
func ownMeta(base, rel string, data []byte, o ownSet) {
	switch strings.ToLower(base) {
	case "package.json", "pyproject.toml", "setup.cfg", "setup.py":
	default:
		return
	}
	for _, m := range ownHomeRe.FindAllSubmatch(data, 8) {
		if u := urlRe.FindStringSubmatch(string(m[1])); u != nil {
			if d := regDomain(strings.ToLower(u[2])); !hostingRe.MatchString(d) {
				o.domains[d] = true
			}
		}
	}
	if m := ownNameRe.FindSubmatch(data); m != nil {
		if len(m[2]) > 0 { // @scope/pkg: the scope is the org
			o.name(string(m[1]))
		} else if !strings.Contains(rel, "/") {
			o.name(string(m[1]))
		}
		if name := string(m[1]); strings.Contains(rel, "/") && !devPath(rel) { // a package below the root: maybe a vendor SDK built here
			if len(m[2]) > 0 {
				name = "@" + name + string(m[2])
			}
			for _, id := range []string{npmIndex[name], pyIndex[strings.ReplaceAll(name, "-", "_")]} {
				if id != "" && kindOf(id) != "framework" {
					o.sdkDirs[path.Dir(rel)+"/"] = id
				}
			}
		}
	}
}

// regDomain: the registrable domain (api.foo.co.uk -> foo.co.uk). ponytail:
// a short list of second-level suffixes, not the public suffix list.
func regDomain(h string) string {
	l := strings.Split(h, ".")
	n := 2
	if len(l) >= 3 && len(l[len(l)-1]) == 2 && (map[string]bool{"co": true, "com": true, "org": true, "net": true, "ac": true, "gov": true})[l[len(l)-2]] {
		n = 3
	}
	return strings.Join(l[max(0, len(l)-n):], ".")
}

func (o ownSet) inSDK(f Finding) bool {
	for dir, id := range o.sdkDirs {
		if f.Provider == id && strings.HasPrefix(f.File, dir) {
			return true
		}
	}
	return false
}

func (o ownSet) has(h string) bool {
	d := regDomain(h)
	return o.domains[d] || o.names[alnumRe.ReplaceAllString(strings.Split(d, ".")[0], "")]
}

// drop removes unlisted endpoints and outbound hosts on the project's own
// domains, and a vendor's findings inside that vendor's own SDK package
// (dify's sdks/nodejs-client is "dify-client": the SDK, not the app calling
// Dify; bench v0.3.0 V4). Calls from code outside the package still count,
// so a vendored or forked SDK (packages/openai) hides nothing else.
// ponytail: a package below the root only; the root package of a monorepo
// ("langfuse") names the product, not an SDK.
func (o ownSet) drop(all []Finding) []Finding {
	kept := all[:0]
	for _, f := range all {
		if o.inSDK(f) {
			continue
		}
		h, ok := strings.CutPrefix(f.Provider, "endpoint:")
		if f.Kind == "outbound-host" {
			h, ok = f.Match, true
		}
		// The project's own hosted AI service (Zammad's ai.zammad.com, #41) receives
		// a self-hosting customer's data: an ai. / llm. host stays an unlisted endpoint.
		if ok && f.Provider != configEndpoint && o.has(h) && !(f.Kind == "endpoint" && ownAIHostRe.MatchString(h)) {
			continue
		}
		kept = append(kept, f)
	}
	return kept
}

var (
	scriptOpenRe  = regexp.MustCompile(`(?i)<script\b[^>]*>`)
	scriptCloseRe = regexp.MustCompile(`(?i)</script\s*>`)
	nbCellRe      = regexp.MustCompile(`^\s*"cell_type"\s*:\s*"(\w+)"`)
	nbSourceRe    = regexp.MustCompile(`^\s*"source"\s*:\s*(\[|".*")\s*,?\s*$`)
	nbLineRe      = regexp.MustCompile(`^\s*(".*")\s*,?\s*$`)
)

// scriptLines keeps only the code of a component or notebook, blanking the
// rest so line numbers still point into the file (bench bug 7): Svelte / Vue /
// Astro <script> blocks and Astro frontmatter; notebook code cells, each JSON
// string decoded on its own line. ponytail: line-based (one tag or one source
// string per line, the layout nbformat and component files use); a notebook
// written on one line is read as nothing.
func scriptLines(name string, raw []string) []string {
	ext := strings.ToLower(path.Ext(name))
	if ext != ".svelte" && ext != ".vue" && ext != ".astro" && ext != ".ipynb" {
		return raw
	}
	out := make([]string, len(raw))
	if ext == ".ipynb" {
		code, src := false, false
		for i, l := range raw {
			switch {
			case src && strings.HasPrefix(strings.TrimSpace(l), "]"):
				src = false
			case src:
				if m := nbLineRe.FindStringSubmatch(l); m != nil {
					out[i] = nbString(m[1])
				}
			case nbCellRe.MatchString(l):
				code = nbCellRe.FindStringSubmatch(l)[1] == "code"
			case code && nbSourceRe.MatchString(l):
				if v := nbSourceRe.FindStringSubmatch(l)[1]; v == "[" {
					src = true
				} else {
					out[i] = nbString(v)
				}
			}
		}
		return out
	}
	in, front := false, false
	for i, l := range raw {
		if ext == ".astro" && strings.TrimSpace(l) == "---" && (i == 0 || front) {
			front = !front
			continue
		}
		if front {
			out[i] = l
			continue
		}
		rest := l
		if !in {
			loc := scriptOpenRe.FindStringIndex(rest)
			if loc == nil {
				continue
			}
			in, rest = true, rest[loc[1]:]
		}
		if loc := scriptCloseRe.FindStringIndex(rest); loc != nil {
			in, rest = false, rest[:loc[0]]
		}
		out[i] = rest
	}
	return out
}

// nbString decodes one notebook source string; shell and magic lines (!pip,
// %pip) are not Python.
func nbString(q string) string {
	var s string
	if json.Unmarshal([]byte(q), &s) != nil {
		return ""
	}
	s = strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", " ")
	if t := strings.TrimSpace(s); strings.HasPrefix(t, "!") || strings.HasPrefix(t, "%") {
		return ""
	}
	return s
}

// decodeText returns UTF-8 text: a UTF-16 file with a byte order mark (some
// Windows editors) is decoded, a UTF-8 BOM dropped (QA-1219 M2). Anything
// else is returned as is.
func decodeText(b []byte) []byte {
	if len(b) >= 2 && (b[0] == 0xFF && b[1] == 0xFE || b[0] == 0xFE && b[1] == 0xFF) {
		u := make([]uint16, (len(b)-2)/2)
		for i := range u {
			if b[0] == 0xFF {
				u[i] = uint16(b[2+2*i]) | uint16(b[3+2*i])<<8
			} else {
				u[i] = uint16(b[2+2*i])<<8 | uint16(b[3+2*i])
			}
		}
		return []byte(string(utf16.Decode(u)))
	}
	return bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
}

// binaryText: NUL bytes in the first 8 KB, unless the file is valid UTF-8
// with at most one NUL per 4 KB read (a literal '\x00' joined into a string,
// QA A8).
func binaryText(data []byte) bool {
	head := data[:min(len(data), 8192)]
	nul := bytes.Count(head, []byte{0})
	return nul > 0 && (nul > len(head)/4096 || !utf8.Valid(data))
}

// otherLang: source languages the scanner does not analyse. They are counted
// so the reports can say the result is incomplete.
var otherLang = map[string]string{".scala": "Scala", ".ex": "Elixir", ".exs": "Elixir", ".dart": "Dart", ".cpp": "C++", ".cc": "C++"}

// repoFileKind flags files whose presence answers a question by itself:
// lockfiles and dependency updaters (AI-39), CODEOWNERS (AI-72).
func repoFileKind(rel string) string {
	switch path.Base(rel) {
	case "package-lock.json", "yarn.lock", "pnpm-lock.yaml", "poetry.lock", "uv.lock", "Pipfile.lock", "go.sum", "bun.lockb", "Cargo.lock":
		return "lockfile"
	case "CODEOWNERS":
		return "codeowners"
	case "renovate.json", ".renovaterc", ".renovaterc.json":
		return "dependency-updater"
	}
	if rel == ".github/dependabot.yml" || rel == ".github/dependabot.yaml" {
		return "dependency-updater"
	}
	return ""
}

func matchAny(globs []string, rel string) bool {
	for _, g := range globs {
		if ok, _ := path.Match(g, rel); ok {
			return true
		}
	}
	return false
}

func add(out *[]Finding, f Finding) { *out = append(*out, f) }

// jsonStringsOutside marks the bytes of s that sit outside every JSON string on
// the line. Quotes are counted from the start of the line and a backslash-
// escaped quote does not open or close one; a JSON string cannot span lines, so
// a line is the whole scope. It is what tells a "name": "value" pair in
// package.json from the same text inside a script or a description (#20).
func jsonStringsOutside(s string) []bool {
	outside := make([]bool, len(s))
	open, escaped := false, false
	for i := 0; i < len(s); i++ {
		outside[i] = !open
		switch {
		case escaped:
			escaped = false
		case open && s[i] == '\\':
			escaped = true
		case s[i] == '"':
			open = !open
		}
	}
	return outside
}

// scanFile returns the file's findings; cut reports that maxPerFile was hit.
func scanFile(ctx context.Context, rel, kind string, raw []string) (out []Finding, cut bool) {
	code := kind == "py" || kind == "js" || kind == "go" || kind == "rb" || kind == "rs"
	localIDs := map[string]bool{} // vector DBs built only as a local store in this file (Z1)
	// Comments and docstrings are not evidence: "# TODO zero_data_retention=True",
	// "x = 1; /* new Anthropic() */", a docstring's usage example.
	lines := make([]string, len(raw))
	var packages map[string]string
	switch kind {
	case "pin":
		for _, l := range raw {
			if litePinRe.MatchString(l) {
				return []Finding{{File: rel, Kind: "lite-pin"}}, false // read by resolve; never output
			}
		}
		return nil, false
	case "nuget":
		lines, packages = nugetNames(raw), nugetProviders
	case "mix":
		lines, packages = mixNames(raw), mixProviders
	case "swiftpm":
		lines, packages = swiftNames(raw), swiftProviders
	case "pubspec":
		// Keep the usual YAML scan for host and environment references.
		for i, name := range pubspecNames(raw) {
			if id := dartProviders[name]; id != "" {
				if len(out) >= maxPerFile {
					return out, true
				}
				add(&out, Finding{File: rel, Line: i + 1, Kind: "dependency", Provider: id, Match: name})
			}
		}
		kind = "config"
		copy(lines, raw)
	case "gem":
		packages = gemProviders
		lines = gemNames(raw, strings.HasSuffix(strings.ToLower(rel), ".lock"))
	case "jvm":
		if e := path.Ext(rel); e == ".edn" || e == ".clj" { // deps.edn, project.clj: ; comments
			raw = cljLines(raw)
		}
		lines = jvmNames(raw)
	case "js":
		lines = blankSampleCode(stripBlockComments(raw))
	case "go":
		lines = stripBlockComments(raw)
		if e := path.Ext(rel); e == ".clj" || e == ".cljs" || e == ".cljc" {
			lines = cljLines(raw)
		}
	case "rs":
		lines = rustLines(raw)
	case "cargo":
		lines = cargoNames(raw)
	case "py":
		lines = blankDocstrings(raw)
	case "rb":
		lines = rubyLines(raw)
	default:
		copy(lines, raw)
		if dockerfile(strings.ToLower(path.Base(rel))) {
			lines = dockerEnv(raw)
		}
	}
	// composer.json: the top-level require object names the packages the app
	// ships; require-dev and composer.lock list tooling and transitive ones.
	if kind == "composer" {
		for _, d := range composerDeps(raw) {
			if id := composerProviders[d.name]; id != "" {
				add(&out, Finding{File: rel, Line: d.line, Kind: "dependency", Provider: id, Match: d.name})
			}
		}
	}
	for i, l := range lines {
		switch kind {
		case "js", "go", "gomod", "rs":
			lines[i] = stripComment(l, false)
		case "npm":
		default:
			lines[i] = stripComment(l, true)
		}
	}
	for i, l := range lines { // user:password@ or token@ in a URL never reaches a rule
		if strings.Contains(l, "@") && strings.Contains(l, "://") {
			lines[i] = userinfoRe.ReplaceAllString(l, "$1")
		}
	}
	// bind: the lines the import rules read names from. A Python import written
	// over several lines is one line there; every other rule reads lines, so a
	// finding keeps the line its text is on.
	bind := lines
	if kind == "py" {
		bind = joinPyImports(lines)
	}
	// A host can be "sent" (a request or client config) only in code and
	// config, never in JSON data (translations, fixtures) or a locale dir.
	jsonFile := kind == "config" && strings.HasSuffix(strings.ToLower(rel), ".json")
	canSend := code || kind == "config" && !jsonFile
	// JSON is data, except a base-URL key in a plugin / provider manifest
	// (openclaw.plugin.json, provider_descriptors.json): it configures the
	// client (report-50). A front-end preset (model.json) stays data.
	jsonBase := kind == "config" && strings.HasSuffix(strings.ToLower(rel), ".json") && manifestRe.MatchString(strings.ToLower(path.Base(rel)))
	// A Camunda REST connector template (task type io.camunda:http-json): its
	// url input is a request the engine sends (bench run 9 X18). ponytail:
	// Camunda's template shape only; every vendor URL in a "value" counts.
	camundaREST := kind == "config" && strings.HasSuffix(strings.ToLower(rel), ".json") && strings.Contains(strings.Join(raw, "\n"), `"io.camunda:http-json:`)
	locale := localePath(rel)
	if locale || kind == "config" && apiContract(raw) || kind == "py" && migrationPath(rel) {
		canSend, jsonBase, camundaREST = false, false, false
	}
	section, inDeps := "", false // pyproject.toml: only dependency tables/arrays count
	calls := 0
	var sdk map[string]string // names this file imports from a vendor SDK
	var sdkCall, sdkDeco, sdkFactory, sdkRef *regexp.Regexp
	var carrierAs map[string]string // alias -> the OpenAI / Anthropic client class it names (OpenAI as _VertexOpenAI)
	var carrierAsRe *regexp.Regexp
	var cloudAs map[string]string                      // alias -> cloud: AzureOpenAI as OpenAI
	modBase := ""                                      // the legacy openai module's address, set in this file
	liteFile, aiSDKFile, aiFile := false, false, false // imports litellm / crewai / dspy; the "ai" package; an AI-named module
	agentSDKFile := false                              // imports the Claude Agent SDK
	genaiFile := genaiEnvRe.MatchString(strings.Join(bind, "\n"))
	bifrostFile := false                                                          // Go: imports Bifrost's provider constants (bench run 9 X16)
	piFile := false                                                               // JS: imports the pi-ai LLM library (field test 1219 #2)
	agentsFile := kind == "py" && agentsPyFile(bind)                              // uses the OpenAI Agents SDK
	parallelFile := kind == "py" && parallelPyFile(bind)                          // uses the Parallel Python SDK
	rbLLMFile := kind == "rb" && rbLLMFileRe.MatchString(strings.Join(raw, "\n")) // a comment may be the only place that says so
	var rsUses map[string]bool
	if kind == "rs" {
		rsUses = rustUses(lines)
	}
	for _, l := range lines {
		agentSDKFile = agentSDKFile || strings.Contains(l, "claude_agent_sdk") || strings.Contains(l, "@anthropic-ai/claude-agent-sdk")
		liteFile = liteFile || kind == "py" && liteImportRe.MatchString(liteImportRe.in(l, ""))
		if kind == "js" {
			for _, m := range jsImportRe.FindAllStringSubmatch(jsImportRe.in(l, ""), -1) {
				aiSDKFile = aiSDKFile || npmPkg(m[1]) == "ai"
				aiFile = aiFile || aiModRe.MatchString(m[1])
				agentsFile = agentsFile || npmIndex[npmPkg(m[1])] == "openai-agents"
				piFile = piFile || piPkgRe.MatchString(m[1])
			}
		}
		if kind == "py" {
			if m := pyImportRe.FindStringSubmatch(pyImportRe.in(l, "")); m != nil {
				aiFile = aiFile || aiModRe.MatchString(m[1]+" "+m[2])
			}
		}
		if kind == "go" {
			if m := goImportRe.FindStringSubmatch(goImportRe.in(l, "")); m != nil {
				aiFile = aiFile || aiModRe.MatchString(m[1])
				bifrostFile = bifrostFile || m[1] == "github.com/maximhq/bifrost/core/schemas"
			}
		}
	}
	provDir := code && aiProviderDir(rel)
	if aiFile || provDir {
		out = append(out, Finding{File: rel, Kind: "ai-file"}) // marks the file AI-related; never output
	}
	var own map[string]bool        // class names this file imports from the repo's own code
	var params map[string][]string // positional parameters of the callees this file defines
	if code {
		own = ownNames(rel, kind, bind)
		params = paramNames(kind, lines)
		for _, c := range wrapClasses(kind, lines) {
			out = append(out, Finding{File: rel, Kind: "wrap-class", Match: c}) // read by resolve; never output
		}
		sdk = sdkNames(kind, bind)
		carrierAs, carrierAsRe = carrierAliases(kind, bind, sdk)
		cloudAs = cloudAliases(kind, bind, sdk)
		if kind == "py" && sdk["openai"] == "openai" {
			modBase = moduleBase(lines)
		}
		if len(sdk) > 0 {
			var alt []string
			for n := range sdk {
				alt = append(alt, regexp.QuoteMeta(n))
			}
			sort.Strings(alt)
			sdkCall = regexp.MustCompile(`\b(` + strings.Join(alt, "|") + `)((?:\.\w+)*)\(`)
			sdkDeco = regexp.MustCompile(`^\s*@(` + strings.Join(alt, "|") + `)\b`)
			// A factory returns or stores the vendor class to build the client
			// later (kotaemon _get_lc_class: "return ChatAnthropic").
			sdkFactory = regexp.MustCompile(`^\s*(?:return\s+|[\w.]+\s*(?::\s*[^=]+)?=\s*)(` + strings.Join(alt, "|") + `)\s*$`)
			if kind == "py" {
				sdkRef = regexp.MustCompile(`(?:^\s*|[(,]\s*)(` + strings.Join(alt, "|") + `)((?:\.\w+)*\.a?(?:call|create))\s*[,)]`)
			}
		}
	}
	proxyModel := map[int]string{}
	if kind == "config" { // Spring AI / LangChain4j credential properties (springAuto)
		proxyModel = liteProxyModels(lines)
		for i := range lines { // in line order: a map's own order changes from run to run
			id := proxyModel[i]
			// "anthropic/*" and ids of no known family: the prefix alone names the vendor
			pre, rest, _ := strings.Cut(id, "/")
			if mf, ok := classifyModel(id); ok && strings.Contains(lines[i], "{") && !strings.Contains(lines[i], `"`+id) && !strings.Contains(lines[i], "'"+id) {
				mf.File, mf.Line, mf.liteProxy = rel, i+1, true // {model: x, ...}: not a value the model rule below reads
				add(&out, mf)
			} else if !ok && litePrefix[pre] != "" && (rest == "*" || modelCharset.MatchString(id) && !tokenish.MatchString(id) && !keyRe.MatchString(id)) {
				if rest != "*" && !looksRouted(rest) {
					id = pre + "/..." // could be a pasted key: never printed
				}
				add(&out, Finding{File: rel, Line: i + 1, Kind: "model", Provider: litePrefix[pre], Match: id, liteProxy: true})
			}
		}
		for _, k := range springKeys(lines) {
			if k.base != "" {
				b := Finding{File: rel, Line: k.line + 1, Kind: "sdk-base", Provider: k.base, Match: "spring-" + k.id}
				add(&out, b) // read by resolve; never output
				continue
			}
			add(&out, Finding{File: rel, Line: k.line + 1, Kind: "config-key", Provider: k.id, Match: k.key})
		}
	}
	if py := kind == "py"; py || kind == "config" {
		if all := strings.Join(lines, "\n"); strings.Contains(all, "callback") && strings.Contains(all, "litellm") {
			for _, c := range liteCallbacks(lines, py) {
				c.File = rel
				add(&out, c)
			}
		}
	}
	// Only the rules whose literals occur somewhere in the file are tried on
	// its lines: a line is part of the file, so a rule absent from the file
	// matches none of them. (llm-key-store reads a line with its string
	// literals blanked; its literals hold no quote, so they are in the line.)
	joined := strings.Join(lines, "\n")
	jlow := foldLine(joined)
	// What a rule asks of the whole file is worked out once, on first use: asked
	// again on every line, a 500 KB file of client calls took half a minute.
	inFile := func(re *regexp.Regexp) func() bool {
		return sync.OnceValue(func() bool { return re.MatchString(joined) })
	}
	hasCloudClient, goOpenAIBedrock := inFile(cloudClientRe), inFile(goOpenAIBedrockRe)
	azureOther, azureOpen := inFile(azureOtherRe), inFile(azureOpenRe)
	storesSet, aiOpenAI := inFile(storeSetRe), sync.OnceValue(func() bool { return aiSDKOpenAI(lines) })
	envLines := sync.OnceValue(func() (out []string) {
		for _, l := range lines {
			if envRefRe.MatchString(l) {
				out = append(out, l)
			}
		}
		return out
	})
	goFileCloud := sync.OnceValue(func() string { return goOptCloud(joined, sdk) })
	goFileBase := sync.OnceValue(func() string { // the first option.WithBaseURL(...) of the file
		if loc := goBaseOptRe.FindStringIndex(joined); loc != nil {
			return joined[loc[0]:min(len(joined), loc[1]+400)]
		}
		return ""
	})
	var libs libClients
	if code {
		libs = libClientsOf(rel, joined)
	}
	var fileVC []vendorCall
	for _, vc := range vendorCalls {
		if vc.hint.may(joined, jlow) {
			fileVC = append(fileVC, vc)
		}
	}
	var fileSig []int
	for k := range appSignals {
		if appSignalHints[k].may(joined, jlow) {
			fileSig = append(fileSig, k)
		}
	}
	var fileGC []genericCall
	for _, g := range genericCalls {
		if g.hint.may(joined, jlow) {
			fileGC = append(fileGC, g)
		}
	}
	// The AI SDK's experimental_evaluate (dub's link check). "evaluate" is a
	// common name (Playwright's page.evaluate, mathjs), so only the name this
	// file imports it under from "ai" counts, and never as a method call.
	if kind == "js" && strings.Contains(joined, "experimental_evaluate") {
		for _, l := range joinJSImports(lines) {
			if m := aiEvaluateRe.FindStringSubmatch(l); m != nil {
				name := "experimental_evaluate"
				if m[1] != "" {
					name = m[1]
				}
				fileGC = append(fileGC, genericCall{re: regexp.MustCompile(`(?:^|[^.\w$])` + regexp.QuoteMeta(name) + `\(`), purpose: "evaluation", aiSDK: true})
			}
		}
	}
	if libs.jvmCohere {
		fileGC = append(fileGC, jvmCohereCalls(joined)...)
	}
	jvmSeen := map[string]bool{} // one import finding per package: a file imports a dozen types of it
	for i, line := range lines {
		if i%256 == 0 && ctx.Err() != nil {
			return nil, false // the scan was cancelled: ScanContext drops everything
		}
		if len(out) >= maxPerFile || calls >= maxCallsPerFn {
			cut = true
			break
		}
		if len(raw[i]) > maxLineBytes && kind != "npm" { // minified / generated; a minified package.json is still a manifest
			continue
		}
		ln := i + 1
		f := func(kind, prov, match string) Finding {
			return Finding{File: rel, Line: ln, Kind: kind, Provider: prov, Match: match}
		}
		for _, m := range keyRe.FindAllString(keyRe.in(raw[i], ""), -1) {
			add(&out, f("hardcoded-key", "", keyType(m))) // type only, never the value
		}
		// Comments are not evidence (commented-out code, docs, TODOs).
		if t := strings.TrimSpace(line); t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "* ") {
			continue
		}
		low := foldLine(line) // for the rules' literal hints (lineRe.in, litHint.may)
		if c := keyColumn(rel, kind, line); c != "" {
			add(&out, f("db-key-column", "", c))
		}
		if fact, lang := sentryDefault(kind, line, lines, i); fact != "" {
			add(&out, f(fact, "", lang)) // read by sentryAuto; never output
		}
		if kind == "sql" {
			if m := pgExtRe.FindString(line); m != "" {
				add(&out, f("vendor-call", "pgvector", shorten(m)))
			}
			continue // seed rows in SQL are data, not evidence
		}
		if !code { // the vendor's id only, never the value
			if m := sdkBaseRe.FindStringSubmatch(sdkBaseRe.in(line, low)); m != nil {
				b := f("sdk-base", hostTarget(strings.ToLower(m[3]), m[4]), "openai") // read by resolve; never output
				if m[2] != "" {
					b.Match = "anthropic"
				}
				add(&out, b)
			}
			if sw, to, ok := switchedOn(false, line, lines, i); ok {
				add(&out, f("sdk-base", to, sw))
			}
			if pair := k8sEnv(lines, i); pair != "" {
				if m := sdkBaseRe.FindStringSubmatch(pair); m != nil {
					b := f("sdk-base", hostTarget(strings.ToLower(m[3]), m[4]), "openai")
					if m[2] != "" {
						b.Match = "anthropic"
					}
					add(&out, b)
				}
				if sw, to, ok := switchedOn(false, pair, nil, 0); ok {
					add(&out, f("sdk-base", to, sw))
				}
			}
		} else if sw, to, ok := switchedOn(true, line, lines, i); ok {
			b := f("sdk-base", to, sw)
			b.fileOnly = true
			add(&out, b)
		}
		if kind == "env" { // names only: env values are never read into findings
			name, _, _ := strings.Cut(line, "=")
			if m := heliconeRe.FindString(line); m != "" && sdkBaseRe.MatchString(line) {
				add(&out, f("endpoint", "helicone", m)) // a fixed host, no part of the value
			}
			for _, m := range envRe.FindAllString(name, -1) {
				add(&out, f("env", envIndex[m], m))
			}
			for _, sig := range appSignals {
				if m := sig.re.FindString(name); m != "" && !sig.codeOnly {
					add(&out, f(sig.kind, "", shorten(strings.TrimSpace(m))))
				}
			}
			continue
		}
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			section = strings.ToLower(t)
		}

		// Imports and declared dependencies.
		switch kind {
		case "py":
			if m := pyImportRe.FindStringSubmatch(pyImportRe.in(line, low)); m != nil {
				mods := []string{m[1]}
				if m[1] == "" {
					mods = strings.Split(m[2], ",")
				}
				for _, mod := range mods {
					mod = strings.TrimSpace(mod)
					if agentsFile && (mod == "agents" || strings.HasPrefix(mod, "agents.")) {
						add(&out, f("import", "openai-agents", mod))
					}
					if parallelFile && (mod == "parallel" || strings.HasPrefix(mod, "parallel.")) {
						add(&out, f("import", "parallel", mod))
					}
					id := longestPrefix(pyIndex, mod, '.')
					if id == "" && m[1] != "" {
						// from google import genai: the vendor module is one level down
						// from the namespace the line names.
						for _, name := range importedNames(bind[i]) {
							if sid := pySubmodule(mod, name); sid != "" {
								add(&out, f("import", sid, mod+"."+name))
								break
							}
						}
						continue
					}
					if id = awsSageMaker(id, mod, importedNames(bind[i])...); id != "" {
						add(&out, f("import", id, mod))
						if byID[id].Kind == "framework" {
							// from llama_index.llms import Replicate -> Replicate
							for _, cls := range importedNames(bind[i]) {
								if cid := classProvider(cls); cid != "" {
									add(&out, f("import", cid, mod+"."+cls))
								}
							}
						}
					}
				}
			}
		case "js":
			for _, m := range jsImportRe.FindAllStringSubmatch(jsImportRe.in(line, low), -1) {
				if id := npmIndex[npmPkg(m[1])]; id != "" {
					add(&out, f("import", id, npmPkg(m[1])))
				}
			}
		case "go":
			if m := goImportRe.FindStringSubmatch(goImportRe.in(line, low)); m != nil {
				if id := goVendor(m[1]); id != "" {
					add(&out, f("import", id, m[1]))
				}
			}
			if m := jvmImportRe.FindStringSubmatch(line); m != nil && !jvmSeen[m[1]] { // only .java and .kt files have such a line
				jvmSeen[m[1]] = true
				add(&out, f("import", jvmSDKs[m[1]].id, m[1]))
			}
			if bifrostFile {
				for _, m := range bifrostProviderRe.FindAllStringSubmatch(line, -1) {
					add(&out, f("vendor-call", bifrostProviders[m[1]], m[0]))
				}
			}
		case "npm":
			// A line can hold several pairs, and a minified manifest puts the whole
			// dependency map on one: every pair outside a string is a declaration (#20).
			if ms := npmDepRe.FindAllStringSubmatchIndex(line, -1); len(ms) > 0 {
				outside := jsonStringsOutside(line)
				for _, m := range ms {
					if !outside[m[0]] {
						continue // text inside a script or a description
					}
					name, val := line[m[2]:m[3]], line[m[4]:m[5]]
					declared := name
					if strings.HasPrefix(val, "npm:") {
						// An npm alias installs a package under another name:
						// "my-anthropic": "npm:@anthropic-ai/sdk@^0.30.0". Look up the
						// package it names, and keep the alias name when that package is
						// not in the table, so a fork installed as "openai" still counts.
						if pkg := npmPkg(val); npmIndex[pkg] != "" {
							declared = pkg
						}
					}
					if id := npmIndex[declared]; id != "" {
						add(&out, f("dependency", id, name))
					}
					// An AI package from a folder outside the repo: its vendor calls are not scanned (#47).
					local, isLocal := strings.CutPrefix(val, "file:")
					if !isLocal {
						local, isLocal = strings.CutPrefix(val, "link:")
					}
					if isLocal && !devPath(rel) && aiNameRe.MatchString(name) && strings.HasPrefix(path.Join(path.Dir(rel), local)+"/", "../") {
						add(&out, f("external-ai", "", name+" ("+local+")"))
					}
				}
			}
			if m := aiSDKOpenAIDepRe.FindStringSubmatch(line); m != nil {
				if major, _ := strconv.Atoi(m[1]); major >= 2 {
					add(&out, f("ai-sdk-responses", "", m[0])) // internal marker for resolve; never output
				}
			}
		case "rb":
			out = append(out, rubyFindings(line, lines, i, rbLLMFile, f)...)
			// A vendor-named provider class (Zammad's AI::Provider::Azure < AI::Provider,
			// Discourse AI's Cohere < Base) in an AI provider folder: the app sends to
			// that vendor at an address and key the admin configures (#41, #48).
			if m := rbClassRe.FindStringSubmatch(line); provDir && m != nil {
				if id := classVendor(m[1]); id != "" {
					v := f("vendor-call", id, "class "+m[1]+" (AI provider class)")
					v.byok, v.cfgClass = true, true
					add(&out, v)
				}
			}
		case "rs":
			out = append(out, rustFindings(line, lines, i, rsUses, f)...)
		case "cargo":
			if id := crateID(line); id != "" {
				add(&out, f("dependency", id, line))
			} else if !devPath(rel) && strings.Contains(strings.ToLower(line), "llm") && aiNameRe.MatchString(line) && !strings.Contains(raw[i], "path") {
				// An LLM crate the scanner has no rules for (llm_adapter, #47). ponytail:
				// a path crate is skipped on its own line only; a member's
				// `{ workspace = true }` line for an in-repo crate still counts.
				add(&out, f("external-ai", "", line))
			}
			continue
		case "gem", "nuget", "mix", "swiftpm":
			if id := packages[line]; id != "" {
				add(&out, f("dependency", id, line))
			}
			continue
		case "jvm":
			add(&out, f("dependency", jvmProvider(line), line)) // jvmNames kept AI SDK artifacts only
			continue
		case "gomod":
			if m := goModRe.FindStringSubmatch(line); m != nil {
				if id := goVendor(m[1]); id != "" {
					add(&out, f("dependency", id, m[1]))
				}
			}
		case "pip":
			var names []string
			pyproj := strings.HasSuffix(rel, "pyproject.toml")
			if m := reqLineRe.FindStringSubmatch(line); m != nil && !pyproj {
				names = append(names, m[1])
			}
			if pyproj {
				t := strings.TrimSpace(line)
				if depArrayRe.MatchString(t) {
					inDeps = true
				}
				if inDeps || strings.Contains(section, "dependencies") {
					for _, m := range pyprojDepRe.FindAllStringSubmatch(line, -1) {
						names = append(names, m[1]+m[2])
					}
				}
				if inDeps && strings.Contains(t, "]") {
					inDeps = false
				}
			} else {
				for _, m := range pyprojDepRe.FindAllStringSubmatch(line, -1) {
					names = append(names, m[1]+m[2])
				}
			}
			seen := map[string]bool{}
			for _, nm := range names {
				if id := pipIndex[pipNorm(nm)]; id != "" && !seen[nm] {
					seen[nm] = true
					add(&out, f("dependency", id, pipNorm(nm)))
				}
			}
		}

		// Env var names (never values).
		envLine := line
		if envUpperUnderscore && !upperUnderscore(line) {
			envLine = "" // no NAME_ shape on the line: no table env name (perf, field test 1219 #13)
		}
		for _, m := range envRe.FindAllString(envLine, -1) {
			e := f("env", envIndex[m], m)
			e.envRead = code && envRefRe.MatchString(line)
			// "NAME=..." in a string: code writing an env file (a dev stack's
			// LANGSMITH_TRACING=false), not the app reading it (bench R3).
			e.tmpl = code && strings.Contains(line, m+"=") && strings.ContainsAny(line[max(0, strings.Index(line, m+"=")-1):][:1], "\"'`")
			// Names only, nothing read: an allowlist of env names, a "<NAME>"
			// placeholder, a JSON catalog's env array (report-50: Helicone and Opik
			// "called" from such lists).
			e.tmpl = e.tmpl || code && !e.envRead && (len(envListRe.FindAllString(line, 3)) >= 2 || strings.Contains(line, "<"+m+">")) ||
				kind == "config" && strings.HasSuffix(strings.ToLower(rel), ".json")
			add(&out, e)
		}

		// Endpoints. A templated host label (f"https://{svc}.openai.azure.com",
		// `https://${name}.openai.azure.com`) is matched as "*". A vendor host
		// is an endpoint only where it is sent: a request or client argument,
		// a base-URL setting, or a name that reaches one in this file. Anywhere
		// else (a comparison, a host table) it is a "host" mention.
		hosts := map[string]bool{}
		tline, tlow := line, low
		if tmplHostRe.in(line, low) != "" {
			tline = tmplHostRe.ReplaceAllString(line, "x0tmpl")
			tlow = foldLine(tline)
		}
		for _, mi := range urlRe.FindAllStringSubmatchIndex(urlRe.in(tline, tlow), -1) {
			m := []string{tline[mi[0]:mi[1]], tline[mi[2]:mi[3]], tline[mi[4]:mi[5]], tline[mi[6]:mi[7]]}
			h := strings.ReplaceAll(strings.ToLower(m[2]), "x0tmpl", "*")
			id, region := matchHost(strings.ReplaceAll(h, "*", "x0tmpl"))
			if mcpPathRe.MatchString(m[3]) {
				// An MCP server (api.githubcopilot.com/mcp/, mcp.exa.ai/mcp in an MCP
				// catalog): MCP use (appSignals), not a model or search API, and not an
				// unlisted AI endpoint (bench v0.3.0 V3, run 8 X3). ponytail: the
				// /mcp path only; an MCP server on another path stays a host.
				continue
			}
			if id == "" {
				id = pathVendor(h + m[3])
			}
			sure := true
			if azureSharedRe.MatchString(h) {
				if id, sure = azureShared(m[3], lines, i, azureOther, azureOpen); id == "" {
					continue
				}
			}
			// A consumer web host (claude.ai, chatgpt.com) counts only as a request
			// URL, never through a url: key in a listing (QA T5). Nor does a
			// vendor's bare site root (url: 'https://metaso.cn/' in a mini-app
			// list, bench run 7 W4); a cluster host's root (x.cloud.qdrant.io) still does.
			// A web page on a vendor's API host (fetch("https://ollama.com/library")
			// reads the model catalog page, continue fetchModels.ts) is not its API.
			cs := canSend && !(id != "" && vendorPageRe.MatchString(m[3]))
			siteRoot := strings.Trim(m[3], "/") == "" && strings.TrimPrefix(h, "www.") == regDomain(h)
			sent, name := cs && sentAt(lines, i, tline, mi[0], (id != "" && !siteRoot || apiURLRe.MatchString(h+m[3])) && !webHost(h)), ""
			sent = sent || jsonBase && id != "" && baseKeyRe.MatchString(valuePrefix(tline, mi[0])) ||
				camundaREST && id != "" && camundaValueRe.MatchString(valuePrefix(tline, mi[0]))
			// addr: set under a base-URL key. The slot of an address parameter
			// (W1) sends the value but is not addr: a helper's endpoint
			// parameter takes any URL, weather and billing APIs too.
			addr := sent && (baseKeyRe.MatchString(ctxPrefix(lines, i, valuePrefix(tline, mi[0]))) || endpointCtorRe.MatchString(valuePrefix(tline, mi[0])))
			if code && cs && urlGetterRe.MatchString(argParam(params, valuePrefix(tline, mi[0]))) {
				sent = true
			}
			if cs && !sent && code && id != "" && !webHost(h) && returnRe.MatchString(tline[:mi[0]]) && urlGetter(lines, i) {
				sent = true // AIProvider::Groq => Ok("https://api.groq.com/..."), in fn get_base_url
			}
			if cs && !sent && code && id != "" && !webHost(h) && (returnedAndSent(lines, i, valuePrefix(tline, mi[0])) || tableSent(lines, i, valuePrefix(tline, mi[0]))) {
				sent = true // fetch(runtimeUrl(region)), with runtimeUrl returning this URL; fetch(HOSTS[name])
			}
			if cs && !sent {
				name = assignedName(lines, i, tline, mi[0])
			}
			if id != "" && !sent && name == "" && webHost(h) {
				id = "" // a consumer web host counts only as a request URL
			}
			site, vend := false, false
			if id == "" && code && (sent || name != "") && strings.HasPrefix(hostTarget(h, ""), "endpoint:") && !placeholderHost(h) && !nonAIHost(h) {
				id = "endpoint:" + h // a request to a host outside the table: kept only in AI-related files (resolve)
				// A vendor's login, console or docs host is that vendor's, as a
				// mention. ponytail: another host under its domain stays an unlisted
				// endpoint: api.inference.wandb.ai is not W&B Weave, and
				// router.tetrate.ai/auth is a signup page (50-app re-run 12-22).
				if v, ws := vendorHost(h); v != "" && ws {
					id, site, vend = v, true, true
				} else if authPathRe.MatchString(m[3]) {
					id = "" // an OAuth / token / userinfo URL is a login, not an AI endpoint (lobe-chat's Google userinfo probe)
				}
			}
			if id != "" && !hosts[h] {
				hosts[h] = sent || !strings.HasPrefix(id, "endpoint:") // a pending unlisted host may still be an outbound host
				e := f("endpoint", id, h)
				// A chat / generation-shaped path makes the request AI-related in any file.
				// So does an address setting next to an LLM client name (a provider
				// registry file that imports no AI library; bench run 7 W3), unless it
				// is an OAuth login URL (tokenEndpoint: 'https://auth.openai.com/oauth/token').
				// A base URL that names the API it speaks (openai.qiniu.com/v1,
				// api.longcat.chat/openai/v1) needs no client name near it.
				// A vendor's own other host keeps the catch-all's gate: it alone
				// never makes a file AI-related (hermes-agent's LINE adapter).
				e.aiOnly = (strings.HasPrefix(id, "endpoint:") || vend) && !aiPathRe.MatchString(m[3]) &&
					!(addr && !authPathRe.MatchString(m[3]) && (aiDialectURLRe.MatchString(h+m[3]) || aiIdentNear(lines, i)))
				e.assign = name
				// Anywhere else an unlisted host is an AI endpoint only when its call
				// site carries an AI payload or path (bench bug 1): a weather,
				// Airtable or login request in an AI tool is another outbound host.
				e.aiSig = !e.aiOnly || aiHostRe.MatchString(h) || aiSigPathRe.MatchString(m[3]) || aiCallSite(lines, i)
				if e.aiOnly && sent && (!e.aiSig || shareHostRe.MatchString(h)) && !vend {
					e.Kind, e.Provider = "outbound-host", ""
				}
				// A constant or setting that holds the vendor's model list (Sentry's
				// OPENROUTER_MODELS_API_URL, read for prices) is a catalog read: it
				// sends the vendor no customer data (bench run 9 X14). ponytail: a
				// model list fetched in place (fetchJson(".../v1/models",
				// { Authorization: k })) still counts, as it carries the customer's
				// key; a keyed request through such a constant reads as a catalog read.
				// Gemini generates under /v1beta/models/{model}:generateContent, so
				// its /models is a generation base (gpt_academic gemini_endpoint);
				// Replicate runs models under /v1/models/{owner}/{name}/predictions.
				// A static model catalog file (models.dev/api.json, NVIDIA's
				// featured-models.json) is downloaded, never sent data (run 10 AA8).
				// A key next to the list URL (Authorization: Bearer {key} in the
				// fetch, required_env=("OPENAI_API_KEY",) in a provider registry
				// whose calls go through a library) still counts (v0.4.2 R2).
				if !sent && name == "" || modelCatalogFileRe.MatchString(m[3]) || !strings.HasPrefix(id, "endpoint:") && id != "google-gemini" && id != "replicate" && modelListPathRe.MatchString(m[3]) && assignEndRe.MatchString(valuePrefix(tline, mi[0])) && !keyNear(lines, i) {
					e.Kind = "host"
				}
				if site {
					e.Kind, e.site = "host", true
				}
				if !sure {
					e.Kind, e.assign = "host", ""
				}
				// A stub request with a placeholder key ('Token YOUR_API_KEY', big-AGI #45) sends nothing real.
				// mi indexes tline, where x0tmpl can make the line longer than lines[i]
				// (PostHog: `${h}` -> x0tmpl panicked in window), so window reads tline.
				if sent && placeholderKey(window(append([]string{tline}, lines[i+1:]...), 0, mi[1])) {
					e.Kind = "host"
				}
				if e.Kind == "endpoint" {
					e.Region = region
				}
				if s := strings.ToLower(m[1]); s == "http" || s == "ws" {
					e.Flags = []string{"plaintext-http"}
				}
				add(&out, e)
				if um := urlModelRe.FindStringSubmatch(m[3]); um != nil {
					if mf, ok := classifyModel(um[1]); ok {
						mf.File, mf.Line = rel, ln
						add(&out, mf)
					}
				}
			}
		}

		if m := consumerRe.FindString(consumerRe.in(line, low)); m != "" {
			add(&out, f("consumer-endpoint", "", strings.TrimSpace(m)))
		}
		for _, k := range fileSig {
			sig := appSignals[k]
			if sig.codeOnly && !code {
				continue
			}
			if !appSignalHints[k].may(line, low) { // see fileSig
				continue
			}
			text, lowText := line, low
			if sig.kind == "llm-key-store" { // an identifier, never prose in a string
				text = literalRe.ReplaceAllString(line, `""`)
				lowText = foldLine(text)
			}
			if !appSignalHints[k].may(text, lowText) {
				continue
			}
			if m := sig.re.FindString(text); m != "" && !(sig.kind == "mcp" && strings.Contains(m, "://docs.")) {
				if u := urlRe.FindStringSubmatch(m); u != nil { // host only: MCP URLs carry keys in the path and query
					m = u[2]
				}
				a := f(sig.kind, "", shorten(strings.TrimSpace(m)))
				a.aiOnly = sig.aiOnly
				add(&out, a)
			}
		}
		if code && (promptAssignRe.MatchString(promptAssignRe.in(line, low)) || kind == "rb" && rbPromptRe.MatchString(rbPromptRe.in(line, low))) {
			re := pyInterpRe
			switch kind {
			case "rb":
				re = rbInterpRe
			case "js", "go":
				re = jsInterpRe
			}
			for _, m := range re.FindAllStringSubmatch(line, -1) {
				pf := f("prompt-field", "", strings.TrimRight(m[1], "."))
				pf.Data, pf.aiOnly = dataCategories(m[1]), true
				add(&out, pf)
			}
		}

		// Model ids in string literals (and bare config values).
		lits, litAt := literalsAt(line)
		if !code {
			if m := cfgValueRe.FindStringSubmatchIndex(line); m != nil {
				lits, litAt = append(lits, line[m[2]:m[3]]), append(litAt, m[2])
			}
		}
		for li, lit := range lits {
			// A string that is exactly a URL to a host outside the vendor table:
			// listed as an outbound host when the file is AI-related (a docs
			// search or tool endpoint an assistant calls).
			if m := urlRe.FindStringSubmatch(lit); code && m != nil && m[0] == lit && apiURLRe.MatchString(m[2]+m[3]) {
				h := strings.ToLower(m[2])
				_, parent, _ := strings.Cut(h, ".")
				if vendor, _ := matchHost(parent); vendor == "" && vendorDomains[regDomain(h)] == "" && !hosts[h] && strings.HasPrefix(hostTarget(h, ""), "endpoint:") && !nonAIHost(h) { // au.api.openai.com: a vendor's regional host
					hosts[h] = true
					o := f("outbound-host", "", h)
					o.aiOnly = true
					add(&out, o)
				}
			}
			id, _ := matchHost(strings.ToLower(lit))
			sure := true
			if azureSharedRe.MatchString(lit) {
				id, sure = azureShared("", lines, i, azureOther, azureOpen)
			}
			if id != "" && !hosts[strings.ToLower(lit)] {
				hosts[strings.ToLower(lit)] = true
				e := f("host", id, strings.ToLower(lit))
				if !sure {
					// stays a mention
				} else if canSend && sentAt(lines, i, line, litAt[li], true) {
					e.Kind = "endpoint"
				} else if canSend {
					if e.assign = assignedName(lines, i, line, litAt[li]); e.assign != "" {
						e.Kind = "endpoint"
					}
				}
				if e.Kind == "endpoint" || !webHost(e.Match) {
					add(&out, e)
				}
			}
			if mf, ok := classifyModel(lit); ok {
				mf.File, mf.Line = rel, ln
				// help or example text: "e.g. 'anthropic/claude-x'", placeholder="openai/gpt-4o-mini"
				mf.text = code && (inLiteral(line[:litAt[li]]) || exampleKeyRe.MatchString(valuePrefix(line, litAt[li])))
				mf.lcVal = codeValue(kind, line, litAt[li], lit)
				mf.liteProxy = proxyModel[i] != ""
				add(&out, mf)
			}
		}

		// Vendor-specific constructors (one finding per provider per line).
		vseen := map[string]bool{}
		var vmatch []string // vendor-call texts on this line
		aws := ""
		if kind == "py" {
			aws = awsClient(lines, i, line)
		}
		for _, vc := range fileVC {
			if !vc.hint.may(line, low) && (aws == "" || !vc.hint.may(aws, foldLine(aws))) {
				continue
			}
			loc := vc.re.FindStringIndex(line)
			if loc == nil && aws != "" && !vseen[vc.id] && vc.re.MatchString(aws) {
				vseen[vc.id] = true
				add(&out, f("vendor-call", vc.id, aws))
				continue
			}
			if loc != nil && !vseen[vc.id] {
				if kind == "go" && (declRe.MatchString(line[:loc[0]]) || methodDeclRe.MatchString(line[:loc[0]])) || fnDeclRe.MatchString(line[:loc[0]]) || strings.HasSuffix(strings.TrimRight(line[:loc[0]], " "), "class") {
					continue // class BedrockModel(models.Model), public record ElasticsearchVectorStore(...), function OpenAI(props) (Dub's SVG icon): the app declares its own type or function
				}
				m := line[loc[0]:loc[1]]
				if (jsonFile || code && inText(line[:loc[0]])) && strings.HasSuffix(m, "(") {
					// A code call inside a JSON string is data (Cognee's conformance cases,
					// field test 1219 #9); quoted in a string in code it is help or error
					// text (browser-use). ponytail: per-line quote state (inText).
					continue
				}
				vseen[vc.id] = true
				vmatch = append(vmatch, m)
				v := f("vendor-call", vc.id, shorten(strings.TrimSpace(strings.TrimSuffix(m, "("))))
				if locale { // help text in a translation file ("localhost:11434", mealie #38): a mention
					v.Kind = "host"
					add(&out, v)
					continue
				}
				// A member call on an own import (Zero's env.AI.run, with env from
				// its own ../env module) is a call on that object, not an own class.
				ctor := strings.TrimPrefix(m, "new ")
				n := leadIdentRe.FindString(ctor)
				if rest := ctor[len(n):]; own[n] && (!strings.HasPrefix(rest, ".") || strings.HasPrefix(rest, ".new")) {
					// nanobot's own MemoryClient, a block's own ExaSearchResults model
					// (report-50): resolve keeps it only if the class wraps the SDK's.
					v.own = n
				}
				v.carrier = redirectedSDK(m)
				if code && strings.HasSuffix(m, "(") {
					w := window(lines, i, loc[1]-1)
					if localStore(vc.id, w) {
						localIDs[vc.id] = localIDs[vc.id] || !envRefRe.MatchString(w) // an env URI with a Lite default may be cloud
						continue
					}
					if _, _, set, _ := baseURL(w); !set && placeholderKey(w) {
						continue // a stub client with a placeholder key (#45); with a base URL, W1 (sdkRedirect) decides
					}
					v.byok = keyPassedIn(w, envLines())
					if vc.id == "google-gemini" {
						if vertexRedirRe.MatchString(w) {
							continue // vertexai=True: read as Vertex AI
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
				add(&out, v)
			}
		}
		// Azure OpenAI's deployment path exists only on Azure: appended to an
		// endpoint from config it is Azure OpenAI whatever the host (cloud run 9 Z7).
		if code && !vseen["azure-openai"] && !strings.Contains(line, "://") { // a full URL goes through the host table
			if m := azureDeployPathRe.FindString(azureDeployPathRe.in(line, low)); m != "" {
				vseen["azure-openai"] = true
				add(&out, f("vendor-call", "azure-openai", m))
			}
		}
		// pi-ai: getModel("anthropic", "claude-...") picks the provider pi-ai
		// sends the prompt to. A provider from a variable names nothing.
		if piFile {
			for _, m := range piGetModelRe.FindAllStringSubmatch(line, -1) {
				if id := piProviders[m[1]]; id != "" && !vseen[id] {
					vseen[id] = true
					add(&out, f("vendor-call", id, "getModel(\""+m[1]+"\") (pi-ai)"))
				}
			}
		}
		// OpenAI / Anthropic clients go to their own vendor unless a base URL
		// points them elsewhere: a known host is that vendor, any other host or a
		// base URL from config is an unlisted endpoint.
		if code {
			locs := carrierCtorRe.FindAllStringSubmatchIndex(carrierCtorRe.in(line, low), -1)
			if carrierAsRe != nil {
				locs = append(locs, carrierAsRe.FindAllStringSubmatchIndex(line, -1)...)
			}
			for _, loc := range locs {
				name, shown := line[loc[2]:loc[3]], ""
				if o := carrierAs[name]; o != "" { // judged as the class it names, shown as written
					name, shown = o, name
				}
				if own[name] || strings.HasSuffix(name, "Provider") && sdk[name] == "" || fnDeclRe.MatchString(line[:loc[0]]) || inText(line[:loc[0]]) {
					continue // import OpenAI from './models/openai', function OpenAI(props): the app's own class or function
				}
				if id := cloudAs[line[loc[2]:loc[3]]]; id != "" {
					continue // from openai import AzureOpenAI as OpenAI: read with the SDK calls below
				}
				w := window(lines, i, loc[1]-1)
				if rest := line[loc[1]-1:]; strings.HasPrefix(rest, w) && strings.HasPrefix(rest[len(w):], ".with_options(") {
					w += rest[len(w):] // OpenAI().with_options(base_url="..."): the copy is what sends
				}
				w = spreadArgs(w, lines)
				if strings.Contains(line[loc[3]:loc[1]], "::") { // Ruby: OpenAI::Client.new(...) or without parentheses
					name += "::Client.new"
					if line[loc[1]-1] != '(' {
						w = line[loc[1]:]
					}
				}
				if rest := line[loc[1]-1:]; strings.HasPrefix(rest, w) && toolsOnlyRe.MatchString(rest[len(w):]) {
					continue // createAnthropic().tools.x(): a tool definition, no request
				}
				if strings.HasSuffix(name, "Provider") && handedClient(w, lines) {
					continue // the client handed in is read on its own line
				}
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
				if !set && (name == "OpenAILike" || name == "createOpenAICompatible") {
					set = true // always custom: no default host
				}
				if !set && placeholderKey(w) {
					continue // OpenAI({ apiKey: 'unused' }) with no base URL: a stub (#45); with one, W1 redirects it
				}
				byok := keyPassedIn(w, envLines())
				if optional && name != "OpenAILike" && name != "createOpenAICompatible" {
					// createAnthropic({ baseURL: process.env.X }): the SDK's own
					// vendor unless the setting is present.
					v := carrierCall(f, name, "", "", false)
					v.Match += " (endpoint may be overridden by config)"
					v.Flags, v.byok = []string{"endpoint-override"}, byok
					if shown != "" {
						v.Match = shown + strings.TrimPrefix(v.Match, name)
					}
					add(&out, v)
				}
				v := carrierCall(f, name, host, port, set)
				v.byok = byok
				if shown != "" {
					v.Match = shown + strings.TrimPrefix(v.Match, name)
				}
				add(&out, v)
			}
			if m := javaClientRe.FindStringSubmatch(javaClientRe.in(line, low)); m != nil {
				if v, ok := javaClient(f, m, lines, i); ok && !vseen[v.Provider] {
					vseen[v.Provider] = true
					add(&out, v)
				}
			}
			if loc := openaiModBaseRe.FindStringIndex(openaiModBaseRe.in(line, low)); loc != nil {
				host, port, set, _ := baseURL("base_url=" + line[loc[1]:])
				if set {
					add(&out, carrierCall(f, "openai.base_url", host, port, set))
				}
			}
			// oai.helicone.ai and anthropic.helicone.ai pass the request on to that
			// maker: both companies get the prompt.
			if m := heliconeRe.FindStringSubmatchIndex(line); m != nil && canSend {
				if id := map[string]string{"oai": "openai", "anthropic": "anthropic"}[line[m[2]:m[3]]]; !vseen[id] {
					vseen[id] = true
					add(&out, f("vendor-call", id, line[m[2]:m[1]]+" (through Helicone)"))
				}
			}
			for _, v := range libs.find(line, lines, i, f) {
				if !vseen[v.Provider] {
					vseen[v.Provider] = true
					add(&out, v)
				}
			}
			if parallelFile {
				if m := parallelPyCallRe.FindStringSubmatch(line); m != nil {
					add(&out, f("vendor-call", "parallel", m[1]+"()"))
				}
			}
			if agentsFile {
				if m := agentsRunRe[kind].FindStringSubmatch(line); m != nil {
					v := f("vendor-call", "openai", strings.Join(m[1:], "")+"() (OpenAI Agents SDK)")
					v.agentRun, v.defEP = true, "openai"
					add(&out, v)
				}
				if m := agentsModelRe.FindString(line); m != "" {
					add(&out, f("agents-model", "", m)) // read by resolve; never output
				}
			}
		}

		// Line-level flags.
		if m := regionRe.FindStringSubmatch(regionRe.in(line, low)); m != nil {
			r := f("region", "", m[2])
			r.Region, r.cands = m[2], []string{"bedrock", "google-vertex", "azure-openai"}
			for _, c := range r.cands { // the key names the vendor: AI_GATEWAY_BEDROCK_REGION
				if strings.Contains(strings.ReplaceAll(strings.ToLower(m[1]), "_", "-"), strings.TrimPrefix(c, "google-")) {
					r.cands, r.named = []string{c}, true
				}
			}
			add(&out, r)
		}
		if zdrRe.MatchString(zdrRe.in(line, low)) {
			add(&out, f("flag", "", "zdr-requested"))
		}

		// Generic SDK call shapes never run on import lines: an import of
		// llama_index.vector_stores is not a call to a vendor's vector store.
		// (An inline dynamic import with a call on its module is a call line.)
		if !code || pyImportRe.MatchString(pyImportRe.in(line, low)) || jsImportRe.MatchString(jsImportRe.in(line, low)) && !(kind == "js" && jsInlineDynRe.MatchString(line)) || goImportRe.MatchString(goImportRe.in(line, low)) {
			continue
		}
		// A call on a name imported from a vendor SDK (google("gemini-2.5-pro"),
		// cohere.Client(), @traceable) is a call to that SDK. Constructors that
		// may point elsewhere are left to carrierCtorRe / vendorCalls.
		var hits [][]int // each call on an SDK name, as sdkCall's match indices
		var hitID []string
		if sdkCall != nil {
			for _, m := range sdkCall.FindAllStringSubmatchIndex(line, -1) {
				hits, hitID = append(hits, m), append(hitID, sdk[line[m[2]:m[3]]])
			}
		}
		if kind == "js" && strings.Contains(line, "import(") {
			// (await import("@ai-sdk/xai")).createXai(s): a call on the module of
			// an inline dynamic import (void's provider table).
			for _, m := range jsInlineDynRe.FindAllStringSubmatchIndex(line, -1) {
				if id := npmIndex[npmPkg(line[m[2]:m[3]])]; id != "" && kindOf(id) != "framework" && (!agentSDK(line[m[2]:m[3]]) || contains(agentSDKSend, line[m[4]:m[5]])) {
					hits, hitID = append(hits, []int{m[0], m[1], m[4], m[5], m[5], m[5]}), append(hitID, id)
				}
			}
		}
		{
			for h, m := range hits {
				chain := line[m[2]:m[5]]
				last := chain[strings.LastIndexByte(chain, '.')+1:]
				id := hitID[h]
				w := window(lines, i, m[1]-1)
				if kind == "go" && (id == "openai" || id == "anthropic") && goHelperRe.MatchString(last) {
					continue // openai.String(...), anthropic.NewUserMessage(...): a request value, no client
				}
				if kind == "go" && id == "google-gemini" && goGenaiHelperRe.MatchString(last) {
					continue // genai.Text(...)
				}
				if id == "weaviate" && localConnRe.MatchString(last) {
					localIDs[id] = true // weaviate.connectToLocal(): your own server
					continue
				}
				to := cloudAs[line[m[2]:m[3]]]
				if to == "" && multiCloudSDK[id] {
					to = cloudClass(last)
				}
				if to == "" && multiCloudSDK[id] && !clientNameRe.MatchString(last) && hasCloudClient() {
					continue // ChatMessage(...), client.WithAwsRegion(...) next to a cloud client: a value for it
				}
				if to != "" { // the SDK's own client class for a cloud
					if !vseen[to] && !inText(line[:m[0]]) {
						vseen[to] = true
						v := f("vendor-call", to, shorten(chain)+"()")
						v.carrier = id
						add(&out, v)
					}
					continue
				}
				if id == "openai" && modBase != "" && strings.HasPrefix(chain, "openai.") && !redirectCtor[last] {
					v := f("vendor-call", id, shorten(chain)+"()")
					sdkRedirect(&v, modBase)
					if !vseen[v.Provider] {
						vseen[v.Provider] = true
						add(&out, v)
					}
					continue
				}
				if (last == "AnthropicModel" || last == "AnthropicProvider" || strings.HasPrefix(last, "OpenAI")) && handedClient(w, lines) {
					continue // Pydantic AI: the client or provider handed in says where it goes, and is read on its own line
				}
				if id == "openai" && (last == "bedrock" || last == "vertex") {
					continue // openai/providers/bedrock, .../vertex: an argument of OpenAI(provider=...), read there (bedrockArgRe)
				}
				// A Google client switched to Vertex AI by an argument that is too
				// plain a name to count anywhere else (Haystack api="vertex",
				// LangChain JS platformType: "gcp").
				if id == "google-gemini" && vertexArgRe.MatchString(w) && !vseen["google-vertex"] && !inText(line[:m[0]]) {
					vseen["google-vertex"] = true
					v := f("vendor-call", "google-vertex", shorten(chain)+"() on Vertex AI")
					v.carrier = "google-gemini"
					add(&out, v)
				}
				// A tracing wrapper of a carrier class (new OpenAI({ posthog }) from @posthog/ai/openai) is that tracer's call too.
				if (redirectCtor[last] || carrierAs[last] != "") && kindOf(id) != "observability" || vseen[id] || strings.Contains(strings.Join(vmatch, " "), line[m[2]:m[3]]) || (id == "google-gemini" && vertexRedirRe.MatchString(w)) || strings.Contains(chain, ".tools.") ||
					errClassRe.MatchString(last) || sdkValueRe.MatchString(last) || configObject(line[m[2]:m[3]], chain) || localStore(id, w) || inText(line[:m[0]]) {
					if localStore(id, w) && !envRefRe.MatchString(w) { // an env URI with a Lite default may be cloud
						localIDs[id] = true
					}
					continue
				}
				if _, _, set, _ := baseURL(w); !set && placeholderKey(w) {
					continue // a stub client with a placeholder key (#45); with a base URL, W1 (sdkRedirect) decides
				}
				vseen[id] = true
				v := f("vendor-call", id, shorten(chain)+"()")
				if kind == "go" && (id == "openai" || id == "anthropic") && last == "NewClient" {
					v.defEP = id
					cloud := ""
					if strings.Contains(w, "...") { // NewClient(opts...), with opts filled above (fabric's Vertex plugin)
						cloud = goFileCloud()
					} else {
						cloud = goOptCloud(w, sdk)
					}
					if cloud != "" {
						v.Provider, v.carrier, v.defEP = cloud, id, ""
						vseen[v.Provider] = true
					}
				}
				if last == "NewMantleClient" { // anthropic-sdk-go/bedrock
					v.carrier = "anthropic"
				}
				if kind == "go" && id == "bedrock" && last == "NewClient" && goOpenAIBedrock() {
					v.carrier = "openai" // the client's own calls are Bedrock's
				}
				v.byok = keyPassedIn(w, envLines())
				if agentSDKFile && id == "anthropic" && (last == "query" || last == "ClaudeSDKClient") {
					v.defEP = claudeCode
				}
				if id == "google-gemini" && genaiFile {
					v.defEP = id
				}
				if kind == "go" && (id == "openai" || id == "anthropic") && v.Provider == id {
					opts := w
					if strings.Contains(w, "...") {
						opts = goFileBase()
					}
					if b := goBase(opts, last, line[:m[0]], lines, i); b != "" {
						sdkRedirect(&v, b)
						v.defEP = ""
						vseen[v.Provider] = true
					}
				}
				sdkRedirect(&v, w)
				// AI SDK: openai("gpt-...") is a Responses API call from @ai-sdk/openai 2.x
				// on (resolve checks the version), openai.responses(...) always. OpenAI
				// stores those unless store: false is set (QA F7).
				if kind == "js" && id == "openai" && aiOpenAI() && !storesSet() {
					switch chain[len(line[m[2]:m[3]]):] {
					case "":
						v.sdkResp = true
					case ".responses":
						v.Flags = append(v.Flags, "responses-store-default")
					}
				}
				add(&out, v)
			}
		}
		// An SDK request function handed to a wrapper that calls it:
		// trace_sdk_call(provider, base_url, dashscope.Generation.call, model=...),
		// asyncio.to_thread(dashscope.TextEmbedding.call, ...) (MoneyPrinterTurbo).
		// ponytail: the last name must be call / create (or their async forms);
		// other request verbs passed by reference stay unseen.
		if sdkRef != nil {
			for _, m := range sdkRef.FindAllStringSubmatchIndex(line, -1) {
				// inspect.signature(sdk.X.create), getattr / isinstance / patch: the
				// method is looked at, not run (opik's message adapter).
				if id := sdk[line[m[2]:m[3]]]; !vseen[id] && !inText(line[:m[2]]) && !introspectRe.MatchString(line[:m[2]]) {
					vseen[id] = true
					add(&out, f("vendor-call", id, line[m[2]:m[5]]+" (passed as a callable)"))
				}
			}
		}
		if sdkCall != nil {
			// The app's own class that subclasses a vendor SDK class (class
			// GeminiChatModel(ChatGoogleGenerativeAI):) uses that vendor (bench run
			// 7 W2). Not a carrier class (ChatOpenAI: its base URL decides), an SDK
			// error or warning, or a data type (types.Part, openai.BaseModel).
			if m := pyBasesRe.FindStringSubmatch(line); kind == "py" && m != nil {
				for _, b := range strings.Split(m[2], ",") {
					b = strings.TrimSpace(b)
					root, _, _ := strings.Cut(b, ".")
					last := b[strings.LastIndexByte(b, '.')+1:]
					if id := sdk[root]; id != "" && !vseen[id] && identRe.MatchString(last) && last[0] >= 'A' && last[0] <= 'Z' &&
						!redirectCtor[last] && !errClassRe.MatchString(last) && !strings.HasSuffix(last, "Warning") && last != "BaseModel" && !sdkDataBaseRe.MatchString(last) &&
						root != "types" && !strings.Contains(b, ".types.") {
						vseen[id] = true
						add(&out, f("vendor-call", id, "class "+m[1]+"("+b+")"))
					}
				}
			}
			if m := sdkDeco.FindStringSubmatch(line); m != nil && !vseen[sdk[m[1]]] {
				vseen[sdk[m[1]]] = true
				add(&out, f("vendor-call", sdk[m[1]], "@"+m[1]))
			}
			// buildProvider(config, createAnthropic): an AI SDK factory passed by
			// reference is invoked by the builder (QA T2).
			for _, m := range factoryArgRe.FindAllStringSubmatch(line, -1) {
				if id := sdk[m[1]]; id != "" && !vseen[id] {
					vseen[id] = true
					add(&out, f("vendor-call", id, m[1]+" (factory passed to a builder)"))
				}
			}
			// A class name has a lower-case letter: "return OMIT" hands back a sentinel (pydantic-ai).
			if m := sdkFactory.FindStringSubmatch(line); m != nil && !vseen[sdk[m[1]]] && m[1][0] >= 'A' && m[1][0] <= 'Z' && strings.ToUpper(m[1]) != m[1] {
				vseen[sdk[m[1]]] = true
				add(&out, f("vendor-call", sdk[m[1]], m[1]+" (class returned by a client factory)"))
			}
		}
		// Generic SDK call shapes: read the call's argument window for flags.
		for _, g := range fileGC {
			if g.lite && !liteFile || g.aiSDK && !aiSDKFile || !g.hint.may(line, low) {
				continue
			}
			loc := g.re.FindStringIndex(line)
			if loc == nil || g.lite && liteDefRe.MatchString(line[:loc[1]]) || !g.sqlBack && inText(line[:loc[0]]) { // def completion(...): the app's own function (#63); a call quoted in a string is text
				continue
			}
			if g.aiSDK && !isWordByte(line[loc[0]]) {
				loc[0]++ // the character before an imported evaluate( is not part of the call
			}
			c := f("call", "", strings.TrimRight(strings.TrimLeft(line[loc[0]:loc[1]], ".:"), "( "))
			c.Purpose, c.cands, c.fileOnly, c.lite = g.purpose, g.cands, g.fileOnly, g.lite
			if !g.lite && !g.aiSDK && g.cands != nil {
				c.recv, c.traced = traceRecv(lines, line[:loc[0]], sdk, 0)
				c.multi = len(g.cands) > 1
				if c.recv == "" && libs.jvmGenai { // Client names no vendor to traceRecv: the client made in this file does
					c.traced = false
				}
				if !c.traced {
					c.factory = importedFactory(lines, line[:loc[0]])
				}
			}
			w := window(lines, i, loc[1]-1)
			if g.sqlBack {
				w = line
				for k := i - 1; k >= max(0, i-10) && !strings.Contains(strings.ToUpper(w), "SELECT"); k-- {
					w = lines[k] + "\n" + w
				}
			}
			c.Flags = callFlags(w, g.flag)
			if strings.Contains(c.Match, "responses.") && !storeSetRe.MatchString(w) {
				c.Flags = append(c.Flags, "responses-store-default")
			}
			if strings.Contains(strings.ToLower(c.Match), "stream") && !contains(c.Flags, "streaming") {
				c.Flags = append(c.Flags, "streaming")
			}
			if g.purpose != "retrieval" && g.purpose != "vector storage" {
				c.Flags = remove(c.Flags, "tenant-scoped")
			}
			c.Data = dataCategories(w)
			for _, lit := range literals(w) {
				if mf, ok := classifyModel(lit); ok {
					c.Model, c.family, c.routed = mf.Match, mf.family, mf.routed
					if mf.Provider != "" && c.cands == nil && !mf.routed {
						c.cands, c.named = []string{mf.Provider}, true
					}
					break
				}
			}
			if g.aiSDK && gatewayModelRe.MatchString(w) && !vseen["vercel-ai-gateway"] {
				// A plain "provider/model" string goes to Vercel's AI Gateway (AI SDK 5
				// on), not to the maker. ponytail: an app that sets its own global
				// default provider is not seen.
				vseen["vercel-ai-gateway"] = true
				add(&out, f("vendor-call", "vercel-ai-gateway", c.Match+"() with a \"provider/model\" string"))
			}
			if m := modelProviderRe.FindStringSubmatch(w); m != nil && c.cands == nil && lcPrefix[m[1]] != "" {
				c.cands, c.named = []string{lcPrefix[m[1]]}, true
			}
			if lcSplitRe.MatchString(w) && strings.Contains(strings.ToLower(c.Match), "chat") {
				// init_chat_model(model, model_provider=provider): a load_chat_model
				// helper that splits "provider/model" ids (LangGraph templates)
				add(&out, Finding{File: rel, Kind: "lc-split"}) // read by resolve; never output
			}
			if m := rbProviderRe.FindStringSubmatch(w); kind == "rb" && m != nil && c.cands == nil && rubyLLMProv[m[1]] != "" {
				c.cands, c.named, c.routed = []string{rubyLLMProv[m[1]]}, true, false // RubyLLM.chat(provider: :openrouter)
			}
			liteTo := ""
			if g.lite {
				if m := liteProviderRe.FindStringSubmatch(w); m != nil {
					liteTo = litePrefix[m[1]]
				}
				// api_base="https://...": LiteLLM sends there, whatever maker the
				// model id names (openai/ is its route to any compatible server).
				if host, port, set, _ := baseURL(w); set && host != "" && host != "azure" && host != "bedrock" && host != "vertex" && liteTo == "" {
					liteTo = hostTarget(host, port)
				}
			}
			if liteTo != "" {
				c.cands, c.named, c.routed = []string{liteTo}, true, false
			} else if g.lite { // the call's own model id names the vendor: "anthropic/claude-...", "gpt-4o"
				for _, lit := range literals(w) {
					if id := liteVendor(lit); id != "" {
						c.Model, c.cands, c.named, c.routed = lit, []string{id}, true, false
						break
					}
				}
			}
			add(&out, c)
			calls++
			break
		}
		// model_provider="fireworks" handed to a wrapper that forwards it to
		// init_chat_model (**kwargs): kept only in a repo that calls it (resolve).
		if m := modelProviderRe.FindStringSubmatch(modelProviderRe.in(line, low)); code && kind == "py" && m != nil && lcPrefix[m[1]] != "" && !lcCallRe.MatchString(line) {
			kw := f("vendor-call", lcPrefix[m[1]], m[0])
			kw.lcKw = true
			add(&out, kw)
		}
		if m := traceAttrRe.FindString(traceAttrRe.in(line, low)); code && m != "" {
			tr := f("prompt-logging", "", m)
			tr.Flags = []string{"trace"}
			add(&out, tr)
			add(&out, Finding{File: rel, Kind: "ai-file"}) // the attribute names are AI-specific by themselves
		}
		if m := promptLogRe.FindStringSubmatch(promptLogRe.in(line, low)); m != nil {
			if v := promptVarRe.FindStringSubmatch(logLitRe.ReplaceAllString(m[1], `""`)); v != nil && !strings.Contains(m[1], "len("+v[1]) && !strings.Contains(m[1], v[1]+".length") {
				add(&out, f("prompt-logging", "", v[1]))
			}
		}
	}
	if code { // functions that build a vendor client, for calls in other files (importedFactory)
		var fnAt []string // per line, the closest function defined on it or above
		for _, v := range out {
			if v.Kind != "vendor-call" || v.own != "" {
				continue
			}
			if fnAt == nil {
				fnAt = make([]string, len(lines))
				name := ""
				for k, l := range lines {
					if m := funcDefRe.FindStringSubmatch(l); m != nil {
						name = m[1] + m[2] + m[3] // a Go function has no name here: no rule looks one up
					}
					fnAt[k] = name
				}
			}
			if name := fnAt[v.Line-1]; name != "" {
				out = append(out, Finding{File: rel, Kind: "client-factory", Match: name, recv: v.Provider})
			}
		}
	}
	// Z1: a file whose only client of a vector DB is a local one (Milvus Lite,
	// embedded Qdrant) gives that vendor no place for its generic calls.
	for _, v := range out {
		if v.Kind == "vendor-call" || v.Kind == "endpoint" {
			delete(localIDs, v.Provider) // a cloud client next to the local one
		}
	}
	for i := range out {
		out[i].local = out[i].Kind == "import" && localIDs[out[i].Provider]
	}
	return settleSent(out, lines), cut
}

// skEndpointRe: an endpoint argument, named or a positional new Uri(...).
var skEndpointRe = regexp.MustCompile(`\bendpoint\s*:\s*|,\s*new\s+Uri\(`)

// litePinRe: a LiteLLM pin in a pip constraints file. OpenHands' launcher
// installs its agent-server with config/python-constraints.txt, the only
// place the repo names LiteLLM, and its UI picks "openai/..." model ids.
var litePinRe = regexp.MustCompile(`(?i)^\s*litellm\s*(?:[=<>~!\[;]|$)`)

// liteDefRe: the text up to a LiteLLM-style match that defines a function or
// class of that name (def completion(, class LLM() rather than calling it.
var liteDefRe = regexp.MustCompile(`\b(?:def|function|class)\s+\w+\($`)

var exampleKeyRe = regexp.MustCompile(`(?i)(?:placeholder|example|examples|hint|sample)\w*["']?\s*(?:=|:)\s*\{?$`)

// modelFamily: the family of a bare model id ("gpt-4o" -> "openai"), or "".
func modelFamily(id string) string {
	fam, _ := classifyBare(id)
	return fam
}

// keyNear: an API key or Authorization header within a few lines of line i.
// ponytail: a fixed window (6 before, 8 after), no data flow; an unrelated
// key name next to a public model-list constant also counts.
func keyNear(lines []string, i int) bool {
	for _, l := range lines[max(0, i-6):min(len(lines), i+9)] {
		if keyNearRe.MatchString(l) {
			return true
		}
	}
	return false
}

var keyNearRe = regexp.MustCompile(`(?i)authorization|bearer|api[_-]?key`)

// funcDefRe: a function definition (JS/TS function or arrow const, Python def,
// Go func). ponytail: the nearest one above a client constructor is taken as
// the function that builds it; no scope tracking.
var funcDefRe = regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?function\s*\*?\s*(\w+)|^\s*(?:export\s+)?(?:const|let)\s+(\w+)\s*=\s*(?:async\s*)?(?:\([^)]*\)|\w+)\s*(?::[^=]+)?=>|^\s*(?:async\s+)?def\s+(?:self\.)?(\w+)|^func\s+(?:\([^)]*\)\s*)?(\w+)`)

var (
	factoryArgRe     = regexp.MustCompile(`[(,]\s*(create[A-Z]\w*)\s*[,)]`)
	storeSetRe       = regexp.MustCompile(`["']?\bstore["']?\s*[:=]`)
	aiSDKOpenAIDepRe = regexp.MustCompile(`"@ai-sdk/openai"\s*:\s*"[\^~>=v\s]*(\d+)`)
)

// aiSDKOpenAI: the file imports the AI SDK's OpenAI provider.
func aiSDKOpenAI(lines []string) bool {
	for _, l := range lines {
		for _, m := range jsImportRe.FindAllStringSubmatch(l, -1) {
			if npmPkg(m[1]) == "@ai-sdk/openai" {
				return true
			}
		}
	}
	return false
}

// importedFactory: the function a call's receiver was built by, when this file
// imports it from the repo's own code (const client = await clientFor(id),
// clientFor imported from "@/lib/ai/client"). resolve credits the call to the
// vendor whose client that function builds (notes-ai-demo gap 2).
func importedFactory(lines []string, pre string) string {
	m := recvChainRe.FindStringSubmatch(pre)
	if m == nil {
		return ""
	}
	root := strings.Split(m[1], ".")[0]
	q := regexp.QuoteMeta(root)
	assign := regexp.MustCompile(`(?:^|[^\w.$])` + q + `\s*(?::[^=]*)?=\s*(?:await\s+)?([A-Za-z_$][\w$]*)\s*\(`)
	for _, l := range lines {
		a := assign.FindStringSubmatch(l)
		if a == nil {
			continue
		}
		name := regexp.MustCompile(`\b` + regexp.QuoteMeta(a[1]) + `\b`)
		for _, imp := range lines {
			if (jsImportRe.MatchString(imp) || pyImportRe.MatchString(imp)) && name.MatchString(imp) {
				return a[1]
			}
		}
	}
	return ""
}

// recvChainRe: the receiver chain right before a generic call shape
// ("await self._client.agents" -> "self._client.agents").
var recvChainRe = regexp.MustCompile(`([A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)*)\s*$`)

// traceRecv follows the receiver of a generic call (messages.create, rerank)
// to what it was assigned from in the same file: "x = Ctor(", "x := pkg.New(",
// "const x = new Ctor(", "with Ctor(...) as x", or a "x: Ctor = ..."
// annotation. Any assignment naming a vendor SDK client wins. traced with id
// "" means only classes that are not a known vendor client (AIProjectClient,
// ZeroEntropy): the call is not credited to a vendor used elsewhere.
// ponytail: line regexes, no data flow; a factory function (lowercase, not a
// vendor SDK name) leaves the receiver untraced.
func traceRecv(lines []string, pre string, sdk map[string]string, depth int) (id string, traced bool) {
	m := recvChainRe.FindStringSubmatch(pre)
	if m == nil {
		return "", false
	}
	segs := strings.Split(m[1], ".")
	root := segs[0]
	if (root == "self" || root == "this" || root == "cls") && len(segs) > 1 {
		root += "." + segs[1]
	} else if v := sdk[root]; v != "" {
		return v, true // module-level call on the SDK itself (cohere.rerank, anthropic.messages)
	}
	// vendor: a name imported from a vendor SDK (Anthropic, cohere.ClientV2) or
	// a dotted path into one (google.genai.Client).
	vendor := func(ctor string) string {
		head, _, _ := strings.Cut(ctor, ".")
		if v := sdk[head]; v != "" {
			return v
		}
		if dot := strings.LastIndexByte(ctor, '.'); dot > 0 {
			if v := longestPrefix(pyIndex, ctor[:dot], '.'); v != "" && kindOf(v) != "framework" {
				return v
			}
		}
		for _, vc := range vendorCalls { // a vendor constructor from the table: InferenceClient(
			if ctor != "" && vc.re.MatchString(ctor+"(") {
				return vc.id
			}
		}
		return ""
	}
	q := regexp.QuoteMeta(root)
	assign := regexp.MustCompile(`(?:^|[^\w.$])` + q + `\s*(?::\s*([A-Za-z_$][\w$.]*)[^=]*?)?:?=\s*(?:await\s+|new\s+)?([A-Za-z_$][\w$.]*)\s*\(|\bwith\s+([A-Za-z_$][\w$.]*)\s*\(.*\bas\s+` + q + `\b`)
	for _, l := range lines {
		a := assign.FindStringSubmatch(l)
		if a == nil {
			continue
		}
		ctor := a[2] + a[3]
		if v := vendor(a[1]); v != "" {
			return v, true
		}
		if v := vendor(ctor); v != "" {
			return v, true
		}
		// index = pc.Index("docs"): follow the object it came from (two hops).
		if dot := strings.LastIndexByte(ctor, '.'); dot > 0 && depth < 2 {
			if v, ok := traceRecv(lines, ctor[:dot], sdk, depth+1); ok && v != "" {
				return v, true
			}
		}
		if last := ctor[strings.LastIndexByte(ctor, '.')+1:]; last != "" && last[0] >= 'A' && last[0] <= 'Z' && !placeholderCtor[last] {
			traced = true
		}
	}
	return "", traced
}

// placeholderCtor: capitalized calls that declare a field or a type, not a
// client (pydantic PrivateAttr(), typing helpers, test mocks).
var placeholderCtor = map[string]bool{"PrivateAttr": true, "Field": true, "Optional": true, "Any": true, "TypeVar": true, "Mock": true, "MagicMock": true, "AsyncMock": true}

// settleSent decides the endpoints assigned to a name: sent when the name
// reaches a request or base-URL argument on another line of the file
// (OPEN_ROUTER_BASE_URL used as base_url=..., vertexURL in http.Post(...)).
// Otherwise a vendor host is a "host" mention and an unlisted one is dropped.
func settleSent(out []Finding, lines []string) []Finding {
	kept, sentHost := out[:0], map[string]bool{}
	for _, f := range out {
		if f.Kind == "endpoint" && f.assign != "" {
			unlisted := strings.HasPrefix(f.Provider, "endpoint:")
			// A consumer web host counts only as a request URL, never through a
			// url-named key, as in sentAt: `? CLAUDE_USAGE_URL : ...` in a ternary
			// reads like a key (Onlook's account links, field test 1219 #1).
			if j := nameSent(f.assign, f.Line-1, lines, (!unlisted || apiURLRe.MatchString(f.Match)) && !webHost(f.Match)); j < 0 {
				if unlisted || webHost(f.Match) {
					continue
				}
				f.Kind, f.Region = "host", ""
			} else if unlisted && (!f.aiSig && !aiCallSite(lines, j) || shareHostRe.MatchString(f.Match)) {
				f.Kind, f.Provider, f.Region = "outbound-host", "", "" // sent, but not with an AI payload (bench bug 1)
			} else {
				sentHost[f.Match] = true
			}
		}
		f.assign = ""
		kept = append(kept, f)
	}
	final := kept[:0]
	for _, f := range kept {
		if !(f.Kind == "outbound-host" && sentHost[f.Match]) { // listed as an unlisted endpoint instead
			final = append(final, f)
		}
	}
	return final
}

// nameSent returns the first line where name reaches a request or base-URL
// argument, or -1. A name that is the default of a parameter in a one-line
// function signature (`function maritimeApi(key, base = MARITIME_API)`) is
// sent when that parameter reaches a request in the next 80 lines (Rowboat's
// Maritime client, field test 1219 #11). ponytail: one hop, no scope tracking.
func nameSent(name string, def int, lines []string, loose bool) int {
	return nameSentIn(name, def, lines, loose, 0, len(lines), true)
}

// logLitRe: a string literal of any length, for the logger check. literalRe
// stops at 160 characters, so "deploy completion" in a long log message read
// as a logged LLM completion (activepieces d37c0ab, CLAUDE-QUALITY Q4).
var logLitRe = regexp.MustCompile("\"(?:[^\"\\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\\n]|\\\\.)*'|`(?:[^`\\\\]|\\\\.)*`")

// assignViaRe: a name assigned from an expression that ends at a value
// slot: `x = NAME`, `x = a || NAME`, `x = fixupHost(a || NAME`. m[2] is the
// helper's name, if any.
var assignViaRe = regexp.MustCompile(`^\s*(?:(?:export\s+)?(?:const|let|var)\s+)?([A-Za-z_$][\w$]*)\s*(?::\s*[\w\[\]|. <>]+?)?\s*=\s*(?:[\w$.]*?([\w$]+)\(\s*)?(?:[^;()=]*?(?:\|\||\?\?)\s*)?$`)

// ternaryViaRe: a name assigned from a ternary that ends at one of its arms.
var ternaryViaRe = regexp.MustCompile(`^\s*(?:(?:export\s+)?(?:const|let|var)\s+)?([A-Za-z_$][\w$]*)\s*(?::\s*[\w\[\]|. <>]+?)?\s*=\s*[^=;{}][^;{}]*?\s\?\s*(?:[^;{}:]*?\s:\s*)?$`)

var paramDefaultRe = regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?(?:function\s*\*?\s*[\w$]*|def\s+\w+)\s*\((?:[^()]*?,\s*)?([A-Za-z_$][\w$]*)\s*(?::\s*[\w\[\]|. <>]+?)?\s*=\s*$`)

func nameSentIn(name string, def int, lines []string, loose bool, from, to int, hop bool) int {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`)
	for j := from; j < to; j++ {
		l := lines[j]
		if j == def || len(l) > 2000 || !strings.Contains(l, name) {
			continue
		}
		for _, loc := range re.FindAllStringIndex(l, 8) {
			at := loc[0]
			if m := schemeRe.FindStringIndex(l[:at]); m != nil { // `https://${host}/v1`: the URL starts at the scheme
				at = m[0]
			}
			if sentAt(lines, j, l, at, loose) {
				return j
			}
			if m := paramDefaultRe.FindStringSubmatch(l[:loc[0]]); hop && m != nil && nameSentIn(m[1], j, lines, loose, j, min(len(lines), j+80), false) >= 0 {
				return j
			}
			// `const groqHost = llmsFixupHost(access.oaiHost || DEFAULT_GROQ_HOST, p)`:
			// one hop through a local built from the name (big-AGI, run 10 AA1).
			// const def = coding ? CODING_HOST : NAME: the same, one more hop allowed
			// (const base = host || def; big-AGI's Moonshot hosts).
			if m := ternaryViaRe.FindStringSubmatch(l[:loc[0]]); hop && m != nil && m[1] != name && strings.Count(m[0], "(") == strings.Count(m[0], ")") &&
				nameSentIn(m[1], j, lines, loose, j, min(len(lines), j+80), true) >= 0 {
				return j
			}
			if m := assignViaRe.FindStringSubmatch(l[:loc[0]]); hop && m != nil && m[1] != name && (m[2] == "" || hostFnRe.MatchString(m[2]) || fmtFnRe.MatchString(m[2])) &&
				nameSentIn(m[1], j, lines, loose, j, min(len(lines), j+80), false) >= 0 {
				return j
			}
		}
	}
	return -1
}

// aiCallSite: the request near line i carries an AI payload (model,
// messages, prompt, max_tokens), an AI-shaped path, an LLM client name or a
// table vendor's URL. ponytail: a fixed
// window of 3 lines before and 12 after, not the call's own arguments; a
// payload built far from the request is missed (the host is then listed as
// another outbound host, not dropped).
func aiCallSite(lines []string, i int) bool {
	for _, l := range lines[max(0, i-3):min(len(lines), i+13)] {
		if len(l) > 2000 || pyImportRe.MatchString(l) || jsImportRe.MatchString(l) {
			continue // an import names the file's SDK, not this request
		}
		if aiPayloadRe.MatchString(l) || aiSigPathRe.MatchString(l) || aiIdentRe.MatchString(l) {
			return true
		}
		for _, m := range urlRe.FindAllStringSubmatch(l, 4) {
			if id, _ := matchHost(strings.ToLower(m[2])); id != "" { // next to a vendor's own URL (provider metadata)
				return true
			}
		}
	}
	return false
}

// aiIdentNear: an LLM client used near line i (aiClientUseRe), outside prose
// strings ("enables LLMs to ..." in a description) and declarations. ponytail:
// a fixed window of 6 lines before (the registry call that opens the object,
// a few keys above its baseUrl) and 12 after, like aiCallSite.
func aiIdentNear(lines []string, i int) bool {
	prose := func(s string) string {
		if strings.Contains(s, " ") {
			return `""`
		}
		return s
	}
	for _, l := range lines[max(0, i-6):min(len(lines), i+13)] {
		if len(l) <= 2000 && !pyImportRe.MatchString(l) && !jsImportRe.MatchString(l) && (aiClientUseRe.MatchString(declNameRe.ReplaceAllString(literalRe.ReplaceAllStringFunc(l, prose), "")) || modelDefRe.MatchString(l)) {
			return true
		}
	}
	return false
}

// returnRe / fnNameRe / urlGetterRe: a vendor URL returned (return, a match
// arm, Ok(...)) by a function named for a base URL or endpoint is an address
// setting (QA W1). ponytail: the nearest function definition above, 60
// lines at most.
var (
	returnRe    = regexp.MustCompile(`(?:\breturn|=>|\bOk\()\s*["'\x60]?$`)
	fnNameRe    = regexp.MustCompile(`\b(?:fn|def|func|function)\s+(?:\([^)]*\)\s*)?(\w+)\s*[(<]`)
	urlGetterRe = regexp.MustCompile(`(?i)base_?url|api_?base|endpoint|api_?url|api_?host`)
)

func urlGetter(lines []string, i int) bool {
	for k := i; k >= max(0, i-60); k-- {
		if m := fnNameRe.FindStringSubmatch(lines[k]); m != nil {
			return urlGetterRe.MatchString(m[1])
		}
	}
	return false
}

// paramNames: the positional parameters of the classes and functions this
// file defines: a Python class's annotated fields (a dataclass), a def's or
// a JS function's parameters. A URL passed in the slot of one named for an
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
		m := fnDefRe.FindStringSubmatchIndex(l)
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
			case c == ')' || c == ']' || c == '}' || c == '>' && (k == 0 || text[k-1] != '='):
				depth--
			}
			if depth < 0 || depth == 0 && text[k] == ',' {
				p := leadIdentRe.FindString(strings.TrimLeft(text[start:k], " \t\n*"))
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

var (
	// baseKeyRe: the text before a value is an address setting: a key or
	// variable named like a base URL or URL (base_url=, baseURL:, YAML
	// base-url:, OPEN_ROUTER_BASE_URL =, azureEndpoint =, apiHost:, url:), possibly
	// behind an env / config default (os.getenv("X", ...), process.env.X ||
	// ..., x or ..., c ? a : ...). Never a comparison (==, !=, startswith).
	baseKeyRe = regexp.MustCompile(`(?i)(?:^|[^\w$-])["']?[\w$-]*(?:base[_-]?ur[il]|api[_-]?base(?:[_-]?ur[il])?|[_-]base|endpoint|server[_-]?ur[il]|api[_-]?host)["']?\s*(?::\s*[\w\[\]., |&'<>]+?\s*=|:=|=>|=|:)\s*` + valueDefault + `$`)
	// envKeyRe: the value is the default of a setting read by its quoted
	// name through any helper: api_url("SERPER_BASE_URL", "https://...")
	// (crewAI's tools), kwargs.pop("base_url", "https://..."). The name may
	// stand on the line above. Like urlKeyRe it counts for a vendor host or an
	// API-looking URL only: os.getenv('RP_ENDPOINT', 'https://reportportal...')
	// is a test report server (jan). ponytail: the name only; what the helper
	// does with the value is not read.
	envKeyRe = regexp.MustCompile(`(?i)(?:^|[(\n])\s*["'][\w-]*(?:base[_-]?ur[il]|api[_-]?base(?:[_-]?ur[il])?|endpoint|server[_-]?ur[il]|api[_-]?host)["']\s*,\s*$`)
	// urlKeyRe: a key or variable named url / uri. It is an address for a
	// vendor API host, but for other hosts only when the URL looks like an API
	// (provider_url, docsUrl, logo_uri name web pages).
	urlKeyRe = regexp.MustCompile(`(?i)(?:^|[^\w$-])["']?[\w$-]*ur[il]["']?\s*(?::\s*[\w\[\]., |&'<>]+?\s*=|:=|=>|=|:)\s*` + valueDefault + `$`)
	// docKeyRe: a url key named for a web page (docsUrl, docs_url, helpUrl,
	// signupUrl, apiKeyUrl): a link shown to a person, never a request
	// target, even on a vendor's API host (report-50 hand check).
	docKeyRe = regexp.MustCompile(`(?i)(?:docs?|models?|help|sign[_-]?up|register|registration|keys?|console|dashboard|home(?:page)?|website|learn[_-]?more|pricing|terms|privacy|logo|icon|avatar|support|status|faq|info|portal)[_-]?(?:page[_-]?)?ur[il]["']?\s*(?::\s*[\w\[\]., |&'<>]+?\s*=|:=|=>|=|:)\s*` + valueDefault + `$`)
	// fmtFnRe: string builders that wrap a URL without sending it
	// (BaseURL: fmt.Sprintf("https://...", model)): read through them.
	// new URL(...) only parses: it is read through like a builder, never a request.
	// hostFnRe: a helper named for building a host or URL (llmsFixupHost,
	// llmsApiUrl, buildBaseURL) passes its argument on (big-AGI, run 10 AA1).
	// A request helper (fetchUrl) still sends; a check (isAllowedUrl) is
	// a pass-through to a context that sends nothing.
	hostFnRe = regexp.MustCompile(`^[a-z][\w$]*(?:Host|Url|URL)$`)
	fmtFnRe  = regexp.MustCompile(`^(?:Sprintf|format|join|urljoin|url_join|resolve|encodeURI|String|str|Join|URL)$`)
	// assignRe: the text before a value assigns it to a plain name.
	assignRe   = regexp.MustCompile(`(?:^|[\n;])\s*(?:(?:export|const|let|var|static|readonly|private|public|protected|final|declare)\s+)*(?:[\w$]+\.)?([A-Za-z_$][\w$]*)\s*(?::\s*[\w\[\]., |<>]+?)?\s*(?::=|=)\s*` + valueDefault + `$`)
	callNameRe = regexp.MustCompile(`((?:[\w$]+(?:\(\))?\.)*)([\w$]+)\s*$`) // httpx.AsyncClient().get( keeps its receiver (run 10 AA2)
	// reqFnRe: calls whose URL argument is requested or becomes a client's
	// address. reqVerbRe needs an HTTP-client receiver (requests.post, axios.get,
	// http.Post, self.session.get), so dict.get(k, url) is not a request.
	// reqFnRe: request functions, incl. verb-named JSON/HTTP/API helpers (`_post_search_json(url, ...)`, `getJSON(url)`; nanobot, run 10 AA2).
	reqFnRe   = regexp.MustCompile(`^(?:\w*(?:[fF]etch|[rR]equest)\w*|sign|axios|got|ky|urlopen|urlretrieve|curl_init|wp_(?:safe_)?remote_(?:post|get|request|head)|WebSocket|connectOverCDP|connect_over_cdp|EventSource|Dial|create_connection|With(?:BaseURL|Endpoint)|\w*(?:Api|API)Endpoint|_*(?:post|get|put|patch)(?:_\w*|[A-Z]\w*)?(?:[jJ]son|JSON|[hH]ttp|HTTP|[aA]pi|API)\w*|set(?:BaseURL|BaseUrl|Endpoint)|\w*Client\w*)$`)
	reqVerbRe = regexp.MustCompile(`^(?:get|post|put|patch|delete|head|request|stream|send|ws_connect|post_form|get_response|Get|Post|PostForm|Put|Patch|Delete|Head)$`)
	reqRecvRe = regexp.MustCompile(`(?i)^(?:requests|httpx|axios|aiohttp|urllib3|session|\w+_?session|\w*client|http|https|got|ky|superagent|needle|request|\$http|resty|req|httparty|faraday|typhoeus|excon|reqwest|ureq|conn|connection)$`)
	// aiModRe: an imported module named for AI (a LangChain tool, a local
	// llm / openai wrapper): the file is AI-related.
	aiModRe = regexp.MustCompile(`(?i)langchain|llama_?index|@ai-sdk|(?:^|[/._ -])(?:llms?|openai|anthropic|genai|mcp|ai)(?:$|[/._ -])`)
)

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
	nonAIHostRe = regexp.MustCompile(`^status\.|^(?:[a-z0-9-]+-)?docs\.|(?:^|\.)(?:qq\.com|linkedin\.com|dingtalk\.com|feishu\.cn|larksuite\.com|slack\.com|discord\.com|telegram\.org|google\.com|github\.com|githubusercontent\.com|bing\.com|bing\.microsoft\.com|duckduckgo\.com|tavily\.com|firecrawl\.dev|search\.brave\.com|serper\.dev|searchapi\.io|serply\.io|exa\.ai|you\.com|ydc-index\.io|parallel\.ai|[rs]\.jina\.ai|anysearch\.com|keenable\.ai|fastcrw\.com|linkup\.so|wikipedia\.org|registry\.npmjs\.org|registry\.yarnpkg\.com|pypi\.org|files\.pythonhosted\.org|crates\.io|proxy\.golang\.org|sum\.golang\.org|repo1\.maven\.org|rubygems\.org|api\.nuget\.org|packagist\.org|repo\.packagist\.org)$|^(?:www\.|m\.)?(?:baidu|sogou|so)\.com$|^(?:www\.)?yandex\.(?:com|ru)$|^search\.(?:yahoo|naver)\.com$`)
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

func nonAIHost(h string) bool { return nonAIHostRe.MatchString(h) }

// vendorDomains: registrable domain -> vendor, from the table's API hosts
// (api\.openai\.com -> openai.com). Shared clouds and companies with many
// products stay out: a host under googleapis.com or nvidia.com is not the AI
// API's by its domain alone. Two vendors on one domain: neither.
// ponytail: hosts written as an alternation (api\.cohere\.(?:ai|com)) add no
// domain; list one here by hand if its login or console host shows up.
var vendorDomains = func() map[string]string {
	shared := map[string]bool{"amazonaws.com": true, "api.aws": true, "azure.com": true, "windows.net": true, "googleapis.com": true,
		"microsoft.com": true, "microsoft.ai": true, "bing.com": true, "cloudflare.com": true, "ibm.com": true, "nvidia.com": true,
		"tencent.com": true, "tencentcloudapi.com": true, "aliyuncs.com": true, "baidubce.com": true, "bytedance.com": true,
		"bytepluses.com": true, "volces.com": true, "sberbank.ru": true, "gitee.com": true, "huggingface.cloud": true, "hf.space": true,
		"langchain.com": true, "datastax.com": true, "meta.ai": true, "llama.com": true, "xf-yun.com": true, "wair.ac.cn": true}
	out := map[string]string{}
	for _, p := range providers {
		for _, h := range p.Hosts {
			s := strings.ReplaceAll(h, `\.`, ".")
			tail := strings.TrimLeft(s[strings.LastIndexAny(s, `)]?*+|\{}`)+1:], ".")
			d := regDomain(tail)
			if !strings.Contains(tail, ".") || shared[d] {
				continue
			}
			if v, ok := out[d]; ok && v != p.ID {
				out[d] = ""
			} else {
				out[d] = p.ID
			}
		}
	}
	return out
}()

// siteLabelRe: a vendor's login, console, docs or web site, not its API
// (auth.openai.com, platform.openai.com, console.anthropic.com).
var siteLabelRe = regexp.MustCompile(`^(?:www|auth|login|oauth|sso|id|accounts?|console|platform|dashboard|app|studio|docs|help|support|community|cookbook|blog|cdn|developers?|learn|status|trust|privacy|chat)\.`)

// vendorHost: the vendor of a host outside the table that sits under a
// vendor's own domain. site: its login / console / docs host or bare domain,
// which is not an AI API: mentioned at most, never an AI endpoint. The scan
// folds only site hosts (see the catch-all in scanFile).
func vendorHost(h string) (id string, site bool) {
	d := regDomain(h)
	if id = vendorDomains[d]; id == "" {
		return "", false
	}
	return id, h == d || siteLabelRe.MatchString(h)
}

// webHost: a vendor's consumer / web-app host (chatgpt.com, chatglm.cn).
func webHost(h string) bool {
	for _, r := range hostRules {
		if r.web && r.re.MatchString(r.re.in(h, "")) {
			return true
		}
	}
	return false
}

// valuePrefix is the code before a value at col, without the value's opening
// quote, string prefix (f"", r"") or template opener ("${", f"{").
func valuePrefix(line string, col int) string {
	pre := strings.TrimRight(line[:col], "\"'`${")
	if n := len(pre) - len(strings.TrimRight(pre, "rRbBfFuU")); n > 0 && n <= 2 {
		if k := len(pre) - n; k == 0 || !isWordByte(pre[k-1]) {
			pre = pre[:k]
		}
	}
	return pre
}

// codeValue: the literal at col is a value in code (an argument, an
// assignment, a list item or a ternary branch), not a lookup-table key ("x": 1),
// not a quoted word in prose, and not a Markdown `code span` inside a Python
// or Ruby string. A bare config value (key: value, no quotes) is a value.
func codeValue(kind, line string, col int, lit string) bool {
	q := line[col]
	if q != '"' && q != '\'' && q != '`' {
		return true
	}
	if q == '`' && kind != "js" && kind != "go" {
		return false
	}
	pre := strings.TrimRight(valuePrefix(line, col), " \t")
	if pre != "" && !strings.ContainsRune("=:(,[{?|", rune(pre[len(pre)-1])) { // | : a default after || (#67)
		return false
	}
	end := col + len(lit) + 2
	if end > len(line) {
		return false
	}
	post := strings.TrimLeft(line[end:], " \t")
	return strings.HasSuffix(pre, "?") || !strings.HasPrefix(post, ":") || strings.HasPrefix(post, "::")
}

func isWordByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// sentAt: the value at col of line i is sent: it is the URL argument of a
// request or client call, or the value of an address setting. A value that
// starts its line is read with the 3 lines before it (a multi-line call or
// "let url =\n  x ||\n  'https://...'").
// loose: a url / uri key counts too (vendor hosts, API-looking URLs).
func sentAt(lines []string, i int, line string, col int, loose bool) bool {
	pre := valuePrefix(line, col)
	if inLiteral(pre) { // 'LLM_DEEPSEEK_BASE_URL=https://...' in a help-text string: the "key" is text (report-50)
		return false
	}
	return sentPre(settingDefault(ctxPrefix(lines, i, pre)), loose)
}

// settingDefaultRe: a value that is a settings field's default: pydantic
// `DS_URL: str = Field(default=`, envalid `DEEPSEEK_CHAT_URL: str({ default: `,
// `getattr(settings, "ALI_URL", ` (group 1). The field is then read in another
// file as settings.DS_URL, so the value is judged by the field's name, as a
// plain module constant `DS_URL = "..."` is (#21). ponytail: the field's name
// only, no cross-file data flow; a URL-named field nobody reads counts too,
// as the plain constant does.
var settingDefaultRe = regexp.MustCompile(`(?:\bField\(\s*(?:\.\.\.\s*,\s*)?default\s*=|\b\w+\(\s*\{\s*default\s*:|\bgetattr\(\s*[\w.]+\s*,\s*["'](\w+)["']\s*,)\s*$`)

// settingDefault rewrites a settings default's prefix to the field's own
// assignment ("DS_URL: str = Field(default=" -> "DS_URL: str = ").
func settingDefault(pre string) string {
	m := settingDefaultRe.FindStringSubmatchIndex(pre)
	if m == nil {
		return pre
	}
	if m[2] >= 0 {
		return pre[:m[0]] + pre[m[2]:m[3]] + " = "
	}
	return pre[:m[0]]
}

// inLiteral: pre (the code before a value) ends inside an open string
// literal, so the value is part of a longer string, not a value of its own.
// ponytail: per-line quote state, like stripComment.
func inLiteral(pre string) bool { return openQuote(pre) >= 0 }

// openQuote: where the string literal that pre ends inside opens (-1: none).
func openQuote(pre string) int {
	var q byte
	at := -1
	for i := 0; i < len(pre); i++ {
		switch c := pre[i]; {
		case q != 0 && c == '\\':
			i++
		case q != 0 && c == q:
			q, at = 0, -1
		case q == 0 && c == '\'' && i > 0 && (pre[i-1] == '&' || pre[i-1] == '<'):
			// a Rust lifetime (&'static str, <'a>), not a quote
		case q == 0 && (c == '"' || c == '\'' || c == '`'):
			q, at = c, i
		}
	}
	return at
}

// inText: pre ends in the text of a string literal, so a call written after
// it is quoted (help text, an error message), not made. Inside the braces of
// an f-string or template literal it is code and runs
// (f"{ls_utils.get_api_url(None)}/otel", langflow). ponytail: any open brace
// in the string counts as code, so "use {client: OpenAI()}" still reads as a call.
func inText(pre string) bool {
	k := openQuote(pre)
	return k >= 0 && strings.Count(pre[k:], "{") <= strings.Count(pre[k:], "}")
}

// ctxPrefix: the code before a value on line i, pre, with the lines above it
// that it continues: a call chain, or a value on a line of its own.
func ctxPrefix(lines []string, i int, pre string) string {
	if t := strings.TrimSpace(pre); t != "" && !ternaryArmRe.MatchString(t) {
		if top := chainTop(lines, i, pre); top < i {
			return joinChain(strings.Join(lines[top:i], "\n") + "\n" + pre)
		}
		return pre
	}
	// "? " / ": " alone: a ternary arm under its assignment (prettier's
	// const url = cond\n  ? `https://...`\n  : `...`; continue Cloudflare.ts).
	// The 3 lines above, after skipping the blank (comment-stripped) lines right
	// above the value: comments between fetch( and its URL argument hid the call
	// (bench run 8 X9).
	n, from := 0, i
	for j := i - 1; j >= 0 && n < 3; j-- {
		if n > 0 || strings.TrimSpace(lines[j]) != "" {
			n, from = n+1, j
			from = min(from, chainTop(lines, j, lines[j]))
		}
	}
	return joinChain(strings.Join(lines[from:i], "\n") + "\n" + pre)
}

func sentPre(pre string, loose bool) bool {
	if baseKeyRe.MatchString(pre) || loose && (envKeyRe.MatchString(pre) || urlKeyRe.MatchString(pre) && !docKeyRe.MatchString(pre)) {
		return true
	}
	if curlURLRe.MatchString(pre) {
		return true
	}
	depth, nested := 0, false
	for i := len(pre) - 1; i >= 0; i-- {
		switch c := pre[i]; c {
		case ')', '}', ']':
			depth++
		case '(', '{', '[':
			if depth > 0 {
				depth--
				continue
			}
			if c != '(' {
				nested = true // inside an object / list argument: only an address key counts (above)
				continue
			}
			m := callNameRe.FindStringSubmatch(pre[:i])
			if m != nil && !nested && m[2] == "unwrap_or" { // Rust: cfg.api_endpoint.as_deref().unwrap_or("https://...")
				return rustDefault(pre[:i], loose)
			}
			if u := rbURIRe.FindStringSubmatchIndex(pre[:i]); u != nil && !nested {
				return sentPre(pre[:u[2]], loose)
			}
			if m != nil && !nested && (fmtFnRe.MatchString(m[2]) || hostFnRe.MatchString(m[2]) && !requestCall(pre[:i], m[2])) {
				return sentPre(trimNew(pre[:i-len(m[0])]), loose)
			}
			if m == nil && !nested && !strings.HasSuffix(strings.TrimRight(pre[:i], " \t"), ")") {
				// A grouping paren: `fetch((process.env.GROQ_API_HOST || DEFAULT_GROQ_HOST) + path)`
				// sends what the enclosing call sends (big-AGI, run 10 AA1).
				continue
			}
			if m == nil || nested {
				return false
			}
			return requestCall(pre[:i], m[2])
		}
	}
	return false
}

// assignedName: the value at col of line i is assigned to a plain name ("" if not).
func assignedName(lines []string, i int, line string, col int) string {
	pre := urlCtorRe.ReplaceAllString(ctxPrefix(lines, i, valuePrefix(line, col)), "") // const u = new URL("...")
	pre = parenDefaultRe.ReplaceAllString(pre, "$1 $2")                                // const h = (cfg.host || "api.elevenlabs.io").trim()
	if m := assignRe.FindStringSubmatch(pre); m != nil {
		return m[1]
	}
	return ""
}

var schemeRe = regexp.MustCompile(`\b(?:https?|wss?)://\$?\{$`)

// parenDefaultRe: an assignment of a default in brackets, x = (a || "...").
var parenDefaultRe = regexp.MustCompile(`([^=!<>]=)\s*\(\s*([^()=,;{}]*(?:\|\||\?\?|\bor\b)\s*)$`)

// placeholderHost: documentation hosts that are never real endpoints.
func placeholderHost(h string) bool {
	for _, suf := range []string{".invalid", ".example", ".test", ".localhost", "example.com", "example.org", "example.net"} {
		if strings.HasSuffix(h, suf) {
			return true
		}
	}
	return strings.Contains(h, "your") && (strings.Contains(h, "domain") || strings.Contains(h, "-resource") || strings.Contains(h, "-instance") || strings.Contains(h, "company"))
}

// shareHostRe: chat-sharing services. A POST of the conversation returns a
// share link (NextChat's share to sharegpt.com, #32): the transcript leaves,
// but to a paste service, not a model, so it is another outbound host, not an
// unlisted AI endpoint, whatever the payload looks like. ponytail: a list.
var shareHostRe = regexp.MustCompile(`^(?:www\.)?sharegpt\.com$`)

// aiProviderDir: a file in an AI provider folder (lib/ai/provider/,
// discourse-ai/lib/completions/endpoints/): a provider or endpoint folder
// below an ai / llm / completions / *-ai folder. Its code is AI-related.
func aiProviderDir(rel string) bool {
	dirs := strings.Split(strings.ToLower(path.Dir(rel)), "/")
	n := len(dirs)
	if n < 2 || !map[string]bool{"provider": true, "providers": true, "endpoint": true, "endpoints": true}[dirs[n-1]] {
		return false
	}
	for _, d := range dirs[:n-1] {
		if aiDirRe.MatchString(d) {
			return true
		}
	}
	return false
}

var (
	aiDirRe   = regexp.MustCompile(`^(?:ai|llms?|completions)$|[_-]ai$`)
	rbClassRe = regexp.MustCompile(`^\s*class\s+(?:\w+::)*(\w+)\s*<\s*[\w:]+`)
)

// classVendor: the vendor a provider class is named for (Azure, OpenAi,
// SambaNova, HuggingFace). ponytail: the class name only, against the
// table's ids and classProvider's names, case and separators ignored.
func classVendor(cls string) string {
	n := alnumRe.ReplaceAllString(strings.ToLower(cls), "")
	if id := map[string]string{"azure": "azure-openai", "azureopenai": "azure-openai", "gemini": "google-gemini", "googlegemini": "google-gemini",
		"vertex": "google-vertex", "vertexai": "google-vertex", "googlevertexai": "google-vertex", "awsbedrock": "bedrock", "mistralai": "mistral"}[n]; id != "" {
		return id
	}
	for _, p := range providers {
		if (p.Kind == "llm" || p.Kind == "self-hosted") && alnumRe.ReplaceAllString(p.ID, "") == n {
			return p.ID
		}
	}
	return ""
}

// migrationPath: a database migration (Django's app/migrations/*.py). Its
// strings are rows written to the database (MaxKB's function templates hold
// request code as text, #31), so a vendor URL there is a mention, never sent.
func migrationPath(rel string) bool {
	return strings.Contains("/"+strings.ToLower(path.Dir(rel))+"/", "/migrations/")
}

// localePath: translation files name vendor hosts as placeholder text.
func localePath(rel string) bool {
	for _, d := range strings.Split(strings.ToLower(path.Dir(rel)), "/") {
		switch d {
		case "locale", "locales", "i18n", "l10n", "translations", "lang", "langs":
			return true
		}
	}
	return false
}

// stripBlockComments removes /* ... */ spans (JS, Go), including inline ones
// and blocks over several lines, outside string literals. ponytail: per-line
// quote state, like stripComment.
func stripBlockComments(raw []string) []string {
	out := make([]string, len(raw))
	in := false
	for i, s := range raw {
		var b strings.Builder
		var q byte
		for j := 0; j < len(s); j++ {
			c := s[j]
			switch {
			case in:
				if c == '*' && j+1 < len(s) && s[j+1] == '/' {
					in = false
					j++
					b.WriteByte(' ')
				}
				continue
			case q != 0:
				if c == '\\' && j+1 < len(s) {
					b.WriteByte(c)
					j++
					c = s[j]
				} else if c == q {
					q = 0
				}
			case c == '"' || c == '\'' || c == '`':
				q = c
			case c == '/' && j+1 < len(s) && s[j+1] == '*':
				in = true
				j++
				continue
			case c == '/' && j+1 < len(s) && s[j+1] == '/' && (j == 0 || s[j-1] != ':'):
				b.WriteString(s[j:]) // a line comment: stripComment drops it
				j = len(s)
				continue
			}
			b.WriteByte(c)
		}
		out[i] = b.String()
	}
	return out
}

// sampleCodeRe: a line of source code that only a code sample or generated
// file holds inside a JS template literal: an import / require line (plain or
// destructured, bench run 9 X10) or an install / curl command.
var sampleCodeRe = regexp.MustCompile(`(?m)^\s*(?:import\s+[^\n]*\bfrom\s+["']|import\s+["']|import\s+[\w.]+(?:\s+as\s+\w+)?;?\s*$|from\s+[\w.]+\s+import\s|(?:const|let|var)\s+(?:\w+|\{[^}\n]*\})\s*=\s*require\(|pip3?\s+install\s|npm\s+(?:i|install)\s|curl\s)`)

// envSnippet: a template literal that is a .env file shown to the user
// (Latitude's onboarding: `WATSONX_API_KEY=...\nWATSONX_URL=https://...`),
// every line a NAME=value assignment.
func envSnippet(body string) bool {
	n := 0
	for _, l := range strings.Split(body, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if !envLineRe.MatchString(l) {
			return false
		}
		n++
	}
	return n >= 2
}

var envLineRe = regexp.MustCompile(`^\s*(?:export\s+)?[A-Z][A-Z0-9_]*=\S`)

// blankSampleCode blanks multi-line JS template literals that hold sample
// code (a snippet shown in docs or a dashboard, a scaffold written to disk):
// the program never runs it, so its imports and calls are not evidence.
// Prompt templates (no import line) are kept. ponytail: a small lexer that
// tracks quotes and line comments, not ${...} nesting; a backtick inside an
// interpolation ends the literal early, which only keeps lines (no blanking).
func blankSampleCode(lines []string) []string {
	out := append([]string(nil), lines...)
	in, si, sj := false, 0, 0 // inside a template literal opened at line si, column sj
	for i, s := range lines {
		var q byte
		for j := 0; j < len(s); j++ {
			c := s[j]
			switch {
			case c == '\\':
				j++
			case in:
				if c != '`' {
					continue
				}
				in = false
				if i == si {
					continue
				}
				body := lines[si][sj+1:] + "\n" + strings.Join(lines[si+1:i], "\n") + "\n" + s[:j]
				if !sampleCodeRe.MatchString(body) && !envSnippet(body) {
					continue
				}
				out[si] = lines[si][:sj+1]
				for k := si + 1; k < i; k++ {
					out[k] = ""
				}
				out[i] = strings.Repeat(" ", j) + s[j:]
			case q != 0:
				if c == q {
					q = 0
				}
			case c == '"' || c == '\'':
				q = c
			case c == '/' && j+1 < len(s) && s[j+1] == '/':
				j = len(s)
			case c == '`':
				in, si, sj = true, i, j
			}
		}
	}
	return out
}

// apiContractRe: the version key an OpenAPI / Swagger / AsyncAPI document
// starts with. Such a contract describes an API; its servers block is a host
// mention, not a client calling it.
var apiContractRe = regexp.MustCompile(`^\s*["']?(?:openapi|swagger|asyncapi)["']?\s*[:=]\s*["']?\d`)

// apiContract: the version key sits among the file's first 30 lines (after a
// license header or comments at most).
func apiContract(raw []string) bool {
	for _, l := range raw[:min(len(raw), 30)] {
		if apiContractRe.MatchString(l) {
			return true
		}
	}
	return false
}

// blankDocstrings blanks Python string statements (module, class or function
// docstrings, bare string expressions): a docstring's usage example is not a
// call. It tracks every string opener and closer on a line (triple single
// or double quotes with any r/u/b/f prefix), outside comments and other
// strings, so the closing quotes of an assigned multi-line string (PROMPT = """ ... """ on its own
// line) never open a fake docstring (QA-1219 H1). Assigned and argument
// strings keep their text; code after a closing quote is kept. ponytail: a
// small lexer, not a tokenizer: brackets count for "starts a statement", a
// backslash line continuation does not.
func blankDocstrings(raw []string) []string {
	out := make([]string, len(raw))
	delim, blank, depth := "", false, 0 // open triple-quoted string; blanked; bracket depth
	for i, s := range raw {
		b := []byte(s)
		for j := 0; j < len(b); j++ {
			c := b[j]
			if delim != "" {
				switch {
				case c == '\\':
					if blank {
						b[j] = ' '
						if j+1 < len(b) {
							b[j+1] = ' '
						}
					}
					j++
				case strings.HasPrefix(s[j:], delim):
					if blank {
						copy(b[j:j+3], "   ")
					}
					delim, blank = "", false
					j += 2
				case blank:
					b[j] = ' '
				}
				continue
			}
			switch {
			case c == '#':
				j = len(b) // a comment: stripComment drops it
			case c == '(' || c == '[' || c == '{':
				depth++
			case (c == ')' || c == ']' || c == '}') && depth > 0:
				depth--
			case c == '"' || c == '\'':
				if q := s[j:min(j+3, len(s))]; q == `"""` || q == "'''" {
					p := j // the string's start, prefix included
					for p > 0 && strings.IndexByte("rRuUbBfF", s[p-1]) >= 0 {
						p--
					}
					delim, blank = q, depth == 0 && strings.TrimSpace(s[:p]) == ""
					if blank {
						for k := p; k < j+3; k++ {
							b[k] = ' '
						}
					}
					j += 2
					continue
				}
				for j++; j < len(b) && b[j] != c; j++ { // a one-line string
					if b[j] == '\\' {
						j++
					}
				}
			}
		}
		out[i] = string(b)
	}
	return out
}

// pyOpenImportRe: an import whose name list goes on over the next lines, in
// parentheses that do not close on the line or behind a backslash.
var pyOpenImportRe = regexp.MustCompile(`^\s*(?:from\s+[\w.]+\s+)?import(?:\s*\([^)]*|\s[^()]*\\\s*)$`)

// joinPyImports puts a Python import written over several lines ("from x
// import (\n    A,\n    B,\n)", what black and ruff produce for a long
// import, or a backslash continuation) on its first line and blanks the
// lines it took, so the import rules read its names as one line at the same
// index. Returns a copy: lines (already comment-stripped) stay as they are.
// ponytail: up to 50 lines an import, like joinJSImports.
func joinPyImports(lines []string) []string {
	lines = append([]string(nil), lines...)
	for i := 0; i < len(lines); i++ {
		if !pyOpenImportRe.MatchString(lines[i]) {
			continue
		}
		paren := strings.Contains(lines[i], "(")
		l := strings.TrimRight(lines[i], "\\ \t")
		k := i
		for end := i + 50; k+1 < len(lines) && k < end; {
			k++
			part := strings.TrimSpace(lines[k])
			cont := strings.HasSuffix(part, "\\")
			l += " " + strings.TrimSpace(strings.TrimSuffix(part, "\\"))
			lines[k] = ""
			if paren && strings.Contains(part, ")") || !paren && !cont {
				break
			}
		}
		lines[i] = l
		i = k
	}
	return lines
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
	goImportSpec  = regexp.MustCompile(`^\s*(?:import\s+)?(?:(\w+)\s+)?"([^"]+)"`)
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

var jsClassRe = regexp.MustCompile(`\bclass\s+([A-Za-z_$][\w$]*)\s+extends\s+([A-Za-z_$][\w$]*)`)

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
		if m := jsImportSpec.FindStringSubmatch(line); m != nil && !ownJSSpecRe.MatchString(m[2]) && !strings.HasPrefix(m[1], "type ") {
			known := npmIndex[npmPkg(m[2])] != ""
			for _, part := range strings.Split(strings.NewReplacer("{", ",", "}", ",", "* as ", "").Replace(m[1]), ",") {
				if fs := strings.Fields(part); len(fs) > 0 && fs[0] != "type" {
					ext[fs[len(fs)-1]] = imp{fs[0], known}
				}
			}
		}
		if m := jsClassRe.FindStringSubmatch(line); m != nil {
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
func joinJSImports(lines []string) []string {
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if jsOpenImportRe.MatchString(l) {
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
	if kind == "js" {
		lines = joinJSImports(lines)
	}
	for _, line := range lines {
		switch kind {
		case "py":
			m := pyImportRe.FindStringSubmatch(line)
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
			m := jsImportSpec.FindStringSubmatch(line)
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
			m := goImportSpec.FindStringSubmatch(line)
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
// sdkNames bound to a vendor SDK counts.
func carrierAliases(kind string, lines []string, sdk map[string]string) (map[string]string, *regexp.Regexp) {
	if kind != "py" && kind != "js" {
		return nil, nil
	}
	if kind == "js" {
		lines = joinJSImports(lines)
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
	if len(alt) == 0 {
		return nil, nil
	}
	sort.Strings(alt)
	return as, regexp.MustCompile(`\b(?:new\s+)?(` + strings.Join(alt, "|") + `)\(`)
}

var importAsRe = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\s+as\s+([A-Za-z_$][\w$]*)`)

// stripComment drops a trailing comment outside string literals: '#' after
// whitespace (hash=true: Python, YAML, TOML, requirements) or '//' not after
// ':' (JS, Go). ponytail: per-line quote state; a comment marker inside a
// multi-line string is cut, which only loses evidence.
func stripComment(s string, hash bool) string {
	var q byte
	for i := 0; i < len(s); i++ {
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
		case hash && c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return s[:i]
		case !hash && c == '/' && i+1 < len(s) && s[i+1] == '/' && (i == 0 || s[i-1] != ':'):
			return s[:i]
		}
	}
	return s
}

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
	// setting (config.OPENAI_BASE_URL, settings.ANTHROPIC_API_BASE), by carrier:
	// false = OpenAI, true = Anthropic. ponytail: a name match; a deployment that
	// points OPENAI_BASE_URL elsewhere is still read as OpenAI, as with
	// process.env.OPENAI_BASE_URL (optionalRe).
	ownBaseVarRe = map[bool]*regexp.Regexp{
		false: regexp.MustCompile(`(?i)\bbase_?url\b["']?\s*[:=]\s*[\w.\[\]"']*\bOPENAI_(?:API_)?BASE(?:_?URL)?\b`),
		true:  regexp.MustCompile(`(?i)\bbase_?url\b["']?\s*[:=]\s*[\w.\[\]"']*\bANTHROPIC_(?:API_)?BASE(?:_?URL)?\b`),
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
	lc4jVendorName   = map[string]string{"VertexAiGemini": "google-vertex", "GoogleAiGemini": "google-gemini", "VoyageAi": "voyage", "ZhipuAi": "zhipu", "Qwen": "dashscope", "QianFan": "baidu-qianfan", "GitHubModels": "github-models", "WorkersAi": "cloudflare-ai", "Watsonx": "ibm-watsonx"}
	// lc4jStoreName: only stores and search engines that are always a hosted
	// service. Qdrant, Milvus, Chroma and the like can run on your own host and
	// count through their cloud host names instead.
	lc4jStoreName = map[string]string{"Pinecone": "pinecone", "AzureAiSearch": "azure-search", "Tavily": "tavily", "SearchApi": "searchapi"}
)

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
		} else if id = lc4jVendorName[m[2]]; id == "" && strings.HasPrefix(m[2], "Bedrock") {
			id = "bedrock" // BedrockAnthropicMessageChatModel
		} else if id == "" {
			id = classVendor(m[2])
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
	var chain strings.Builder
	for j := i; j < len(lines) && j < i+30; j++ {
		chain.WriteString(lines[j] + "\n")
		if strings.Contains(lines[j], ".build()") || strings.HasSuffix(strings.TrimSpace(lines[j]), ";") {
			break
		}
	}
	if b := javaBackendRe.FindStringSubmatch(chain.String()); b != nil && id == "anthropic" {
		v.Provider, v.carrier = map[string]string{"Bedrock": "bedrock", "Vertex": "google-vertex"}[b[1]], id
		v.Match += " with a " + b[0]
		return v, true
	}
	if loc := baseURLCallRe.FindStringIndex(chain.String()); loc != nil {
		sdkRedirect(&v, "baseUrl="+chain.String()[loc[1]:])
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

// kindOf / nameOf cover the table and the synthetic "endpoint:" providers.
func kindOf(id string) string {
	if p := byID[id]; p != nil {
		return p.Kind
	}
	if strings.HasPrefix(id, "endpoint:") {
		return "llm"
	}
	return ""
}

func keyType(k string) string {
	for _, p := range []struct{ pre, name string }{{"sk-ant-", "Anthropic"}, {"sk-", "OpenAI-format"}, {"gsk_", "Groq"}, {"AIza", "Google"}, {"r8_", "Replicate"}, {"hf_", "Hugging Face"}, {"pcsk_", "Pinecone"}, {"xai-", "xAI"}} {
		if strings.HasPrefix(k, p.pre) {
			return p.name + " API key literal (" + p.pre + "...)"
		}
	}
	return "API key literal"
}

var userinfoRe = regexp.MustCompile("(?i)\\b((?:https?|wss?)://)[^/?#\\s\"'`@]+@")

func shorten(s string) string {
	if len(s) > 60 {
		return s[:60] + "..."
	}
	return s
}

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

func matchHost(h string) (id, region string) {
	if t, ok := strings.CutPrefix(h, "x0tmpl-"); ok { // ${location}-aiplatform.googleapis.com
		h = t
	}
	for _, r := range hostRules {
		if m := r.re.FindStringSubmatch(r.re.in(h, "")); m != nil {
			if len(m) > 1 {
				region = m[1]
			}
			return r.id, region
		}
	}
	// A regional label in front of a vendor API host (au.api.openai.com,
	// eu-west-1.api.example-vendor.com) is that vendor in that region (bench N5).
	if m := regionLabelRe.FindStringSubmatch(h); m != nil {
		if id, _ := matchHost(h[len(m[0]):]); id != "" && !webHost(h[len(m[0]):]) {
			return id, m[1]
		}
	}
	return "", ""
}

// pathVendor: vendors on a shared host, named by host and path (bench Q6).
func pathVendor(hostPath string) string {
	for _, p := range pathVendors {
		if p.re.MatchString(hostPath) {
			return p.id
		}
	}
	return ""
}

var pathVendors = []struct {
	re *regexp.Regexp
	id string
}{
	{regexp.MustCompile(`(?i)^(?:www\.)?googleapis\.com/customsearch/`), "google-pse"},
	{regexp.MustCompile(`(?i)^api\.cloudflare\.com/client/v4/accounts/[^/]+/ai/`), "cloudflare-ai"},
	{regexp.MustCompile(`(?i)^[a-z0-9*.-]+\.snowflakecomputing\.com/api/v2/cortex(?:/|$)`), "snowflake-cortex"}, // no slash: the base URL Snowflake gives for the Anthropic SDK
	{regexp.MustCompile(`(?i)^api\.(?:[a-z0-9]+\.)?(?:datadoghq\.(?:com|eu)|ddog-gov\.com)/api/intake/llm-obs/`), "datadog-llmobs"},
	{regexp.MustCompile(`(?i)^api\.github\.com/copilot_internal/`), "github-copilot"},
	{regexp.MustCompile(`(?i)^opencode\.ai/(?:zen|inference)(?:/|$)`), "opencode-zen"}, // inference/go: OpenCode Go, same vendor and key (#43)
}

// regionLabelRe: a two-letter geo or a cloud region as the first host label.
var regionLabelRe = regexp.MustCompile(`^([a-z]{2}(?:-[a-z]+-\d)?)\.`)

func literals(s string) []string {
	lits, _ := literalsAt(s)
	return lits
}

// literalsAt: the string literals in s and the offset of each, at its
// opening quote. One regex pass, none on a line without a quote.
func literalsAt(s string) (lits []string, at []int) {
	if !strings.ContainsAny(s, "\"'`") {
		return nil, nil
	}
	for _, m := range literalRe.FindAllStringSubmatchIndex(s, -1) {
		lit := ""
		for g := 2; g < len(m); g += 2 {
			if m[g] >= 0 {
				lit += s[m[g]:m[g+1]]
			}
		}
		if len(lit) < 2 {
			continue
		}
		lits, at = append(lits, lit), append(at, m[0])
	}
	return lits, at
}

// classifyModel recognizes a model id literal. The returned finding has
// Provider set when the id itself names the vendor (bedrock ids, router
// prefixes); otherwise family/cands are set for resolve(). Anything outside a
// strict model-id shape is rejected, so arbitrary source text (query strings,
// tokens, file names) can never reach a report as a "model".
func classifyModel(lit string) (Finding, bool) {
	lit = strings.TrimSpace(lit)
	if !modelCharset.MatchString(lit) || fileExtRe.MatchString(lit) || tokenish.MatchString(lit) || keyRe.MatchString(lit) {
		return Finding{}, false
	}
	model := Finding{Kind: "model", Match: lit, Model: lit}
	if m := bedrockModel.FindStringSubmatch(lit); m != nil {
		model.Provider = "bedrock"
		if m[1] != "" {
			model.Region = m[1] + " (cross-region inference profile)"
		}
		return model, true
	}
	// LangChain init_chat_model ids: "google_genai:gemini-2.5-flash".
	if pre, rest, ok := strings.Cut(lit, ":"); ok && lcPrefix[pre]+pydPrefix[pre] != "" && !strings.Contains(rest, "/") {
		if _, bare := classifyBare(rest); bare || looksRouted(rest) {
			model.Provider = lcPrefix[pre]
			if model.Provider == "" { // Pydantic AI: "google-gla:gemini-2.5-pro", "grok:grok-4"
				model.Provider = pydPrefix[pre]
			}
			return model, true
		}
	}
	if pre, rest, ok := strings.Cut(lit, "/"); ok && rest != "" {
		_, bare := classifyBare(rest)
		if vendorPrefixes[pre] && (bare || looksRouted(rest)) {
			model.routed = true
			switch {
			case openWeightsRe.MatchString(rest): // google/gemma-3, google/embeddinggemma: weights anyone can run, not the vendor's API
				model.family = "open"
			case vendorPrefixFamily[pre] != "":
				model.family = vendorPrefixFamily[pre]
			case routePrefix[pre] != "":
				model.Provider = routePrefix[pre]
			default:
				model.family = "open"
			}
			return model, true
		}
		if id := routePrefix[pre]; id != "" && (bare || (pre == "accounts" && strings.HasPrefix(rest, "fireworks/models/")) || (pre != "accounts" && looksRouted(rest)) || (pre == "typesafe-ai" && jevRe.MatchString(rest)) || pre == "openrouter" && makerModel(rest)) {
			model.Provider = id
			return model, true
		}
	}
	if fam, ok := classifyBare(lit); ok {
		model.family = fam
		if fam == "anthropic" && strings.Contains(lit, "@") { // "claude-x@date" exists only on Vertex AI
			model.Provider = "google-vertex"
		}
		return model, true
	}
	return Finding{}, false
}

// makerModel: "openai/gpt-5", what follows "openrouter/" in a model id.
func makerModel(s string) bool {
	pre, rest, ok := strings.Cut(s, "/")
	_, bare := classifyBare(rest)
	return ok && vendorPrefixes[pre] && (bare || looksRouted(rest))
}

// looksRouted: what follows a router prefix must look like a model id: no
// underscore, at least one digit and one '-' or '.', and a known model family
// word, so "openrouter/Passw0rd-xyz" or "openai/v1.0" is never a model.
func looksRouted(s string) bool {
	return routedRest.MatchString(s) && strings.ContainsAny(s, "0123456789") && strings.ContainsAny(s, "-.") && modelWordRe.MatchString(s)
}

var (
	modelCharset = regexp.MustCompile(`^[\w./:@-]{3,100}$`)
	fileExtRe    = regexp.MustCompile(`(?i)\.(?:json|jsonl|md|mdx|txt|lock|ya?ml|toml|py|ts|tsx|js|jsx|mjs|go|sh|png|jpe?g|svg|csv|html?)$`)
	tokenish     = regexp.MustCompile(`[A-Za-z0-9]{30,}`)
	routedRest   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.:-]*(?:/[A-Za-z0-9][A-Za-z0-9.:-]*)*$`)
)

// openWeightsRe: open-weights families published under a vendor's name on
// Hugging Face (bench bug 8). ponytail: a list of names, extend as needed.
var openWeightsRe = regexp.MustCompile(`(?i)^(?:\w*gemma|(?:flan-|m|by|umt)?t5|bert|electra|vit|siglip|owlv(?:it|2)|pegasus|gpt-oss|whisper-(?:tiny|base|small|medium|large)|clip-vit)\b`)

func classifyBare(s string) (string, bool) {
	for _, fm := range families {
		if fm.re.MatchString(s) {
			return fm.name, true
		}
	}
	return "", false
}

// window returns the call's argument text: from the opening paren at col to
// the matching close, at most 30 lines. ponytail: paren counting ignores
// parens inside strings; the 30-line cap bounds the damage.
func window(lines []string, i, col int) string {
	var b strings.Builder
	depth := 0
	for j := i; j < len(lines) && j < i+30 && b.Len() < 2048; j++ {
		s := lines[j]
		if j == i {
			s = s[min(col, len(s)):] // never past the line, whatever string col was taken from
		}
		for k, r := range s {
			switch r {
			case '(', '{', '[':
				depth++
			case ')', '}', ']':
				depth--
				if depth <= 0 {
					b.WriteString(s[:k+1])
					return b.String()
				}
			}
		}
		b.WriteString(s)
		b.WriteByte('\n')
	}
	return b.String()
}

func callFlags(w, base string) []string {
	var fl []string
	if base != "" {
		fl = append(fl, base)
	}
	if m := storeRe.FindStringSubmatch(w); m != nil {
		fl = append(fl, "store:"+strings.ToLower(m[1]))
	}
	if userRe.MatchString(w) {
		fl = append(fl, "end-user-id")
	}
	if streamRe.MatchString(w) {
		fl = append(fl, "streaming")
	}
	for _, m := range toolsRe.FindAllStringSubmatch(w, -1) {
		if !nullishRe.MatchString(m[1]) { // tools=None is not tool calling
			fl = append(fl, "tool-calling")
			break
		}
	}
	if zdrRe.MatchString(w) {
		fl = append(fl, "zdr-requested")
	}
	if m := filePurpose.FindStringSubmatch(w); m != nil {
		fl = append(fl, "file-upload:"+m[1])
	}
	if fileInputRe.MatchString(w) {
		fl = append(fl, "file-or-image-input")
	}
	if tenantRe.MatchString(w) {
		fl = append(fl, "tenant-scoped")
	}
	if noApproval.MatchString(w) {
		fl = append(fl, "no-approval")
	}
	return fl
}

// dataCategories guesses what is sent from identifier names in the call's
// arguments (string literals removed first so "role": "user" does not count).
func dataCategories(w string) []string {
	ids := literalRe.ReplaceAllString(w, `""`)
	var out []string
	for _, c := range dataCats {
		if c.re.MatchString(ids) {
			out = append(out, c.label)
		}
	}
	return out
}

// scrub drops any finding whose text is a value from a .env* file: env values
// can be secrets and must never reach a report. Table-bound kinds (module,
// package, env name, host, constructor) are not free text and are kept.
func scrub(all []Finding, secrets map[string]bool) []Finding {
	if len(secrets) == 0 {
		return all
	}
	exact := make(map[string]bool, len(secrets))
	var long []string
	for v := range secrets {
		if v = strings.ToLower(v); !exact[v] {
			exact[v] = true
			if len(v) >= 8 {
				long = append(long, v)
			}
		}
	}
	seen := map[string]bool{} // findings repeat the same few texts
	hit := func(s string) bool {
		if s == "" {
			return false
		}
		s = strings.ToLower(s) // hosts are lowercased before they reach a finding
		h, ok := seen[s]
		if !ok {
			h = exact[s] || slices.ContainsFunc(long, func(v string) bool { return strings.Contains(s, v) })
			seen[s] = h
		}
		return h
	}
	out := all[:0]
	for _, f := range all {
		switch f.Kind {
		case "import", "dependency", "env", "endpoint", "host", "vendor-call":
		default:
			if hit(f.Match) {
				continue
			}
			if hit(f.Model) {
				f.Model = ""
			}
			if hit(f.Region) {
				f.Region = ""
			}
		}
		out = append(out, f)
	}
	return out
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

// resolve attributes calls, models and flags to providers using what else is
// in the same file, then the repo. Unattributable findings are dropped
// (precision over recall).
func resolve(all []Finding) []Finding {
	all = placeDefaults(all)
	carriers := map[string]bool{"openai": true, "anthropic": true, "google-gemini": true}
	// A call on a client built by a function in another file of the repo goes
	// to the one vendor that function builds ("*": several, nothing moves).
	factories := map[string]string{}
	for _, f := range all {
		if f.Kind == "client-factory" && !f.Dev {
			if v := factories[f.Match]; v == "" || v == f.recv {
				factories[f.Match] = f.recv
			} else {
				factories[f.Match] = "*"
			}
		}
	}
	responsesSDK := false // @ai-sdk/openai 2.x or later declared: openai("model") uses the Responses API
	for _, f := range all {
		responsesSDK = responsesSDK || f.Kind == "ai-sdk-responses"
	}
	for i, f := range all {
		if v := factories[f.factory]; f.Kind == "call" && f.factory != "" && v != "" && v != "*" {
			all[i].traced, all[i].recv = true, v
		}
		if f.sdkResp && responsesSDK {
			all[i].Flags = append(all[i].Flags, "responses-store-default")
		}
	}
	// The app's own class with an SDK's name is that vendor's client only when
	// the repo declares it as a subclass of the SDK's class (Flowise's
	// ChatXAI extends @langchain/xai's ChatXAI, bench v0.3.0 V1).
	// ponytail: matched by class name repo-wide, not by import path; two own
	// classes of one name, one wrapping and one not, both count.
	wraps := map[string]bool{}
	for _, f := range all {
		wraps[f.Match] = wraps[f.Match] || f.Kind == "wrap-class"
	}
	kept := all[:0]
	for _, f := range all {
		if f.own == "" || wraps[f.own] {
			kept = append(kept, f)
		}
	}
	all = kept
	// ponytail: repo-wide. Any agent given another model provider drops every
	// Agents SDK run's OpenAI call; a repo mixing both keeps OpenAI "mentioned".
	agentsOther := false
	for _, f := range all {
		agentsOther = agentsOther || f.Kind == "agents-model" && !f.Dev
	}
	if agentsOther {
		kept := all[:0]
		for _, f := range all {
			if !f.agentRun {
				kept = append(kept, f)
			}
		}
		all = kept
	}

	// 1. A carrier SDK import (openai, anthropic, google-genai) belongs to the
	// vendor its client is redirected to, only when the same file shows the
	// redirect (base URL, AzureOpenAI, AnthropicBedrock, vertexai=True) and no
	// direct use of the SDK's own vendor. Declared dependencies never move.
	redir := map[string]map[string]string{} // file -> carrier -> first target
	direct := map[string]map[string]bool{}  // file -> carrier used directly
	repoRedir := map[string]string{}
	set2 := func(m map[string]map[string]bool, a, b string) {
		if m[a] == nil {
			m[a] = map[string]bool{}
		}
		m[a][b] = true
	}
	for _, f := range all {
		switch {
		case f.Kind == "vendor-call" && f.carrier != "":
			if redir[f.File] == nil {
				redir[f.File] = map[string]string{}
			}
			switch t := redir[f.File][f.carrier]; {
			case t == "":
				redir[f.File][f.carrier] = f.Provider
			case t != f.Provider:
				redir[f.File][f.carrier] = "*" // several targets: ambiguous, nothing moves
			}
			if repoRedir[f.carrier] == "" {
				repoRedir[f.carrier] = f.Provider
			}
		case (f.Kind == "vendor-call" || f.Kind == "endpoint") && carriers[f.Provider]:
			set2(direct, f.File, f.Provider)
		}
	}
	for i := range all {
		f := &all[i]
		if f.Kind == "import" && carriers[f.Provider] && !direct[f.File][f.Provider] {
			if t := redir[f.File][f.Provider]; t != "" && t != "*" {
				f.Provider = t
			}
		}
	}

	// Files that reference any AI provider or AI library (for app-level
	// signals). Eval / example / CI code does not count.
	aiFiles := map[string]bool{}
	for _, f := range all {
		if (f.Provider != "" || f.Kind == "ai-file") && !f.Dev && !f.aiOnly {
			aiFiles[f.File] = true
		}
	}

	// A "vendor/model" id under a gateway belongs to the gateway (same file
	// first, then repo): the model's maker never receives the data. Repo-wide
	// only when the gateway, set up in product code, is the product's only LLM
	// client: next to other vendors (a model factory) or only in examples, a
	// model id or AI SDK call elsewhere does not say which one it goes to.
	gwFile, gwRepo := map[string]string{}, ""
	otherLLM := false
	for _, f := range all {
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
	for _, f := range all {
		for _, g := range gateways {
			if f.Provider == g && f.Kind != "model" && f.Kind != "host" {
				if gwFile[f.File] == "" {
					gwFile[f.File] = g
				}
				if gwRepo == "" && !f.Dev && !otherLLM {
					gwRepo = g
				}
			}
		}
	}
	for i := range all {
		if !all[i].routed {
			continue
		}
		if g := gwFile[all[i].File]; g != "" {
			all[i].Provider = g
		} else if gwRepo != "" {
			all[i].Provider = gwRepo
		}
		if all[i].Provider != "" && all[i].Kind == "call" {
			all[i].cands, all[i].traced, all[i].multi = []string{all[i].Provider}, false, false
		}
	}

	// 2. Anchors, in line order. Per file: anything naming a vendor except model
	// ids. Per repo: only imports, constructors and endpoints; a model id, an
	// env name or a declared dependency never attributes code elsewhere.
	fileSet := map[string][]string{}
	repoSet, repoAny := map[string]bool{}, map[string]bool{} // repoAny: for model ids only
	repoProd := map[string]bool{}                            // repoSet without dev code: places product calls
	fileCode := map[string][]string{}                        // per file: imports, constructors, endpoints only
	for _, f := range all {
		// A host string is not a client: it never places a call or a model.
		// Nor does a model_provider= keyword: it names one call's vendor, not a client in the file.
		if f.Provider == "" || f.Kind == "model" || f.Kind == "host" || kindOf(f.Provider) == "framework" || f.aiOnly || f.local || f.lcKw {
			continue
		}
		if !contains(fileSet[f.File], f.Provider) {
			fileSet[f.File] = append(fileSet[f.File], f.Provider)
		}
		repoAny[f.Provider] = true
		if f.Kind == "import" || f.Kind == "vendor-call" || f.Kind == "endpoint" {
			repoSet[f.Provider] = true
			repoProd[f.Provider] = repoProd[f.Provider] || !f.Dev
			if !contains(fileCode[f.File], f.Provider) {
				fileCode[f.File] = append(fileCode[f.File], f.Provider)
			}
		}
	}

	// The vendor itself wins over gateways: carrier imports pointed elsewhere
	// were already re-attributed, so a vendor still in the file is used directly.
	pickIn := func(repoSet map[string]bool, file string, cands []string, vendor string) string {
		if vendor != "" && contains(fileSet[file], vendor) {
			return vendor
		}
		for _, c := range cands {
			if contains(fileSet[file], c) {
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
	pick := func(file string, cands []string, vendor string) string { return pickIn(repoSet, file, cands, vendor) }
	famByName := map[string]family{}
	for _, fm := range families {
		famByName[fm.name] = fm
	}
	// resolveModel uses anchors only: a model name alone never picks a vendor.
	resolveModel := func(file, fam string, repo map[string]bool) string {
		fm := famByName[fam]
		if fm.def == "" { // open weights: same file only
			for _, c := range fm.cands {
				if contains(fileSet[file], c) {
					return c
				}
			}
			return ""
		}
		return pickIn(repo, file, fm.cands, fm.def)
	}
	firstIn := func(set map[string][]string, file string) string {
		for _, id := range set[file] {
			if kindOf(id) == "llm" {
				return id
			}
		}
		return ""
	}
	firstLLM := func(file string) string { return firstIn(fileSet, file) }
	imported := map[string]map[string]bool{} // carrier imports left in place
	for _, f := range all {
		if f.Kind == "import" && carriers[f.Provider] {
			set2(imported, f.File, f.Provider)
		}
	}
	// redirected: an OpenAI / Anthropic-shaped call in a file whose client
	// points at another vendor (repo-wide fallback: redirectedRepo).
	redirected := func(f Finding) string {
		for _, c := range []string{"openai", "anthropic"} {
			if !contains(f.cands, c) {
				continue
			}
			if t := redir[f.File][c]; t != "" && t != "*" && !direct[f.File][c] && !imported[f.File][c] {
				return t
			}
		}
		return ""
	}

	liteRepo, lcRepo, lcSplit, pydRepo := false, false, false, false
	mastraFile := map[string]bool{} // per file: a repo-wide rule took chatbox's model registry ids
	for _, f := range all {
		mastraFile[f.File] = mastraFile[f.File] || f.Kind == "import" && f.Provider == "mastra" && !f.Dev
		pydRepo = pydRepo || f.Kind == "import" && !f.Dev && strings.HasPrefix(f.Match, "pydantic_ai")
		liteRepo = liteRepo || (f.Kind == "import" || f.Kind == "dependency") && f.Provider == "litellm" && !f.Dev || f.Kind == "lite-pin" && !f.Dev
		lcRepo = lcRepo || f.Kind == "call" && !f.Dev && (f.Match == "init_chat_model" || f.Match == "initChatModel")
		lcSplit = lcSplit || f.Kind == "lc-split" && !f.Dev
	}
	var out []Finding
	for _, f := range all {
		if f.lcKw && !lcRepo {
			continue
		}
		switch f.Kind {
		case "model":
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
			if pre, rest, _ := strings.Cut(f.Match, "/"); (liteRepo && rest != "" || f.liteProxy) && !f.Dev && !f.text &&
				(!strings.HasSuffix(pre, "openai") || modelFamily(rest) == "openai" || f.liteProxy && rest == "*") {
				if id := liteVendor(f.Match); id != "" {
					f.Provider, f.liteRoute = id, true
				} else if f.liteProxy && f.family == "" && f.Provider != "" {
					f.liteRoute = true
				}
			}
			// The same for LangChain: a "provider:model" id in product code of a
			// repo that calls init_chat_model / initChatModel is what it hands
			// to the model loader (chat-langchain kept them in a ModelConfig
			// table and passed .id; outside feedback 12-22). "provider/model"
			// only with a load_chat_model helper that splits on "/". Lookup
			// keys, prose, help text and dev paths stay mentions.
			if id := lcVendor(f.Match, lcSplit); lcRepo && id != "" && !f.liteRoute && !f.Dev && !f.text && f.lcVal &&
				(f.Provider == "" || f.Provider == id) {
				f.Provider, f.lcRoute = id, true
			}
			// Pydantic AI takes the same "provider:model" ids (Agent("anthropic:claude-...")).
			if id := pydVendor(f.Match); pydRepo && id != "" && !f.liteRoute && !f.lcRoute && !f.Dev && !f.text && f.lcVal &&
				(f.Provider == "" || f.Provider == id) {
				f.Provider, f.pydRoute = id, true
			}
			// Mastra's model router takes "provider/model" ids (model: 'openai/gpt-4.1')
			// in the file that builds the agent.
			if id := mastraVendor(f.Match); mastraFile[f.File] && id != "" && !f.liteRoute && !f.lcRoute && !f.pydRoute && !f.Dev && !f.text && f.lcVal &&
				(f.Provider == "" || f.Provider == id) {
				f.Provider, f.msRoute = id, true
			}
			// Oracle's OCI takes the same maker-prefixed ids as Bedrock.
			if f.Provider == "bedrock" && contains(fileSet[f.File], "oci-genai") && !contains(fileSet[f.File], "bedrock") {
				f.Provider = "oci-genai"
			}
			if f.Provider == "" {
				f.Provider = resolveModel(f.File, f.family, repoAny)
				// Model id only: the family's vendor is "mentioned", never when
				// the file already uses another LLM vendor.
				if fm := famByName[f.family]; f.Provider == "" && fm.def != "" && firstLLM(f.File) == "" {
					f.Provider = fm.def
				}
			}
		case "call":
			// A vendor set up only in examples / scripts / evals never places a
			// product call made elsewhere (a "google/..." id is not OpenRouter's
			// because an example uses OpenRouter).
			rs := repoSet
			if !f.Dev {
				rs = repoProd
			}
			var fromModel string
			if f.family != "" {
				fromModel = resolveModel(f.File, f.family, rs)
			}
			switch t := redirected(f); {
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
					if contains(f.cands, c) && contains(fileCode[f.File], c) {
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
				f.Provider = firstIn(fileCode, f.File)
				if f.Provider == "" && gwRepo != "" { // AI SDK call routed by a repo-wide gateway
					f.Provider = gwRepo
				}
			default:
				f.Provider = pickIn(rs, f.File, f.cands, "")
				if f.Provider == "" {
					f.Provider = redirectedRepo(repoRedir, f.cands)
				}
			}
			if f.Provider != fromModel && f.Provider != gwRepo && !contains(fileSet[f.File], f.Provider) && !rs[f.Provider] && len(f.cands) != 1 && !f.named {
				f.Provider = ""
			}
			// A single-vendor call shape (invoke_model, replicate.run) still needs
			// an import, constructor or endpoint of that vendor in the repo, unless
			// the call itself names it (init_chat_model("anthropic:claude-...")).
			if len(f.cands) == 1 && !rs[f.Provider] && !f.named {
				f.Provider = ""
			}
		case "region":
			f.Provider = pick(f.File, f.cands, "")
			if f.named && repoSet[f.cands[0]] { // the setting's name says which vendor
				f.Provider = f.cands[0]
			} else if !contains(fileSet[f.File], f.Provider) {
				f.Provider = ""
			}
		case "flag", "prompt-field":
			f.Provider = firstLLM(f.File)
		}
		// An AI SDK / LiteLLM call whose vendor is unknown is still an AI call
		// site: keep it so its tool and data flags feed the questionnaire.
		app := appLevel[f.Kind] || (f.Kind == "call" && f.cands == nil)
		if f.Provider == "" && !app {
			continue
		}
		if f.aiOnly && f.Provider != "" && !aiFiles[f.File] {
			continue // catch-all unlisted host outside AI-related code
		}
		if f.Provider == "" && f.Dev && !repoLevel[f.Kind] {
			continue // app-level facts from eval / example / CI code are not the product
		}
		if f.Provider == "" && (f.aiOnly || f.Kind == "prompt-logging" || f.Kind == "call") && !aiFiles[f.File] {
			continue // only AI-related files
		}
		out = append(out, f)
	}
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
			if p.File == f.File && p.Line == f.Line && p.Provider == f.Provider && p.Kind == f.Kind && p.Match == f.Match {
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
		return f.liteRoute || f.lcRoute || f.pydRoute || f.msRoute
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
	devFile := map[string]bool{}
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
		}
		if f.Kind == "model" {
			p.Models = addU(p.Models, f.Match)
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
		if contains(p.Flags, "endpoint-override") {
			p.Note = strings.TrimSpace(p.Note + " Endpoint may be overridden by config: a base-URL setting can send these calls elsewhere; check where it points in each environment.")
		}
		if len(p.Purposes) == 0 {
			p.Purposes = []string{defaultPurpose(p)}
		}
		for _, s := range []*[]string{&p.Purposes, &p.Models, &p.Regions, &p.Endpoints, &p.DataCategories, &p.Flags, &p.Files} {
			if *s == nil {
				*s = []string{}
			}
			sort.Strings(*s)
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
	case "host":
		return "host strings (not a request)"
	}
	return f.Kind + " findings"
}

// servicePurpose: AI services that are not chat LLMs.
var servicePurpose = map[string]string{"llamacloud": "document parsing / extraction / indexing", "elevenlabs": "text-to-speech / speech AI",
	"azure-docintel": "document parsing / OCR", "azure-vision": "image analysis",
	"e2b": "code sandbox for AI agents (receives the code and files it runs)", "daytona": "code sandbox for AI agents (receives the code and files it runs)", "maritime": "agent hosting (receives the agent's requests and data)", "cursor": "coding agent (receives the task prompt and repository access)",
	"mathpix": "PDF and image OCR (receives the documents)"}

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

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func remove(s []string, v string) []string {
	var out []string
	for _, x := range s {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func addU(s []string, v string) []string {
	if contains(s, v) {
		return s
	}
	return append(s, v)
}
