package scanner

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// MCP server: the scanner as Model Context Protocol tools over stdio
// (newline-delimited JSON-RPC 2.0), so a coding agent (Claude Code, Cursor,
// VS Code, any MCP client) can call it. Read-only: it scans files and returns
// the reports as text; it never writes, runs scanned code or opens a socket.
//
// ponytail: hand-rolled JSON-RPC instead of the official Go SDK, to keep the
// tool on the standard library only (docs/install.md says so). Requests are
// handled one at a time, so a ping waits for a running scan; the upgrade path
// is a goroutine per tools/call with a lock on the writer.

// mcpVersions are the protocol revisions this server speaks, newest first.
// It only uses tools with text content, which all of them share.
var mcpVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// mcpMaxText caps one tool answer (Claude Code warns above ~25k tokens).
const mcpMaxText = 80_000

const mcpInstructions = "Diasso Scan reads a code repository on this machine and lists the AI vendors and models it uses, with the file and line for each. It covers LLM APIs (OpenAI, Anthropic, Amazon Bedrock, Google Gemini, Vertex AI, Azure OpenAI, Mistral, Cohere and others), embeddings, speech, vector databases, web search APIs, LLM tracing and agent sandboxes. Use it for questions such as which AI vendors and models a repo uses, where the code calls an LLM, which model ids are in it, and which outside AI services get prompts or user data. It also shows the shutdown date for models whose vendor has published one, and model_end_date checks a model id before you write it in code. It can draft an AI subprocessor list and answers to the AI section of a security questionnaire, and return a CycloneDX 1.6 AI-BOM. The command line version (uvx diasso-scan) can also fail a CI job when a change adds an AI vendor (--diff with --fail-on-added). The scan reads files only. It shows what the code sends. It can't show contract terms or account settings, so treat the results as a draft. What each vendor keeps from API calls is at https://diasso.dev/providers/, with links to the vendor's own pages."

type mcpTool struct {
	name, desc string
	run        func(*Inventory) (string, error)
}

var mcpTools = []mcpTool{
	{"scan_ai_vendors", "Lists the AI vendors and models a code repository uses, with the file and line for each. Covers LLM APIs, embeddings, speech, vector databases, web search APIs, LLM tracing and agent sandboxes. Use it for questions such as 'which AI vendors and models does this repo use', 'where do we call an LLM', 'which model ids are in the code', 'is any model we use about to be shut down', 'do we use OpenAI anywhere' and 'where do our prompts go'. Returns JSON (schema diasso.ai-inventory/v1). providers[] has the models, regions, data sent, and retention or training settings found in the code. Its tier is called-in-code, or one to confirm by hand: mentioned, unlisted-endpoint or customer-key. model_shutdowns has the date and the vendor's page for a model that is about to stop, or already has. findings[] has the file and line. Reads files only and never runs the code.",
		func(inv *Inventory) (string, error) { return mcpJSON(inv) }},
	{"ai_subprocessor_table", "Drafts an AI subprocessor list from the code, as a markdown table: each AI vendor the code calls, its purpose, the data sent as far as variable names show, models, region, and retention or training settings in the code. Lists the vendors to confirm by hand, possible prompt logging, and the file and line behind each row. Use it for questions such as 'list our AI subprocessors' and 'which third parties get our data for AI features', or for the AI rows of a DPA, trust page or vendor list. Reads files only.",
		func(inv *Inventory) (string, error) { return mcpText(inv, WritePage) }},
	{"ai_questionnaire_draft", "Drafts answers to 31 common AI questions in security questionnaires (SIG, CAIQ, HECVAT or a customer's own) from the code: which AI vendors and models are used, what data is sent, retention and training settings, regions and prompt logging. Each answer has its evidence and says what the code can't show. Use it to fill in or check the AI section of a questionnaire or vendor assessment. Reads files only.",
		func(inv *Inventory) (string, error) { return mcpText(inv, WriteQuestionnaire) }},
	{"ai_bom", "Returns an AI bill of materials for the repository as CycloneDX 1.6 JSON: the AI vendors the code uses as services, each model id as a machine-learning-model component, and the AI packages, with the file and line for each. Use it for questions such as 'make an AI-BOM' and 'which models are in this repo, in SBOM format'. Reads files only and writes nothing to disk.",
		func(inv *Inventory) (string, error) { return mcpBOM(inv) }},
}

// endDateTool needs no repository, so it is not in mcpTools.
const endDateTool = "model_end_date"

