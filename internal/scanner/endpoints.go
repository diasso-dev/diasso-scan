package scanner

import (
	"path"
	"regexp"
	"strings"
)

// urls reads the endpoints on the line. A templated host label
// (f"https://{svc}.openai.azure.com", `https://${name}.openai.azure.com`) is
// matched as "*". A vendor host is an endpoint only where it is sent: a request
// or client argument, a base-URL setting, or a name that reaches one in this
// file. Anywhere else (a comparison, a host table) it is a "host" mention.
func (l *lineScan) urls() {
	if !strings.Contains(l.line, "://") { // putting x0tmpl in for a template never makes one
		return
	}
	tline, tlow := l.line, l.low
	if tmplHostRe.in(l.line, l.low) != "" {
		tline = tmplLabels(l.line)
		tlow = foldLine(tline)
	}
	for _, mi := range urlRe.FindAllStringSubmatchIndex(urlRe.in(tline, tlow), -1) {
		l.url(tline, mi)
	}
}

// urlRead is one URL on a line and what is known about it so far.
type urlRead struct {
	text               string // the line, templated labels replaced
	at                 []int  // urlRe's match indices in text
	pre                string // valuePrefix: the key or argument the URL is given to
	scheme, host, path string

	id, region string // the vendor, or "endpoint:host" for a host outside the table
	sure       bool   // false: a shared Azure host that may be another service
	canSend    bool   // the file and the path allow a request here
	sent       bool   // a request or client setting uses it
	addr       bool   // set under a base-URL key
	name       string // the variable it is stored in, when not sent on the spot
	site, vend bool   // the vendor's web page; found through the vendor's domain
}

// url lists one URL: whose it is, whether it is sent, then the finding.
func (l *lineScan) url(tline string, mi []int) {
	u := &urlRead{text: tline, at: mi, pre: valuePrefix(tline, mi[0]), sure: true,
		scheme: strings.ToLower(tline[mi[2]:mi[3]]), path: tline[mi[6]:mi[7]],
		host: strings.ReplaceAll(strings.ToLower(tline[mi[4]:mi[5]]), "x0tmpl", "*")}
	if !l.urlVendor(u) {
		return
	}
	l.urlSent(u)
	l.urlUnlisted(u)
	if u.id == "" || l.hosts[u.host] {
		return
	}
	l.hosts[u.host] = u.sent || !strings.HasPrefix(u.id, "endpoint:") // a pending unlisted host may still be an outbound host
	l.add(l.urlFinding(u))
	if um := urlModelRe.FindStringSubmatch(u.path); um != nil {
		if mf, ok := classifyModel(um[1]); ok && l.readsModels() {
			mf.File, mf.Line = l.rel, l.ln
			l.add(mf)
		}
	}
}

// urlVendor names the vendor of the host. It returns false for a URL that is
// no endpoint at all.
func (l *lineScan) urlVendor(u *urlRead) bool {
	u.id, u.region = matchHost(strings.ReplaceAll(u.host, "*", "x0tmpl"))
	if mcpPathRe.MatchString(u.path) {
		// An MCP server (api.githubcopilot.com/mcp/, mcp.exa.ai/mcp in an MCP
		// catalog): MCP use (appSignals), not a model or search API, and not an
		// unlisted AI endpoint (bench v0.3.0 V3, run 8 X3). ponytail: the
		// /mcp path only; an MCP server on another path stays a host.
		return false
	}
	if u.id == "" {
		u.id = pathVendor(u.host + u.path)
	}
	if azureSharedRe.MatchString(u.host) {
		if u.id, u.sure = azureShared(u.path, l.lines, l.i, l.azureOther, l.azureOpen); u.id == "" {
			return false
		}
	}
	return true
}

