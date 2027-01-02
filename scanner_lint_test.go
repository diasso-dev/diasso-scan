package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLint(t *testing.T) {
	dir := t.TempDir()
	lintFile(t, dir, "src/app.py", "from openai import OpenAI\n\nclient = OpenAI()\n\ndef ask(q):\n    return client.chat.completions.create(model=\"gpt-3.5-turbo\", messages=q)\n")
	lintFile(t, dir, "tests/test_app.py", "from openai import OpenAI\n\nOpenAI().chat.completions.create(model=\"gpt-4\", messages=[])\n")
	run := func(args ...string) (string, error) {
		var b bytes.Buffer
		err := runScanner(append([]string{"lint", dir}, args...), &b)
		return b.String(), err
	}
	out, err := run()
	if !errors.Is(err, errLint) || !strings.HasPrefix(out, "src/app.py:6: model-end-date gpt-3.5-turbo: OpenAI stopped serving") || strings.Count(out, "\n") != 1 {
		t.Errorf("text: %v\n%s", err, out)
	}
	out, err = run("--format", "sarif")
	var doc struct {
		Runs []struct{ Results []struct{ Level string } }
	}
	if e := json.Unmarshal([]byte(out), &doc); e != nil || !errors.Is(err, errLint) || len(doc.Runs) != 1 || len(doc.Runs[0].Results) != 1 {
		t.Errorf("sarif: %v %v\n%s", e, err, out)
	}
	if out, err = run("--ignore", "src"); err != nil || out != "" {
		t.Errorf("ignored folder: %v %q", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "diasso-scan")); err == nil {
		t.Error("lint wrote a report folder")
	}
	for _, bad := range [][]string{{"--days", "-1"}, {"--format", "xml"}, {"second"}} {
		if _, err := run(bad...); err == nil || errors.Is(err, errLint) {
			t.Errorf("%v: %v", bad, err)
		}
	}
}

// A model with a later date counts once it is inside --days.
func TestLintDays(t *testing.T) {
	dir := t.TempDir()
	lintFile(t, dir, "app.py", "import voyageai\n\nvo = voyageai.Client()\nvo.embed(texts, model=\"voyage-code-3\")\n") // ends 2028-02-13
	var b bytes.Buffer
	if err := runScanner([]string{"lint", dir, "--days", "36500"}, &b); !errors.Is(err, errLint) {
		t.Errorf("100 years: %v %s", err, b.String())
	}
}

func lintFile(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