const endDateDesc = "Says when the vendor stops a model, before you put its name in code. Use it each time you write, suggest or change a model id, such as gpt-4o, claude-sonnet-4-5 or gemini-2.5-pro: your own training data may have a model that is off by now. Also for 'is gpt-4o deprecated' and 'what replaces this model'. Give one or more model ids. For each you get the date, the replacement the vendor names and the vendor's page, or that no end date is known. Covers the vendors' own APIs, and not Azure OpenAI, Amazon Bedrock or Vertex AI. The dates come with this version of the tool, so nothing is looked up online."

type mcpMsg struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   json.RawMessage `json:"error,omitempty"`
}

// MCPServer answers MCP JSON-RPC messages; Handle writes each reply line to
// out. ServeMCP drives it over stdio; an HTTP transport can call Handle per
// request with its own out.
type MCPServer struct {
	out     io.Writer
	version string
	dirs    []string // allowed directories from the command line (default: the working directory)
	roots   []string // allowed directories the client sent with roots/list
	asked   int      // roots/list requests sent
	rootsOK bool     // the client declared the roots capability
}

// ServeMCP runs the MCP server on in/out until in closes. dirs are the
// directories the tools may scan (each must exist); directories the client
// lists as MCP roots are allowed too.
func ServeMCP(in io.Reader, out io.Writer, dirs []string, version string) error {
	s, err := NewMCPServer(out, dirs, version)
	if err != nil {
		return err
	}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		s.Handle(line)
	}
	return sc.Err()
}

// NewMCPServer returns a server whose tools may scan dirs (each must exist)
// and the client's MCP roots. Replies go to out.
func NewMCPServer(out io.Writer, dirs []string, version string) (*MCPServer, error) {
	s := &MCPServer{out: out, version: version}
	for _, d := range dirs {
		r, err := realDir(d)
		if err != nil {
			return nil, err
		}
		s.dirs = append(s.dirs, r)
	}
	return s, nil
}

// Handle answers one JSON-RPC message (no batches).
func (s *MCPServer) Handle(line []byte) {
	var m mcpMsg
	if err := json.Unmarshal(line, &m); err != nil {
		s.send(json.RawMessage("null"), nil, &rpcError{-32700, "parse error"})
		return
	}
	s.handle(m)
}

// MCPToolText runs the named tool on an inventory scanned elsewhere (a
// hosted transport that cloned the repo itself).
func MCPToolText(name string, inv *Inventory) (string, error) {
	for _, t := range mcpTools {
		if t.name == name {
			return t.run(inv)
		}
	}
	return "", fmt.Errorf("unknown tool %s", name)
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *MCPServer) send(id json.RawMessage, result any, e *rpcError) {
	resp := map[string]any{"jsonrpc": "2.0", "id": id}
	if e != nil {
		resp["error"] = e
	} else {
		resp["result"] = result
	}
	s.write(resp)
}

// write sends one message as a line; HTML stays unescaped so markdown reads plainly.
func (s *MCPServer) write(msg any) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(msg) // ends with '\n'
	s.out.Write(b.Bytes())
}

