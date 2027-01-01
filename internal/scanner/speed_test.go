package scanner

import (
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The scan of a big TypeScript repo (simstudioai/sim, agentes-chat) spent most
// of its time on regexes that could not match. The checks in front of them must
// never change an answer: each is compared here with the plain regex.

// speedLines: this package's own code, the README, and lines put together from
// the pieces the rules look for.
func speedLines(t *testing.T) []string {
	t.Helper()
	var out []string
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) < 20 {
		t.Fatal("no source files", err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.Split(string(b), "\n")...)
	}
	parts := []string{"import ", "import", "\t", " ", "\v", "\u00a0", "{", "}", "{ A as B", "A, ", "* as x", "from ", `"openai"`, "'@fal-ai/client'", "\"", "'", "`", `\`, "é", "\xff", "ſ",
		"const ", "let ", "var ", "sdk", " = ", "=", "await ", "yield* ", "import(", "require(", "loadPeer(", "requireOptional(", "Load(", ")", "(", "({ GoogleGenAI }", "this.", "this.fal", "type ",
		"def f(", "export ", "async ", "function ", "g(a, b)", "class X extends Y", "${host}", "https://", "api.openai.com", "/v1", "{region}", "%s", "gpt-4o", "claude-opus-4", "MiniMax-M2", "text-embedding-3-small",
		strings.Repeat("a", 159), strings.Repeat("é", 160), "x"}
	r := rand.New(rand.NewSource(112))
	for range 60000 {
		var b strings.Builder
		for range 1 + r.Intn(9) {
			b.WriteString(parts[r.Intn(len(parts))])
		}
		out = append(out, b.String())
	}
	return out
}

func TestSpeedChecksKeepEveryMatch(t *testing.T) {
	lines := speedLines(t)
	hit := map[string]int{}
	for _, l := range lines {
		if got, want := replaceLiterals(l, `""`), literalRe.ReplaceAllString(l, `""`); got != want {
			t.Fatalf("replaceLiterals(%q) = %q, want %q", l, got, want)
		}
		var at []int
		var lits []string
		for _, m := range literalRe.FindAllStringIndex(l, -1) {
			if lit := l[m[0]+1 : m[1]-1]; len(lit) >= 2 {
				lits, at = append(lits, lit), append(at, m[0])
			}
		}
		gl, ga := literalsAt(l)
		if strings.Join(gl, "\x00") != strings.Join(lits, "\x00") || len(ga) != len(at) || len(at) > 0 && !reflect.DeepEqual(ga, at) {
			t.Fatalf("literalsAt(%q) = %q %v, want %q %v", l, gl, ga, lits, at)
		}
		hit["literal"] += len(lits)
		for _, c := range []struct {
			name string
			may  bool
			re   []*regexp.Regexp
		}{
			{"import", startsWord(l, "import"), []*regexp.Regexp{jsImportSpec, jsOpenImportRe}},
			{"declared", startsWord(l, "const", "let", "var"), []*regexp.Regexp{jsOpenAssignRe, jsOpenDynRe, jsRequireSpec, jsDynSpec}},
			{"load", mayLoad(l), []*regexp.Regexp{jsRequireSpec, jsDynSpec, jsDynMemberSpec, jsLoadSpec}},
			{"function", strings.Contains(l, "def") || strings.Contains(l, "function"), []*regexp.Regexp{fnDefRe}},
		} {
			for _, re := range c.re {
				if re.MatchString(l) {
					hit[c.name]++
					if !c.may {
						t.Fatalf("%s skips %q, %s matches it", c.name, l, re)
					}
				}
			}
		}
		for i, fm := range families {
			if fm.re.MatchString(l) {
				hit["family"]++
				if !familyHints[i].may(l, foldLine(l)) {
					t.Fatalf("family %s skips %q", fm.name, l)
				}
			}
		}
	}
	for _, k := range []string{"literal", "import", "declared", "load", "function", "family"} {
		if hit[k] == 0 {
			t.Errorf("no sample line reaches %s", k)
		}
	}
}

// One pass over the file gives the same rules as asking each rule in turn.
func TestFileRulesSameAsHints(t *testing.T) {
	lines := speedLines(t)
	n := 0
	for i := 0; i < len(lines); i += 40 {
		text := strings.Join(lines[i:min(len(lines), i+40)], "\n")
		low := foldLine(text)
		got := rulesIn(text, low)
		for k, h := range ruleHints() {
			if got[k] != (!h.ok || h.any(text, low)) {
				t.Fatalf("rule %d: %v, want %v in %q", k, got[k], !got[k], text)
			}
			if got[k] && h.ok {
				n++
			}
		}
	}
	if n < 1000 {
		t.Errorf("only %d hits, the sample is too thin", n)
	}
}

// No rule may skip a line it matches: every hinted rule, on lines of real code
// and on lines written to match.
func TestHintsKeepEveryMatch(t *testing.T) {
	lines := append(speedLines(t), []string{`import { Server } from "@modelcontextprotocol/sdk"`, `{"type": "MCP"}`, `"type": "mcp"`, `from mcp.server import FastMCP`, `import mcp`, `github.com/mark3labs/mcp-go`,
		`organization_llm_api_keys`, `ORG_LLM_CONNECTIONS`, `userLlmApiKeyſ`, `ai_provider_credentials`, `@tool`, `llm.bind_tools(x)`, `tools: [`, `enable_ai_features`, `AI_GATEWAY_ENABLED`, `aiGatewayEnabled`, `if (!env.OPENAI_API_KEY) return`,
		`{"role": "system"}`, `requires_approval`, `REDACT_PII(x)`,
		`use WordPress\AiClient\AiClient;`, `wp_ai_client_prompt( $x )`, `->using_model_preference( 'a' )`, `use Anthropic\Client;`, `use GeminiAPI\Client;`, `$c = new Orhanerday\OpenAi`, `\Gemini::client($k)`,
		`data class Conf(val a: String)`, `class  A (`, `- litellm_params: {model: gpt-4o}`, `"litellm_params": { "model": "x" }`, `import com.google.genai.Client;`, `import static com.cohere.api.Cohere.x`, `	sdk "github.com/openai/openai-go"`, `import "x.y/z"`}...)
	type rule struct {
		re *regexp.Regexp
		h  litHint
	}
	var rules []rule
	for _, v := range vendorCalls {
		rules = append(rules, rule{v.re, v.hint})
	}
	for i, a := range appSignals {
		rules = append(rules, rule{a.re, appSignalHints[i]})
	}
	for _, g := range genericCalls {
		rules = append(rules, rule{g.re, g.hint})
	}
	for _, r := range []lineRe{pyImportRe, jsImportRe, jsClassRe, cloudSwitchRe, urlRe, tmplHostRe, promptAssignRe, regionRe, zdrRe, traceAttrRe, promptLogRe, consumerRe, sdkBaseRe, keyRe, goImportRe, liteImportRe, wpClientRe, phpSDKHintRe, ktClassRe, liteFlowRe, jvmImportRe, goImportSpec} {
		rules = append(rules, rule{r.Regexp, r.hint})
	}
	n := 0
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if i%8 != 0 && i < len(lines)-40 { // all of them take half a minute (round 112 ran 49,000)
			continue
		}
		low := foldLine(l)
		for _, r := range rules {
			if !r.h.may(l, low) && r.re.MatchString(l) {
				t.Fatalf("the hint of %.80s skips %q", r.re, l)
			}
		}
		n++
	}
	t.Log(n, "lines,", len(rules), "rules")
}

// envRe: every env name of the rules as one regex, what the scan used before.
var envRe = sync.OnceValue(func() *regexp.Regexp {
	var names []string
	for e := range envIndex {
		names = append(names, regexp.QuoteMeta(e))
	}
	return regexp.MustCompile(`\b(` + strings.Join(names, "|") + `)\b`)
})

// envNamesIn finds what that regex finds.
func TestEnvNamesSameAsRegex(t *testing.T) {
	var names []string
	for e := range envIndex {
		names = append(names, e)
	}
	slices.Sort(names)
	parts := append([]string{"_", " ", "é", "$", "=", "'", "-", "x", "9", "ſ", "\xff", "KEY", "getenv(", ".", "{"}, names...)
	var lines []string
	for i, l := range speedLines(t) {
		if i%16 == 0 { // the old regex is slow, that's why it went
			lines = append(lines, l)
		}
	}
	r := rand.New(rand.NewSource(205))
	for range 6000 {
		var b strings.Builder
		for range 1 + r.Intn(6) {
			if r.Intn(2) == 0 {
				b.WriteString(parts[r.Intn(15)])
			} else {
				b.WriteString(parts[r.Intn(len(parts))])
			}
		}
		lines = append(lines, b.String())
	}
	n := 0
	for _, l := range lines {
		got, want := envNamesIn(l), envRe().FindAllString(l, -1)
		if !slices.Equal(got, want) {
			t.Fatalf("envNamesIn(%q) = %q, want %q", l, got, want)
		}
		n += len(got)
	}
	if n < 2000 {
		t.Errorf("only %d names, the sample is too thin", n)
	}
}

// hostRulesIn may only leave out a host rule that cannot match.
func TestHostRulesSameAsHints(t *testing.T) {
	var hosts []string
	for _, l := range speedLines(t) {
		if lits, _ := literalsAt(l); len(lits) > 0 {
			hosts = append(hosts, lits...)
		}
	}
	for _, h := range hostRules { // a host made from each rule's own literals
		for _, l := range h.re.hint.lits {
			hosts = append(hosts, l, "api."+l, "eu."+l, l+".com", strings.ToUpper(l))
		}
	}
	slices.Sort(hosts)
	hosts = slices.Compact(hosts)
	n := 0
	for _, h := range hosts {
		low := foldLine(h)
		hit := hostRulesIn(h, low)
		for i, r := range hostRules {
			if r.re.MatchString(h) {
				n++
				if !hit[i] {
					t.Fatalf("host rule %s is left out for %q", r.re, h)
				}
			}
		}
	}
	if n < 100 {
		t.Errorf("only %d hosts match, the sample is too thin", n)
	}
}