// urlSent works out whether a request or client setting uses the URL.
func (l *lineScan) urlSent(u *urlRead) {
	// A consumer web host (claude.ai, chatgpt.com) counts only as a request
	// URL, never through a url: key in a listing (QA T5). Nor does a
	// vendor's bare site root (url: 'https://metaso.cn/' in a mini-app
	// list, bench run 7 W4); a cluster host's root (x.cloud.qdrant.io) still does.
	// A web page on a vendor's API host (fetch("https://ollama.com/library")
	// reads the model catalog page, continue fetchModels.ts) is not its API.
	u.canSend = l.canSend && !(u.id != "" && vendorPageRe.MatchString(u.path))
	siteRoot := strings.Trim(u.path, "/") == "" && strings.TrimPrefix(u.host, "www.") == regDomain(u.host)
	u.sent = u.canSend && sentAt(l.lines, l.i, u.text, u.at[0], (u.id != "" && !siteRoot || apiURLRe.MatchString(u.host+u.path)) && !webHost(u.host))
	u.sent = u.sent || l.jsonFile && u.id != "" && baseKeyRe.MatchString(u.pre) && (l.jsonBase || !l.dataOnly && jsonKeyEnv(l.lines, l.i, u.at[0])) ||
		l.camundaREST && u.id != "" && camundaValueRe.MatchString(u.pre)
	// addr: set under a base-URL key. The slot of an address parameter
	// (W1) sends the value but is not addr: a helper's endpoint
	// parameter takes any URL, weather and billing APIs too.
	u.addr = u.sent && (baseKeyRe.MatchString(ctxPrefix(l.lines, l.i, u.pre)) || endpointCtorRe.MatchString(u.pre))
	if l.code && u.canSend && urlGetterRe.MatchString(argParam(l.params, u.pre)) {
		u.sent = true
	}
	if u.canSend && !u.sent && l.code && u.id != "" && !webHost(u.host) && returnRe.MatchString(u.text[:u.at[0]]) && urlGetter(l.lines, l.i) {
		u.sent = true // AIProvider::Groq => Ok("https://api.groq.com/..."), in fn get_base_url
	}
	if u.canSend && !u.sent && l.code && u.id != "" && !webHost(u.host) && (returnedAndSent(l.lines, l.i, u.pre) || tableSent(l.lines, l.i, u.pre)) {
		u.sent = true // fetch(runtimeUrl(region)), with runtimeUrl returning this URL; fetch(HOSTS[name])
	}
	if u.canSend && !u.sent && l.kind == "go" && !csFile(l.rel) && !cFile(l.rel) && u.id != "" && !siteRoot && !webHost(u.host) && !modelListPathRe.MatchString(u.path) && goSent(l.lines, l.i, u.at[0]) {
		u.sent = true // u, err := url.Parse("https://..."); a POST request with u.String()
	}
	if u.canSend && !u.sent && u.id != "" && !siteRoot && !webHost(u.host) && !modelListPathRe.MatchString(u.path) && csFile(l.rel) && csSent(l.lines, l.i, u.at[0]) {
		u.sent = true // public string BaseUri { get; set; } = "https://..."; await PostJson(client, "https://...", body)
	}
	if u.canSend && !u.sent && u.id != "" && !siteRoot && !webHost(u.host) && cFile(l.rel) && !cModelList(u) && cSent(l.lines, l.i, u.pre) {
		u.sent = true // http.begin("https://..."); curl_easy_setopt(curl, CURLOPT_URL, CHAT_URL)
	}
	if u.canSend && !u.sent {
		u.name = assignedName(l.lines, l.i, u.text, u.at[0])
		if u.name != "" && u.id != "" && csFile(l.rel) && csOwnVar(l.lines, l.i, u.at[0]) {
			u.name = "" // csSent has looked at all it reaches
		}
	}
	if inWatchTable(l.lines, l.i) { // a service it recognises, not one it calls
		u.sent, u.addr, u.name = false, false, ""
		l.hosts[u.host] = l.hosts[u.host] || u.id == "" // no outbound host either (stringLiterals)
	}
	if u.id != "" && !u.sent && u.name == "" && webHost(u.host) {
		u.id = "" // a consumer web host counts only as a request URL
	}
}

// urlUnlisted: a request to a host outside the vendor table.
func (l *lineScan) urlUnlisted(u *urlRead) {
	if u.id == "" && l.code && (u.sent || u.name != "") && strings.HasPrefix(hostTarget(u.host, ""), "endpoint:") && !placeholderHost(u.host) && !nonAIHost(u.host) {
		u.id = "endpoint:" + u.host // a request to a host outside the table: kept only in AI-related files (resolve)
		// A vendor's login, console or docs host is that vendor's, as a
		// mention. ponytail: another host under its domain stays an unlisted
		// endpoint: api.inference.wandb.ai is not W&B Weave, and
		// router.tetrate.ai/auth is a signup page (50-app re-run 12-22).
		if v, ws := vendorHost(u.host); v != "" && ws {
			u.id, u.site, u.vend = v, true, true
		} else if authPathRe.MatchString(u.path) {
			u.id = "" // an OAuth / token / userinfo URL is a login, not an AI endpoint (lobe-chat's Google userinfo probe)
		}
	}
}

