package scanner

import (
	"regexp"
	"strings"
)

// PHP SDKs besides openai-php (clients.go). PHP code writes a class by a short
// name, "new Client(", so the file's namespace and use lines say whose it is.

// phpSDK is a class that sends to a vendor: with new, or with one of its static calls.
type phpSDK struct {
	id     string
	static *regexp.Regexp // nil: only new
	env    bool           // reads the vendor's own base URL setting (ANTHROPIC_BASE_URL)
}

var (
	phpCloudRe = regexp.MustCompile(`^(?:fromEnvironment|withCredentials|withApiKey|withAccessToken)$`)
	phpSDKs    = map[string]phpSDK{
		`Anthropic\Client`:                    {id: "anthropic", env: true}, // anthropic-ai/sdk, the official one
		`Anthropic\Bedrock\Client`:            {id: "bedrock", static: phpCloudRe},
		`Anthropic\Bedrock\MantleClient`:      {id: "bedrock", static: phpCloudRe},
		`Anthropic\Vertex\Client`:             {id: "google-vertex", static: phpCloudRe},
		`Anthropic\Foundry\Client`:            {id: "azure-openai", static: phpCloudRe},
		`Anthropic`:                           {id: "anthropic", static: regexp.MustCompile(`^(?:client|factory|fromEnvironment)$`)}, // mozex/anthropic-php
		`Anthropic\Laravel\Facades\Anthropic`: {id: "anthropic", static: regexp.MustCompile(`^(?:messages|completions|batches|files|agents|sessions)$`), env: true},
		`Gemini`:                              {id: "google-gemini", static: regexp.MustCompile(`^(?:client|factory)$`)}, // google-gemini-php/client
		`Gemini\Laravel\Facades\Gemini`:       {id: "google-gemini", static: regexp.MustCompile(`^(?:\w+Model|chat|geminiPro|geminiFlash)$`)},
		`GeminiAPI\Client`:                    {id: "google-gemini"}, // gemini-api-php/client
		`Orhanerday\OpenAi\OpenAi`:            {id: "openai"},
	}
	phpSDKHintRe = hinted(`\b(?:Anthropic|Gemini|GeminiAPI|Orhanerday)\b`)
	phpNSRe      = regexp.MustCompile(`(?m)^\s*(?:<\?php\s+)?namespace\s+([\w\\]+)\s*[;{]`)
	phpUseRe     = regexp.MustCompile(`(?m)^\s*use\s+\\?([A-Za-z_][\w\\]*?)(?:\\\{([^}]*)\}|(?:\s+as\s+(\w+))?)\s*;`)
	phpNameRe    = regexp.MustCompile(`\bnew\s+(\\?[A-Za-z_][\w\\]*)|(?:^|[^\w\\$>])(\\?[A-Za-z_][\w\\]*)::(\w+)\(`)
	// phpMovedRe: a folder that tools like Strauss and PHP-Scoper put copied packages under (Acme\Dependencies\GeminiAPI\Client).
	phpMovedRe   = regexp.MustCompile(`(?i)(?:^|\\)\w*(?:vendor|dependenc|prefixed|scoped|third_?party)\w*\\$`)
	phpSetBaseRe = regexp.MustCompile(`->(?:withBaseUr[il]|setBaseURL|setCustomURL)\(\s*(?:["'](?:https?://)?([\w.-]+)(?::(\d+))?[^"']*["'])?`)
	phpKeyArgRe  = regexp.MustCompile(`\b(?:apiKey|authToken|credentials)\s*:|^\(\s*[^\s):]+\s*[,)]`)
	phpAssignRe  = regexp.MustCompile(`(\$\w+(?:->\w+)*)\s*=\s*\(?\s*(?:new\s+)?$`)
	phpIfRe      = regexp.MustCompile(`\bif\s*\(|\?\s*$`)
)

// phpFile is what a PHP file's names mean.
type phpFile struct {
	ns   string
	uses map[string]string // short name -> full name
}

