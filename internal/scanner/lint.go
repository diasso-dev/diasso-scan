package scanner

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// WriteLint writes the lines of product code that call a model which has ended or ends within days, and returns how
// many there are. Text is one "file:line: model-end-date message" each, for linters that run other tools.
func WriteLint(w io.Writer, inv *Inventory, dir string, days int, sarif bool) (int, error) {
	last := now().UTC().AddDate(0, 0, days).Format(time.DateOnly)
	due := []sarifResult{} // never null in the JSON
	for _, r := range sarifResults(inv, dir) {
		if r.Level != "note" && r.date <= last {
			due = append(due, r)
		}
	}
	if sarif {
		return len(due), writeSARIF(w, inv, due)
	}
	for _, r := range due {
		at := r.Locations[0].Physical
		if _, err := fmt.Fprintf(w, "%s:%d: %s %s\n", r.file, at.Region.Start, sarifRule, strings.ReplaceAll(r.Message.Text, "\n", " ")); err != nil {
			return 0, err
		}
	}
	return len(due), nil
}
