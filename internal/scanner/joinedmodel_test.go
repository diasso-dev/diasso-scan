package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A default written as provider + "/gpt-4o" is a model; a path that only looks like one is not.
func TestJoinedModelName(t *testing.T) {
	head := "import com.openai.client.OpenAIClient;\nclass A {\n"
	for name, c := range map[string]struct{ src, want string }{
		"A.java": {head + "String m(String p) { return p + \"/gpt-4o\"; }\n}\n", "gpt-4o"},
		"B.java": {head + "String m() { return get(\"/gpt-4o\"); }\n}\n", ""},
		"C.java": {head + "String m(String p) { return p + \"/models\"; }\n}\n", ""},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(c.src), 0o600); err != nil {
			t.Fatal(err)
		}
		inv, err := Scan(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, p := range inv.Providers {
			got += strings.Join(p.Models, ",")
		}
		if got != c.want {
			t.Errorf("%s: models %q, want %q", name, got, c.want)
		}
	}
}
