package scanner

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// WriteJSON writes the machine-readable inventory.
func WriteJSON(w io.Writer, inv *Inventory) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(inv)
}

// ReadJSON loads a previous inventory (for diff mode).
func ReadJSON(p string) (*Inventory, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var inv Inventory
	if err := json.Unmarshal(b, &inv); err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	if inv.Schema != Schema {
		return nil, fmt.Errorf("%s: schema %q, want %q", p, inv.Schema, Schema)
	}
	return &inv, nil
}

// ErrSymlink is returned when an output path is a symlink: a committed link
// could otherwise redirect the report write outside the workspace.
var ErrSymlink = errors.New("refusing to write through a symlink")

// SafeDir creates dir, refusing it (and every component below root, when dir
// is inside root) if any of them is a symlink or a Windows junction. root may
// be "".
func SafeDir(root, dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	l := ""
	if isLink(abs) {
		l = abs
	} else if r, err := filepath.Abs(root); root != "" && err == nil {
		l = linkBelow(r, abs)
	}
	if l != "" {
		return fmt.Errorf("%s: %w", l, ErrSymlink)
	}
	return os.MkdirAll(abs, 0o755)
}

// isLink: p is a symlink, or a junction (mount point) on Windows, which Go
// 1.23+ reports as irregular, not as a symlink. Other irregular directories
// (OneDrive folders carry a cloud reparse tag) keep ModeDir and are fine.
func isLink(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && (fi.Mode()&os.ModeSymlink != 0 || fi.Mode()&os.ModeIrregular != 0 && !fi.IsDir())
}

// linkBelow returns the first component of p below dir that is a link (see
// isLink), or "" if there is none or p is not inside dir. dir itself is not
// checked.
func linkBelow(dir, p string) string {
	rel, err := filepath.Rel(dir, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	for _, c := range strings.Split(rel, string(filepath.Separator)) {
		dir = filepath.Join(dir, c)
		if isLink(dir) {
			return dir
		}
	}
	return ""
}

// samePath: a and b name the same path (case-insensitive on Windows, where
// filepath.Rel is).
func samePath(a, b string) bool {
	rel, err := filepath.Rel(a, b)
	return err == nil && rel == "."
}

// WriteFile writes dir/name through a temp file in dir and a rename, so an
// interrupt or a full disk never leaves a half-written report (QA-1219 L3). A
// symlink or any non-regular file at that path is refused.
func WriteFile(dir, name string, fn func(io.Writer) error) error {
	p := filepath.Join(dir, name)
	if fi, err := os.Lstat(p); err == nil && !fi.Mode().IsRegular() {
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: %w", p, ErrSymlink)
		}
		return fmt.Errorf("%s: not a regular file", p)
	}
	f, err := os.CreateTemp(dir, "."+name+".tmp*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // no-op after the rename
	err = fn(f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o644)
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), p) // rename replaces a symlink itself, never its target
}

// WriteAll writes the three outputs into dir (see SafeDir for root).
func WriteAll(root, dir string, inv *Inventory) error {
	if err := SafeDir(root, dir); err != nil {
		return err
	}
	for _, o := range []struct {
		name string
		fn   func(io.Writer, *Inventory) error
	}{{"ai-subprocessors.json", WriteJSON}, {"AI-SUBPROCESSORS.md", WritePage}, {"ai-questionnaire-draft.md", WriteQuestionnaire}} {
		if err := WriteFile(dir, o.name, func(w io.Writer) error { return o.fn(w, inv) }); err != nil {
			return err
		}
	}
	return nil
}

var flagText = map[string]string{
	"store:false":             "store=false requested",
	"responses-store-default": "Responses API call without store=false: OpenAI stores responses by default (30 days) unless the account has zero data retention",
	"store:true":              "store=true (vendor keeps responses)",
	"zdr-requested":           "zero data retention requested",
	"fine-tune-upload":        "fine-tuning job (data sent for training a custom model)",
	"batch-upload":            "batch job (inputs held by vendor until processed)",
	"file-upload":             "file upload to vendor",
	"provider-side-storage":   "vendor-side storage (assistants / vector stores)",
	"end-user-id":             "end-user id sent",
	"streaming":               "streaming",
	"tool-calling":            "tool / function calling",
	"plaintext-http":          "non-TLS (http://) endpoint",
	"file-upload:fine-tune":   "file uploaded for fine-tuning",
	"file-upload:batch":       "file uploaded for batch processing",
	"file-upload:assistants":  "file uploaded for assistants (stored by vendor)",
	"file-upload:user_data":   "file uploaded (user_data, stored by vendor)",
	"file-upload:vision":      "image file uploaded",
	"file-upload:evals":       "file uploaded for evals",
	"file-or-image-input":     "file / image input",
	"tenant-scoped":           "tenant / namespace filter in call",
	"no-approval":             "tool approval set to never",
	"feedback-to-vendor":      "feedback sent to vendor",
	"trace-inputs-hidden":     "set to leave prompts out of traces",
	"trace-outputs-hidden":    "set to leave answers out of traces",
	"trace-mask":              "own function edits trace text (check what it removes)",
	"trace-hide-ignored":      "hide setting has a value the SDK ignores, so the text is still sent (use lowercase true)",
	"model-kept-30d":          "Claude Opus 5.6, Fable 5 or Mythos 5: prompts are kept for about 30 days unless you are approved for zero data retention on that model",
	"train-default":           "no mip_opt_out=true in code: Deepgram keeps these requests and trains on them by default",
	"train-opt-out":           "training opt-out sent (mip_opt_out=true; it counts per request, so check every call has it)",
	"train-opt-out-var":       "mip_opt_out is set from a variable (Deepgram trains on the request unless it is true)",
}

