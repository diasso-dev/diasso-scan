package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestScannerCLI: writes the three reports, then --diff against a previous
// inventory that lacked a provider trips --fail-on-added.
func TestScannerCLI(t *testing.T) {
	fx := filepath.Join("internal", "scanner", "testdata", "python-app")
	out := t.TempDir()
	var stdout bytes.Buffer
	if err := runScanner([]string{fx, "--out", out, "--commit", "abc123"}, &stdout); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"ai-subprocessors.json", "AI-SUBPROCESSORS.md", "ai-questionnaire-draft.md"} {
		if _, err := os.Stat(filepath.Join(out, n)); err != nil {
			t.Fatal(err)
		}
	}
	// Previous inventory without Pinecone.
	raw, _ := os.ReadFile(filepath.Join(out, "ai-subprocessors.json"))
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	var kept []any
	for _, p := range m["providers"].([]any) {
		if p.(map[string]any)["id"] != "pinecone" {
			kept = append(kept, p)
		}
	}
	m["providers"] = kept
	prev := filepath.Join(t.TempDir(), "prev.json")
	b, _ := json.Marshal(m)
	os.WriteFile(prev, b, 0o644)

	err := runScanner([]string{"--out", out, "--diff", prev, "--fail-on-added", fx}, &stdout)
	if !errors.Is(err, errNewSubprocessor) {
		t.Fatalf("want errNewSubprocessor, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "ai-subprocessors-changes.md")); err != nil {
		t.Fatal(err)
	}
	// Same inventory: no change, no error.
	if err := runScanner([]string{"--out", t.TempDir(), "--diff", filepath.Join(out, "ai-subprocessors.json"), "--fail-on-added", fx}, &stdout); err != nil {
		t.Fatal(err)
	}
}

// TestScannerOutDirExcluded: a previous report directory inside the repo
// is never scanned, and a symlinked --out is refused.
func TestScannerOutDirExcluded(t *testing.T) {
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "app.py"), []byte("import openai\nopenai.OpenAI()\n"), 0o644)
	os.MkdirAll(filepath.Join(repo, "reports"), 0o755)
	os.WriteFile(filepath.Join(repo, "reports", "old.py"), []byte("import xai_sdk\n"), 0o644)
	var stdout bytes.Buffer
	if err := runScanner([]string{repo, "--out", filepath.Join(repo, "reports")}, &stdout); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stdout.Bytes(), []byte("xAI")) {
		t.Fatalf("output dir was scanned:\n%s", stdout.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("OpenAI")) {
		t.Fatalf("missing OpenAI:\n%s", stdout.String())
	}

	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(repo, "linked")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks need Developer Mode or admin on Windows: %v", err)
		}
		t.Fatal(err)
	}
	err := runScanner([]string{repo, "--out", filepath.Join(repo, "linked", "sub")}, &stdout)
	if err == nil {
		t.Fatal("wrote through a symlinked output path")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatal("files written outside the repo")
	}
}

// TestScannerV011: the v0.1.1 CLI fixes (--version, path errors,
// backslash --ignore, column width and plurals, progress lines).
func TestScannerV011(t *testing.T) {
	var stdout bytes.Buffer
	if err := runScanner([]string{"--version"}, &stdout); err != nil || !strings.HasPrefix(stdout.String(), "diasso-scan ") {
		t.Fatalf("--version: %v %q", err, stdout.String())
	}

	repo := t.TempDir()
	if err := runScanner([]string{filepath.Join(repo, "nope")}, &stdout); err == nil || !strings.Contains(err.Error(), "no such path") {
		t.Fatalf("missing path: %v", err)
	}
	os.WriteFile(filepath.Join(repo, "f.py"), []byte("x = 1\n"), 0o644)
	if err := runScanner([]string{filepath.Join(repo, "f.py")}, &stdout); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("file path: %v", err)
	}
	if err := runScanner([]string{repo, "--out", t.TempDir(), "--ignore", "["}, &stdout); err == nil {
		t.Fatal("bad --ignore pattern accepted")
	}

	// One long-named vendor under app/api: a Windows-style --ignore drops it.
	os.MkdirAll(filepath.Join(repo, "app", "api"), 0o755)
	os.WriteFile(filepath.Join(repo, "app", "api", "qwen.py"), []byte("import dashscope\ndashscope.Generation.call(model='qwen-max')\n"), 0o644)
	stdout.Reset()
	if err := runScanner([]string{repo, "--out", t.TempDir()}, &stdout); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "Your code calls 1 AI vendor.") || strings.Contains(stdout.String(), "customer's own key") {
		t.Fatalf("plurals:\n%s", stdout.String())
	}
	// With a short-named vendor too, the refs column stays aligned.
	os.WriteFile(filepath.Join(repo, "o.py"), []byte("import openai\nopenai.OpenAI().chat.completions.create(model='gpt-4o')\n"), 0o644)
	stdout.Reset()
	if err := runScanner([]string{repo, "--out", t.TempDir()}, &stdout); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(stdout.String(), "\n")
	if len(lines) < 3 || !strings.Contains(lines[0], " refs") || strings.Index(lines[0], " refs") != strings.Index(lines[1], " refs") {
		t.Fatalf("columns not aligned:\n%s", stdout.String())
	}
	os.Remove(filepath.Join(repo, "o.py"))
	stdout.Reset()
	if err := runScanner([]string{repo, "--out", t.TempDir(), "--ignore", `app\api\*`}, &stdout); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stdout.String(), "DashScope") || !strings.Contains(stdout.String(), "No AI vendor calls found") {
		t.Fatalf("backslash --ignore not applied:\n%s", stdout.String())
	}

	var files atomic.Int64
	files.Store(42)
	r, w := io.Pipe()
	stop := progress(w, 5*time.Millisecond, &files)
	line, err := bufio.NewReader(r).ReadString('\n') // waits for the line, however busy the machine is
	r.Close()
	stop()
	if !strings.Contains(line, "still scanning, 42 files read") {
		t.Fatalf("progress: %q %v", line, err)
	}
}