// urlFinding is the finding for a URL with a known vendor or an unlisted host.
func (l *lineScan) urlFinding(u *urlRead) Finding {
	e := l.f("endpoint", u.id, u.host)
	// A chat / generation-shaped path makes the request AI-related in any file.
	// So does an address setting next to an LLM client name (a provider
	// registry file that imports no AI library; bench run 7 W3), unless it
	// is an OAuth login URL (tokenEndpoint: 'https://auth.openai.com/oauth/token').
	// A base URL that names the API it speaks (openai.qiniu.com/v1,
	// api.longcat.chat/openai/v1) needs no client name near it.
	// A vendor's own other host keeps the catch-all's gate: it alone
	// never makes a file AI-related (hermes-agent's LINE adapter).
	e.aiOnly = (strings.HasPrefix(u.id, "endpoint:") || u.vend) && !aiPathRe.MatchString(u.path) &&
		!(u.addr && !authPathRe.MatchString(u.path) && (aiDialectURLRe.MatchString(u.host+u.path) || aiIdentNear(l.lines, l.i)))
	e.assign = u.name
	// Anywhere else an unlisted host is an AI endpoint only when its call
	// site carries an AI payload or path (bench bug 1): a weather,
	// Airtable or login request in an AI tool is another outbound host.
	e.aiSig = !e.aiOnly || aiHostRe.MatchString(u.host) || aiSigPathRe.MatchString(u.path) || aiCallSite(l.lines, l.i) || u.addr && inVendorTable(l.lines, l.i)
	if e.aiOnly && u.sent && (!e.aiSig || shareHostRe.MatchString(u.host)) && !u.vend {
		e.Kind, e.Provider = "outbound-host", ""
	}
	l.urlKind(u, &e)
	if e.Kind == "endpoint" {
		e.Region = u.region
	}
	if u.scheme == "http" || u.scheme == "ws" {
		e.Flags = []string{"plaintext-http"}
	}
	return e
}

// urlKind turns an endpoint into a "host" mention when nothing is sent to it.
func (l *lineScan) urlKind(u *urlRead, e *Finding) {
	// A constant or setting that holds the vendor's model list (Sentry's
	// OPENROUTER_MODELS_API_URL, read for prices) is a catalog read: it
	// sends the vendor no customer data (bench run 9 X14). ponytail: a
	// model list fetched in place (fetchJson(".../v1/models",
	// { Authorization: k })) still counts, as it carries the customer's
	// key; a keyed request through such a constant reads as a catalog read.
	// Gemini generates under /v1beta/models/{model}:generateContent, so
	// its /models is a generation base (gpt_academic gemini_endpoint);
	// Replicate runs models under /v1/models/{owner}/{name}/predictions.
	// A static model catalog file (models.dev/api.json, NVIDIA's
	// featured-models.json) is downloaded, never sent data (run 10 AA8).
	// A key next to the list URL (Authorization: Bearer {key} in the
	// fetch, required_env=("OPENAI_API_KEY",) in a provider registry
	// whose calls go through a library) still counts (v0.4.2 R2).
	if !u.sent && u.name == "" || modelCatalogFileRe.MatchString(u.path) || !strings.HasPrefix(u.id, "endpoint:") && u.id != "google-gemini" && u.id != "replicate" && modelListPathRe.MatchString(u.path) && assignEndRe.MatchString(u.pre) && !keyNear(l.lines, l.i) {
		e.Kind = "host"
	}
	if e.Kind == "host" && u.canSend && l.code && !webHost(u.host) && !strings.HasPrefix(u.id, "endpoint:") && (!modelListPathRe.MatchString(u.path) || cFile(l.rel) && !cModelList(u)) && !modelCatalogFileRe.MatchString(u.path) {
		if fn := returnedBy(l.lines, l.i, u.pre); fn != "" && !cFile(l.rel) {
			e.xname, e.xregion = fn+"(", u.region
		} else if cFile(l.rel) {
			e.xname, e.xregion = cName(u.pre), u.region
			if fn := cReturnedBy(l.lines, l.i, u.pre); fn != "" {
				e.xname = fn + "("
			}
		} else if jvmFile(l.rel) {
			e.xenum, e.xregion = enumAddress(l.lines, l.i, strings.Index(l.line, u.text[u.at[0]:u.at[1]])), u.region
		} else if m := phpFormRe.FindStringSubmatch(u.pre); m != nil && path.Ext(l.rel) == ".php" {
			e.xform, e.xregion = m[1], u.region
		}
	}
	if u.site {
		e.Kind, e.site, e.xname = "host", true, ""
	}
	if !u.sure {
		e.Kind, e.assign, e.xname = "host", "", ""
	}
	// A stub request with a placeholder key ('Token YOUR_API_KEY', big-AGI #45) sends nothing real.
	// at indexes text, where x0tmpl can make the line longer than lines[i]
	// (PostHog: `${h}` -> x0tmpl panicked in window), so window reads text.
	if u.sent && placeholderKey(window(append([]string{u.text}, l.lines[l.i+1:]...), 0, u.at[1])) {
		e.Kind = "host"
	}
}