func (s *MCPServer) handle(m mcpMsg) {
	if m.Method == "" { // a response: only roots/list is ever asked
		var r struct {
			Roots []struct {
				URI string `json:"uri"`
			} `json:"roots"`
		}
		if m.Error == nil && json.Unmarshal(m.Result, &r) == nil {
			s.roots = s.roots[:0]
			for _, root := range r.Roots {
				if p, err := fileURIPath(root.URI); err == nil {
					if d, err := realDir(p); err == nil {
						s.roots = append(s.roots, d)
					}
				}
			}
		}
		return
	}
	switch m.Method {
	case "notifications/initialized", "notifications/roots/list_changed":
		if s.rootsOK {
			s.asked++
			s.write(map[string]any{"jsonrpc": "2.0", "id": fmt.Sprintf("roots-%d", s.asked), "method": "roots/list"})
		}
		return
	}
	if len(m.ID) == 0 { // other notifications need no answer
		return
	}
	switch m.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			Capabilities    struct {
				Roots json.RawMessage `json:"roots"`
			} `json:"capabilities"`
		}
		json.Unmarshal(m.Params, &p)
		v := mcpVersions[0]
		for _, known := range mcpVersions {
			if p.ProtocolVersion == known {
				v = known
			}
		}
		s.rootsOK = p.Capabilities.Roots != nil // ask for roots once the client says initialized
		s.send(m.ID, map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "diasso-scan", "title": "Diasso Scan", "version": s.version},
			"instructions":    mcpInstructions,
		}, nil)
	case "ping":
		s.send(m.ID, map[string]any{}, nil)
	case "tools/list":
		var tools []map[string]any
		for _, t := range mcpTools {
			tools = append(tools, map[string]any{
				"name":        t.name,
				"description": t.desc,
				"inputSchema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{"type": "string", "description": "Repository directory to scan: absolute, or relative to the project directory. Default: the project directory."},
						"ignore": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
							"description": "Shell globs of repo-relative paths to skip (path.Match), e.g. [\"vendor/*\", \"testdata\"]."},
					},
				},
				"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
			})
		}
		tools = append(tools, map[string]any{
			"name":        endDateTool,
			"description": endDateDesc,
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"models"},
				"properties": map[string]any{
					"models": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Model ids as written in code, e.g. [\"gpt-4o\", \"claude-sonnet-4-5\"]."},
				},
			},
			"annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
		})
		s.send(m.ID, map[string]any{"tools": tools}, nil)
	case "tools/call":
		var p struct {
			Name      string `json:"name"`
			Arguments struct {
				Path   string   `json:"path"`
				Ignore []string `json:"ignore"`
				Models []string `json:"models"`
			} `json:"arguments"`
		}
		if err := json.Unmarshal(m.Params, &p); err != nil {
			s.send(m.ID, nil, &rpcError{-32602, "invalid params"})
			return
		}
		if p.Name == endDateTool {
			var lines []string
			for _, id := range p.Arguments.Models[:min(len(p.Arguments.Models), 50)] {
				if id = strings.TrimSpace(id); id != "" && len(id) <= 200 {
					lines = append(lines, EndDate(id))
				}
			}
			res := map[string]any{"content": []any{map[string]any{"type": "text", "text": strings.Join(lines, "\n")}}}
			if lines == nil {
				res = map[string]any{"content": []any{map[string]any{"type": "text", "text": "diasso-scan: give at least one model id in models"}}, "isError": true}
			}
			s.send(m.ID, res, nil)
			return
		}
		for _, t := range mcpTools {
			if t.name == p.Name {
				text, err := s.call(t, p.Arguments.Path, p.Arguments.Ignore)
				if err != nil {
					s.send(m.ID, map[string]any{"content": []any{map[string]any{"type": "text", "text": "diasso-scan: " + err.Error()}}, "isError": true}, nil)
				} else {
					s.send(m.ID, map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}, nil)
				}
				return
			}
		}
		s.send(m.ID, nil, &rpcError{-32602, "unknown tool " + p.Name})
	default:
		s.send(m.ID, nil, &rpcError{-32601, "method not found: " + m.Method})
	}
}

