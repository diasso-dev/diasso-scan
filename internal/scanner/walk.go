package scanner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Scan walks root and returns the inventory. ignore holds path.Match globs
// against the repo-relative slash path; a matching directory skips its subtree.
func Scan(root string, ignore []string) (*Inventory, error) {
	return ScanProgress(root, ignore, nil)
}

// ScanProgress is Scan that also counts, in files, every file the walk
// visits, so a caller can report progress on a large repo. files may be nil.
func ScanProgress(root string, ignore []string, files *atomic.Int64) (*Inventory, error) {
	return ScanContext(context.Background(), root, ignore, files)
}

// ScanContext is ScanProgress that stops when ctx is done and then returns
// ctx.Err() and no inventory. ctx is checked before every file and every 256
// lines inside one.
//
// S2: the walk lists files in order; a bounded pool reads and scans them; the
// merge takes the results back in walk order, so the output does not depend on
// scheduling.
func ScanContext(ctx context.Context, root string, ignore []string, files *atomic.Int64) (*Inventory, error) {
	if files == nil {
		files = new(atomic.Int64)
	}
	w := &walker{ctx: ctx, root: root, ignore: ignore, files: files, jobs: make(chan *slot, 64), unanalysed: map[string]int{}, shipped: map[string]bool{}}
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for sl := range w.jobs {
				if ctx.Err() == nil {
					sl.read(ctx)
				}
			}
		}()
	}
	err := filepath.WalkDir(root, w.visit)
	close(w.jobs)
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	w.followHosts()
	return w.merge(), nil
}

// walker lists the files of a repo for the readers.
type walker struct {
	ctx        context.Context
	root       string
	ignore     []string
	files      *atomic.Int64
	slots      []*slot // in walk order
	jobs       chan *slot
	skipped    int             // docs, images, unread formats
	unanalysed map[string]int  // language -> files the scanner cannot read
	shipped    map[string]bool // folders named eval that are the product (shippedEval)
}

// slot is one file: what the walk knows about it, then what reading it gave.
// .env values and package manifests are kept for the merge.
type slot struct {
	name, rel, p string
	kind         string
	isEnv, tmpl  bool // a .env* file; a template of one
	dev          bool // devPath, for this repo (isDev)
	nbook        bool

	repo           *Finding // repoFileKind: added before the findings cap is checked
	fs             []Finding
	notes          []string
	scanned, code  bool
	binary, unread bool
	sized          int
	env, meta      []byte // .env* data (envValues), manifest data (ownMeta)
}

func unreadNote(rel string, err error) string { // QA-1219 M3: never skip silently
	why := "permission denied"
	var pe *fs.PathError
	if !errors.Is(err, fs.ErrPermission) && errors.As(err, &pe) {
		why = pe.Err.Error()
	}
	return rel + ": unreadable (" + why + ")"
}

func (w *walker) visit(p string, d fs.DirEntry, err error) error {
	if w.ctx.Err() != nil {
		return w.ctx.Err()
	}
	rel, _ := filepath.Rel(w.root, p)
	rel = filepath.ToSlash(rel)
	if err != nil {
		w.slots = append(w.slots, &slot{unread: true, notes: []string{unreadNote(rel, err)}}) // keep walking
		return nil
	}
	if rel != "." && matchAny(w.ignore, rel) {
		if d.IsDir() {
			return filepath.SkipDir
		}
		return nil
	}
	if d.IsDir() {
		return w.visitDir(p, rel, d)
	}
	w.visitFile(p, rel, d)
	return nil
}

func (w *walker) visitDir(p, rel string, d fs.DirEntry) error {
	// testHelpers, Tests too (bench run 9 X17); only test-named folders match
	// in any case, so a PascalCase product folder (components/Build) is scanned.
	if low := strings.ToLower(d.Name()); rel != "." && (skipDirs[d.Name()] || strings.Contains(low, "test") && skipDirs[low] || rootSkipDirs[d.Name()] && (path.Dir(rel) == "." || isPackageRoot(filepath.Dir(p)))) {
		return filepath.SkipDir
	}
	if shippedEval(p) {
		w.shipped[rel] = true
	}
	if d.Name() == "molecule" { // Ansible's test tool: molecule/<scenario>/molecule.yml
		scenarios, _ := os.ReadDir(p)
		for _, sc := range scenarios {
			for _, name := range []string{"molecule.yml", "molecule.yaml"} {
				if _, err := os.Stat(filepath.Join(p, sc.Name(), name)); err == nil {
					return filepath.SkipDir
				}
			}
		}
	}
	if d.Name() == "mod" && path.Base(path.Dir(rel)) == "pkg" { // a Go module cache (GOPATH/pkg/mod) is not product code
		if _, err := os.Stat(filepath.Join(p, "cache", "download")); err == nil {
			return filepath.SkipDir
		}
	}
	return nil
}