// stringLiterals: model ids and bare hosts in string literals (and bare config values).
func (l *lineScan) stringLiterals() {
	// Model ids in string literals (and bare config values).
	lits, litAt := literalsAt(l.line)
	if !l.code {
		if m := cfgValueRe.FindStringSubmatchIndex(l.line); m != nil {
			lits, litAt = append(lits, l.line[m[2]:m[3]]), append(litAt, m[2])
		}
	}
	for li, lit := range lits {
		// A string that is exactly a URL to a host outside the vendor table:
		// listed as an outbound host when the file is AI-related (a docs
		// search or tool endpoint an assistant calls).
		if m := urlRe.FindStringSubmatch(lit); l.code && m != nil && m[0] == lit && apiURLRe.MatchString(m[2]+m[3]) {
			h := strings.ToLower(m[2])
			_, parent, _ := strings.Cut(h, ".")
			if vendor, _ := matchHost(parent); vendor == "" && vendorDomains[regDomain(h)] == "" && !l.hosts[h] && strings.HasPrefix(hostTarget(h, ""), "endpoint:") && !nonAIHost(h) { // au.api.openai.com: a vendor's regional host
				l.hosts[h] = true
				o := l.f("outbound-host", "", h)
				o.aiOnly = true
				l.add(o)
			}
		}
		host := strings.ToLower(lit)
		if tmplHostRe.in(lit, host) != "" { // "bedrock-runtime.{region}.amazonaws.com"
			host = strings.ToLower(tmplHostRe.ReplaceAllString(lit, "x0tmpl"))
		}
		id, _ := matchHost(host)
		host = strings.ReplaceAll(host, "x0tmpl", "*")
		sure := true
		if azureSharedRe.MatchString(lit) {
			id, sure = azureShared("", l.lines, l.i, l.azureOther, l.azureOpen)
		}
		if id != "" && !l.hosts[host] {
			l.hosts[host] = true
			e := l.f("host", id, host)
			if !sure {
				// stays a mention
			} else if l.canSend && (sentAt(l.lines, l.i, l.line, litAt[li], true) || cFile(l.rel) && cSent(l.lines, l.i, valuePrefix(l.line, litAt[li]))) {
				e.Kind = "endpoint"
			} else if l.canSend {
				if e.assign = assignedName(l.lines, l.i, l.line, litAt[li]); e.assign != "" {
					e.Kind = "endpoint"
				}
			}
			if e.Kind == "host" && sure && l.canSend && cFile(l.rel) && !webHost(e.Match) {
				e.xname = cName(valuePrefix(l.line, litAt[li]))
			}
			if e.Kind == "endpoint" || !webHost(e.Match) {
				l.add(e)
			}
		}
		if m := pydPrefixRe.FindStringSubmatch(lit); m != nil && l.kind == "py" && l.pydFile && pydPrefix[m[1]] != "" {
			l.add(l.f("vendor-call", pydPrefix[m[1]], "Pydantic AI "+m[1]+":<model>"))
		}
		mf, ok := classifyModel(lit)
		if !ok {
			mf, ok = shortModel(lit, l.line[:litAt[li]])
		}
		if id, slash := strings.CutPrefix(lit, "/"); !ok && slash && joinedRe.MatchString(l.line[:litAt[li]]) { // provider + "/gpt-4o"
			if modelFamily(id) != "" {
				mf, ok = classifyModel(id)
			}
		}
		if ok && l.readsModels() && !l.goneModel(litAt[li]) {
			mf.File, mf.Line = l.rel, l.ln
			// help or example text: "e.g. 'anthropic/claude-x'", placeholder="openai/gpt-4o-mini"
			mf.text = l.code && (inLiteral(l.line[:litAt[li]]) || exampleKeyRe.MatchString(valuePrefix(l.line, litAt[li])))
			mf.lcVal = codeValue(l.kind, l.line, litAt[li], lit)
			mf.setting = l.kind == "py" && mf.lcVal && modelSettingRe.MatchString(valuePrefix(l.line, litAt[li])) && !kwargLineRe.MatchString(l.line)
			mf.set = shortClaudeID(lit) != "" && setsModel(l.line, litAt[li])
			mf.compared = l.code && comparedModel(l.line, litAt[li], litAt[li]+len(lit)+2)
			mf.liteProxy = l.proxyModel[l.i] != ""
			mf.loaded = l.code && strings.Contains(lit, "/") && loadsWeights(l.lines, l.i, litAt[li])
			l.add(mf)
		}
	}
	if l.kind == "go" && l.readsModels() {
		for _, at := range bodyModels(l.line) {
			if mf, ok := classifyModel(l.line[at[0]:at[1]]); ok {
				mf.File, mf.Line, mf.lcVal = l.rel, l.ln, true
				l.add(mf)
			}
		}
	}
}

