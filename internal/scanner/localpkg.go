package scanner

import (
	"path"
	"regexp"
	"strings"
)

// A repo's own Python package can carry a vendor's name: groq/__init__.py with
// its own class Groq, and "from groq import Groq" in main.py. That import is
// the app's code, not the vendor's SDK.

var setupDepRe = regexp.MustCompile(`["']([A-Za-z][\w.-]*)`)

// dropLocalPkgs removes what a file's imports of such a package made look like
// the vendor's client. pkgs: the folders that hold an __init__.py; setup: the
// text of the repo's setup.py files. A vendor whose Python SDK is declared
// anywhere in the repo is left alone, and so is a folder without __init__.py
// (the installed SDK wins over it) or one inside another package (it is
// imported as app.groq). Requests to the vendor's host always stay.
// ponytail: an SDK installed only by hand (README, Dockerfile) next to a
// package of its name is read as the package.
func dropLocalPkgs(all []Finding, pkgs map[string]bool, setup string) []Finding {
	declared := map[string]bool{}
	for _, f := range all {
		if f.Kind == "dependency" && fileKind(f.File) == "pip" {
			declared[f.Provider] = true
		}
	}
	if _, deps, ok := strings.Cut(setup, "_requires"); ok {
		for _, m := range setupDepRe.FindAllStringSubmatch(deps, -1) {
			declared[pipIndex[pipNorm(m[1])]] = true
		}
	}
	local := map[[2]string]bool{} // file, vendor
	for _, f := range all {
		if f.Kind != "import" || declared[f.Provider] || !strings.HasSuffix(f.File, ".py") ||
			kindOf(f.Provider) == "framework" || longestPrefix(pyIndex, f.Match, '.') != f.Provider {
			continue // a framework sends nothing itself, and LiteLLM's own repo is not a copy of it
		}
		if strings.HasPrefix(f.Match, liveKitNS) || strings.HasPrefix(f.Match, pipecatNS) {
			continue // the same: Pipecat's own plugin still sends to the vendor
		}
		mod, _, _ := strings.Cut(f.Match, ".")
		for dir := path.Dir(f.File); ; dir = path.Dir(dir) {
			if pkgs[path.Join(dir, mod)] && (dir == "." || !pkgs[dir]) {
				local[[2]string{f.File, f.Provider}] = true
			}
			if dir == "." {
				break
			}
		}
	}
	if len(local) == 0 {
		return all
	}
	kept := all[:0]
	for _, f := range all {
		id := f.Provider
		if f.Kind == "client-factory" {
			id = f.recv
		} else if f.Provider == configEndpoint && f.carrier != "" {
			id = f.carrier
		}
		if local[[2]string{f.File, id}] && (f.Kind == "import" || f.Kind == "vendor-call" || f.Kind == "client-factory") {
			continue
		}
		if f.Kind == "call" && local[[2]string{f.File, f.recv}] {
			f.recv = "" // traced to the app's own class
		}
		kept = append(kept, f)
	}
	return kept
}
