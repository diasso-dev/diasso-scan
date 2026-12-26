package scanner

import (
	"encoding/json"
	"os"
	"testing"
)

// TestDumpIndex writes the package -> provider tables to the file named in
// DIASSO_DUMP_INDEX, for lab/misshunt.py: an independent grep for vendor
// imports that is diffed against the scanner's own findings.
func TestDumpIndex(t *testing.T) {
	path := os.Getenv("DIASSO_DUMP_INDEX")
	if path == "" {
		t.Skip("set DIASSO_DUMP_INDEX=<file> to dump")
	}
	b, err := json.Marshal(map[string]map[string]string{"py": pyIndex, "npm": npmIndex, "go": goIndex})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}
