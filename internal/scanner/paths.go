package scanner

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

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

// isTestFile: test sources, Storybook stories and price / cost tables in data files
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
	if cTestRe.MatchString(low) {
		return true
	}
	// Rust: tests.rs / foo_tests.rs / test_cases_09.rs hold #[cfg(test)] modules
	// (cloud run 9 Z2); test_data.py and
	// _test_data.py build fake responses (report-50 hand check).
	return testNameRe.MatchString(low) || catalogRe.MatchString(low) || strings.HasPrefix(low, "test_") && (strings.HasSuffix(low, ".py") || strings.HasSuffix(low, ".rs")) || low == "conftest.py" ||
		low == "tests.rs" || low == "test.rs" || testDataRe.MatchString(low)
}

// classTestRe: JUnit, Kotest, xUnit, PHPUnit and XCTest classes are named
// FooTest / FooTests, and screenshot / UI-test data FooFixture(s) (openclaw's
// ModelSignInFixture.swift). Case matters: Latest.java and Contest.php are
// product code.
var classTestRe = regexp.MustCompile(`(?:Tests?|Fixtures?)(?:\+\w+)?\.(?:java|kt|cs|php|swift)$`)

// cTestRe: C and C++ tests: client_test.cc, test-chat.cpp, test_client.c.
var cTestRe = regexp.MustCompile(`(?:^(?:unit)?tests?[_-].*|[_-](?:unit)?tests?)\.(?:c|cc|cpp|cxx|h|hh|hpp)$`)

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
// foo.stories.tsx; model-prices.json, llm_costs.yaml. A price table in code is
// read (priceFile).
var testNameRe = regexp.MustCompile(`\.(?:\w*test|spec|\w*e2e|stories|story|fixtures?|golden)\.[a-z]+$|(?:^|[^a-z])(?:model|token|llm)?[_.-]?(?:prices?|pricing|costs?)(?:[_.-]\w+)?\.(?:json|ya?ml|csv)$`)

// devConfigRe: test runner and CI config files, and Django development /
// test settings (Zulip's dev_settings.py, bench run 9 X12). local_settings.py
// is often the production override, so it is not here.
// catalogRe: model price lists and model catalogs (defaultPrices.json,
// model-catalog.json): a table of every model a vendor sells, used to show
// costs, not what the product calls (QA F3).
var catalogRe = regexp.MustCompile(`prices?\.(?:json|ya?ml|csv)$|(?:model|llm)s?[_.-]?catalog[\w.-]*\.(?:json|ya?ml|[cm]?[jt]s|py|go)$`)

// sampleSeedRe: sample payloads and seed scripts (samples.ts, seed-ai-spans.mts):
// made-up data, not the product's own calls (QA F1, F3).
var sampleSeedRe = regexp.MustCompile(`^(?:samples?|seed(?:s|er|ers|ing)?)(?:[._-]|$)`)

// devDirRe: ai_evals, llm-evals, evaluation, integration_tests, community-nodes.
// catalogDirRe: a parent that makes a "community" folder an integration catalog.
var (
	devDirRe     = regexp.MustCompile(`(?:^|[_-])evals?(?:$|[_-])|^evaluations?$|[_-]tests$|^integration[_-]?tests?$|^community[_-]?(?:pieces|nodes|integrations|plugins|connectors|extensions|tools)$`)
	catalogDirRe = regexp.MustCompile(`^(?:pieces|nodes|integrations|plugins|connectors|extensions|tools|providers)$`)
)

// webRootRe, webScriptRe: a folder a web server hands out, and a file a browser runs.
var (
	webRootRe   = regexp.MustCompile(`^(?:public|static|www|wwwroot)$`)
	webScriptRe = regexp.MustCompile(`\.(?:[cm]?js|jsx|tsx?)$`)
)

var devConfigRe = regexp.MustCompile(`^(?:pytest\.ini|tox\.ini|noxfile\.py|\.coveragerc|\.gitlab-ci\.ya?ml|\.travis\.ya?ml|azure-pipelines\.ya?ml|bitbucket-pipelines\.ya?ml|cloudbuild\.ya?ml|\.pre-commit-config\.ya?ml|(?:docker-)?compose[._-](?:test|ci|e2e)\w*\.ya?ml|jest\.config\.\w+|vitest\.config\.\w+|playwright\.config\.\w+|(?:dev|development|test)_settings\.py|settings_(?:dev|development|test)\.py)$`)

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
	case base == "dev.exs" && elixirConfigRe.MatchString(strings.ToLower(rel)):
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
	dirs, asWritten := strings.Split(dir, "/"), strings.Split(path.Dir(rel), "/")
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
		// public/scripts/openai.js: the browser loads it (SillyTavern), so it is the product.
		if d == "scripts" && i > 0 && webRootRe.MatchString(dirs[i-1]) && webScriptRe.MatchString(strings.ToLower(path.Base(rel))) {
			continue
		}
		if csFile(rel) && asWritten[i] == "Scripts" { // Unity: the product's own code
			continue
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
	case elixirConfigRe.MatchString(strings.ToLower(rel)): // settings; the code in .ex files is not read (otherLang)
		return "config"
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
	case ".java", ".kt", ".kts", ".cs", ".php", ".swift", ".clj", ".cljs", ".cljc",
		".c", ".h", ".cpp", ".cc", ".cxx", ".hpp", ".hh", ".ino":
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
	case ".yaml", ".yml", ".toml", ".json", ".ini", ".cfg", ".conf", ".hocon", ".properties", ".tf", ".tfvars", ".hcl", ".prisma":
		return "config"
	}
	return ""
}

// elixirConfigRe: Elixir's settings, config/runtime.exs, not config/test.exs.
var elixirConfigRe = regexp.MustCompile(`(?:^|/)config/(?:config|dev|prod|releases|runtime)\.exs$`)

// otherLang: source languages the scanner does not analyse. They are counted
// so the reports can say the result is incomplete.
var otherLang = map[string]string{".scala": "Scala", ".ex": "Elixir", ".exs": "Elixir", ".dart": "Dart"}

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