// QA-1219 L1, L2, M6: --fail-on-added needs --diff; a run without --diff
// removes a stale changes file; the JSON records its versions, and against a
// baseline from older rules a vendor whose evidence was already there is
// reported as a scanner update, not a new subprocessor.
func TestScannerQA1219(t *testing.T) {
	fx := filepath.Join("internal", "scanner", "testdata", "python-app")
	out := t.TempDir()
	var stdout bytes.Buffer
	if err := runScanner([]string{fx, "--out", out, "--fail-on-added"}, &stdout); err == nil || !strings.Contains(err.Error(), "--fail-on-added needs --diff") {
		t.Fatalf("L1: got %v", err)
	}
	stale := filepath.Join(out, "ai-subprocessors-changes.md")
	os.WriteFile(stale, []byte("Removed: Anthropic\n"), 0o644)
	if err := runScanner([]string{fx, "--out", out}, &stdout); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("L2: stale changes file kept (%v)", err)
	}
	raw, _ := os.ReadFile(filepath.Join(out, "ai-subprocessors.json"))
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m["tool_version"] == nil || m["rules_version"] == nil {
		t.Fatalf("M6: versions missing: tool %v rules %v", m["tool_version"], m["rules_version"])
	}
	var kept []any
	for _, p := range m["providers"].([]any) {
		if p.(map[string]any)["id"] != "pinecone" {
			kept = append(kept, p)
		}
	}
	m["providers"] = kept
	delete(m, "rules_version") // a v0.1.x baseline
	prev := filepath.Join(t.TempDir(), "prev.json")
	b, _ := json.Marshal(m)
	os.WriteFile(prev, b, 0o644)
	stdout.Reset()
	if err := runScanner([]string{"--out", out, "--diff", prev, "--fail-on-added", fx}, &stdout); err != nil {
		t.Fatalf("M6: reclassified vendor failed the gate: %v", err)
	}
	if !strings.Contains(stdout.String(), "added (scanner update): Pinecone") {
		t.Errorf("M6: stdout = %q", stdout.String())
	}
}