// visitFile hands the file to the readers, unless it is one the scanner skips.
func (w *walker) visitFile(p, rel string, d fs.DirEntry) {
	w.files.Add(1)
	sl := &slot{}
	w.slots = append(w.slots, sl)
	if k := repoFileKind(rel); k != "" {
		sl.repo = &Finding{File: rel, Kind: k, Match: d.Name()}
	}
	kind := fileKind(rel)
	isEnv, tmpl := envFile(d.Name())
	if lang := otherLang[strings.ToLower(path.Ext(d.Name()))]; lang != "" && kind != "jvm" && kind != "mix" && kind != "config" && kind != "swiftpm" && d.Type().IsRegular() && !isTestFile(rel) && !w.isDev(rel) {
		w.unanalysed[lang]++
	}
	if (kind == "" && !isEnv) || isTestFile(rel) || !d.Type().IsRegular() {
		if kind == "" && !isEnv && d.Type().IsRegular() && !isTestFile(rel) {
			w.skipped++ // docs, images, unread formats: counted so the header can say so (bench item 7)
		}
		return
	}
	info, err := d.Info()
	if err != nil {
		return
	}
	// A notebook's saved outputs (plots) do not count: its cap applies to
	// the code cells below (QA-1219 M1).
	nbook := strings.EqualFold(path.Ext(d.Name()), ".ipynb")
	if info.Size() > maxFileSize && !nbook || info.Size() > maxNotebookSize {
		sl.sized++
		sl.notes = append(sl.notes, rel+": skipped, larger than "+map[bool]string{false: "512 KB", true: "20 MB"}[nbook])
		return
	}
	// A JSON / YAML data file this big is a generated catalog or dump
	// (Corsair's API catalogs, field test 1219 #13), slow to read line by line.
	if info.Size() > maxDataFileSize && dataFile(d.Name()) {
		sl.sized++
		sl.notes = append(sl.notes, rel+": skipped, data file larger than 256 KB")
		return
	}
	sl.name, sl.rel, sl.p, sl.kind, sl.isEnv, sl.tmpl, sl.nbook = d.Name(), rel, p, kind, isEnv, tmpl, nbook
	sl.dev = w.isDev(rel)
	w.jobs <- sl
}

// read scans the file.
func (sl *slot) read(ctx context.Context) {
	rel, kind := sl.rel, sl.kind
	data, err := os.ReadFile(sl.p)
	if err != nil {
		sl.unread, sl.notes = true, append(sl.notes, unreadNote(rel, err))
		return
	}
	if data = decodeText(data); binaryText(data) {
		if kind != "" { // a source file with binary-looking content: say so, or it hides from the gate (M2)
			sl.binary, sl.notes = true, append(sl.notes, rel+": skipped, binary content")
		}
		return
	}
	if sl.isEnv {
		sl.env = data
	}
	switch strings.ToLower(sl.name) {
	case "package.json", "pyproject.toml", "setup.cfg", "setup.py":
		sl.meta = data
	}
	if kind == "" {
		return // a developer's own .env: values collected for the scrub only
	}
	sl.scanned, sl.code = true, codeKind(kind)
	lines := scriptLines(sl.name, strings.Split(string(data), "\n"))
	var at []int // a notebook read as JSON: the file's line for each line of code
	if sl.nbook {
		if strings.TrimSpace(strings.Join(lines, "")) == "" || nbPackedRe.Match(data) {
			if l, a := nbCells(data); len(l) > 0 {
				lines, at = l, a
			}
		}
		if size := len(lines) + len(strings.Join(lines, "")); size > maxFileSize {
			sl.sized++
			sl.notes = append(sl.notes, rel+": skipped, more than 512 KB of code")
			return
		}
	}
	fs, cut := scanFile(ctx, rel, kind, lines)
	if cut {
		sl.sized++
		sl.notes = append(sl.notes, rel+": cut short (more than "+strconv.Itoa(maxPerFile)+" findings or "+strconv.Itoa(maxCallsPerFn)+" AI call sites)")
	}
	// ponytail: a uv script at the repo root is the product (a single-file
	// MCP server); one in a folder is tooling. A product script in a folder of
	// a script-only repo reads as tooling; the upgrade is a repo-level check.
	dev := sl.dev || kind == "py" && strings.Contains(rel, "/") && standaloneScriptRe.Match(data[:min(len(data), 2048)])
	lsOff := langsmithOff(lines)
	for i := range fs {
		if n := fs[i].Line; at != nil && n > 0 {
			fs[i].Line = at[n-1]
		}
		fs[i].Dev, fs[i].tmpl = dev, fs[i].tmpl || sl.tmpl || lsOff && fs[i].Kind == "env" && fs[i].Provider == "langsmith"
		// Importing traces from a tracing vendor reads the customer's own
		// account there (Latitude's Langfuse / LangSmith / Braintrust import
		// regions, field test 1219 #12), like an ETL source connector (X6).
		// ponytail: tracing vendors only, by path; an LLM call under imports/ counts.
		if traceImportRe.MatchString(strings.ToLower(rel)) && kindOf(fs[i].Provider) == "observability" {
			fs[i].Dev = true
		}
	}
	sl.fs = fs
}

