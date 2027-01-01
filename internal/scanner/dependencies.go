package scanner

import (
	"path"
	"strconv"
	"strings"
)

// declarations reads the line as an import or a declared dependency. It
// returns true for a manifest line that holds nothing else.
func (l *lineScan) declarations() bool {
	switch l.kind {
	case "py":
		l.pyImports()
	case "js":
		l.jsImports()
	case "go":
		l.goImports()
	case "npm":
		l.npmDeps()
	case "rb":
		l.rubyLine()
	case "rs":
		l.out = append(l.out, rustFindings(l.line, l.lines, l.i, l.rsUses, l.f)...)
	case "gomod":
		l.goModDep()
	case "pip":
		l.pipDeps()
	case "cargo":
		l.cargoDep()
		return true
	case "gem", "nuget", "mix", "swiftpm":
		if id := l.packages[l.line]; id != "" {
			l.add(l.f("dependency", id, l.line))
		}
		return true
	case "jvm":
		l.add(l.f("dependency", jvmProvider(l.line), l.line)) // jvmNames kept AI SDK artifacts only
		return true
	}
	return false
}

func (l *lineScan) pyImports() {
	if m := pyImportRe.FindStringSubmatch(pyImportRe.in(l.line, l.low)); m != nil {
		mods := []string{m[1]}
		if m[1] == "" {
			mods = strings.Split(m[2], ",")
		}
		for _, id := range pluginImports(l.bind[l.i]) {
			l.add(l.f("import", id, strings.TrimSpace(mods[0])))
		}
		for _, mod := range mods {
			mod = strings.TrimSpace(mod)
			if l.agentsFile && (mod == "agents" || strings.HasPrefix(mod, "agents.")) {
				l.add(l.f("import", "openai-agents", mod))
			}
			if l.parallelFile && (mod == "parallel" || strings.HasPrefix(mod, "parallel.")) {
				l.add(l.f("import", "parallel", mod))
			}
			id := longestPrefix(pyIndex, mod, '.')
			if id == "" && m[1] != "" {
				// from google import genai: the vendor module is one level down
				// from the namespace the line names.
				seen := map[string]bool{}
				for _, name := range importedNames(l.bind[l.i]) {
					if sid := pySubmodule(mod, name); sid != "" && !seen[sid] { // livekit.plugins: several vendors on one line
						seen[sid] = true
						l.add(l.f("import", sid, mod+"."+name))
					}
				}
				continue
			}
			if id = awsSageMaker(id, mod, importedNames(l.bind[l.i])...); id != "" {
				l.add(l.f("import", id, mod))
				if byID[id].Kind == "framework" {
					// from llama_index.llms import Replicate -> Replicate
					for _, cls := range importedNames(l.bind[l.i]) {
						if cid := classProvider(cls); cid != "" {
							l.add(l.f("import", cid, mod+"."+cls))
						}
					}
				}
			}
		}
	}
}

func (l *lineScan) jsImports() {
	for _, m := range jsImportRe.FindAllStringSubmatch(jsImportRe.in(l.line, l.low), -1) {
		if id := npmIndex[npmPkg(m[1])]; id != "" {
			l.add(l.f("import", id, npmPkg(m[1])))
		}
	}
}

func (l *lineScan) goImports() {
	if m := goImportRe.FindStringSubmatch(goImportRe.in(l.line, l.low)); m != nil {
		if id := goVendor(m[1]); id != "" {
			l.add(l.f("import", id, m[1]))
		}
	}
	if m := jvmImportRe.FindStringSubmatch(jvmImportRe.in(l.line, l.low)); m != nil && !l.jvmSeen[m[1]] { // only .java and .kt files have such a line
		l.jvmSeen[m[1]] = true
		l.add(l.f("import", jvmSDKs[m[1]].id, m[1]))
	}
	if l.bifrostFile {
		for _, m := range bifrostProviderRe.FindAllStringSubmatch(l.line, -1) {
			l.add(l.f("vendor-call", bifrostProviders[m[1]], m[0]))
		}
	}
}