// baseURLSettings: a setting that points an SDK at another vendor.
func (l *lineScan) baseURLSettings() {
	if !l.code { // the vendor's id only, never the value
		if m := sdkBaseRe.FindStringSubmatch(sdkBaseRe.in(l.line, l.low)); m != nil {
			b := l.f("sdk-base", hostTarget(strings.ToLower(m[3]), m[4]), "openai") // read by resolve; never output
			if m[2] != "" {
				b.Match = "anthropic"
			}
			l.add(b)
		}
		if sw, to, ok := switchedOn(false, l.line, l.lines, l.i); ok {
			l.add(l.f("sdk-base", to, sw))
		}
		if pair := k8sEnv(l.lines, l.i); pair != "" {
			if m := sdkBaseRe.FindStringSubmatch(pair); m != nil {
				b := l.f("sdk-base", hostTarget(strings.ToLower(m[3]), m[4]), "openai")
				if m[2] != "" {
					b.Match = "anthropic"
				}
				l.add(b)
			}
			if sw, to, ok := switchedOn(false, pair, nil, 0); ok {
				l.add(l.f("sdk-base", to, sw))
			}
		}
	} else if sw, to, ok := switchedOn(true, l.line, l.lines, l.i); ok {
		b := l.f("sdk-base", to, sw)
		b.fileOnly = true
		l.add(b)
	}
}

// tableURLRe: an entry's address in a table: "api_base": "https://host.
var tableURLRe = regexp.MustCompile(`^\s*["']?([\w-]+)["']?\s*[:=]\s*["'](?:https?|wss?)://([^/"':\s]+)`)

// inVendorTable: line i gives the address of one entry in a table ("anyscale": { "api_base": "https://..." }) and
// most other entries give a known vendor's address under the same key. The entries can be long, so this does not
// depend on what stands a few lines away, as aiCallSite does. ponytail: by indentation, 600 lines each way.
func inVendorTable(lines []string, i int) bool {
	vendors, others := tableHosts(lines, i)
	return len(vendors) >= 2 && len(vendors) > len(others)
}

// hostPatternRe: a key with the hosts an entry is recognised by: hostSuffixes: ['stripe.com'].
var hostPatternRe = regexp.MustCompile(`(?i)^\s*["']?(?:host(?:name)?|domain)_?(?:suffix(?:es)?|patterns?)["']?\s*[:=]`)

