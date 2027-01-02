package scanner

import (
	"strings"
)

// lineScan is one line of a fileScan while its rules run.
type lineScan struct {
	*fileScan
	i, ln int // index in lines, and the line number shown
	line  string
	low   string // foldLine(line), for the rules' literal hints (lineRe.in, litHint.may)

	hosts  map[string]bool // hosts already listed for this line
	vseen  map[string]bool // vendors already listed: one finding per provider per line
	vmatch []string        // vendor-call texts on this line
}

func (l *lineScan) f(kind, prov, match string) Finding {
	return Finding{File: l.rel, Line: l.ln, Kind: kind, Provider: prov, Match: match}
}

// scanLine runs the rules on line i. The order matters: a vendor found by an
// earlier rule is not listed again by a later one (vseen, hosts).
func (s *fileScan) scanLine(i int, line string) {
	l := &lineScan{fileScan: s, i: i, ln: i + 1, line: line}
	for _, m := range keyRe.FindAllString(keyRe.in(s.raw[i], ""), -1) {
		l.add(l.f("hardcoded-key", "", keyType(m))) // type only, never the value
	}
	// Comments are not evidence (commented-out code, docs, TODOs).
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") && !(cFile(s.rel) && cDefineRe.MatchString(t)) || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "* ") {
		return
	}
	l.low, l.hosts, l.vseen = foldLine(line), map[string]bool{}, map[string]bool{}
	l.facts()
	if s.kind == "sql" {
		l.sql()
		return
	}
	l.baseURLSettings()
	if s.kind == "env" {
		l.envFile()
		return
	}
	if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
		s.section = strings.ToLower(t)
	}
	if l.declarations() {
		return
	}
	l.envNames()
	l.urls()
	l.signals()
	l.promptFields()
	l.stringLiterals()
	l.goModels()
	l.vendorCalls()
	l.azurePath()
	l.piAI()
	if s.code {
		l.carrierClients()
		l.otherClients()
	}
	l.flags()
	// Generic SDK call shapes never run on import lines: an import of
	// llama_index.vector_stores is not a call to a vendor's vector store.
	if !s.code || l.importLine() {
		return
	}
	l.sdkCalls()
	l.callables()
	if s.sdkCallRe != nil {
		l.sdkClasses()
	}
	l.genericCalls()
	l.wrapperArgs()
	l.promptLogs()
}

// importLine: an import, except an inline dynamic one with a call on its
// module, which is a call line.
func (l *lineScan) importLine() bool {
	return pyImportRe.MatchString(pyImportRe.in(l.line, l.low)) ||
		jsImportRe.MatchString(jsImportRe.in(l.line, l.low)) && !(l.kind == "js" && jsInlineDynRe.MatchString(l.line)) ||
		goImportRe.MatchString(goImportRe.in(l.line, l.low))
}

// facts: a stored key column, a Sentry default.
func (l *lineScan) facts() {
	if c := keyColumn(l.rel, l.kind, l.line); c != "" {
		l.add(l.f("db-key-column", "", c))
	}
	if fact, lang := sentryDefault(l.kind, l.line, l.lines, l.i); fact != "" {
		l.add(l.f(fact, "", lang)) // read by sentryAuto; never output
	}
}

// sql: seed rows are data, not evidence; only the pgvector extension counts.
func (l *lineScan) sql() {
	if m := pgExtRe.FindString(l.line); m != "" {
		l.add(l.f("vendor-call", "pgvector", shorten(m)))
	}
}

// envFile reads names only: env values are never read into findings.
func (l *lineScan) envFile() {
	name, _, _ := strings.Cut(l.line, "=")
	if m := heliconeRe.FindString(l.line); m != "" && sdkBaseRe.MatchString(l.line) {
		l.add(l.f("endpoint", "helicone", m)) // a fixed host, no part of the value
	}
	for _, m := range envNamesIn(name) {
		l.add(l.f("env", envIndex[m], m))
	}
	for _, sig := range appSignals {
		if m := sig.re.FindString(name); m != "" && !sig.codeOnly {
			l.add(l.f(sig.kind, "", shorten(strings.TrimSpace(m))))
		}
	}
	l.traceText() // a hide setting's value is a fixed word (hideEnvRe), never a secret
}

// traceText: a tracing vendor's setting for leaving the prompt text out.
func (l *lineScan) traceText() {
	prov, flags := traceText(l.kind, l.line, l.lines, l.i)
	for _, x := range flags {
		l.add(l.f("flag", prov, x))
	}
}

