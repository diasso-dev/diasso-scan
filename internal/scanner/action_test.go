package scanner

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// runActionStep runs the "Inventory AI providers" bash step of
// action.yml with a fake diasso-scan and a fake gh on PATH.
// gh404 lists the gh api path prefixes that answer HTTP 404.
func runActionStep(t *testing.T, env map[string]string, gh404 ...string) (out, ghOut string, err error) {
	t.Helper()
	if runtime.GOOS == "windows" { // Git Bash would get a Windows PATH joined with ':'
		t.Skip("this harness builds a Unix PATH for bash; the step is tested on Linux and macOS")
	}
	for _, b := range []string{"bash", "jq"} {
		if _, e := exec.LookPath(b); e != nil {
			t.Skip(b + " not installed")
		}
	}
	y, e := os.ReadFile(filepath.Join("..", "..", "action.yml"))
	if e != nil {
		t.Fatal(e)
	}
	_, body, _ := strings.Cut(string(y), "id: inv")
	_, body, _ = strings.Cut(body, "run: |\n")
	body, _, _ = strings.Cut(body, "\n    - uses:")
	var script []string
	for _, l := range strings.Split(body, "\n") {
		script = append(script, strings.TrimPrefix(l, "        "))
	}

	dir, _ := filepath.EvalSymlinks(t.TempDir()) // macOS: /var -> /private/var, as bash's $PWD sees it
	ws, tmp, bin := filepath.Join(dir, "ws"), filepath.Join(dir, "tmp"), filepath.Join(dir, "bin")
	for _, d := range []string{ws, tmp, bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fake := "#!/bin/sh\nexit 0\n"
	if env["diasso"] != "" { // a fake diasso script body
		fake = env["diasso"]
	}
	write(t, tmp, "diasso-scan-cli", fake)
	var cases []string
	for _, p := range gh404 {
		cases = append(cases, "  *\""+p+"\"*) echo 'gh: Not Found (HTTP 404)' >&2; exit 1 ;;")
	}
	write(t, bin, "gh", "#!/bin/bash\ncase \"$*\" in\n"+strings.Join(cases, "\n")+"\nesac\necho '{}'\n")
	for _, f := range []string{filepath.Join(tmp, "diasso-scan-cli"), filepath.Join(bin, "gh")} {
		os.Chmod(f, 0o755)
	}
	ghOut = filepath.Join(dir, "gh_output")
	cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", "-c", strings.Join(script, "\n"))
	cmd.Dir = ws
	cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "GITHUB_WORKSPACE=" + ws, "RUNNER_TEMP=" + tmp,
		"GITHUB_OUTPUT=" + ghOut, "GITHUB_STEP_SUMMARY=" + filepath.Join(dir, "summary"), "GITHUB_REPOSITORY=o/r", "GITHUB_SHA=abc", "IN_PATH=."}
	for k, v := range env {
		if k == "diasso" {
			continue
		}
		if k == "symlink" {
			os.Mkdir(filepath.Join(dir, "target"), 0o755)
			os.Symlink(filepath.Join(dir, "target"), filepath.Join(ws, v))
			continue
		}
		if name, ok := strings.CutPrefix(k, "ws:"); ok { // a file in the workspace
			os.MkdirAll(filepath.Dir(filepath.Join(ws, name)), 0o755)
			write(t, ws, name, v)
			continue
		}
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	b, err := cmd.CombinedOutput()
	g, _ := os.ReadFile(ghOut)
	return string(b), string(g), err
}

// act/: a committed `ai-inventory -> ../target` symlink with out=ai-inventory/
// (trailing slash) must be refused, and no out= may reach the upload step.
func TestActionSymlinkTrailingSlash(t *testing.T) {
	for _, o := range []string{"ai-inventory/", "ai-inventory//", "ai-inventory/.", "./ai-inventory/"} {
		out, ghOut, err := runActionStep(t, map[string]string{"symlink": "ai-inventory", "IN_OUT": o})
		if err == nil || !strings.Contains(out, "is a symlink") || strings.Contains(ghOut, "out=") {
			t.Errorf("out=%q: want refusal and no output, got err=%v out=%q gh_output=%q", o, err, out, ghOut)
		}
	}
	// A real directory still works and is uploaded.
	out, ghOut, err := runActionStep(t, map[string]string{"IN_OUT": "reports/"})
	if err != nil || !strings.Contains(ghOut, "out=") || strings.HasSuffix(strings.TrimSpace(ghOut), "/") {
		t.Errorf("plain dir: err=%v out=%q gh_output=%q", err, out, ghOut)
	}
}

// The README badge counts only called-in-code vendors and links the public scan;
// a private repo links the scanner instead, and no report means no badge.
func TestActionBadge(t *testing.T) {
	fake := `#!/bin/sh
while [ "$1" != "--out" ]; do shift; done
mkdir -p "$2"
echo '{"providers":[{"tier":"called-in-code"},{"tier":"called-in-code"},{"tier":"mentioned"}]}' > "$2/ai-subprocessors.json"
`
	out, ghOut, err := runActionStep(t, map[string]string{"diasso": fake})
	want := "[![AI vendors: 2](https://img.shields.io/badge/AI%20vendors-2-blue)](https://diasso.dev/scan/?repo=o/r&src=badge)"
	if err != nil || !strings.Contains(out, "README badge: "+want) || !strings.Contains(ghOut, "badge="+want) {
		t.Errorf("public badge: err=%v out=%q gh_output=%q", err, out, ghOut)
	}
	ev := filepath.Join(t.TempDir(), "event.json")
	write(t, filepath.Dir(ev), "event.json", `{"repository":{"private":true}}`)
	out, _, err = runActionStep(t, map[string]string{"diasso": fake, "GITHUB_EVENT_PATH": ev})
	if err != nil || !strings.Contains(out, "AI%20vendors-2-blue)](https://github.com/diasso-dev/diasso-scan)") {
		t.Errorf("private repo must link the scanner: err=%v out=%q", err, out)
	}
	out, ghOut, err = runActionStep(t, nil)
	if err != nil || strings.Contains(out, "README badge") || strings.Contains(ghOut, "badge=") {
		t.Errorf("no report, no badge: err=%v out=%q gh_output=%q", err, out, ghOut)
	}
}

// The job summary ends with one star line when a vendor was found, never with none.
func TestActionStarLine(t *testing.T) {
	for n, want := range map[string]bool{`{"tier":"called-in-code"}`: true, `{"tier":"mentioned"}`: false} {
		fake := "#!/bin/sh\nwhile [ \"$1\" != \"--out\" ]; do shift; done\nmkdir -p \"$2\"\necho '{\"providers\":[" + n + "]}' > \"$2/ai-subprocessors.json\"\n"
		sum := filepath.Join(t.TempDir(), "summary")
		if _, _, err := runActionStep(t, map[string]string{"diasso": fake, "GITHUB_STEP_SUMMARY": sum}); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(sum)
		lines := strings.Split(strings.TrimSpace(string(b)), "\n")
		got := strings.Contains(lines[len(lines)-1], "a star on [diasso-dev/diasso-scan](https://github.com/diasso-dev/diasso-scan)")
		if got != want || strings.Count(string(b), "a star on") > 1 {
			t.Errorf("%s: want star line last=%v, summary:\n%s", n, want, b)
		}
	}
}

// M7: a 404 on the baseline is a first run only when the base branch is
// readable; a 404 on the branch too (no permission, bad ref) fails closed.
func TestActionBaseline404(t *testing.T) {
	pr := map[string]string{"IN_PREV": "ai-subprocessors.json", "IN_FAIL": "true", "GITHUB_BASE_REF": "main"}
	out, _, err := runActionStep(t, pr, "contents/ai-subprocessors.json")
	if err != nil || !strings.Contains(out, "::warning::Nothing was compared") {
		t.Errorf("missing file on a readable branch, and no checkout to compare: a warning; err=%v out=%q", err, out)
	}
	out, _, err = runActionStep(t, pr, "contents/")
	if err == nil || !strings.Contains(out, "::error::could not read the baseline") {
		t.Errorf("404 on the branch must fail closed; err=%v out=%q", err, out)
	}
	pr["IN_REQUIRE"] = "true"
	out, _, err = runActionStep(t, pr, "contents/ai-subprocessors.json")
	if err == nil || !strings.Contains(out, "require-baseline") {
		t.Errorf("require-baseline: err=%v out=%q", err, out)
	}
}

// With no baseline file a pull request is compared with a scan of its base branch,
// fetched into a clone of its own.
func TestActionBaseScan(t *testing.T) {
	srv := t.TempDir()
	repo := filepath.Join(srv, "o", "r")
	if err := os.MkdirAll(filepath.Join(repo, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, repo, "a.py", "groq\n")
	write(t, filepath.Join(repo, "app"), "b.py", "none\n")
	for _, a := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "x"}} {
		cmd := exec.Command("git", append([]string{"-C", repo}, a...)...)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", a, err, b)
		}
	}
	// The fake lists the vendors named in the scanned folder. With --diff it prints what is new and exits 3 on --fail-on-added.
	fake := `#!/bin/bash
while [ $# -gt 0 ]; do case "$1" in --out) o="$2"; shift ;; --diff) d="$2"; shift ;; --fail-on-added) f=1 ;; --) p="$2"; shift ;; esac; shift; done
mkdir -p "$o"; rc=0
for v in groq openai; do if grep -rqs --exclude-dir=.git "$v" "$p"; then echo "$v" >> "$o/v"; fi; done
touch "$o/v"; echo '{"providers":[]}' > "$o/ai-subprocessors.json"
if [ -n "$d" ]; then while read -r v; do grep -qx "$v" "$(dirname "$d")/v" || { echo "added: $v"; [ -n "$f" ] && rc=3; }; done < "$o/v"; fi
exit $rc
`
	run := func(more map[string]string) (string, string, error) {
		env := map[string]string{"diasso": fake, "GITHUB_SERVER_URL": "file://" + srv, "GITHUB_BASE_REF": "main", "GH_TOKEN": "sekrit",
			"ws:.git": "x", "ws:a.py": "groq\n", "ws:c.py": "openai\n"}
		for k, v := range more {
			env[k] = v
		}
		return runActionStep(t, env, "contents/base.json")
	}
	out, gh, err := run(map[string]string{"IN_FAIL": "true"})
	if err == nil || !strings.Contains(out, "::error::New AI subprocessor: openai") || strings.Contains(out, "added: groq") || !strings.Contains(gh, "base-scan=true") {
		t.Errorf("a new vendor must fail the job: err=%v out=%q gh_output=%q", err, out, gh)
	}
	if strings.Contains(out, "sekrit") {
		t.Errorf("token printed: %q", out)
	}
	out, _, err = run(map[string]string{"IN_FAIL": "true", "ws:c.py": "none\n"})
	if err != nil || strings.Contains(out, "added:") {
		t.Errorf("nothing new passes: err=%v out=%q", err, out)
	}
	out, _, err = run(map[string]string{"IN_COMMENT": "true"})
	if err != nil || !strings.Contains(out, "added: openai") {
		t.Errorf("comment alone compares and passes: err=%v out=%q", err, out)
	}
	out, _, err = run(map[string]string{"IN_FAIL": "true", "IN_PREV": "base.json"})
	if err == nil || !strings.Contains(out, "added: openai") {
		t.Errorf("a baseline that is not there yet: err=%v out=%q", err, out)
	}
	out, _, err = run(map[string]string{"IN_FAIL": "true", "IN_PATH": "app", "ws:app/c.py": "groq\n"})
	if err == nil || !strings.Contains(out, "added: groq") {
		t.Errorf("only the scanned folder counts: err=%v out=%q", err, out)
	}
	out, _, err = run(map[string]string{"IN_FAIL": "true", "IN_PATH": "new", "ws:new/c.py": "groq\n"})
	if err == nil || !strings.Contains(out, "added: groq") {
		t.Errorf("a folder the pull request adds: err=%v out=%q", err, out)
	}
	out, gh, err = run(nil)
	if err != nil || strings.Contains(out, "compared") || strings.Contains(gh, "base-scan") {
		t.Errorf("a plain list needs no base scan: err=%v out=%q", err, out)
	}
	// Submodules that were not fetched are missing on both sides, so the comparison is fair. Fetched ones are only on one side.
	out, _, err = run(map[string]string{"IN_FAIL": "true", "ws:.gitmodules": ""})
	if err == nil || !strings.Contains(out, "added: openai") {
		t.Errorf("an empty .gitmodules must not stop the comparison: err=%v out=%q", err, out)
	}
	super := filepath.Join(srv, "super")
	for _, a := range [][]string{{"init", "-q", "-b", "main", super}, {"-C", super, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", repo, "sub"}} {
		if b, err := exec.Command("git", a...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", a, err, b)
		}
	}
	mods, _ := os.ReadFile(filepath.Join(super, ".gitmodules"))
	gitdir := "gitdir: " + super + "/.git\n"
	out, _, err = run(map[string]string{"IN_FAIL": "true", "ws:.git": gitdir, "ws:.gitmodules": string(mods)})
	if err == nil || !strings.Contains(out, "added: openai") {
		t.Errorf("a submodule that was not fetched: err=%v out=%q", err, out)
	}
	for name, more := range map[string]map[string]string{
		"submodules": {"IN_FAIL": "true", "ws:.git": gitdir, "ws:.gitmodules": string(mods), "ws:sub/.git": "gitdir: " + super + "/.git/modules/sub\n"},
		"unreadable": {"IN_FAIL": "true", "ws:.git": "gitdir: /nowhere\n", "ws:.gitmodules": string(mods)}, "outside": {"IN_FAIL": "true", "IN_PATH": "../ws"}, "no such branch": {"IN_FAIL": "true", "GITHUB_BASE_REF": "gone"}} {
		out, _, err = run(more)
		if err != nil || !strings.Contains(out, "::warning::Nothing was compared") {
			t.Errorf("%s: want a warning, err=%v out=%q", name, err, out)
		}
	}
}