// trainFlags say whether a request opts out of a vendor's training program.
var trainFlags = []string{"train-default", "train-opt-out", "train-opt-out-var"}

// traceFlags are the tracing vendors' settings for leaving the text out.
var traceFlags = []string{"trace-inputs-hidden", "trace-outputs-hidden", "trace-mask", "trace-hide-ignored"}

// retentionFlags are the flags that answer "is data stored / trained on".
var retentionFlags = []string{"store:false", "store:true", "responses-store-default", "zdr-requested", "fine-tune-upload", "batch-upload", "provider-side-storage", "model-kept-30d",
	"file-upload", "file-upload:fine-tune", "file-upload:batch", "file-upload:assistants", "file-upload:user_data", "file-upload:vision", "file-upload:evals"}

var kindLabel = map[string]string{"llm": "LLM / AI API", "web": "Web search / scraping", "vector-db": "Vector database", "observability": "LLM tracing", "framework": "Library", "self-hosted": "Self-hosted", "sandbox": "Agent sandbox / hosting"}

// storeText: responses-store-default where it isn't OpenAI's own API. Read 2026-12-31:
// https://learn.microsoft.com/en-us/azure/foundry/openai/how-to/responses ("By default, response data is retained for 30 days.")
// https://docs.aws.amazon.com/bedrock/latest/userguide/bedrock-mantle.html ("When store is true (the default), Amazon Bedrock retains the response, including the input and output, for 30 days.")
var storeText = map[string]string{
	"azure-openai": "Azure keeps responses for 30 days by default",
	"bedrock":      "Amazon Bedrock stores responses by default (30 days), in your AWS account's project",
}

// ft: the text for a flag on a provider's row.
func ft(f, provider string) string {
	if f == "responses-store-default" && provider != "openai" {
		t := storeText[provider]
		if t == "" {
			t = "check whether this vendor stores responses by default"
		}
		return "Responses API call without store=false: " + t
	}
	if t, ok := flagText[f]; ok {
		return t
	}
	return f
}

func orNot(s []string) string {
	if len(s) == 0 {
		return "not set in code"
	}
	return strings.Join(s, ", ")
}

func cell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

// ref: an evidence item's file:line, a link to that line at the scanned
// commit when blobURL knows where the file lives.
func ref(f Finding, base string) string {
	at := f.File
	if f.Line > 0 {
		at = fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	if base == "" {
		return mdCode(at)
	}
	parts := strings.Split(f.File, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p) // ( ) < > and spaces too, so a file name cannot end the link
	}
	u := base + strings.Join(parts, "/")
	if f.Line > 0 {
		u += "#L" + strconv.Itoa(f.Line)
	}
	return "[" + mdCode(at) + "](" + u + ")"
}

var (
	ghNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	shaRe    = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
)

// blobURL: where the scanned files live at the scanned commit, when the report
// names a GitHub repo (--repo github.com/owner/name, as the Action passes) and
// a commit sha. "" for other hosts and local scans: evidence stays plain text.
// ponytail: GitHub only; GitLab and others have their own URL shapes.
func blobURL(inv *Inventory) string {
	r := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(inv.Repo, "https://"), "http://"), ".git")
	rest, ok := strings.CutPrefix(r, "github.com/")
	owner, name, two := strings.Cut(rest, "/")
	if !ok || !two || !ghNameRe.MatchString(owner) || !ghNameRe.MatchString(name) || name == "." || name == ".." || !shaRe.MatchString(inv.Commit) {
		return ""
	}
	return "https://github.com/" + owner + "/" + name + "/blob/" + inv.Commit + "/"
}

// mdPath escapes control and format characters (newlines, bidi overrides
// such as U+202E) with strconv.Quote, so a hostile file name cannot inject
// headings or reorder text. Other characters are kept: the path stays real.
func mdPath(p string) string {
	if strings.IndexFunc(p, func(r rune) bool { return r < 0x20 || r == 0x7f || unicode.Is(unicode.Cf, r) }) >= 0 {
		p = strconv.Quote(p)
	}
	return p
}

