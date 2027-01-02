package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"github.com/diasso-dev/diasso-scan/internal/scanner"
)

// errNewSubprocessor is returned by --fail-on-added when the diff adds a provider.
var errNewSubprocessor = errors.New("new AI subprocessor added since the previous inventory")

// errEnding is returned by --fail-on-ending when product code calls a model that stops in that time.
var errEnding = errors.New("the code calls a model that its vendor stops")

// githubURLRe: a GitHub repo address given where a folder is expected (owner, repo).
var githubURLRe = regexp.MustCompile(`^(?i:(?:https?://|git@|ssh://git@)?(?:www\.)?github\.com)[/:]([\w.-]+)/([\w.-]+?)(?:\.git)?(?:[/?#].*)?$`)

// runScanner scans a repository for AI/LLM providers and writes
// ai-subprocessors.json, AI-SUBPROCESSORS.md and ai-questionnaire-draft.md.
// Local only: it reads files and writes the reports, nothing else. The one
// network call is `push drata` (scanner_drata.go), run only when asked.
func runScanner(args []string, stdout io.Writer) error {
	// ponytail: `mcp` as the first word is the MCP server; scan a folder named
	// mcp as ./mcp.
	if len(args) > 0 && args[0] == "mcp" {
		return runMCP(args[1:], os.Stdin, stdout)
	}
	// `push drata` sends an earlier report to Drata: the only network call, opt-in.
	if len(args) > 0 && args[0] == "push" {
		return runPush(args[1:], stdout, os.Stderr)
	}
	// `end-date gpt-4o` looks up model ids and scans nothing; a folder of that name is ./end-date.
	if len(args) > 0 && args[0] == "end-date" {
		if len(args) == 1 || strings.HasPrefix(args[1], "-") {
			return errors.New("usage: end-date MODEL... (for example: end-date gpt-4o claude-sonnet-4-5)")
		}
		for _, m := range args[1:] {
			fmt.Fprintln(stdout, scanner.EndDate(m))
		}
		return nil
	}
	// `lint` prints the lines to change and writes no report; a folder of that name is ./lint.
	if len(args) > 0 && args[0] == "lint" {
		return runLint(args[1:], stdout)
	}
	fset := flag.NewFlagSet("diasso-scan", flag.ContinueOnError)
	version := fset.Bool("version", false, "print the version and exit")
	out := fset.String("out", "diasso-scan", "directory to write the reports into")
	repo := fset.String("repo", "", "repository name shown in the reports (default: the scanned directory name); github.com/owner/name with --commit links the evidence to GitHub")
	commit := fset.String("commit", "", "commit sha recorded in the reports")
	diff := fset.String("diff", "", "previous ai-subprocessors.json: also write ai-subprocessors-changes.md listing added/removed providers")
	cyclonedx := fset.Bool("cyclonedx", false, "also write "+scanner.CycloneDXName+", a CycloneDX 1.6 AI-BOM (vendors as services, models, AI packages, with file:line evidence)")
	sarif := fset.Bool("sarif", false, "also write "+scanner.SARIFName+", the lines that call a model with an end date, for GitHub code scanning")
	failOnAdded := fset.Bool("fail-on-added", false, "with --diff, exit 3 when a provider was added, as a subprocessor, unlisted endpoint or customer-key provider (CI change-notice gate)")
	failOnEnding := fset.Int("fail-on-ending", -1, "exit 4 when product code calls a model that its vendor stops within this many `days`, or already stopped (0: only those past their date)")
	fset.Usage = func() {
		fmt.Fprintf(fset.Output(), "Usage: diasso-scan [PATH] [flags]\n\nScans PATH (default: the current directory) and writes the reports into --out.\nSubcommands: end-date MODEL... (when a vendor stops a model), lint (only the lines that call a model that stops; see lint -h), mcp (MCP server), push drata (send the report to Drata; see push drata -h).\n\nFlags:\n")
		fset.PrintDefaults()
	}
	var ignore globList
	fset.Var(&ignore, "ignore", "skip paths whose repo-relative path matches this shell glob (path.Match; a matching directory skips its subtree); repeatable and comma-separated")
	// Accept flags after the path too (`diasso-scan . --out x`).
	var pos []string
	for rest := args; ; {
		if err := fset.Parse(rest); err != nil {
			return err
		}
		if fset.NArg() == 0 {
			break
		}
		pos = append(pos, fset.Arg(0))
		rest = fset.Args()[1:]
	}
	toolVersion := buildVersion()
	if *version {
		fmt.Fprintf(stdout, "diasso-scan %s\n", toolVersion)
		return nil
	}
	if *failOnAdded && *diff == "" {
		return errors.New("--fail-on-added needs --diff PREVIOUS.json")
	}
	if *failOnEnding < -1 {
		return errors.New("--fail-on-ending needs a number of days, 0 or more")
	}
	if len(pos) > 1 {
		return fmt.Errorf("one path at most, got %d", len(pos))
	}
	root := "."
	if len(pos) == 1 {
		root = pos[0]
	}
	abs, err := scanRoot(root)
	if err != nil {
		return err
	}
	if err := ignore.check(); err != nil {
		return err
	}
	var prev *scanner.Inventory
	if *diff != "" { // read before writing: --diff may point into --out
		if prev, err = scanner.ReadJSON(*diff); err != nil {
			return err
		}
	}
	// The default --out collides with the release binary when both sit in one
	// folder (curl + tar, then `./diasso-scan .`): write next to it instead.
	outSet := false
	fset.Visit(func(f *flag.Flag) { outSet = outSet || f.Name == "out" })
	if fi, err := os.Stat(*out); !outSet && err == nil && !fi.IsDir() {
		*out = "diasso-scan-report"
		fmt.Fprintf(os.Stderr, "diasso-scan: ./diasso-scan is a file (the binary?), so the reports go to ./%s\n", *out)
	}
	// Never inventory the report directory itself.
	if outAbs, err := filepath.Abs(*out); err == nil {
		if rel, err := filepath.Rel(abs, outAbs); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			ignore = append(ignore, filepath.ToSlash(rel))
		}
	}
	if home, _ := os.UserHomeDir(); abs == filepath.Dir(abs) || abs == home {
		fmt.Fprintf(os.Stderr, "diasso-scan: warning: %s is not a repository; scanning every file below it can take hours\n", abs)
	}
	var seen atomic.Int64
	every := 30 * time.Second // off a terminal (CI, pipes) too, so a long scan never looks hung
	if st, err := os.Stderr.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		every = 5 * time.Second // ponytail: char device = terminal (or /dev/null, where the lines are harmless)
	}
	stop := progress(os.Stderr, every, &seen)
	inv, err := scanner.ScanProgress(abs, ignore, &seen)
	stop()
	if err != nil {
		return err
	}
	inv.Repo, inv.Commit, inv.ToolVersion = *repo, *commit, toolVersion
	if inv.Repo == "" {
		inv.Repo = filepath.Base(abs)
	}
	if err := scanner.WriteAll(abs, *out, inv); err != nil {
		return err
	}
	for _, x := range []struct {
		on    bool
		name  string
		write func(io.Writer) error
	}{
		{*cyclonedx, scanner.CycloneDXName, func(w io.Writer) error { return scanner.WriteCycloneDX(w, inv) }},
		{*sarif, scanner.SARIFName, func(w io.Writer) error { return scanner.WriteSARIF(w, inv, inGitRepo(abs)) }},
	} {
		if x.on {
			if err := scanner.WriteFile(*out, x.name, x.write); err != nil {
				return err
			}
		} else if fi, err := os.Lstat(filepath.Join(*out, x.name)); err == nil && fi.Mode().IsRegular() {
			// a file from an earlier run would contradict this report
			if err := os.Remove(filepath.Join(*out, x.name)); err != nil {
				return err
			}
		}
	}
	if onTerminal(stdout) { // people only: pipes, CI logs and the Action's parsed output stay as they were
		defer fmt.Fprintln(stdout, feedbackHint)
	}
	subs, check, byok, width, atWidth := 0, 0, 0, 32, 0
	for _, p := range inv.Providers {
		if p.Subprocessor {
			width = max(width, len(p.Name))
			if n := len(scanner.FirstEvidence(inv, p.ID)); n <= 48 { // a longer path just pushes its own row
				atWidth = max(atWidth, n)
			}
		}
	}
	for _, p := range inv.Providers {
		switch {
		case p.Tier == scanner.TierCustomerKey:
			byok++
		case !p.Subprocessor && p.Tier != scanner.TierCalled && p.Kind != "framework" && p.Kind != "self-hosted" && !scanner.IsLocal(p.ID):
			check++
		}
		if p.Subprocessor {
			subs++
			models := strings.Join(p.Models, ", ")
			if models == "" {
				models = "-"
			}
			fmt.Fprintf(stdout, "%-*s %4d refs  %-*s  %s\n", width, p.Name, p.Evidence, atWidth, scanner.FirstEvidence(inv, p.ID), models)
		}
	}
	skipped := ""
	if inv.SkippedByType > 0 {
		skipped = fmt.Sprintf(" (%d skipped by type)", inv.SkippedByType)
	}
	found := "No AI vendor calls found"
	if subs > 0 {
		found = "Your code calls " + plural(subs, "AI vendor")
	}
	if check > 0 {
		found += fmt.Sprintf(", %d more to check by hand", check)
	}
	if byok > 0 {
		found += fmt.Sprintf(", %d only with your customer's own key", byok)
	}
	fmt.Fprintf(stdout, "%s. %s scanned%s. Reports are in %s, start with AI-SUBPROCESSORS.md\n", found, plural(inv.FilesScanned, "file"), skipped, *out)
	for _, p := range inv.Providers {
		for _, s := range p.Shutdowns { // stderr: the Action parses stdout
			fmt.Fprintf(os.Stderr, "diasso-scan: note: %s\n", s.Text)
		}
	}
	var ending error
	if *failOnEnding >= 0 {
		for _, text := range scanner.Ending(inv, *failOnEnding) {
			fmt.Fprintf(stdout, "ending: %s\n", text)
			ending = errEnding
		}
	}
	starHint(os.Stderr, subs)
	if inv.SizeLimited > 0 {
		fmt.Fprintf(os.Stderr, "diasso-scan: warning: %d file(s) over the size limits were skipped or cut short, so AI use in them may be missing: %s (see truncated in ai-subprocessors.json)\n", inv.SizeLimited, strings.ReplaceAll(strings.Join(scanner.SizeSkipped(inv, 3), ", "), "`", ""))
	}
	if n := inv.SkippedBinary + inv.Unreadable; n > 0 {
		fmt.Fprintf(os.Stderr, "diasso-scan: warning: %d unreadable, %d skipped as binary content; AI use in them is not in the report (see truncated in ai-subprocessors.json)\n", inv.Unreadable, inv.SkippedBinary)
	}
	changes := filepath.Join(*out, "ai-subprocessors-changes.md")
	if prev == nil { // a stale changes file would contradict this report (QA-1219 L2)
		if fi, err := os.Lstat(changes); err == nil && fi.Mode().IsRegular() {
			if err := os.Remove(changes); err != nil {
				return err
			}
		}
		return ending
	}
	if n := scanner.VersionNote(prev, inv); n != "" {
		fmt.Fprintf(os.Stderr, "diasso-scan: note: %s\n", n)
	}
	ch := scanner.Diff(prev, inv)
	if err := scanner.WriteFile(*out, "ai-subprocessors-changes.md", func(w io.Writer) error { return scanner.WriteChanges(w, prev, inv, ch) }); err != nil {
		return err
	}
	added := false
	for _, c := range ch {
		fmt.Fprintf(stdout, "%s: %s %s\n", c.OpText(), c.Provider.Name, strings.Join(c.Models, " "))
		added = added || strings.HasPrefix(c.Op, "added") && !c.Reclassified
	}
	if len(ch) == 0 {
		fmt.Fprintln(stdout, "no AI subprocessor changes")
	}
	if added && *failOnAdded {
		return errNewSubprocessor
	}
	return ending
}

