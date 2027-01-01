package scanner

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestMCPServer starts the MCP server in-process and calls the tools on the
// python-app fixture the way a client does.
func TestMCPServer(t *testing.T) {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		done <- ServeMCP(inR, outW, []string{filepath.Join("testdata", "python-app")}, "test")
		outW.Close()
	}()
	rd := bufio.NewReader(outR)
	id := 0
	call := func(method string, params any) (result map[string]any) {
		t.Helper()
		id++
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if _, err := inW.Write(append(b, '\n')); err != nil {
			t.Fatal(err)
		}
		line, err := rd.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var resp struct {
			ID     int            `json:"id"`
			Result map[string]any `json:"result"`
			Error  any            `json:"error"`
		}
		if err := json.Unmarshal(line, &resp); err != nil || resp.ID != id || resp.Error != nil {
			t.Fatalf("%s: bad response %s", method, line)
		}
		return resp.Result
	}
	text := func(r map[string]any) string {
		return r["content"].([]any)[0].(map[string]any)["text"].(string)
	}

	init := call("initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"roots": map[string]any{}}, "clientInfo": map[string]any{"name": "test", "version": "0"}})
	if init["protocolVersion"] != "2025-06-18" || init["serverInfo"].(map[string]any)["name"] != "diasso-scan" {
		t.Fatalf("initialize: %v", init)
	}
	inW.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n"))
	// The client declared roots: the server asks for them; go-app becomes allowed too.
	line, _ := rd.ReadBytes('\n')
	var ask struct {
		ID     string `json:"id"`
		Method string `json:"method"`
	}
	if json.Unmarshal(line, &ask) != nil || ask.Method != "roots/list" {
		t.Fatalf("want roots/list, got %s", line)
	}
	goApp, _ := filepath.Abs(filepath.Join("testdata", "go-app"))
	goURI := (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(goApp), "/")}).String() // file:///C:/... on Windows
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": ask.ID, "result": map[string]any{"roots": []any{map[string]any{"uri": goURI}}}})
	inW.Write(append(b, '\n'))

	var names []string
	for _, tool := range call("tools/list", map[string]any{})["tools"].([]any) {
		names = append(names, tool.(map[string]any)["name"].(string))
	}
	if strings.Join(names, ",") != "scan_ai_vendors,ai_subprocessor_table,ai_questionnaire_draft,ai_bom,model_end_date" {
		t.Fatalf("tools: %v", names)
	}

	end := func(models ...string) map[string]any {
		return call("tools/call", map[string]any{"name": "model_end_date", "arguments": map[string]any{"models": models}})
	}
	if got := end("gpt-4o", "gpt-6-luna")["content"].([]any)[0].(map[string]any)["text"].(string); !strings.Contains(got, "2027-01-14") || !strings.Contains(got, "gpt-6-luna: no end date known") {
		t.Fatalf("model_end_date: %s", got)
	}
	if end()["isError"] != true {
		t.Fatal("model_end_date without a model is not an error")
	}

	r := call("tools/call", map[string]any{"name": "scan_ai_vendors", "arguments": map[string]any{}})
	var inv Inventory
	if r["isError"] == true || json.Unmarshal([]byte(text(r)), &inv) != nil {
		t.Fatalf("scan_ai_vendors: %v", r)
	}
	subs := map[string]bool{}
	for _, p := range inv.Providers {
		subs[p.Name] = p.Subprocessor
	}
	if !subs["OpenAI"] || !subs["Anthropic"] || subs["LangSmith"] || inv.Repo != "python-app" {
		t.Fatalf("scan_ai_vendors providers: %v", subs)
	}
	found := false
	for _, f := range inv.Findings {
		found = found || f.File == "app/claude.py" && f.Line > 0
	}
	if !found {
		t.Fatal("scan_ai_vendors: no file:line evidence for app/claude.py")
	}

	page := text(call("tools/call", map[string]any{"name": "ai_subprocessor_table", "arguments": map[string]any{"path": "."}}))
	for _, want := range []string{"| Provider |", "| OpenAI |", "LangSmith (", "`app/claude.py:"} {
		if !strings.Contains(page, want) {
			t.Fatalf("ai_subprocessor_table: missing %q in\n%s", want, page)
		}
	}

	if r := call("tools/call", map[string]any{"name": "ai_questionnaire_draft", "arguments": map[string]any{"path": goApp}}); r["isError"] == true {
		t.Fatalf("client root go-app: %v", text(r))
	}

	var bom struct {
		BOMFormat, SpecVersion string
		Components             []any
	}
	if s := text(call("tools/call", map[string]any{"name": "ai_bom", "arguments": map[string]any{}})); json.Unmarshal([]byte(s), &bom) != nil || bom.BOMFormat != "CycloneDX" || bom.SpecVersion != "1.6" || len(bom.Components) == 0 {
		t.Fatalf("ai_bom: %.300s", s)
	}
	big := &Inventory{Repo: "big"}
	for i := range 2000 {
		big.Providers = append(big.Providers, Provider{ID: fmt.Sprint("p", i), Name: "Example", Tier: TierCalled, Subprocessor: true})
	}
	if s, err := mcpBOM(big); err == nil || s != "" || !strings.Contains(err.Error(), "--cyclonedx") {
		t.Fatalf("a BOM over the limit must be an error, not cut JSON: %v", err)
	}

	// Outside the allowed directory: refused, as a tool error.
	r = call("tools/call", map[string]any{"name": "ai_subprocessor_table", "arguments": map[string]any{"path": ".."}})
	if r["isError"] != true || !strings.Contains(text(r), "outside the allowed directories") {
		t.Fatalf("path outside: %v", r)
	}

	// A missing path outside reads the same as an existing one.
	r = call("tools/call", map[string]any{"name": "scan_ai_vendors", "arguments": map[string]any{"path": "../no-such-dir"}})
	if r["isError"] != true || !strings.Contains(text(r), "outside the allowed directories") {
		t.Fatalf("missing path outside: %v", r)
	}

	if runtime.GOOS == "windows" {
		// The same folder spelled with a lower-case drive or forward slashes is in.
		py, _ := filepath.Abs(filepath.Join("testdata", "python-app"))
		for _, p := range []string{strings.ToLower(py[:1]) + py[1:], filepath.ToSlash(py)} {
			if r := call("tools/call", map[string]any{"name": "scan_ai_vendors", "arguments": map[string]any{"path": p}}); r["isError"] == true {
				t.Errorf("%s: %v", p, text(r))
			}
		}
		// The drive root, the parent as \\?\ path, another drive: out.
		for _, p := range []string{filepath.VolumeName(py) + `\`, `\\?\` + filepath.Dir(py), `Z:\`, `Z:\repo`} {
			if r := call("tools/call", map[string]any{"name": "scan_ai_vendors", "arguments": map[string]any{"path": p}}); r["isError"] != true {
				t.Errorf("%s was scanned", p)
			}
		}
	}

	inW.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// TestMCPRootURI: root URIs from clients on each OS; anything that is not an
// absolute local path is dropped instead of being read against the cwd.
func TestMCPRootURI(t *testing.T) {
	for _, c := range []struct {
		uri     string
		windows bool
		want    string
	}{
		{"file:///home/me/repo", false, "/home/me/repo"},
		{"file://localhost/home/me/repo", false, "/home/me/repo"},
		{"file://host/home/me/repo", false, ""},
		{"file:///C:/Users/me/repo", true, `C:\Users\me\repo`},
		{"file:///c%3A/Users/me/repo", true, `c:\Users\me\repo`}, // VS Code
		{"file://C:/repo", true, `C:\repo`},
		{"file://server/share/repo", true, `\\server\share\repo`},
		{"file:///repo", true, ""},   // no drive: the current drive's root
		{"file:///C:repo", true, ""}, // drive-relative
		{"file:///C:", true, ""},
	} {
		u, err := url.Parse(c.uri)
		if err != nil {
			t.Fatal(err)
		}
		got, err := uriPath(u.Host, u.Path, c.windows)
		if got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s (windows %v): %q, %v; want %q", c.uri, c.windows, got, err, c.want)
		}
	}
	if _, err := fileURIPath("https://example.com/repo"); err == nil {
		t.Error("https URI accepted")
	}
}

// TestLinkBelow: a symlink between an allowed directory and the path is found;
// the allowed directory itself and paths outside it are not reported.
func TestLinkBelow(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(root, "a", "b"), 0o755)
	if !symlinkOK(t, outside, filepath.Join(root, "a", "l")) {
		t.Skip("symlinks not allowed for this user")
	}
	l := filepath.Join(root, "a", "l")
	for p, want := range map[string]string{
		filepath.Join(root, "a", "b"): "",
		filepath.Join(l, "x"):         l,
		l:                             l,
		root:                          "",
		filepath.Dir(root):            "",
	} {
		if got := linkBelow(root, p); got != want {
			t.Errorf("linkBelow(%s): %q, want %q", p, got, want)
		}
	}
	if got := linkBelow(l, filepath.Join(l, "x")); got != "" {
		t.Errorf("the allowed directory itself was checked: %q", got)
	}
}

// TestMCPJunction: a junction (mklink /J, no admin needed) inside an allowed
// directory does not lead out of it, for scans or for report writes. Go's
// EvalSymlinks does not resolve junctions since 1.23.
func TestMCPJunction(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("junctions are Windows only; TestLinkBelow covers the check with a symlink")
	}
	repo, outside := t.TempDir(), t.TempDir()
	write(t, outside, "sub/app.py", "import openai\nopenai.OpenAI()\n")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(repo, "j"), outside).CombinedOutput(); err != nil {
		t.Skipf("mklink /J: %v %s", err, out)
	}
	s, err := NewMCPServer(io.Discard, []string{repo}, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"j", filepath.Join("j", "sub")} {
		if _, err := s.call(mcpTools[0], p, nil); err == nil || !strings.Contains(err.Error(), "outside the allowed") {
			t.Errorf("%s: scanned through a junction (err %v)", p, err)
		}
	}
	if err := WriteAll(repo, filepath.Join(repo, "j", "out"), &Inventory{Schema: Schema}); !errors.Is(err, ErrSymlink) {
		t.Errorf("report written through a junction: %v", err)
	}
	if ents, _ := os.ReadDir(outside); len(ents) != 1 {
		t.Errorf("files written outside: %d entries", len(ents))
	}
}
