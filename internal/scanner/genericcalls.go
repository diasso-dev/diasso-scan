package scanner

import (
	"slices"
	"strings"
)

// genericCalls: SDK call shapes that name no vendor. The first one on the line
// counts; its argument window is read for flags.
func (l *lineScan) genericCalls() {
	for _, g := range l.fileGC {
		if g.lite && !l.liteFile || g.aiSDK && !l.aiSDKFile || !g.hint.may(l.line, l.low) {
			continue
		}
		loc := g.re.FindStringIndex(l.line)
		if loc == nil || g.lite && liteDefRe.MatchString(l.line[:loc[1]]) || !g.sqlBack && inText(l.line[:loc[0]]) { // def completion(...): the app's own function (#63); a call quoted in a string is text
			continue
		}
		if g.aiSDK && !isWordByte(l.line[loc[0]]) {
			loc[0]++ // the character before an imported evaluate( is not part of the call
		}
		l.genericCall(g, loc)
		l.calls++
		return
	}
}

func (l *lineScan) genericCall(g genericCall, loc []int) {
	c := l.f("call", "", strings.TrimRight(strings.TrimLeft(l.line[loc[0]:loc[1]], ".:"), "( "))
	c.Purpose, c.cands, c.fileOnly, c.lite = g.purpose, g.cands, g.fileOnly, g.lite
	if !g.lite && !g.aiSDK && g.cands != nil {
		if l.traces == nil {
			l.traces = traces{}
		}
		c.recv, c.traced = l.traces.recv(l.lines, l.line[:loc[0]], l.sdk, 0)
		c.multi = len(g.cands) > 1
		if c.recv == "" && l.libs.jvmGenai { // Client names no vendor to traces.recv: the client made in this file does
			c.traced = false
		}
		if !c.traced {
			c.factory = importedFactory(l.lines, l.line[:loc[0]])
		}
	}
	w := window(l.lines, l.i, loc[1]-1)
	if g.sqlBack {
		w = l.line
		for k := l.i - 1; k >= max(0, l.i-10) && !strings.Contains(strings.ToUpper(w), "SELECT"); k-- {
			w = l.lines[k] + "\n" + w
		}
	}
	l.callSettings(g, &c, w)
	l.callModel(g, &c, w)
	if g.lite {
		c.liteTarget(w)
		c.liteVar = c.Model == "" && c.cands == nil
		c.open = c.liteVar && !slices.ContainsFunc(l.lines, baseArgRe.MatchString)
	}
	l.add(c)
}

// callSettings reads flags and data categories from the call's argument window w.
func (l *lineScan) callSettings(g genericCall, c *Finding, w string) {
	c.Flags = callFlags(w, g.flag)
	if g.aiSDK && strings.HasPrefix(g.purpose, "chat") {
		l.add(l.f(aiSDKTelemetry(w), "", "")) // read by sentryAuto; never output
	}
	if strings.Contains(c.Match, "responses.") && !storeSetRe.MatchString(w) {
		c.Flags = append(c.Flags, "responses-store-default")
	}
	if strings.Contains(strings.ToLower(c.Match), "stream") && !contains(c.Flags, "streaming") {
		c.Flags = append(c.Flags, "streaming")
	}
	if g.purpose != "retrieval" && g.purpose != "vector storage" {
		c.Flags = remove(c.Flags, "tenant-scoped")
	}
	c.Data = dataCategories(w)
}

// callModel reads the model and the provider the arguments name.
func (l *lineScan) callModel(g genericCall, c *Finding, w string) {
	for _, lit := range literals(w) {
		if mf, ok := classifyModel(lit); ok {
			c.Model, c.family, c.routed = mf.Match, mf.family, mf.routed
			if mf.Provider != "" && c.cands == nil && !mf.routed {
				c.cands, c.named = []string{mf.Provider}, true
			}
			break
		}
	}
	if m := shortInCallRe.FindStringSubmatch(w); m != nil && c.Model == "" {
		c.Model, c.family = m[1], "openai"
	}
	if g.aiSDK && gatewayModelRe.MatchString(w) && !l.vseen["vercel-ai-gateway"] {
		// A plain "provider/model" string goes to Vercel's AI Gateway (AI SDK 5
		// on), not to the maker. ponytail: an app that sets its own global
		// default provider is not seen.
		l.vseen["vercel-ai-gateway"] = true
		l.add(l.f("vendor-call", "vercel-ai-gateway", c.Match+"() with a \"provider/model\" string"))
	}
	if m := modelProviderRe.FindStringSubmatch(w); m != nil && c.cands == nil && lcPrefix[m[1]] != "" {
		c.cands, c.named = []string{lcPrefix[m[1]]}, true
	}
	if lcSplitRe.MatchString(w) && strings.Contains(strings.ToLower(c.Match), "chat") {
		// init_chat_model(model, model_provider=provider): a load_chat_model
		// helper that splits "provider/model" ids (LangGraph templates)
		l.add(Finding{File: l.rel, Kind: "lc-split"}) // read by resolve; never output
	}
	if m := rbProviderRe.FindStringSubmatch(w); l.kind == "rb" && m != nil && c.cands == nil && rubyLLMProv[m[1]] != "" {
		c.cands, c.named, c.routed = []string{rubyLLMProv[m[1]]}, true, false // RubyLLM.chat(provider: :openrouter)
	}
}

// liteTarget: where a LiteLLM call goes. Its provider argument or address wins
// over the model id.
func (c *Finding) liteTarget(w string) {
	liteTo := ""
	if m := liteProviderRe.FindStringSubmatch(w); m != nil {
		liteTo = litePrefix[m[1]]
	}
	// api_base="https://...": LiteLLM sends there, whatever maker the
	// model id names (openai/ is its route to any compatible server).
	if host, port, set, _ := baseURL(w); set && host != "" && host != "azure" && host != "bedrock" && host != "vertex" && liteTo == "" {
		liteTo = hostTarget(host, port)
	}
	if liteTo != "" {
		c.cands, c.named, c.routed = []string{liteTo}, true, false
		return
	}
	// the call's own model id names the vendor: "anthropic/claude-...", "gpt-4o"
	for _, lit := range literals(w) {
		if id := liteVendor(lit); id != "" {
			c.Model, c.cands, c.named, c.routed = lit, []string{id}, true, false
			break
		}
	}
}
