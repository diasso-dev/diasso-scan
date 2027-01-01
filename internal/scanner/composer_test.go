package scanner

import (
	"strings"
	"testing"
)

func TestComposerMentions(t *testing.T) {
	for pkg, id := range map[string]string{
		"openai-php/client": "openai", "openai-php/laravel": "openai",
		"laravel/ai":       "laravel-ai",
		"anthropic-ai/sdk": "anthropic", "google-gemini-php/client": "google-gemini", "orhanerday/open-ai": "openai",
	} {
		t.Run(pkg, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{"composer.json": `{
  "require": {
    "php": ">=8.1",
    "` + pkg + `": "^0.9"
  }
}
`})
			wantTiers(t, inv, map[string]string{id: TierMentioned})
		})
	}
}

// A finding cites the line the package is declared on, so the report points at
// the dependency and not at the top of the file.
func TestComposerLineAndProvider(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"composer.json": `{
  "require": {
    "php": ">=8.1",
    "openai-php/client": "^0.9"
  }
}
`})
	var got *Finding
	for i, f := range inv.Findings {
		if f.Kind == "dependency" && f.File == "composer.json" {
			got = &inv.Findings[i]
		}
	}
	if got == nil {
		t.Fatal("no dependency finding for composer.json")
	}
	if got.Line != 4 || got.Provider != "openai" || got.Match != "openai-php/client" {
		t.Errorf("finding = line %d %q %q, want line 4 openai openai-php/client", got.Line, got.Provider, got.Match)
	}
}

// Only require is read: require-dev holds tooling the app does not ship, and a
// lock file lists transitive packages, so neither counts. A lock file is
// already skipped as a lock; the fixture is here to keep it that way.
func TestComposerReadsOnlyRequire(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"composer.json": `{
  "require": {"php": ">=8.1"},
  "require-dev": {"openai-php/client": "^0.9"}
}
`,
		"composer.lock": `{"packages": [{"name": "openai-php/laravel"}]}`,
	})
	if len(inv.Providers) != 0 {
		t.Errorf("unexpected providers: %v", inv.Providers)
	}
}

// Two packages on one line both count, and CRLF checkouts read the same.
func TestComposerSeveralOnOneLineCRLF(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"composer.json": "{\r\n  \"require\": {\"openai-php/client\": \"^0.9\", \"openai-php/laravel\": \"^0.9\"}\r\n}\r\n",
	})
	wantTiers(t, inv, map[string]string{"openai": TierMentioned})
	if n := len(inv.Findings); n < 2 {
		t.Errorf("findings = %d, want both packages", n)
	}
}

// A package name in prose or in a script is not a declaration. The last two
// cases are the ones that matter once the reader stops anchoring on a line: a
// JSON object written inside a string is text, and a "key": "value" there must
// not be read as a dependency.
func TestComposerIgnoresTextOutsideRequire(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"composer.json": `{
  "description": "openai-php/client bindings for acme, see {\"require\": {\"openai-php/client\": \"^0.9\"}}",
  "scripts": {
    "post-install-cmd": "openai-php/client install",
    "check": "echo '{\"require\": {\"openai-php/laravel\": \"^0.9\"}}'"
  },
  "require": {"php": ">=8.1"}
}
`})
	if len(inv.Providers) != 0 {
		t.Errorf("providers from prose or scripts: %v", inv.Providers)
	}
}

// A require object nested under another key is not the manifest's require, and
// neither is one written inside a string.
func TestComposerIgnoresNestedRequire(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"composer.json": `{
  "extra": {"require": {"openai-php/client": "^0.9"}},
  "require": {"php": ">=8.1"}
}
`})
	if len(inv.Providers) != 0 {
		t.Errorf("providers from a nested require: %v", inv.Providers)
	}
	inv, _ = scanTree(t, map[string]string{"composer.json": `{
  "extra": {"note": "{\"require\": {\"openai-php/client\": \"^0.9\"}}"},
  "require": {"php": ">=8.1"}
}
`})
	if len(inv.Providers) != 0 {
		t.Errorf("providers from a require written inside a string: %v", inv.Providers)
	}
}

// laravel/ai is a facade over several vendors: composer.json names the SDK and
// not the vendor, so the row is a library, never a subprocessor. The vendors
// come from config/ai.php, which this reader does not open.
func TestComposerLaravelAIStaysALibrary(t *testing.T) {
	inv, all := scanTree(t, map[string]string{"composer.json": `{
  "require": {
    "php": ">=8.1",
    "laravel/framework": "^11.0",
    "laravel/ai": "^1.0"
  }
}
`})
	p := providerOf(inv, "laravel-ai")
	if p == nil || p.Kind != "framework" || p.Tier != TierMentioned || p.Subprocessor {
		t.Fatalf("laravel-ai = %+v, want a mentioned framework library", p)
	}
	if !strings.Contains(all, "- Laravel AI SDK (`composer.json`)") {
		t.Errorf("libraries section does not list the SDK:\n%s", all)
	}
	if strings.Contains(all, "| Laravel AI SDK |") {
		t.Error("Laravel AI SDK is in the subprocessor table")
	}
}
