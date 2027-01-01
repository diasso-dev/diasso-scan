package scanner

import (
	"regexp"
	"strings"
)

func nonAIHost(h string) bool { return nonAIHostRe.MatchString(h) || noHostRe.MatchString(h) }

// noHostRe: no company's address: only a template and an ending (f"https://{provider}.com"), or an ending nobody can register.
var noHostRe = regexp.MustCompile(`^(?:\*\.)+[a-z]{2,}$|\.(?:invalid|test|example)$`)

// tmplLabels puts x0tmpl in for each template. One right behind the host is the path:
// `https://api.openai.com${path}` is api.openai.com and not "api.openai.comx0tmpl".
func tmplLabels(s string) string {
	return tmplPathRe.ReplaceAllString(tmplHostRe.ReplaceAllString(s, "x0tmpl"), "$1/x0tmpl$2")
}

var tmplPathRe = regexp.MustCompile(`(?i)(://(?:[a-z0-9-]+\.)+[a-z]{2,})x0tmpl($|[^a-z0-9_.:-])`)

// vendorDomains: registrable domain -> vendor, from the table's API hosts
// (api\.openai\.com -> openai.com). Shared clouds and companies with many
// products stay out: a host under googleapis.com or nvidia.com is not the AI
// API's by its domain alone. Two vendors on one domain: neither.
// ponytail: hosts written as an alternation (api\.cohere\.(?:ai|com)) add no
// domain; list one here by hand if its login or console host shows up.
var vendorDomains = func() map[string]string {
	shared := map[string]bool{"amazonaws.com": true, "api.aws": true, "azure.com": true, "windows.net": true, "googleapis.com": true,
		"microsoft.com": true, "microsoft.ai": true, "bing.com": true, "cloudflare.com": true, "ibm.com": true, "nvidia.com": true,
		"tencent.com": true, "tencentcloudapi.com": true, "aliyuncs.com": true, "baidubce.com": true, "bytedance.com": true,
		"bytepluses.com": true, "volces.com": true, "sberbank.ru": true, "gitee.com": true, "huggingface.cloud": true, "hf.space": true,
		"langchain.com": true, "datastax.com": true, "meta.ai": true, "llama.com": true, "xf-yun.com": true, "wair.ac.cn": true}
	out := map[string]string{}
	for _, p := range providers {
		for _, h := range p.Hosts {
			s := strings.ReplaceAll(h, `\.`, ".")
			tail := strings.TrimLeft(s[strings.LastIndexAny(s, `)]?*+|\{}`)+1:], ".")
			d := regDomain(tail)
			if !strings.Contains(tail, ".") || shared[d] {
				continue
			}
			if v, ok := out[d]; ok && v != p.ID {
				out[d] = ""
			} else {
				out[d] = p.ID
			}
		}
	}
	return out
}()

// siteLabelRe: a vendor's login, console, docs or web site, not its API
// (auth.openai.com, platform.openai.com, console.anthropic.com).
var siteLabelRe = regexp.MustCompile(`^(?:www|auth|login|oauth|sso|id|accounts?|console|platform|dashboard|app|studio|docs|help|support|community|cookbook|blog|cdn|developers?|learn|status|trust|privacy|chat)\.`)

// vendorHost: the vendor of a host outside the table that sits under a
// vendor's own domain. site: its login / console / docs host or bare domain,
// which is not an AI API: mentioned at most, never an AI endpoint. The scan
// folds only site hosts (see the catch-all in scanFile).
func vendorHost(h string) (id string, site bool) {
	d := regDomain(h)
	if id = vendorDomains[d]; id == "" {
		return "", false
	}
	return id, h == d || siteLabelRe.MatchString(h)
}

// webHost: a vendor's consumer / web-app host (chatgpt.com, chatglm.cn).
func webHost(h string) bool {
	for _, r := range hostRules {
		if r.web && r.re.MatchString(r.re.in(h, "")) {
			return true
		}
	}
	return false
}