// followHosts settles the vendor addresses that one file defines and another requests.
func (w *walker) followHosts() {
	var src []srcFile
	var held, enums, forms, settings []*Finding
	for _, sl := range w.slots {
		if sl.code && !sl.nbook && !priceFile(sl.rel) { // a price file asks for prices there
			src = append(src, srcFile{sl.p, sl.rel, sl.kind, sl.dev})
		}
		for i := range sl.fs {
			if f := &sl.fs[i]; f.setKey != "" && !f.Dev {
				settings = append(settings, f)
			} else if f.xname != "" && !f.Dev && !f.tmpl {
				held = append(held, f)
			} else if f.xenum != nil && !f.Dev && !f.tmpl {
				enums = append(enums, f)
			} else if f.xform != "" && !f.Dev && !f.tmpl {
				forms = append(forms, f)
			}
		}
	}
	sentElsewhere(w.ctx, held, src)
	sentByEnum(w.ctx, enums, src)
	sentByForm(w.ctx, forms, src)
	readSettings(w.ctx, settings, src)
}

func (inv *Inventory) note(s string) {
	if len(inv.Truncated) < maxTruncatedLn {
		inv.Truncated = append(inv.Truncated, s)
	}
}

// merge puts the files' results together, in walk order.
func (w *walker) merge() *Inventory {
	inv := &Inventory{Schema: Schema, Disclaimer: disclaimer, SkippedByType: w.skipped, RulesVersion: RulesVersion}
	if len(w.unanalysed) > 0 {
		inv.Unanalysed = w.unanalysed
	}
	secrets := map[string]bool{} // values from .env* files: never output
	own := ownSet{names: map[string]bool{}, domains: map[string]bool{}, sdkDirs: map[string]string{}}
	if abs, err := filepath.Abs(w.root); err == nil {
		own.name(filepath.Base(abs))
	}
	pkgs, setup := map[string]bool{}, "" // dropLocalPkgs
	var all []Finding
	for _, sl := range w.slots {
		if sl.repo != nil {
			all = append(all, *sl.repo)
		}
		if len(all) >= maxFindings {
			inv.note("scan stopped: " + strconv.Itoa(maxFindings) + " findings")
			break
		}
		for _, s := range sl.notes {
			inv.note(s)
		}
		if sl.unread {
			inv.Unreadable++
		}
		if sl.binary {
			inv.SkippedBinary++
		}
		if sl.scanned {
			inv.FilesScanned++
		}
		if sl.code {
			inv.CodeFiles++
		}
		inv.SizeLimited += sl.sized
		if sl.name == "__init__.py" {
			pkgs[path.Dir(sl.rel)] = true
		} else if sl.name == "setup.py" {
			setup += string(sl.meta)
		}
		if sl.env != nil {
			envValues(sl.env, secrets, sl.tmpl)
		}
		if sl.meta != nil {
			ownMeta(sl.name, sl.rel, sl.meta, own)
		}
		for i := range sl.fs {
			if sl.fs[i].Kind == "sdk-base" || sl.fs[i].voice != "" {
				sl.fs[i].pkg = packageDir(w.root, path.Dir(sl.rel))
			}
		}
		all = append(all, settleLiveKit(w.root, sl.fs)...)
	}
	kept := all[:0]
	for _, f := range all {
		if f.Kind == "external-ai" {
			inv.ExternalAI = addU(inv.ExternalAI, f.File+":"+strconv.Itoa(f.Line)+" "+f.Match)
		} else {
			kept = append(kept, f)
		}
	}
	all = kept
	inv.Findings = resolve(scrub(springAuto(sentryAuto(own.drop(dropLocalPkgs(all, pkgs, setup)))), secrets))
	inv.Providers = summarize(inv.Findings)
	for i, p := range inv.Providers {
		if own.vendor(p.ID) {
			inv.Providers[i].Note = strings.TrimSpace(p.Note + " " + ownVendorNote)
		}
		if h, ok := strings.CutPrefix(p.ID, "endpoint:"); ok && p.ID != configEndpoint && own.has(h) {
			inv.Providers[i].Note = strings.TrimSpace(p.Note + " " + ownHostNote)
		}
	}
	return inv
}
