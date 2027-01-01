package scanner

import (
	"strings"
	"testing"
	"time"
)

func TestEndDateAndEnding(t *testing.T) {
	old := now
	defer func() { now = old }()
	now = func() time.Time { return time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC) }
	for id, want := range map[string]string{"gpt-4o": "2027-01-14", "openai/gpt-4o": "2027-01-14", "gpt-6-luna": "no end date known", "nonsense": "no end date known"} {
		if got := EndDate(id); !strings.Contains(got, want) {
			t.Errorf("%s: %s", id, got)
		}
	}
	inv := &Inventory{Providers: []Provider{
		{Tier: TierCalled, Shutdowns: append(shutdowns("openai", []string{"gpt-4o", "gpt-5.4-nano"}), Shutdown{Date: "2026-01-01", Text: "dev", Dev: true}, Shutdown{Date: "2026-01-01", Text: "rerouted", Rerouted: true})},
		{Tier: TierMentioned, Shutdowns: shutdowns("openai", []string{"gpt-4.1"})},
	}}
	for days, want := range map[int]int{0: 0, 11: 0, 12: 1, 200: 2} { // January 14 and April 1
		if got := Ending(inv, days); len(got) != want {
			t.Errorf("%d days: %q", days, got)
		}
	}
}