func phpFileOf(joined string) *phpFile {
	if !phpSDKHintRe.MatchString(phpSDKHintRe.in(joined, "")) {
		return nil
	}
	p := &phpFile{uses: map[string]string{}}
	if m := phpNSRe.FindStringSubmatch(joined); m != nil {
		p.ns = m[1]
	}
	add := func(full, as string) {
		if as == "" {
			as = full[strings.LastIndexByte(full, '\\')+1:]
		}
		p.uses[as] = full
	}
	for _, m := range phpUseRe.FindAllStringSubmatch(joined, -1) {
		if m[2] == "" {
			add(m[1], m[3])
			continue
		}
		for _, part := range strings.Split(m[2], ",") {
			if w := strings.Fields(part); len(w) == 1 {
				add(m[1]+`\`+w[0], "")
			} else if len(w) == 3 && w[1] == "as" {
				add(m[1]+`\`+w[0], w[2])
			}
		}
	}
	return p
}

// sdk: the SDK class a name in this file stands for.
func (p *phpFile) sdk(name string) (string, phpSDK, bool) {
	full := strings.TrimPrefix(name, `\`)
	if full == name {
		first, rest, _ := strings.Cut(name, `\`)
		if u := p.uses[first]; u != "" {
			full = strings.TrimSuffix(u+`\`+rest, `\`)
		} else if p.ns != "" {
			full = p.ns + `\` + name
		}
	}
	for at := 0; ; {
		if s, ok := phpSDKs[full[at:]]; ok && (at == 0 || phpMovedRe.MatchString(full[:at])) {
			return full[at:], s, true
		}
		i := strings.IndexByte(full[at:], '\\')
		if i < 0 {
			return "", phpSDK{}, false
		}
		at += i + 1
	}
}

// find: the vendor-calls of those SDKs on line i.
func (p *phpFile) find(line string, lines []string, i int, f func(kind, prov, match string) Finding) (out []Finding) {
	for _, m := range phpNameRe.FindAllStringSubmatchIndex(line, -1) {
		at, name, call := m[2], "", ""
		if at >= 0 {
			name = line[at:m[3]]
		} else {
			at = m[4]
			name, call = line[at:m[5]], line[m[6]:m[7]]
		}
		full, s, ok := p.sdk(name)
		if !ok || inText(line[:at]) || (call == "") != (s.static == nil) || call != "" && !s.static.MatchString(call) {
			continue
		}
		match := "new " + full
		if call != "" {
			match = full + "::" + call
		}
		v := f("vendor-call", s.id, match+"()")
		if s.env {
			v.defEP = s.id
		}
		w := ""
		if open := strings.IndexByte(line[m[1]-1:], '('); open >= 0 {
			w = window(lines, i, m[1]-1+open)
		}
		plain := v
		sdkRedirect(&v, w)
		if s.env && v.Provider == configEndpoint && !phpKeyArgRe.MatchString(w) {
			v = plain // no key passed: the SDK sends ANTHROPIC_API_KEY, and a null address is its own
		}
		if host, port, rest, set := phpBase(lines, i, at); v.carrier == "" && set {
			if host == "" {
				sdkRedirect(&v, "baseUrl="+rest)
			} else if id := hostTarget(host, port); id != s.id {
				v.carrier, v.Provider, v.Match = s.id, id, v.Match+" base URL "+host
			}
		}
		if v.carrier != "" && v.Provider != configEndpoint {
			v.defEP = ""
		}
		out = append(out, v)
	}
	return out
}

// phpBase: the address set on the client made at column at of line i, in the
// same statement or on its variable in the 30 lines below. host is "" when the
// address is no literal; rest is the code after the call's "(".
func phpBase(lines []string, i, at int) (host, port, rest string, set bool) {
	body := lines[i][at:] + "\n" + strings.Join(lines[i+1:min(len(lines), i+31)], "\n")
	end := strings.IndexByte(body, ';')
	if end < 0 {
		end = len(body)
	}
	name := ""
	if m := phpAssignRe.FindStringSubmatch(lines[i][:at]); m != nil {
		name = m[1]
	}
	for _, m := range phpSetBaseRe.FindAllStringSubmatchIndex(body, -1) {
		if m[0] > end && (name == "" || !strings.HasSuffix(body[:m[0]], name)) {
			continue
		}
		// "if ($base) { $c->setBaseURL($base); }": without it, the vendor's own address.
		if before := body[:m[0]]; m[2] < 0 && phpIfRe.MatchString(before[strings.LastIndexByte(before, ';')+1:]) {
			continue
		}
		if m[2] >= 0 {
			host = strings.ToLower(body[m[2]:m[3]])
		}
		if m[4] >= 0 {
			port = body[m[4]:m[5]]
		}
		return host, port, body[m[1]:min(len(body), m[1]+200)], true
	}
	return "", "", "", false
}
