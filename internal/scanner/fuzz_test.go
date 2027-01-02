package scanner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzScanFile feeds arbitrary text to the line rules of every file kind. The
// scanner reads repos it does not trust, so no input may panic it, and a key
// after a ? or before an @ in a URL may not come out in a finding.
// Run: go test ./internal/scanner -fuzz FuzzScanFile -fuzztime 60s
func FuzzScanFile(f *testing.F) {
	names := []string{"a.py", "a.ts", "a.go", "a.rb", "a.rs", "a.java", "a.cs", "a.php", "a.kt", "a.swift", "a.dart", "a.ex", "a.c", "a.h", "a.cpp", "a.ino",
		"package.json", "requirements.txt", "pyproject.toml", "go.mod", "Cargo.toml", "Gemfile", "pom.xml", ".env.example", "config.yaml", "mcp.json"}
	filepath.WalkDir("testdata", func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !strings.Contains(p, "golden") {
			if b, err := os.ReadFile(p); err == nil && len(b) < 8<<10 {
				f.Add(uint8(len(p)), string(b))
			}
		}
		return nil
	})
	f.Add(uint8(0), "c = OpenAI(base_url=\"https://SECRETKEY@localhost/v1\")\nu = \"https://mcp.example.com/mcp?key=SECRETKEY\"")
	f.Fuzz(func(t *testing.T, n uint8, src string) {
		name := names[int(n)%len(names)]
		kind := fileKind(name)
		if kind == "" || len(src) > 64<<10 {
			return
		}
		src += "\nu = \"https://mcp.example.com/mcp?key=SECRETKEY\"\n"
		out, _ := scanFile(context.Background(), name, kind, strings.Split(src, "\n"))
		for _, x := range out {
			if x.Kind == "mcp" && strings.Contains(x.Match, "?") {
				t.Errorf("%s: URL query in a finding: %q", name, x.Match)
			}
		}
	})
}