// TestScannerHelpAndBinaryCollision: --help names the command, and the
// default --out falls back to diasso-scan-report when ./diasso-scan is a
// file (the downloaded binary), instead of failing on mkdir.
func TestScannerHelpAndBinaryCollision(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "help"))
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = f // flag prints usage to os.Stderr
	err = runScanner([]string{"--help"}, io.Discard)
	os.Stderr = stderr
	f.Close()
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("--help: %v", err)
	}
	help, _ := os.ReadFile(f.Name())
	if want := "Usage: diasso-scan [PATH]"; !strings.HasPrefix(string(help), want) {
		t.Fatalf("--help starts %q, want %q", help[:min(len(help), 40)], want)
	}

	fx, err := filepath.Abs(filepath.Join("internal", "scanner", "testdata", "python-app"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile("diasso-scan", []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	if err := runScanner([]string{fx}, &stdout); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join("diasso-scan-report", "ai-subprocessors.json")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "Reports are in diasso-scan-report,") {
		t.Fatalf("summary does not name the fallback dir:\n%s", stdout.String())
	}
	// An explicit --out that is a file still fails.
	if err := runScanner([]string{fx, "--out", "diasso-scan"}, &stdout); err == nil {
		t.Fatal("explicit --out onto a file: want an error")
	}
}

// TestScannerFeedbackHint: the "wrong or missing row" link is the last line
// of a run on a terminal, and never reaches piped stdout, --version or the reports.
func TestScannerFeedbackHint(t *testing.T) {
	fx := filepath.Join("internal", "scanner", "testdata", "python-app")
	out := t.TempDir()
	var piped bytes.Buffer
	if err := runScanner([]string{fx, "--out", out}, &piped); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(piped.String(), "issues/new") {
		t.Fatalf("hint leaked into piped stdout:\n%s", piped.String())
	}
	files, _ := os.ReadDir(out)
	for _, f := range files {
		if b, _ := os.ReadFile(filepath.Join(out, f.Name())); bytes.Contains(b, []byte("issues/new")) {
			t.Fatalf("hint leaked into %s", f.Name())
		}
	}

	orig := onTerminal
	onTerminal = func(io.Writer) bool { return true }
	defer func() { onTerminal = orig }()
	for _, args := range [][]string{
		{fx, "--out", t.TempDir()},
		{fx, "--out", t.TempDir(), "--diff", filepath.Join(out, "ai-subprocessors.json")},
	} {
		var tty bytes.Buffer
		if err := runScanner(args, &tty); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(tty.String()), "\n")
		if len(lines) < 2 || lines[len(lines)-1] != feedbackHint || strings.Count(tty.String(), feedbackHint) != 1 {
			t.Fatalf("%v: want the hint once, as the last line:\n%s", args, tty.String())
		}
	}
	var ver bytes.Buffer
	if err := runScanner([]string{"--version"}, &ver); err != nil || strings.Contains(ver.String(), "issues/new") {
		t.Fatalf("--version: %v %q", err, ver.String())
	}
}

// --cyclonedx writes the AI-BOM with the commit and version; a run without it
// removes the stale one.
func TestScannerCycloneDX(t *testing.T) {
	fx := filepath.Join("internal", "scanner", "testdata", "python-app")
	out := t.TempDir()
	if err := runScanner([]string{fx, "--out", out, "--commit", "abc123", "--cyclonedx"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "ai-bom.cdx.json"))
	if err != nil || !bytes.Contains(b, []byte(`"specVersion": "1.6"`)) || !bytes.Contains(b, []byte(`"value": "abc123"`)) {
		t.Fatalf("ai-bom.cdx.json: err=%v\n%.400s", err, b)
	}
	if err := runScanner([]string{fx, "--out", out}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "ai-bom.cdx.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale ai-bom.cdx.json kept: %v", err)
	}
}

