package scanner

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
)

// SARIFName is the file --sarif writes.
const SARIFName = "ai-models.sarif"

const sarifRule = "model-end-date"

// SARIF 2.1.0, only the fields GitHub code scanning reads.
type (
	sarifText struct {
		Text string `json:"text"`
	}
	sarifResult struct {
		RuleID    string     `json:"ruleId"`
		Level     string     `json:"level"`
		Message   sarifText  `json:"message"`
		Locations []sarifLoc `json:"locations"`
		date      string     // the model's last day
		file      string     // as written, the location has it as a URI
	}
	sarifLoc struct {
		Physical struct {
			Artifact struct {
				URI string `json:"uri"`
			} `json:"artifactLocation"`
			Region struct {
				Start int `json:"startLine"`
			} `json:"region"`
		} `json:"physicalLocation"`
	}
)

// WriteSARIF writes one result for each line that calls a model with an end date. dir is the scanned folder's path
// from the repository root ("" when it is the root), because GitHub wants paths from there.
func WriteSARIF(w io.Writer, inv *Inventory, dir string) error {
	return writeSARIF(w, inv, sarifResults(inv, dir))
}

func sarifResults(inv *Inventory, dir string) []sarifResult {
	today := now().UTC().Format(time.DateOnly)
	results, seen := []sarifResult{}, map[string]bool{}
	calls := map[string]bool{} // outside the product, a name counts only in a file that calls the vendor (summary.go)
	for _, f := range inv.Findings {
		if f.Kind == "vendor-call" || f.Kind == "call" || f.Kind == "endpoint" {
			calls[f.Provider+" "+f.File] = true
		}
	}
	for _, p := range inv.Providers {
		for _, s := range p.Shutdowns {
			level := "warning"
			switch {
			case s.Dev || s.Rerouted:
				level = "note"
			case s.Date <= today:
				level = "error"
			}
			for _, f := range inv.Findings {
				if f.Provider != p.ID || f.Dev != s.Dev || !s.at(f) || s.Dev && !calls[p.ID+" "+f.File] {
					continue
				}
				r := sarifResult{RuleID: sarifRule, Level: level, Message: sarifText{s.Text}, Locations: make([]sarifLoc, 1), date: s.Date, file: path.Join(dir, f.File)}
				if m := f.calledModel(); m != "" {
					r.Message.Text = m + ": " + s.Text
				}
				at := &r.Locations[0].Physical
				at.Artifact.URI = (&url.URL{Path: r.file}).String()
				at.Region.Start = max(f.Line, 1)
				key := fmt.Sprint(at.Artifact.URI, ":", at.Region.Start, " ", r.Message.Text)
				if !seen[key] {
					seen[key] = true
					results = append(results, r)
				}
			}
		}
	}
	return results
}

func writeSARIF(w io.Writer, inv *Inventory, results []sarifResult) error {
	driver := map[string]any{
		"name":           "Diasso Scan",
		"informationUri": "https://github.com/diasso-dev/diasso-scan",
		"rules": []any{map[string]any{
			"id":               sarifRule,
			"name":             "ModelEndDate",
			"shortDescription": sarifText{"AI model with an end date"},
			"fullDescription":  sarifText{"The vendor of this model stops it on the date in the message, or already did. Calls to it fail after that."},
			"help":             sarifText{"Change the model name to the one the vendor names as the replacement, and try it before you switch. Some settings may not work with the new model. If the message says that it needs new code, the name alone is not enough."},
			"helpUri":          "https://diasso.dev/model-shutdown-dates/",
		}},
	}
	if inv.ToolVersion != "" {
		driver["version"] = inv.ToolVersion
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"version": "2.1.0",
		"runs":    []any{map[string]any{"tool": map[string]any{"driver": driver}, "results": results}},
	})
}

// at says whether f is a line this end date is about. Three end dates are for an API and not for a model name.
func (s Shutdown) at(f Finding) bool {
	switch s.Source {
	case translationsSrc:
		return f.toEnglish
	case voiceAgentSrc:
		return f.Kind == "endpoint" && strings.Contains(f.Match, "agents.")
	case ghRetiredSrc:
		return f.Kind == "vendor-call" || f.Kind == "call" || f.Kind == "endpoint"
	}
	m := f.calledModel()
	return m != "" && !f.compared && slices.Contains(s.Models, m)
}

// Compared: the line only checks for this model name and sends nothing.
func (f Finding) Compared() bool { return f.compared }

// calledModel is the model id this line names.
func (f Finding) calledModel() string {
	switch f.Kind {
	case "model":
		return f.Match
	case "call":
		return f.Model
	}
	return ""
}