// mdCode: a path as a code span, so raw HTML and link syntax in a file name
// render as text. A name with backticks gets a longer fence (CommonMark),
// so it cannot close the span; "|" is kept (no path is put in a table).
func mdCode(p string) string {
	p = mdPath(p)
	longest, run := 0, 0
	for i := 0; i < len(p); i++ {
		if p[i] == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	if longest == 0 {
		return "`" + p + "`"
	}
	fence := strings.Repeat("`", longest+1)
	return fence + " " + p + " " + fence
}

// tierLabel: the tier as shown in the Markdown reports.
func tierLabel(t string) string {
	return map[string]string{TierCalled: "Called in code", TierMentioned: "Mentioned only", TierUnlisted: "Unlisted endpoint", TierCustomerKey: "Customer key"}[t]
}

func mdPaths(ps []string) string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = mdCode(p)
	}
	return strings.Join(out, ", ")
}

func evidenceFor(inv *Inventory, keep func(Finding) bool) []Finding {
	var out []Finding
	for _, f := range inv.Findings {
		if keep(f) {
			out = append(out, f)
		}
	}
	return out
}

func hasFlag(f Finding, flags ...string) bool {
	for _, x := range flags {
		if contains(f.Flags, x) || (f.Kind == "flag" && f.Match == x) {
			return true
		}
	}
	return false
}

func describe(f Finding) string {
	f.Match = strings.NewReplacer("`", "'", "\n", " ", "\r", " ").Replace(f.Match)
	switch f.Kind {
	case "import":
		return "imports `" + f.Match + "`"
	case "dependency":
		return "declares dependency `" + f.Match + "`"
	case "env":
		return "reads env var `" + f.Match + "`"
	case "endpoint":
		return "endpoint `" + f.Match + "`"
	case "host":
		if f.site {
			return "vendor site `" + f.Match + "` (login, console or docs, not an AI API call)"
		}
		return "host string `" + f.Match + "` (not a request)"
	case "vendor-call":
		if f.lcKw {
			return "`" + f.Match + "` (LangChain sends to this provider)"
		}
		if f.espKw {
			return "`" + f.Match + "` (Esperanto sends to this provider)"
		}
		return "`" + f.Match + "`"
	case "model":
		if f.byCall {
			return "model `" + f.Match + "` (the default of a setting, your LLM library sends to this provider)"
		}
		if f.liteRoute {
			return "model `" + f.Match + "` (LiteLLM sends to this provider)"
		}
		if f.lcRoute {
			return "model `" + f.Match + "` (LangChain sends to this provider)"
		}
		if f.pydRoute {
			return "model `" + f.Match + "` (Pydantic AI sends to this provider)"
		}
		if f.msRoute {
			return "model `" + f.Match + "` (Mastra sends to this provider)"
		}
		if f.setRoute {
			return "model `" + f.Match + "` (your code asks this provider for it by default)"
		}
		return "model `" + f.Match + "`"
	case "region":
		return "region `" + f.Match + "`"
	case "flag":
		return ft(f.Match, f.Provider)
	case "prompt-logging":
		if contains(f.Flags, "trace") {
			return "trace export includes `" + f.Match + "`"
		}
		return "logger call includes `" + f.Match + "`"
	case "prompt-field":
		return "prompt interpolates `" + f.Match + "`"
	case "hardcoded-key":
		return f.Match + " (value not shown)"
	case "lockfile", "codeowners", "dependency-updater":
		return f.Kind
	}
	if appLevel[f.Kind] {
		return f.Kind + ": `" + f.Match + "`"
	}
	s := "`" + f.Match + "`"
	if f.Purpose != "" {
		s += " (" + f.Purpose + ")"
	}
	if f.Model != "" {
		s += ", model `" + f.Model + "`"
	}
	var fl []string
	for _, x := range f.Flags {
		fl = append(fl, ft(x, f.Provider))
	}
	if len(fl) > 0 {
		s += "; " + strings.Join(fl, "; ")
	}
	return s
}

func title(inv *Inventory) string {
	if inv.Repo != "" {
		return inv.Repo
	}
	return "this repository"
}

// skippedText: ", 12 skipped by type" when files were not read because of
// their type (Markdown, images, formats the scanner does not parse).
func skippedText(inv *Inventory) string {
	s := ""
	if inv.SkippedByType > 0 {
		s = fmt.Sprintf(", %d skipped by type", inv.SkippedByType)
	}
	if inv.SkippedBinary > 0 {
		s += fmt.Sprintf(", %d skipped as binary", inv.SkippedBinary)
	}
	if inv.Unreadable > 0 {
		s += fmt.Sprintf(", %d unreadable", inv.Unreadable)
	}
	return s
}

// notRead splits the truncated list: paths the scan could not read or
// skipped as binary (listed in the header, QA-1219 M2/M3) and the rest.
func notRead(inv *Inventory) (paths []string, sizeLimited int) {
	for _, t := range inv.Truncated {
		if p, ok := strings.CutSuffix(t, ": skipped, binary content"); ok {
			paths = append(paths, mdCode(p)+" (binary)")
		} else if p, _, ok := strings.Cut(t, ": unreadable ("); ok {
			paths = append(paths, mdCode(p)+" (unreadable)")
		} else {
			sizeLimited++
		}
	}
	return paths, sizeLimited
}

