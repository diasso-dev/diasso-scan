package scanner

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// EndDate says what the vendors' pages give for one model id: one line per vendor that lists it, and the clouds' own
// days behind the last one.
func EndDate(model string) string {
	var lines, cloud, read []string
	for _, p := range slices.Sorted(maps.Keys(shutdownVendors)) {
		name := shutdownVendors[p].company
		if n := map[string]string{"azure-openai": "Microsoft Azure", "bedrock": "Amazon Bedrock", "google-vertex": "Google Vertex AI"}[p]; n != "" {
			name = n
		}
		read = append(read, name)
		for _, s := range shutdowns(p, []string{model}) {
			switch {
			case contains(clouds, p) && p != "bedrock": // Bedrock's ids are its own, so there's no other day to ask for
				cloud = append(cloud, s.Text)
			default:
				lines = append(lines, s.Text)
			}
		}
	}
	switch {
	case lines == nil && cloud == nil:
		return fmt.Sprintf("%s: no end date known. That doesn't mean the name is right or the model is new. Lists read up to %s: %s.",
			model, shutdownsRead, strings.Join(read, ", "))
	case lines == nil:
		lines = []string{strings.Join(append(cloud, "Only a cloud gives a day for this name. We know none for the maker's own API."), " ")}
	default:
		lines[len(lines)-1] = strings.Join(append(lines[len(lines)-1:], cloud...), " ")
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