// placeholderHost: documentation hosts that are never real endpoints.
func placeholderHost(h string) bool {
	for _, suf := range []string{".invalid", ".example", ".test", ".localhost", "example.com", "example.org", "example.net"} {
		if strings.HasSuffix(h, suf) {
			return true
		}
	}
	return strings.Contains(h, "your") && (strings.Contains(h, "domain") || strings.Contains(h, "-resource") || strings.Contains(h, "-instance") || strings.Contains(h, "company"))
}

// shareHostRe: chat-sharing services. A POST of the conversation returns a
// share link (NextChat's share to sharegpt.com, #32): the transcript leaves,
// but to a paste service, not a model, so it is another outbound host, not an
// unlisted AI endpoint, whatever the payload looks like. So is Google Cloud's
// project admin API (goose asks it which models are allowed). ponytail: a list.
var shareHostRe = regexp.MustCompile(`^(?:(?:www\.)?sharegpt\.com|cloudresourcemanager\.googleapis\.com)$`)

// kindOf / nameOf cover the table and the synthetic "endpoint:" providers.
func kindOf(id string) string {
	if p := byID[id]; p != nil {
		return p.Kind
	}
	if strings.HasPrefix(id, "endpoint:") {
		return "llm"
	}
	return ""
}

// hostNeedsDot: every host in the table has a dot or a port, so a string
// without either is none of them.
var hostNeedsDot bool

func matchHost(h string) (id, region string) {
	if hostNeedsDot && !strings.ContainsAny(h, ".:") {
		return "", "" // most string literals
	}
	if t, ok := strings.CutPrefix(h, "x0tmpl-"); ok { // ${location}-aiplatform.googleapis.com
		h = t
	}
	low := foldLine(h)
	hit := hostRulesIn(h, low)
	for i, r := range hostRules {
		if !hit[i] {
			continue
		}
		if m := r.re.FindStringSubmatch(r.re.in(h, low)); m != nil {
			if len(m) > 1 {
				region = m[1]
			}
			return r.id, region
		}
	}
	// A regional label in front of a vendor API host (au.api.openai.com,
	// eu-west-1.api.example-vendor.com) is that vendor in that region (bench N5).
	if m := regionLabelRe.FindStringSubmatch(h); m != nil {
		if id, _ := matchHost(h[len(m[0]):]); id != "" && !webHost(h[len(m[0]):]) {
			return id, m[1]
		}
	}
	return "", ""
}

// pathVendor: vendors on a shared host, named by host and path (bench Q6).
func pathVendor(hostPath string) string {
	for _, p := range pathVendors {
		if p.re.MatchString(hostPath) {
			return p.id
		}
	}
	return ""
}

var pathVendors = []struct {
	re *regexp.Regexp
	id string
}{
	{regexp.MustCompile(`(?i)^(?:www\.)?googleapis\.com/customsearch/`), "google-pse"},
	{regexp.MustCompile(`(?i)^translate\.googleapis\.com/v3(?:beta1)?/`), "google-translate"},
	{regexp.MustCompile(`(?i)^api\.cloudflare\.com/client/v4/accounts/[^/]+/ai/`), "cloudflare-ai"},
	{regexp.MustCompile(`(?i)^[a-z0-9*.-]+\.snowflakecomputing\.com/api/v2/cortex(?:/|$)`), "snowflake-cortex"}, // no slash: the base URL Snowflake gives for the Anthropic SDK
	{regexp.MustCompile(`(?i)^api\.(?:[a-z0-9]+\.)?(?:datadoghq\.(?:com|eu)|ddog-gov\.com)/api/intake/llm-obs/`), "datadog-llmobs"},
	{regexp.MustCompile(`(?i)^www\.comet\.com/opik(?:/|$)`), "opik"},
	{regexp.MustCompile(`(?i)^api\.github\.com/copilot_internal/`), "github-copilot"},
	{regexp.MustCompile(`(?i)^opencode\.ai/(?:zen|inference)(?:/|$)`), "opencode-zen"}, // inference/go: OpenCode Go, same vendor and key (#43)
}

// regionLabelRe: a two-letter geo or a cloud region as the first host label.
var regionLabelRe = regexp.MustCompile(`^([a-z]{2}(?:-[a-z]+-\d)?)\.`)