// SizeSkipped: up to n files the size limits skipped or cut short, in walk
// order (S1: a 1 MB provider catalog skipped without a name hid the app's
// headline vendor).
func SizeSkipped(inv *Inventory, n int) []string {
	var out []string
	for _, t := range inv.Truncated {
		for _, why := range []string{": skipped, larger than", ": skipped, data file larger than", ": skipped, more than", ": cut short ("} {
			if i := strings.LastIndex(t, why); i > 0 && len(out) < n {
				out = append(out, mdCode(t[:i]))
				break
			}
		}
	}
	return out
}

func header(w *strings.Builder, inv *Inventory, what string) {
	fmt.Fprintf(w, "# %s: %s\n\n", what, title(inv))
	src := "Generated by `diasso-scan`"
	if inv.ToolVersion != "" {
		src += " " + inv.ToolVersion
	}
	src += " (rules version " + strconv.Itoa(inv.RulesVersion) + ") from source code"
	if inv.Commit != "" {
		src += " at commit `" + inv.Commit + "`"
	}
	fmt.Fprintf(w, "> %s (%d files scanned%s). **Draft: verify before you send or publish.**\n>\n> %s\n", src, inv.FilesScanned, skippedText(inv), inv.Disclaimer)
	paths, sized := notRead(inv)
	if inv.SizeLimited > sized { // truncated lists 100 at most
		sized = inv.SizeLimited
	}
	if sized > 0 {
		fmt.Fprintf(w, ">\n> Size limits: %d file(s) were skipped or cut short, so AI use in them may be missing (%s); see `truncated` in ai-subprocessors.json and check them by hand.\n", sized, strings.Join(SizeSkipped(inv, 3), ", "))
	}
	if n := inv.SkippedBinary + inv.Unreadable; n > 0 {
		more := ""
		if n > len(paths) {
			more = fmt.Sprintf(" and %d more", n-len(paths))
		}
		fmt.Fprintf(w, ">\n> **Not read:** %d file(s) or folder(s) could not be read or look binary, so AI use in them is not in this report: %s%s. Check them by hand.\n", n, strings.Join(paths, ", "), more)
	}
	if len(inv.ExternalAI) > 0 {
		fmt.Fprintf(w, ">\n> **AI code outside this repo:** LLM requests may go through a dependency whose code is not in this repository (%s). The vendors it calls are not in this report: check that package.\n", mdPaths(inv.ExternalAI))
	}
	if n := llmSubprocessors(inv); n >= selectableAt {
		fmt.Fprintf(w, ">\n> **%d LLM vendors are called in code.** An app that lets an admin or user pick the provider lists every provider it supports. This is what the code can send data to, not what one deployment uses: keep the ones your deployment enables.\n", n)
	}
	if s := sampleNote(inv); s != "" {
		fmt.Fprintf(w, ">\n> %s\n", s)
	}
	if u := unanalysedText(inv); u != "" {
		fmt.Fprintf(w, ">\n> **Incomplete:** %s were not analysed (the scanner reads Python and Jupyter notebooks, JavaScript / TypeScript with Svelte, Vue and Astro components, Go, Ruby, Rust, Java, Kotlin, C#, PHP, Swift, C and C++). AI vendors called from those files are not in this report.\n", u)
	}
	w.WriteString("\n")
}

// sampleNote: when most vendor references sit in sample / dev paths
// (openai-cookbook: OpenAI 1,710 refs, all under examples/), say so, so that
// a short "called in code" list is not read as the repo's whole story.
func sampleNote(inv *Inventory) string {
	dev, total := map[string]int{}, 0
	nDev := 0
	for _, f := range inv.Findings {
		if f.Provider == "" {
			continue
		}
		total++
		if f.Dev {
			nDev++
			dev[f.Provider]++
		}
	}
	if nDev*2 <= total {
		return ""
	}
	var called, samples []string
	var ms []Provider
	for _, p := range inv.Providers {
		switch {
		case p.Subprocessor:
			called = append(called, p.Name)
		case dev[p.ID] > 0:
			ms = append(ms, p)
		}
	}
	sort.SliceStable(ms, func(a, b int) bool { return dev[ms[a].ID] > dev[ms[b].ID] })
	for i, p := range ms {
		if i == 3 {
			samples = append(samples, fmt.Sprintf("%d more", len(ms)-3))
			break
		}
		samples = append(samples, fmt.Sprintf("%s (%s refs)", p.Name, commas(dev[p.ID])))
	}
	s := fmt.Sprintf("**Most references (%s of %s) are in examples, docs, scripts or other sample / dev paths**, which count as Mentioned only. Product code calls: %s.",
		commas(nDev), commas(total), strings.Join(append(called, "none")[:max(len(called), 1)], ", "))
	if len(samples) > 0 {
		s += " Mentioned in samples: " + strings.Join(samples, ", ") + "."
	}
	return s
}