// cyclonedx: true passes --cyclonedx and sets the output; off by default.
func TestActionCycloneDX(t *testing.T) {
	fake := `#!/bin/sh
for a; do [ "$a" = --cyclonedx ] && cdx=1; [ "$a" = --sarif ] && sarif=1; done
while [ "$1" != "--out" ]; do shift; done
mkdir -p "$2"
[ -n "$cdx" ] && echo '{}' > "$2/ai-bom.cdx.json"
[ -n "$sarif" ] && echo '{}' > "$2/ai-models.sarif"
exit 0
`
	_, ghOut, err := runActionStep(t, map[string]string{"diasso": fake, "IN_CDX": "true", "IN_SARIF": "true"})
	if err != nil || !strings.Contains(ghOut, "/ai-bom.cdx.json") || !strings.Contains(ghOut, "sarif=") {
		t.Errorf("cyclonedx and sarif on: err=%v gh_output=%q", err, ghOut)
	}
	_, ghOut, err = runActionStep(t, map[string]string{"diasso": fake})
	if err != nil || strings.Contains(ghOut, "cyclonedx=") || strings.Contains(ghOut, "sarif=") {
		t.Errorf("cyclonedx and sarif off: err=%v gh_output=%q", err, ghOut)
	}
}

// fail-on-ending goes to the scanner as a number, and exit 4 still hands out the reports and names the model.
func TestActionFailOnEnding(t *testing.T) {
	fake := "#!/bin/sh\necho \"args $*\"\necho 'ending: OpenAI stops serving gpt-4o.'\nexit 4\n"
	out, gh, err := runActionStep(t, map[string]string{"diasso": fake, "IN_ENDING": "30"})
	if err == nil || !strings.Contains(out, "--fail-on-ending 30") || !strings.Contains(out, "::error::OpenAI stops serving gpt-4o.") || !strings.Contains(gh, "out=") {
		t.Errorf("err %v\n%s\n%s", err, out, gh)
	}
	if out, _, err := runActionStep(t, map[string]string{"IN_ENDING": "30; id"}); err == nil || !strings.Contains(out, "must be a number") {
		t.Errorf("took a word for a number: %v %s", err, out)
	}
}
