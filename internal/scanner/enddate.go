package scanner

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// EndDate says what the vendors' pages give for one model id, one line per vendor that lists it.
func EndDate(model string) string {
	var lines, read []string
	for _, p := range slices.Sorted(maps.Keys(shutdownVendors)) {
		read = append(read, shutdownVendors[p].company)
		for _, s := range shutdowns(p, []string{model}) {
			lines = append(lines, s.Text)
		}
	}
	if lines == nil {
		return fmt.Sprintf("%s: no end date known. That doesn't mean the name is right or the model is new. Lists read up to %s: %s. Azure OpenAI, Amazon Bedrock and Vertex AI set their own dates, which are not in here.",
			model, shutdownsRead, strings.Join(read, ", "))
	}
	return model + ": " + strings.Join(lines, "\n"+model+": ")
}

// Ending lists the models product code calls that stop within days from now, or already did. Left out: an old name the
// vendor still answers with a newer model, and calls with the customer's own key.
func Ending(inv *Inventory, days int) []string {
	last := now().UTC().AddDate(0, 0, days).Format(time.DateOnly)
	var out []string
	for _, p := range inv.Providers {
		for _, s := range p.Shutdowns {
			if p.Tier == TierCalled && !s.Dev && !s.Rerouted && s.Date <= last {
				out = append(out, s.Text)
			}
		}
	}
	return out
}