// commas: 1710 -> "1,710".
func commas(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// selectableAt: from this many LLM subprocessors the code is almost surely a
// provider picker (bench bug 10). ponytail: a count, not a per-vendor
// "selectable vs active by default" reading of the provider switch.
const selectableAt = 8

func llmSubprocessors(inv *Inventory) (n int) {
	for _, p := range inv.Providers {
		if p.Subprocessor && p.Kind == "llm" {
			n++
		}
	}
	return n
}

// unanalysedText: "312 Ruby files, 4 Java files", or "".
func unanalysedText(inv *Inventory) string {
	var langs []string
	for l := range inv.Unanalysed {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	for i, l := range langs {
		langs[i] = fmt.Sprintf("%d %s file(s)", inv.Unanalysed[l], l)
	}
	return strings.Join(langs, ", ")
}

// undetermined: most source code is in languages the scanner does not read,
// so "nothing found" is not an answer.
func undetermined(inv *Inventory) bool {
	n := 0
	for _, c := range inv.Unanalysed {
		n += c
	}
	return n > inv.CodeFiles
}

const notDetermined = "Not determined: most source files are in languages the scanner does not analyse (see the note at the top). Answer from your own inventory."

// unconfirmed lists the lower tiers: providers only mentioned in code, and
// client calls to endpoints whose vendor is not known.
func unconfirmed(inv *Inventory) []Provider {
	var out []Provider
	for _, p := range inv.Providers {
		if p.Tier != TierCalled && p.Tier != TierCustomerKey && p.Kind != "framework" && p.Kind != "self-hosted" && !IsLocal(p.ID) {
			out = append(out, p)
		}
	}
	return out
}

func unconfirmedLine(p Provider) string {
	if p.Tier == TierUnlisted {
		return p.Name + " (client call in " + mdPaths(p.Files) + ")"
	}
	return p.Name + " (" + p.Reason + ")"
}

// writeUnconfirmed is the "check these" section shared by both reports.
func writeUnconfirmed(w *strings.Builder, inv *Inventory) {
	uc := unconfirmed(inv)
	if len(uc) == 0 {
		return
	}
	w.WriteString("## Found in code but not called in code: check each before you publish\n\n")
	w.WriteString("These are not in the subprocessor list. An unlisted endpoint receives data, but the code does not show who runs it: name the vendor. A provider that is only mentioned (model ids, env names, host strings, imports without a client call, or eval / example code) may not receive any data: confirm or drop it.\n\n")
	// Unlisted hosts that all come from one file (a provider catalog: fabric's
	// providers_config.go has ~45) share one row, so the list stays readable.
	// ponytail: 3+ hosts in the same single file; the JSON keeps one row each.
	byFile := map[string][]string{}
	for _, p := range uc {
		if p.Tier == TierUnlisted && len(p.Files) == 1 && p.ID != configEndpoint {
			byFile[p.Files[0]] = append(byFile[p.Files[0]], strings.TrimPrefix(p.ID, "endpoint:"))
		}
	}
	for _, p := range uc {
		if hs := byFile[firstOr(p.Files)]; p.Tier == TierUnlisted && len(p.Files) == 1 && p.ID != configEndpoint && len(hs) >= 3 {
			if hs[0] == strings.TrimPrefix(p.ID, "endpoint:") { // once, at the file's first host
				fmt.Fprintf(w, "- %d unlisted AI endpoints in %s (one file, likely a provider catalog; name the vendor of each one the app uses): %s\n",
					len(hs), mdCode(p.Files[0]), mdPaths(hs))
			}
			continue
		}
		fmt.Fprintf(w, "- %s\n", unconfirmedLine(p))
	}
	w.WriteString("\n")
}

func firstOr(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// customerKey: providers your customers connect with their own keys.
func customerKey(inv *Inventory) []Provider {
	var out []Provider
	for _, p := range inv.Providers {
		if p.Tier == TierCustomerKey {
			out = append(out, p)
		}
	}
	return out
}

func writeCustomerKey(w *strings.Builder, inv *Inventory) {
	ck := customerKey(inv)
	if len(ck) == 0 {
		return
	}
	w.WriteString("## AI providers your customers connect with their own keys (not your subprocessors)\n\n")
	w.WriteString("The code stores per-customer LLM keys or connections, and builds these clients only with a key passed in at run time. Each customer's own agreement with the provider covers that data. Confirm your hosted service never calls them with your own key; if it does, they are subprocessors.\n\n")
	for _, p := range ck {
		fmt.Fprintf(w, "- %s (%s)\n", p.Name, mdPaths(p.Files[:min(len(p.Files), 5)]))
	}
	w.WriteString("\n")
}

// outboundHosts: one finding per host outside the vendor table that
// AI-related product code calls.
func outboundHosts(inv *Inventory) []Finding {
	var out []Finding
	seen := map[string]bool{}
	for _, f := range inv.Findings {
		if f.Kind == "outbound-host" && !f.Dev && !seen[f.Match] {
			seen[f.Match] = true
			out = append(out, f)
		}
	}
	return out
}

func subprocessors(inv *Inventory) []Provider {
	var out []Provider
	for _, p := range inv.Providers {
		if p.Subprocessor {
			out = append(out, p)
		}
	}
	return out
}

// WritePage writes AI-SUBPROCESSORS.md, a page meant for a trust center.
func WritePage(out io.Writer, inv *Inventory) error {
	var w strings.Builder
	header(&w, inv, "AI subprocessors")
	subs := subprocessors(inv)
	w.WriteString("## AI subprocessors found in code\n\n")
	switch {
	case len(subs) == 0 && inv.Unanalysed != nil:
		fmt.Fprintf(&w, "No AI provider is called in the code the scanner reads. %s were not analysed, so this list is incomplete.\n\n", unanalysedText(inv))
	case len(subs) == 0:
		w.WriteString("No AI provider was found in the scanned code.\n\n")
	default:
		w.WriteString("| Provider | Type | Purpose (from code) | Data sent (best effort, from variable names) | Models | Region | Retention / training flags in code | Evidence |\n|---|---|---|---|---|---|---|---|\n")
		for _, p := range subs {
			var rf []string
			for _, f := range p.Flags {
				if contains(retentionFlags, f) || contains(traceFlags, f) || contains(trainFlags, f) {
					rf = append(rf, ft(f, p.ID))
				}
			}
			data := p.DataCategories
			if len(data) == 0 {
				data = []string{"not inferable from code"}
			}
			fmt.Fprintf(&w, "| %s | %s | %s | %s | %s | %s | %s | %d refs in %d file(s) |\n",
				cell(p.Name), kindLabel[p.Kind], cell(strings.Join(p.Purposes, "; ")), cell(strings.Join(data, "; ")),
				cell(orNot(p.Models)), cell(orNot(p.Regions)), cell(orNot(rf)), p.Evidence, len(p.Files))
		}
		w.WriteString("\n")
		for _, p := range subs {
			if p.Note != "" {
				fmt.Fprintf(&w, "- **%s:** %s\n", p.Name, p.Note)
			}
			for _, s := range p.Shutdowns {
				if !s.Dev {
					fmt.Fprintf(&w, "- %s\n", s.Text)
				}
			}
		}
		w.WriteString("\n")
	}
	outside := ""
	for _, p := range inv.Providers {
		for _, s := range p.Shutdowns {
			if s.Dev {
				outside += "- " + s.Text + "\n"
			}
		}
	}
	if outside != "" {
		w.WriteString("## Models with an end date, called outside your product code\n\n" + outside + "\n")
	}
	writeUnconfirmed(&w, inv)
	writeCustomerKey(&w, inv)
	if hs := outboundHosts(inv); len(hs) > 0 {
		w.WriteString("## Other hosts called from AI-related code: check whether prompts, tool input or model output reach them\n\n")
		w.WriteString("These hosts are not AI vendors in the scanner's table. An assistant or tool may still send customer data to them (for example a documentation search). List any that receive customer data.\n\n")
		writeEvidence(&w, inv, hs, 25)
		w.WriteString("\n")
	}
	var fw []Provider
	for _, p := range inv.Providers {
		if p.Kind == "framework" || p.Kind == "self-hosted" || IsLocal(p.ID) {
			fw = append(fw, p)
		}
	}
	if len(fw) > 0 {
		w.WriteString("## AI libraries and self-hosted models (run in your own infrastructure, not subprocessors by themselves)\n\n")
		for _, p := range fw {
			fmt.Fprintf(&w, "- %s (%s)\n", p.Name, mdPaths(p.Files))
		}
		w.WriteString("\n")
	}
	if pl := evidenceFor(inv, func(f Finding) bool { return f.Kind == "prompt-logging" }); len(pl) > 0 {
		w.WriteString("## Possible logging of prompts or model output by this application\n\n")
		writeEvidence(&w, inv, pl, 25)
		w.WriteString("\n")
	}
	if len(inv.Providers) > 0 {
		w.WriteString("## Evidence\n\n")
	}
	for _, p := range inv.Providers {
		fmt.Fprintf(&w, "### %s (%s)\n\n", p.Name, tierLabel(p.Tier))
		writeEvidence(&w, inv, rankedEvidence(inv, p.ID), 25)
		w.WriteString("\n")
	}
	w.WriteString("## Change log\n\nRun `diasso-scan --diff <previous ai-subprocessors.json>` on each release to list added and removed providers (for 30-day subprocessor change notices).\n")
	_, err := io.WriteString(out, w.String())
	return err
}

// rankedEvidence: a vendor's findings, product calls first (bench R5).
func rankedEvidence(inv *Inventory, id string) []Finding {
	ev := evidenceFor(inv, func(f Finding) bool { return f.Provider == id })
	sort.SliceStable(ev, func(a, b int) bool { return evRank(ev[a]) < evRank(ev[b]) })
	return ev
}

// FirstEvidence is the file:line that AI-SUBPROCESSORS.md lists first for a vendor.
func FirstEvidence(inv *Inventory, id string) string {
	ev := rankedEvidence(inv, id)
	if len(ev) == 0 {
		return "-"
	}
	if ev[0].Line == 0 {
		return mdPath(ev[0].File)
	}
	return fmt.Sprintf("%s:%d", mdPath(ev[0].File), ev[0].Line)
}

// evRank orders a vendor's evidence for a reviewer: product client calls
// first, then request URLs (a billing-link table or proxy allowlist can be a
// URL row; run 10 AA5), other product rows, model ids, then dev-only rows.
func evRank(f Finding) int {
	switch {
	case f.Dev:
		return 4
	case f.Kind == "vendor-call" || f.Kind == "call" || f.liteRoute || f.lcRoute || f.pydRoute || f.msRoute || f.setRoute: // a routed model id is the call's evidence
		return 0
	case f.Kind == "endpoint":
		return 1
	case f.Kind == "model":
		return 3
	}
	return 2
}

func writeEvidence(w *strings.Builder, inv *Inventory, fs []Finding, max int) {
	base := blobURL(inv)
	for i, f := range fs {
		if i == max {
			fmt.Fprintf(w, "- ... and %d more in ai-subprocessors.json\n", len(fs)-max)
			return
		}
		tag := ""
		if f.Dev {
			tag = " (dev-only)" // examples, docs, scripts, evals, CI: sample code, not the product
		}
		fmt.Fprintf(w, "- %s %s%s\n", ref(f, base), describe(f), tag)
	}
}

type qa struct {
	id, q, answer, status string
	ev                    []Finding
}

// cloudHosted notes the clouds that serve third-party models (AI-09).
func cloudHosted(llms []string) string {
	var c []string
	for _, n := range llms {
		if n == "Amazon Bedrock" || n == "Google Vertex AI" || n == "Azure OpenAI / Azure AI Foundry" {
			c = append(c, n)
		}
	}
	if len(c) == 0 {
		return ""
	}
	return " Models built by other companies run inside the cloud provider's own infrastructure on: " + strings.Join(c, ", ") + "."
}

func orNone(s []string, none string) string {
	if len(s) == 0 {
		return none
	}
	return strings.Join(s, "; ")
}

func flagSummary(subs []Provider, keep []string) []string {
	var out []string
	for _, p := range subs {
		var fl []string
		for _, f := range p.Flags {
			if contains(keep, f) {
				fl = append(fl, ft(f, p.ID))
			}
		}
		if len(fl) > 0 {
			out = append(out, p.Name+": "+strings.Join(fl, ", "))
		}
	}
	return out
}

// Change is one provider added or removed between two inventories.
type Change struct {
	Op       string // "added" | "removed" | "models" | "added-customer-key" | "removed-customer-key"
	Provider Provider
	Models   []string // for "models": "+id" / "-id"
	// Reclassified: an added provider whose evidence (file and match) was all
	// in the baseline under another provider, with a different rules version:
	// a scanner rule change, not a code change. --fail-on-added ignores it.
	Reclassified bool
}

// OpText is the change as printed: "added (customer-key)".
func (c Change) OpText() string {
	if c.Reclassified {
		return c.Op + " (scanner update)"
	}
	if op, ok := strings.CutSuffix(c.Op, "-customer-key"); ok {
		return op + " (customer-key)"
	}
	return c.Op
}

// Diff lists subprocessors (and unlisted endpoints) added or removed, model
// changes for kept ones, and customer-key providers added or removed as a
// separate class: a vendor moving between the two shows as removed from one
// and added to the other, so a tier change never passes --fail-on-added
// silently.
func Diff(old, cur *Inventory) []Change {
	idx := func(inv *Inventory, ck bool) map[string]Provider {
		m := map[string]Provider{}
		for _, p := range inv.Providers {
			if p.ID == "endpoint:config" { // id before v0.1.6
				p.ID = configEndpoint
			}
			if ck && p.Tier == TierCustomerKey || !ck && (p.Subprocessor || p.Tier == TierUnlisted) {
				m[p.ID] = p
			}
		}
		return m
	}
	// QA-1219 M6: with another rules version, an added provider whose every
	// finding (file and match) was already in the baseline, credited to
	// another provider or to none, comes from a rule change, not a code change.
	var oldEv map[[2]string]bool
	if old.RulesVersion != cur.RulesVersion {
		oldEv = map[[2]string]bool{}
		for _, f := range old.Findings {
			oldEv[[2]string{f.File, f.Match}] = true
		}
	}
	reclassified := func(id string) bool {
		n := 0
		for _, f := range cur.Findings {
			if f.Provider == id {
				if !oldEv[[2]string{f.File, f.Match}] {
					return false
				}
				n++
			}
		}
		return n > 0
	}
	var out []Change
	for _, ck := range []bool{false, true} {
		suf := ""
		if ck {
			suf = "-customer-key"
		}
		o, c := idx(old, ck), idx(cur, ck)
		for id, p := range c {
			op, ok := o[id]
			if !ok {
				out = append(out, Change{Op: "added" + suf, Provider: p, Reclassified: oldEv != nil && reclassified(id)})
				continue
			}
			var ms []string
			for _, m := range p.Models {
				if !contains(op.Models, m) {
					ms = append(ms, "+"+m)
				}
			}
			for _, m := range op.Models {
				if !contains(p.Models, m) {
					ms = append(ms, "-"+m)
				}
			}
			if len(ms) > 0 && !ck {
				out = append(out, Change{Op: "models", Provider: p, Models: ms})
			}
		}
		for id, p := range o {
			if _, ok := c[id]; !ok {
				out = append(out, Change{Op: "removed" + suf, Provider: p})
			}
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Op != out[b].Op {
			return out[a].Op < out[b].Op
		}
		return out[a].Provider.Name < out[b].Provider.Name
	})
	return out
}

// clientConfirms is on every report: the scan points, the client decides.
const clientConfirms = "The client confirms the final subprocessor list; this report points to evidence."

// WriteChanges writes ai-subprocessors-changes.md.
func WriteChanges(out io.Writer, old, cur *Inventory, ch []Change) error {
	var w strings.Builder
	fmt.Fprintf(&w, "# AI subprocessor changes: %s\n\n", title(cur))
	fmt.Fprintf(&w, "Compared commit `%s` with `%s`.\n\n%s\n\n", orDash(old.Commit), orDash(cur.Commit), clientConfirms)
	if n := VersionNote(old, cur); n != "" {
		fmt.Fprintf(&w, "**Note:** %s\n\n", n)
	}
	if len(ch) == 0 {
		w.WriteString("No AI subprocessor was added or removed.\n")
	}
	for _, c := range ch {
		if c.Reclassified {
			fmt.Fprintf(&w, "- **Reclassified by a scanner update:** %s (%s). Its evidence was already in the baseline under another name: %s. No code change; check it and refresh the baseline.\n", c.Provider.Name, c.OpText(), mdPaths(c.Provider.Files))
			continue
		}
		switch c.Op {
		case "added":
			end := shutdownText(c.Provider.Shutdowns)
			fmt.Fprintf(&w, "- **Added:** %s (%s). Evidence: %s. If you promise customers notice of new subprocessors, send it before this ships.%s\n", c.Provider.Name, strings.Join(c.Provider.Purposes, "; "), mdPaths(c.Provider.Files), either(end != "", " "+end, ""))
		case "removed":
			fmt.Fprintf(&w, "- **Removed:** %s.\n", c.Provider.Name)
		case "models":
			var added []string
			for _, m := range c.Models {
				if m[0] == '+' {
					added = append(added, m[1:])
				}
			}
			added = datedModels(added, func(m string) bool {
				return slices.ContainsFunc(c.Provider.Shutdowns, func(s Shutdown) bool { return contains(s.Models, m) })
			})
			end := shutdownText(shutdowns(c.Provider.ID, added))
			fmt.Fprintf(&w, "- **Models changed** for %s: %s.%s%s\n", c.Provider.Name, strings.Join(c.Models, ", "),
				either(slices.ContainsFunc(c.Models, func(m string) bool { return m[0] == '+' && keptModel(m) }), " The new model keeps prompts for about 30 days unless you are approved for zero data retention on it. Check what you told customers.", ""), either(end != "", " "+end, ""))
		case "added-customer-key":
			fmt.Fprintf(&w, "- **Added (customer-key):** %s. Evidence: %s. The code builds its client only with a key passed in at run time; confirm your service never calls it with your own key, or treat it as a new subprocessor.\n", c.Provider.Name, mdPaths(c.Provider.Files))
		case "removed-customer-key":
			fmt.Fprintf(&w, "- **Removed (customer-key):** %s.\n", c.Provider.Name)
		}
	}
	_, err := io.WriteString(out, w.String())
	return err
}

// VersionNote explains a rules version change between a baseline and this
// scan ("" when both use the same rules).
func VersionNote(old, cur *Inventory) string {
	if old.RulesVersion == cur.RulesVersion {
		return ""
	}
	v := func(inv *Inventory) string {
		s := "rules version " + strconv.Itoa(inv.RulesVersion)
		if inv.RulesVersion == 0 {
			s = "no rules version (before v0.2.0)"
		}
		if inv.ToolVersion != "" {
			s += ", " + inv.ToolVersion
		}
		return s
	}
	return fmt.Sprintf("the baseline was written by another scanner version (%s; this scan: %s). New rules can add or rename vendors without a code change. Vendors whose evidence was already in the baseline are marked as reclassified and do not fail --fail-on-added; any other addition still does. Refresh the baseline once you have checked the list.", v(old), v(cur))
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