// envNames: env var names (never values).
func (l *lineScan) envNames() {
	// Env var names (never values).
	envLine := l.line
	if envUpperUnderscore && !upperUnderscore(l.line) {
		envLine = "" // no NAME_ shape on the line: no table env name (perf, field test 1219 #13)
	}
	for _, m := range envNamesIn(envLine) {
		e := l.f("env", envIndex[m], m)
		e.envRead = l.code && envRefRe.MatchString(l.line)
		// "NAME=..." in a string: code writing an env file (a dev stack's
		// LANGSMITH_TRACING=false), not the app reading it (bench R3).
		e.tmpl = l.code && strings.Contains(l.line, m+"=") && strings.ContainsAny(l.line[max(0, strings.Index(l.line, m+"=")-1):][:1], "\"'`")
		// Names only, nothing read: an allowlist of env names, a "<NAME>"
		// placeholder, a JSON catalog's env array (report-50: Helicone and Opik
		// "called" from such lists).
		e.tmpl = e.tmpl || l.code && !e.envRead && (len(envListRe.FindAllString(l.line, 3)) >= 2 || strings.Contains(l.line, "<"+m+">")) ||
			l.kind == "config" && strings.HasSuffix(strings.ToLower(l.rel), ".json")
		l.add(e)
	}
}

// signals: app-level facts (moderation, MCP, key stores...).
func (l *lineScan) signals() {
	if m := consumerRe.FindString(consumerRe.in(l.line, l.low)); m != "" {
		l.add(l.f("consumer-endpoint", "", strings.TrimSpace(m)))
	}
	for _, k := range l.fileSig {
		sig := appSignals[k]
		if sig.codeOnly && !l.code {
			continue
		}
		if !appSignalHints[k].may(l.line, l.low) { // see fileSig
			continue
		}
		text, lowText := l.line, l.low
		if sig.kind == "llm-key-store" { // an identifier, never prose in a string
			text = replaceLiterals(l.line, `""`)
			lowText = foldLine(text)
		}
		if !appSignalHints[k].may(text, lowText) {
			continue
		}
		if m := sig.re.FindString(text); m != "" && !(sig.kind == "mcp" && strings.Contains(m, "://docs.")) {
			if u := urlRe.FindStringSubmatch(m); u != nil { // host only: MCP URLs carry keys in the path and query
				m = u[2]
			}
			a := l.f(sig.kind, "", shorten(strings.TrimSpace(m)))
			a.aiOnly = sig.aiOnly
			l.add(a)
		}
	}
}

// promptFields: what a prompt template puts into the prompt.
func (l *lineScan) promptFields() {
	if l.code && (promptAssignRe.MatchString(promptAssignRe.in(l.line, l.low)) || l.kind == "rb" && rbPromptRe.MatchString(rbPromptRe.in(l.line, l.low))) {
		re := pyInterpRe
		switch l.kind {
		case "rb":
			re = rbInterpRe
		case "js", "go":
			re = jsInterpRe
		}
		for _, m := range re.FindAllStringSubmatch(l.line, -1) {
			pf := l.f("prompt-field", "", strings.TrimRight(m[1], "."))
			pf.Data, pf.aiOnly = dataCategories(m[1]), true
			l.add(pf)
		}
	}
}

// flags: line-level settings (region, retention, opt-outs, trace text).
func (l *lineScan) flags() {
	if m := regionRe.FindStringSubmatch(regionRe.in(l.line, l.low)); m != nil {
		r := l.f("region", "", m[2])
		r.Region, r.cands = m[2], []string{"bedrock", "google-vertex", "azure-openai"}
		for _, c := range r.cands { // the key names the vendor: AI_GATEWAY_BEDROCK_REGION
			if strings.Contains(strings.ReplaceAll(strings.ToLower(m[1]), "_", "-"), strings.TrimPrefix(c, "google-")) {
				r.cands, r.named = []string{c}, true
			}
		}
		l.add(r)
	}
	if zdrRe.MatchString(zdrRe.in(l.line, l.low)) {
		if id := zdrOwner(l.lines, l.i); id != "" {
			l.add(l.f("flag", id, "zdr-requested"))
		}
	}
	if x := mipOptOut(l.line, l.low); x != "" {
		l.add(l.f("flag", "deepgram", x))
	}
	l.traceText()
}

// promptLogs: prompts written to traces or logs.
func (l *lineScan) promptLogs() {
	if m := traceAttrRe.FindString(traceAttrRe.in(l.line, l.low)); l.code && m != "" {
		tr := l.f("prompt-logging", "", m)
		tr.Flags = []string{"trace"}
		l.add(tr)
		l.add(Finding{File: l.rel, Kind: "ai-file"}) // the attribute names are AI-specific by themselves
	}
	if m := promptLogRe.FindStringSubmatch(promptLogRe.in(l.line, l.low)); m != nil {
		if v := promptVarRe.FindStringSubmatch(logLitRe.ReplaceAllString(m[1], `""`)); v != nil && !strings.Contains(m[1], "len("+v[1]) && !strings.Contains(m[1], v[1]+".length") {
			l.add(l.f("prompt-logging", "", v[1]))
		}
	}
}