// A pre-commit hook build (tagless shallow clone) stamps a pseudo-version; the
// report header shows the last release instead. A tag stays as it is.
func TestStampedVersion(t *testing.T) {
	for in, want := range map[string]string{
		"v0.0.0-20261223075945-1b2c34060b76":        lastRelease,
		"v0.5.7-0.20261223075945-1b2c34060b76":      lastRelease,
		"v0.5.7-rc.1.0.20261223075945-1b2c34060b76": lastRelease,
		"v0.0.0-20261223075945-1b2c34060b76+dirty":  lastRelease,
		"v0.5.6":     "v0.5.6",
		"v0.5.6-rc1": "v0.5.6-rc1",
	} {
		if got := stampedVersion(in); got != want {
			t.Errorf("stampedVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

// The star line shows only on a terminal, outside CI, without DIASSO_NO_STAR,
// and only after a scan that found an AI vendor.
func TestStarHint(t *testing.T) {
	orig := onTerminal
	defer func() { onTerminal = orig }()
	for _, c := range []struct {
		tty     bool
		ci, off string
		vendors int
		want    bool
	}{
		{true, "", "", 1, true},
		{false, "", "", 1, false}, // piped
		{true, "true", "", 1, false},
		{true, "", "1", 1, false},
		{true, "", "", 0, false},
	} {
		onTerminal = func(io.Writer) bool { return c.tty }
		t.Setenv("CI", c.ci)
		t.Setenv("DIASSO_NO_STAR", c.off)
		var w bytes.Buffer
		starHint(&w, c.vendors)
		if got := w.String() == starText+"\n"; got != c.want || (!c.want && w.Len() > 0) {
			t.Errorf("%+v: got %q", c, w.String())
		}
	}
}

// A GitHub address is not a folder: point to the browser scan.
func TestScannerGitHubURL(t *testing.T) {
	for arg, want := range map[string]string{
		"https://github.com/owner/my.repo":              "https://diasso.dev/scan/?repo=owner/my.repo",
		"https://github.com/owner/repo.git":             "https://diasso.dev/scan/?repo=owner/repo",
		"github.com/owner/repo/tree/main/src?tab=x#top": "https://diasso.dev/scan/?repo=owner/repo",
		"git" + "@github.com:owner/repo.git":            "https://diasso.dev/scan/?repo=owner/repo",
		"https://gitlab.com/owner/repo":                 "", // no scan link; the path error is worded by the system
		"https://github.com/owner":                      "",
	} {
		err := runScanner([]string{arg, "--out", t.TempDir()}, io.Discard)
		if err == nil || !strings.HasSuffix(err.Error(), want) || want == "" && strings.Contains(err.Error(), "diasso.dev") || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: %v, want it to end with %q", arg, err, want)
		}
	}
	// A folder of that name is scanned.
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("github.com/owner/repo", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runScanner([]string{"github.com/owner/repo", "--out", t.TempDir()}, io.Discard); err != nil {
		t.Error(err)
	}
}

// Each vendor row shows where to look first: a call before an env var name.
func TestScannerFirstLine(t *testing.T) {
	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "a.py"), []byte("import os\nKEY = os.environ[\"OPENAI_API_KEY\"]\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "b.py"), []byte("import openai\n\nclient = openai.OpenAI()\n"), 0o644)
	var stdout bytes.Buffer
	if err := runScanner([]string{repo, "--out", t.TempDir()}, &stdout); err != nil {
		t.Fatal(err)
	}
	if row, _, _ := strings.Cut(stdout.String(), "\n"); !strings.Contains(row, " refs  b.py:3  ") {
		t.Errorf("no file:line in %q", row)
	}
}

func TestFailOnEndingAndEndDate(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "1798848000") // 2027-01-02
	dir := t.TempDir()
	code := "from openai import OpenAI\nc = OpenAI()\nc.chat.completions.create(model=\"gpt-4o\", messages=[])\n"
	if err := os.WriteFile(filepath.Join(dir, "app.py"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	for days, want := range map[string]error{"5": nil, "30": errEnding} {
		var b bytes.Buffer
		err := runScanner([]string{dir, "--out", t.TempDir(), "--fail-on-ending", days}, &b)
		if !errors.Is(err, want) || strings.Contains(b.String(), "ending: OpenAI stops serving gpt-4o") != (want != nil) {
			t.Errorf("%s days: %v\n%s", days, err, b.String())
		}
	}
	if err := runScanner([]string{dir, "--fail-on-ending", "-5"}, &bytes.Buffer{}); err == nil {
		t.Error("a negative number of days was taken")
	}
	var b bytes.Buffer
	if err := runScanner([]string{"end-date", "gpt-4o", "gpt-6-luna"}, &b); err != nil || strings.Count(b.String(), "\n") != 2 || !strings.Contains(b.String(), "2027-01-14") {
		t.Errorf("end-date: %v %s", err, b.String())
	}
	if err := runScanner([]string{"end-date"}, &b); err == nil {
		t.Error("end-date without a model")
	}
}

// --sarif: one result a line, with the path from the repository root even when a subfolder is scanned.
func TestScannerSARIF(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "1798848000") // 2027-01-02
	root, out := t.TempDir(), t.TempDir()
	for p, code := range map[string]string{
		"api/my app.py":      "from openai import OpenAI\nc = OpenAI()\nc.chat.completions.create(model=\"gpt-4o\", messages=[])\nc.chat.completions.create(model=\"o1\", messages=[])\nc.chat.completions.create(model=\"gpt-6-luna\", messages=[])\n",
		"api/scripts/try.py": "from openai import OpenAI\nOpenAI().chat.completions.create(model=\"gpt-4.1\", messages=[])\n",
		"api/scripts/m.json": "{\"model\": \"gpt-4.1\"}\n", // a name, and no call in the file
		".git/HEAD":          "ref: refs/heads/main\n",
	} {
		p = filepath.Join(root, filepath.FromSlash(p))
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte(code), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
	if err := runScanner([]string{filepath.Join(root, "api"), "--out", out, "--sarif"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(out, "ai-models.sarif"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Runs []struct {
			Results []struct {
				Level     string
				Message   struct{ Text string }
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct{ URI string }
						Region           struct{ StartLine int }
					}
				}
			}
		}
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range doc.Runs[0].Results {
		l := r.Locations[0].PhysicalLocation
		model, _, _ := strings.Cut(r.Message.Text, ":")
		got = append(got, fmt.Sprintf("%s %s %s:%d", r.Level, model, l.ArtifactLocation.URI, l.Region.StartLine))
	}
	slices.Sort(got)
	want := []string{"error o1 api/my%20app.py:4", "note gpt-4.1 api/scripts/try.py:2", "warning gpt-4o api/my%20app.py:3"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if err := runScanner([]string{filepath.Join(root, "api"), "--out", out}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "ai-models.sarif")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stale ai-models.sarif kept: %v", err)
	}
}