// npmDeps: the packages a package.json line declares.
func (l *lineScan) npmDeps() {
	// A line can hold several pairs, and a minified manifest puts the whole
	// dependency map on one: every pair outside a string is a declaration (#20).
	if ms := npmDepRe.FindAllStringSubmatchIndex(l.line, -1); len(ms) > 0 {
		outside := jsonStringsOutside(l.line)
		for _, m := range ms {
			if !outside[m[0]] {
				continue // text inside a script or a description
			}
			name, val := l.line[m[2]:m[3]], l.line[m[4]:m[5]]
			declared := name
			if strings.HasPrefix(val, "npm:") {
				// An npm alias installs a package under another name:
				// "my-anthropic": "npm:@anthropic-ai/sdk@^0.30.0". Look up the
				// package it names, and keep the alias name when that package is
				// not in the table, so a fork installed as "openai" still counts.
				if pkg := npmPkg(val); npmIndex[pkg] != "" {
					declared = pkg
				}
			}
			if id := npmIndex[declared]; id != "" {
				l.add(l.f("dependency", id, name))
			}
			// An AI package from a folder outside the repo: its vendor calls are not scanned (#47).
			local, isLocal := strings.CutPrefix(val, "file:")
			if !isLocal {
				local, isLocal = strings.CutPrefix(val, "link:")
			}
			if isLocal && !devPath(l.rel) && aiNameRe.MatchString(name) && strings.HasPrefix(path.Join(path.Dir(l.rel), local)+"/", "../") {
				l.add(l.f("external-ai", "", name+" ("+local+")"))
			}
		}
	}
	if m := aiSDKOpenAIDepRe.FindStringSubmatch(l.line); m != nil {
		if major, _ := strconv.Atoi(m[1]); major >= 2 {
			l.add(l.f("ai-sdk-responses", "", m[0])) // internal marker for resolve; never output
		}
	}
}

// rubyLine: RubyLLM and SDK rules, and vendor-named provider classes.
func (l *lineScan) rubyLine() {
	l.out = append(l.out, rubyFindings(l.line, l.lines, l.i, l.rbLLMFile, l.f)...)
	// A vendor-named provider class (Zammad's AI::Provider::Azure < AI::Provider,
	// Discourse AI's Cohere < Base) in an AI provider folder: the app sends to
	// that vendor at an address and key the admin configures (#41, #48).
	if m := rbClassRe.FindStringSubmatch(l.line); l.provDir && m != nil {
		if id := classVendor(m[1]); id != "" {
			v := l.f("vendor-call", id, "class "+m[1]+" (AI provider class)")
			v.byok, v.cfgClass = true, true
			l.add(v)
		}
	}
}

func (l *lineScan) cargoDep() {
	if id := crateID(l.line); id != "" {
		l.add(l.f("dependency", id, l.line))
	} else if !devPath(l.rel) && strings.Contains(strings.ToLower(l.line), "llm") && aiNameRe.MatchString(l.line) && !strings.Contains(l.raw[l.i], "path") {
		// An LLM crate the scanner has no rules for (llm_adapter, #47). ponytail:
		// a path crate is skipped on its own line only; a member's
		// `{ workspace = true }` line for an in-repo crate still counts.
		l.add(l.f("external-ai", "", l.line))
	}
}

func (l *lineScan) goModDep() {
	if m := goModRe.FindStringSubmatch(l.line); m != nil {
		if id := goVendor(m[1]); id != "" {
			l.add(l.f("dependency", id, m[1]))
		}
	}
}

// pipDeps: requirements files, setup.py and pyproject.toml.
func (l *lineScan) pipDeps() {
	var names []string
	pyproj := strings.HasSuffix(l.rel, "pyproject.toml")
	if m := reqLineRe.FindStringSubmatch(l.line); m != nil && !pyproj {
		names = append(names, m[1])
	}
	if pyproj {
		t := strings.TrimSpace(l.line)
		if depArrayRe.MatchString(t) {
			l.inDeps = true
		}
		if l.inDeps || strings.Contains(l.section, "dependencies") {
			for _, m := range pyprojDepRe.FindAllStringSubmatch(l.line, -1) {
				names = append(names, m[1]+m[2])
			}
		}
		if l.inDeps && strings.Contains(t, "]") {
			l.inDeps = false
		}
	} else {
		for _, m := range pyprojDepRe.FindAllStringSubmatch(l.line, -1) {
			names = append(names, m[1]+m[2])
		}
	}
	seen := map[string]bool{}
	for _, nm := range names {
		if id := pipIndex[pipNorm(nm)]; id != "" && !seen[nm] {
			seen[nm] = true
			l.add(l.f("dependency", id, pipNorm(nm)))
		}
	}
}
