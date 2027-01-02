package scanner

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// devPath takes a folder named eval for test code. In a repo that makes an eval tool it is the product: openai/evals keeps
// its code in evals/, and the whole scan said that no vendor is called.

var (
	evalNameRe = regexp.MustCompile(`^eval|(?:^|[_-])evals?(?:$|[_-])`)
	cfgNameRe  = regexp.MustCompile(`(?m)^name\s*=\s*([\w.-]+)\s*$`) // setup.cfg has no quotes
)

// shippedEval: the folder at p is the package that its repo publishes. npm: its own package.json has files and an entry,
// and isn't private. Python: the project next to it (or next to its src) has the folder's name.
// ponytail: a Python eval folder with a project file inside it stays test code, most of those only list what to install.
func shippedEval(p string) bool {
	name := strings.ToLower(filepath.Base(p))
	if !evalNameRe.MatchString(name) {
		return false
	}
	var pkg struct {
		Private bool            `json:"private"`
		Files   []string        `json:"files"`
		Main    string          `json:"main"`
		Bin     json.RawMessage `json:"bin"`
		Exports json.RawMessage `json:"exports"`
	}
	if data := readManifest(filepath.Join(p, "package.json")); data != nil && json.Unmarshal(data, &pkg) == nil &&
		!pkg.Private && len(pkg.Files) > 0 && (pkg.Main != "" || len(pkg.Bin)+len(pkg.Exports) > 0) {
		return true
	}
	dir := filepath.Dir(p)
	if filepath.Base(dir) == "src" {
		dir = filepath.Dir(dir)
	}
	same := func(s string) bool {
		return strings.NewReplacer("-", "_", ".", "_").Replace(strings.ToLower(s)) == strings.ReplaceAll(name, "-", "_")
	}
	for _, f := range []string{"pyproject.toml", "setup.cfg", "setup.py"} {
		data := readManifest(filepath.Join(dir, f))
		if m := ownNameRe.FindSubmatch(data); m != nil && len(m[2]) == 0 {
			return same(string(m[1]))
		}
		if m := cfgNameRe.FindSubmatch(data); f == "setup.cfg" && m != nil {
			return same(string(m[1]))
		}
	}
	return false
}

// readManifest: a manifest of a normal size, else nil.
func readManifest(p string) []byte { return readUpTo(p, maxFileSize) }

// readUpTo: a regular file of at most size bytes, else nil. No links: they can lead out of the repo.
func readUpTo(p string, size int64) []byte {
	if info, err := os.Lstat(p); err != nil || !info.Mode().IsRegular() || info.Size() > size {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return data
}

// isDev: devPath, without the names of the eval folders above rel that are the product.
func (w *walker) isDev(rel string) bool {
	if len(w.shipped) > 0 && devPath(rel) {
		var keep []string
		for d := rel; d != "."; d = path.Dir(d) {
			if !w.shipped[d] {
				keep = append([]string{path.Base(d)}, keep...)
			}
		}
		rel = path.Join(keep...)
	}
	return devPath(rel)
}