// inWatchTable: line i gives the address of one entry in a table of services to recognise, in traffic or in other
// people's code (akasecurity/ai-tc): the entry says which hosts belong to it, and most entries are no AI vendors.
// Both are needed. A model picker matches hosts too (BeefTV), and an integration platform lists every kind of
// service with its address (no host patterns), and those two do send.
func inWatchTable(lines []string, i int) bool {
	if !tableURLRe.MatchString(lines[i]) {
		return false
	}
	ind, own := indentOf(lines[i]), false
	for _, step := range []int{-1, 1} {
		for k := i + step; k >= 0 && k < len(lines) && k-i < 60 && i-k < 60 && !own; k += step {
			if n := indentOf(lines[k]); strings.TrimSpace(lines[k]) != "" && n < ind {
				break
			} else if n == ind {
				own = hostPatternRe.MatchString(lines[k])
			}
		}
	}
	if !own {
		return false
	}
	vendors, others := tableHosts(lines, i)
	services := 0
	for h := range others {
		if !aiHostRe.MatchString(h) {
			services++
		}
	}
	return services >= 4 && services > len(vendors)+len(others)-services
}

// tableHosts: the vendors and the other hosts that the entries around line i give under the same key as line i.
func tableHosts(lines []string, i int) (vendors, others map[string]bool) {
	at := tableURLRe.FindStringSubmatch(lines[i])
	ind := indentOf(lines[i])
	if at == nil || ind == 0 {
		return nil, nil
	}
	entry := -1 // the indentation of the entries' own lines
	vendors, others = map[string]bool{}, map[string]bool{}
	read := func(l string) bool { // false: past the table
		n := indentOf(l)
		if strings.TrimSpace(l) == "" {
			return true
		}
		if n < ind && entry < 0 {
			entry = n
		}
		if entry >= 0 && n < entry {
			return false
		}
		if m := tableURLRe.FindStringSubmatch(l); m != nil && n == ind && m[1] == at[1] && m[2] != at[2] {
			if id, _ := matchHost(strings.ToLower(m[2])); id != "" {
				vendors[id] = true
			} else {
				others[m[2]] = true
			}
		}
		return true
	}
	for k := i - 1; k >= max(0, i-600) && read(lines[k]); k-- {
	}
	for k := i + 1; k < min(len(lines), i+600) && read(lines[k]); k++ {
	}
	return vendors, others
}

var (
	// jsonKeyEnvRe: a JSON key whose value is the name of the setting with the API key.
	jsonKeyEnvRe  = regexp.MustCompile(`(?i)"(?:[\w-]*(?:key|token)[_-]?env(?:[_-]?(?:var|name))?|env[_-]?(?:var[_-]?)?key)"\s*:\s*"(?-i:[A-Z][A-Z0-9]*_[A-Z0-9_]+)"`)
	jsonAuthObjRe = regexp.MustCompile(`(?i)"[\w-]*(?:auth|credential)[\w-]*"\s*:\s*$`)
)

// jsonKeyEnv: the object that holds the URL at column at of line i, or its auth
// object, names the setting with the key. A provider file (libre-webui's
// plugins/openai-tts.json), not a list of addresses: some client reads both.
func jsonKeyEnv(lines []string, i, at int) bool {
	before := strings.Join(append(append([]string{}, lines[max(0, i-60):i]...), lines[i][:min(at, len(lines[i]))]), "\n")
	after := lines[i][min(at, len(lines[i])):] + "\n" + strings.Join(lines[i+1:min(len(lines), i+60)], "\n")
	before, after = before[max(0, len(before)-6000):], after[:min(len(after), 6000)]
	start, depth := 0, 0
	for k := len(before) - 1; k >= 0; k-- { // the "{" that opens the URL's object
		if before[k] == '}' {
			depth++
		} else if before[k] == '{' {
			if depth--; depth < 0 {
				start = k + 1
				break
			}
		}
	}
	obj := before[start:] + after
	var own strings.Builder
	depth, auth := 0, false
	for k := 0; k < len(obj) && depth >= 0; k++ {
		switch obj[k] {
		case '{':
			if depth++; depth == 1 {
				auth = jsonAuthObjRe.MatchString(obj[max(0, k-60):k])
			}
		case '}':
			depth--
		}
		if depth == 0 || depth == 1 && auth {
			own.WriteByte(obj[k])
		}
	}
	return jsonKeyEnvRe.MatchString(own.String())
}
