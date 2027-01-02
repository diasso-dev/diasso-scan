package scanner

import (
	"path"
	"regexp"
	"strings"
)

// ownVendorNote (field test 1219 #7, open class X1): Laminar's repo traces
// its own app with its own SDK. The row keeps its tier, since a repo like
// mem0 or langfuse really calls its own cloud, but the reader is told.
const ownVendorNote = "This vendor is named like the scanned repo or its package scope: if it is your own product, these calls go to your own service, not a subprocessor."

// ownHostNote: an AI client is pointed at a host named like the project.
const ownHostNote = "This host is named like the scanned repo or its homepage: if it is your own service, it is not a subprocessor."

// vendor: the vendor's id, Python module or package name, or npm scope or
// name matches one of the project's own names (repo folder, npm scope, root
// package name). ponytail: names only; a fork named like a vendor gets the note too.
func (o ownSet) vendor(id string) bool {
	p := byID[id]
	if p == nil {
		return false
	}
	names := append([]string{p.ID}, p.Pip...)
	for _, m := range p.Py {
		names = append(names, strings.Split(m, ".")[0])
	}
	for _, n := range p.NPM {
		scope, name, ok := strings.Cut(strings.TrimPrefix(n, "@"), "/")
		names = append(names, scope)
		if ok {
			names = append(names, name)
		}
	}
	for _, n := range names {
		if n = alnumRe.ReplaceAllString(strings.ToLower(n), ""); len(n) >= 4 && o.names[n] {
			return true
		}
	}
	return false
}

// ownSet: the project's own names (repo folder, npm scope, root package
// name) and domains (package homepage). A request to them is the product's
// own backend, update or share service, never an AI vendor (bench bugs 1, 9).
type ownSet struct {
	names, domains map[string]bool
	sdkDirs        map[string]string // folder of a vendor SDK package built in this repo -> vendor
}

var (
	ownAIHostRe = regexp.MustCompile(`^(?:ai|llms?|genai|inference)\.`)
	ownHomeRe   = regexp.MustCompile(`(?im)^\s*["']?(?:homepage|website|home-page|url)["']?\s*[:=]\s*["'](https?://[^"'\s]+)`)
	ownNameRe   = regexp.MustCompile(`(?m)^\s*["']?name["']?\s*[:=]\s*["']@?([\w.-]+)(/[\w.-]+)?["']`)
	alnumRe     = regexp.MustCompile(`[^a-z0-9]`)
	// hostingRe: shared hosts a homepage may sit on; they are nobody's own domain.
	hostingRe = regexp.MustCompile(`^(?:github\.(?:com|io)|gitlab\.com|npmjs\.(?:com|org)|pypi\.org|readthedocs\.(?:io|org)|vercel\.app|netlify\.app|pages\.dev|huggingface\.co|google\.com|medium\.com)$`)
)

func (o ownSet) name(n string) {
	if n = alnumRe.ReplaceAllString(strings.ToLower(n), ""); len(n) >= 4 {
		o.names[n] = true
	}
}

// ownMeta reads package metadata: homepage domains anywhere, the npm scope
// anywhere, the package name at the repo root only (a monorepo's "web" or
// "server" package names nothing).
func ownMeta(base, rel string, data []byte, o ownSet) {
	switch strings.ToLower(base) {
	case "package.json", "pyproject.toml", "setup.cfg", "setup.py":
	default:
		return
	}
	for _, m := range ownHomeRe.FindAllSubmatch(data, 8) {
		if u := urlRe.FindStringSubmatch(string(m[1])); u != nil {
			if d := regDomain(strings.ToLower(u[2])); !hostingRe.MatchString(d) {
				o.domains[d] = true
			}
		}
	}
	if m := ownNameRe.FindSubmatch(data); m != nil {
		if len(m[2]) > 0 { // @scope/pkg: the scope is the org
			o.name(string(m[1]))
		} else if !strings.Contains(rel, "/") {
			o.name(string(m[1]))
		}
		if name := string(m[1]); strings.Contains(rel, "/") && !devPath(rel) { // a package below the root: maybe a vendor SDK built here
			if len(m[2]) > 0 {
				name = "@" + name + string(m[2])
			}
			for _, id := range []string{npmIndex[name], pyIndex[strings.ReplaceAll(name, "-", "_")]} {
				if id != "" && kindOf(id) != "framework" && !strings.HasPrefix(name, "@mastra/") { // Mastra's voice packages are Mastra's, not the vendor's SDK
					o.sdkDirs[path.Dir(rel)+"/"] = id
				}
			}
		}
	}
}

// regDomain: the registrable domain (api.foo.co.uk -> foo.co.uk). ponytail:
// a short list of second-level suffixes, not the public suffix list.
func regDomain(h string) string {
	l := strings.Split(h, ".")
	n := 2
	if len(l) >= 3 && len(l[len(l)-1]) == 2 && (map[string]bool{"co": true, "com": true, "org": true, "net": true, "ac": true, "gov": true})[l[len(l)-2]] {
		n = 3
	}
	return strings.Join(l[max(0, len(l)-n):], ".")
}

func (o ownSet) inSDK(f Finding) bool {
	for dir, id := range o.sdkDirs {
		if f.Provider == id && strings.HasPrefix(f.File, dir) {
			return true
		}
	}
	return false
}

func (o ownSet) has(h string) bool {
	d := regDomain(h)
	return o.domains[d] || o.names[alnumRe.ReplaceAllString(strings.Split(d, ".")[0], "")]
}

// drop removes unlisted endpoints and outbound hosts on the project's own
// domains, and a vendor's findings inside that vendor's own SDK package
// (dify's sdks/nodejs-client is "dify-client": the SDK, not the app calling
// Dify; bench v0.3.0 V4). Calls from code outside the package still count,
// so a vendored or forked SDK (packages/openai) hides nothing else.
// ponytail: a package below the root only; the root package of a monorepo
// ("langfuse") names the product, not an SDK.
func (o ownSet) drop(all []Finding) []Finding {
	kept := all[:0]
	for _, f := range all {
		if o.inSDK(f) {
			continue
		}
		h, ok := strings.CutPrefix(f.Provider, "endpoint:")
		if f.Kind == "outbound-host" {
			h, ok = f.Match, true
		}
		// The project's own hosted AI service (Zammad's ai.zammad.com, #41) receives
		// a self-hosting customer's data: an ai. / llm. host stays an unlisted endpoint.
		// So does the host an AI SDK's client is pointed at: without it the call counts for the SDK's maker.
		if ok && f.Provider != configEndpoint && f.carrier == "" && o.has(h) && !(f.Kind == "endpoint" && ownAIHostRe.MatchString(h)) {
			continue
		}
		kept = append(kept, f)
	}
	return kept
}