// call resolves dir inside an allowed directory, scans it and runs the tool.
func (s *MCPServer) call(t mcpTool, dir string, ignore []string) (string, error) {
	allowed := append(append([]string{}, s.dirs...), s.roots...)
	if len(allowed) == 0 {
		return "", errors.New("no directory allowed: start the server as `diasso-scan mcp DIR`")
	}
	if dir == "" {
		dir = allowed[0]
	} else if !filepath.IsAbs(dir) {
		dir = filepath.Join(allowed[0], dir)
	}
	// inside: p is in an allowed directory. filepath.Rel compares
	// case-insensitively on Windows and fails across drives and volume forms
	// (C: vs \\?\C:), so those land outside. With noLinks the way down from
	// that directory must not cross a symlink or junction: EvalSymlinks leaves
	// Windows junctions in place (Go 1.23+), so one could lead anywhere.
	inside := func(p string, noLinks bool) bool {
		for _, a := range allowed {
			if rel, err := filepath.Rel(a, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && (!noLinks || linkBelow(a, p) == "") {
				return true
			}
		}
		return false
	}
	outside := func(p string) error {
		return fmt.Errorf("%s is outside the allowed directories (%s); add it as an argument: diasso-scan mcp DIR", p, strings.Join(allowed, ", "))
	}
	abs, err := realDir(dir)
	if err != nil { // say "outside" before "missing", so a path outside can't be probed
		// noLinks: EvalSymlinks can fail below a Windows junction (j\sub), so
		// the link check has to run on the path as given too.
		if !inside(filepath.Clean(dir), true) {
			return "", outside(filepath.Clean(dir))
		}
		return "", err
	}
	if !inside(abs, true) {
		return "", outside(abs)
	}
	// The drive root or the home folder is not a repository. EvalSymlinks
	// fixes the case of abs on Windows; %USERPROFILE% may differ, so compare
	// resolved paths with Rel (case-insensitive there).
	home, err := os.UserHomeDir()
	if err == nil {
		home, err = realDir(home)
	}
	if abs == filepath.Dir(abs) || err == nil && samePath(abs, home) {
		return "", fmt.Errorf("%s is not a repository; pass the repository directory as path", abs)
	}
	for i, g := range ignore {
		ignore[i] = strings.ReplaceAll(g, `\`, "/")
		if _, err := path.Match(ignore[i], ""); err != nil {
			return "", fmt.Errorf("ignore %q: %v", g, err)
		}
	}
	inv, err := Scan(abs, ignore)
	if err != nil {
		return "", err
	}
	inv.Repo, inv.ToolVersion = filepath.Base(abs), s.version
	return t.run(inv)
}

// realDir returns p as an absolute path with symlinks resolved, if it is a directory.
func realDir(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return "", fmt.Errorf("%s: no such directory", p)
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return "", fmt.Errorf("%s: not a directory", p)
	}
	return abs, nil
}

// fileURIPath turns a file:// root URI into an absolute local path:
// file:///home/me/repo, file:///C:/repo (and VS Code's file:///c%3A/repo),
// file://C:/repo, and on Windows file://server/share/repo (UNC).
func fileURIPath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return "", fmt.Errorf("not a file URI: %s", uri)
	}
	return uriPath(u.Host, u.Path, runtime.GOOS == "windows")
}

// uriPath is fileURIPath after parsing; windows is a parameter so both
// forms are tested on any OS.
func uriPath(host, p string, windows bool) (string, error) {
	if host == "localhost" {
		host = ""
	}
	drive := func(s string) bool { return len(s) == 2 && s[1] == ':' && ('a' <= s[0]|0x20 && s[0]|0x20 <= 'z') }
	switch {
	case !windows:
		if host != "" || !strings.HasPrefix(p, "/") {
			return "", fmt.Errorf("not a local path: file://%s%s", host, p)
		}
		return p, nil
	case drive(host): // file://C:/repo
		p = host + p
	case host != "": // UNC
		p = "//" + host + p
	case len(p) >= 3 && p[0] == '/' && drive(p[1:3]): // /C:/repo
		p = p[1:]
	}
	// Only C:/... or //server/share/... are absolute on Windows; /repo or
	// C:repo would resolve against the working directory or drive.
	if len(p) < 3 || !(drive(p[:2]) && p[2] == '/' || strings.HasPrefix(p, "//")) {
		return "", fmt.Errorf("not an absolute Windows path: %s", p)
	}
	return strings.ReplaceAll(p, "/", `\`), nil
}

// mcpText renders a markdown report, cut at mcpMaxText on a line boundary.
func mcpText(inv *Inventory, write func(io.Writer, *Inventory) error) (string, error) {
	var b strings.Builder
	if err := write(&b, inv); err != nil {
		return "", err
	}
	s := b.String()
	if len(s) > mcpMaxText {
		s = s[:strings.LastIndexByte(s[:mcpMaxText], '\n')+1] +
			"\n(Cut here to fit the agent's context. Run `diasso-scan " + inv.Repo + "` in a shell for the full report files.)\n"
	}
	return s, nil
}

// mcpBOM is the CycloneDX file. Half a JSON document is no use to anyone, so a BOM that doesn't fit is an error that names the command.
func mcpBOM(inv *Inventory) (string, error) {
	var b strings.Builder
	if err := WriteCycloneDX(&b, inv); err != nil {
		return "", err
	}
	if b.Len() > mcpMaxText {
		return "", fmt.Errorf("the AI-BOM for %s is too long for one answer (%d characters); run `diasso-scan PATH --cyclonedx` in a shell, it writes %s", inv.Repo, b.Len(), CycloneDXName)
	}
	return b.String(), nil
}

// mcpJSON is the ai-subprocessors.json text; on a big repo it keeps the
// first findings that fit and says how many were left out.
func mcpJSON(inv *Inventory) (string, error) {
	all := inv.Findings
	for n := len(all); ; n /= 2 {
		cp := *inv
		cp.Findings = all[:n]
		var b bytes.Buffer
		if err := WriteJSON(&b, &cp); err != nil {
			return "", err
		}
		if b.Len() <= mcpMaxText || n == 0 {
			s := b.String()
			if n < len(all) {
				s = fmt.Sprintf("Showing %d of %d findings to fit the agent's context; providers[] is complete. Run `diasso-scan` in a shell for the full ai-subprocessors.json.\n", n, len(all)) + s
			}
			return s, nil
		}
	}
}