// scanRoot is the absolute path of the folder to scan.
func scanRoot(root string) (string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(abs); err != nil && githubURLRe.MatchString(root) {
		return "", fmt.Errorf("this scans a folder on your disk. For a public GitHub repo, open %s", githubURLRe.ReplaceAllString(root, "https://diasso.dev/scan/?repo=$1/$2"))
	} else if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%s: no such path", root)
	} else if err != nil {
		return "", err
	} else if !st.IsDir() {
		return "", fmt.Errorf("%s: not a directory", root)
	}
	return abs, nil
}

// check turns the globs into slash paths: report paths are always slash paths, and path.Match reads `\` as an
// escape, so a Windows-style `app\api\*` would silently match nothing.
func (ignore globList) check() error {
	for i, g := range ignore {
		ignore[i] = strings.ReplaceAll(g, `\`, "/")
		if _, err := path.Match(ignore[i], ""); err != nil {
			return fmt.Errorf("--ignore %q: %v", g, err)
		}
	}
	return nil
}

// releaseVersion overrides the stamped version: scripts/regen_examples.sh
// builds with -ldflags "-X main.releaseVersion=vX.Y.Z" so the example reports
// carry the version they are released with.
var releaseVersion string

// lastRelease is the newest released version; bump it in every release (see
// the checklist in scripts/build_scanner_export.sh). pre-commit builds the
// hook from a tagless shallow clone, so Go stamps a pseudo-version
// (v0.0.0-20261223075945-1b2c34060b76); the header shows this instead.
const lastRelease = "v0.5.50"

// pseudoRe: a Go pseudo-version (vX.Y.Z-[pre.]yyyymmddhhmmss-<12 hex>).
var pseudoRe = regexp.MustCompile(`^v\d+\.\d+\.\d+-(?:[\w.]+\.)?(?:0\.)?\d{14}-[0-9a-f]{12}(?:\+dirty)?$`)

// buildVersion is the module version go install / the release build stamped.
func buildVersion() string {
	if releaseVersion != "" {
		return releaseVersion
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return stampedVersion(bi.Main.Version)
	}
	return "(devel)"
}

// stampedVersion maps a pseudo-version to lastRelease and keeps a tag as is.
func stampedVersion(v string) string {
	if pseudoRe.MatchString(v) {
		return lastRelease
	}
	return v
}

// runMCP serves the scanner as MCP tools on stdin/stdout. dirs are the
// directories the tools may scan (default: the working directory); the
// client's MCP roots are allowed too.
func runMCP(dirs []string, stdin io.Reader, stdout io.Writer) error {
	for _, d := range dirs {
		if strings.HasPrefix(d, "-") {
			fmt.Fprintf(os.Stderr, "Usage: diasso-scan mcp [DIR...]\n\nRuns an MCP server on stdio for coding agents (Claude Code, Cursor, VS Code).\nTools: scan_ai_vendors, ai_subprocessor_table, ai_questionnaire_draft, ai_bom, model_end_date.\nDIR: directories the tools may scan (default: the current directory). Read-only.\n")
			if d == "-h" || d == "-help" || d == "--help" {
				return nil
			}
			return fmt.Errorf("mcp: unknown flag %s", d)
		}
	}
	if len(dirs) == 0 { // the working directory, unless the client started us in / or $HOME (then only its MCP roots)
		wd, _ := os.Getwd()
		if home, _ := os.UserHomeDir(); wd != "" && wd != filepath.Dir(wd) && wd != home {
			dirs = []string{wd}
		}
	}
	if onTerminal(os.Stdin) {
		fmt.Fprintln(os.Stderr, "diasso-scan: MCP server on stdio, waiting for a client (Ctrl-D to quit). To scan a folder named mcp, run: diasso-scan ./mcp")
	}
	return scanner.ServeMCP(stdin, stdout, dirs, buildVersion())
}

// feedbackHint is the last stdout line of a scan run on a terminal.
const feedbackHint = "Wrong or missing row? https://github.com/diasso-dev/diasso-scan/issues/new?template=wrong-row.yml"

// starText is the one star ask, on stderr after the summary of a scan that
// found an AI vendor.
const starText = "If this was useful, a star helps other people find it: https://github.com/diasso-dev/diasso-scan"

// starHint prints starText to w for a person at a terminal: never when the
// scan found no AI vendor, in CI, piped, or with DIASSO_NO_STAR set. The MCP
// server and push drata never reach it. No network, no state file.
func starHint(w io.Writer, vendors int) {
	if vendors > 0 && os.Getenv("CI") == "" && os.Getenv("DIASSO_NO_STAR") == "" && onTerminal(w) {
		fmt.Fprintln(w, starText)
	}
}

// onTerminal reports whether w is a terminal; a var so tests can fake one.
// Same char-device check as the progress interval (main.go's isTTY is not in
// the public export). ponytail: /dev/null counts too, where the line is harmless.
var onTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// plural returns "1 file", "2 files".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// progress prints a line to w every interval until the returned stop is
// called, so a long scan on a big repo does not look hung.
func progress(w io.Writer, every time.Duration, files *atomic.Int64) (stop func()) {
	start := time.Now()
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				fmt.Fprintf(w, "diasso-scan: still scanning, %d files read in %s\n", files.Load(), time.Since(start).Round(time.Second))
			}
		}
	}()
	return func() { close(done); <-finished }
}

// inGitRepo is dir's path from the root of its git checkout, "" when it is the root or not in one.
func inGitRepo(dir string) string {
	for root := dir; ; root = filepath.Dir(root) {
		if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
			rel, _ := filepath.Rel(root, dir)
			return filepath.ToSlash(rel)
		}
		if root == filepath.Dir(root) {
			return ""
		}
	}
}
