package scanner

import (
	"fmt"
	"strings"
	"testing"
)

// Round 169, akasecurity/ai-tc: a security tool keeps a table of services it
// recognises in other people's traffic. It has the address of each one and
// sends nothing to any of them. We said it calls five AI vendors.
func TestServicesToRecogniseAreNotCalls(t *testing.T) {
	entry := func(id, host, base, extra string) string {
		return fmt.Sprintf("  {\n    id: '%s',\n%s    apiBase: '%s',\n    sdks: {\n      npm: ['%s'],\n    },\n  },\n", id, strings.ReplaceAll(extra, "HOST", host), base, id)
	}
	const suffix = "    hostSuffixes: ['HOST'],\n"
	table := func(extra string, rows ...[3]string) map[string]string {
		var b strings.Builder
		b.WriteString("export const REGISTRY: readonly Entry[] = [\n")
		for _, r := range rows {
			b.WriteString(entry(r[0], r[1], r[2], extra))
		}
		b.WriteString("];\n")
		return map[string]string{"src/egress/registry.ts": b.String()}
	}
	ai := [][3]string{
		{"openai", "openai.com", "https://api.openai.com"},
		{"anthropic", "anthropic.com", "https://api.anthropic.com"},
	}
	services := [][3]string{
		{"stripe", "stripe.com", "https://api.stripe.com"},
		{"datadog", "datadoghq.com", "https://api.datadoghq.com"},
		{"newrelic", "newrelic.com", "https://api.newrelic.com"},
		{"cloudflare", "cloudflare.com", "https://api.cloudflare.com"},
		{"twilio", "twilio.com", "https://api.twilio.com"},
	}
	all := append(append([][3]string{}, services...), ai...)

	inv, _ := scanTree(t, table(suffix, all...))
	for _, v := range []string{"openai", "anthropic"} {
		if got := tierOf(inv, v); got != TierMentioned {
			t.Errorf("table to recognise services: %s tier = %q, want %q", v, got, TierMentioned)
		}
	}
	for _, f := range inv.Findings {
		if f.Kind == "outbound-host" || f.Kind == "endpoint" {
			t.Errorf("table to recognise services: %s %s at line %d counts as sent to", f.Kind, f.Match, f.Line)
		}
	}

	checkSent(t, []sentCase{
		// A model picker matches hosts too (BeefTV), and does call its vendors.
		{"only AI vendors in the table", table(suffix, ai...), "openai", TierCalled, ""},
		// An integration platform has every address too, and calls them.
		{"no host patterns", table("", all...), "openai", TierCalled, ""},
	})
}
