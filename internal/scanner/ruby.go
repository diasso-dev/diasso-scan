package scanner

import (
	"regexp"
	"strings"
)

// Ruby (QA C1). Ruby has no import that binds a vendor name, so calls
// are read from the SDK's own constants (OpenAI::Client.new,
// Aws::BedrockRuntime::Client.new: the provider table's Calls), langchainrb
// classes, RubyLLM's per-provider config keys, and HTTP requests to vendor
// hosts. ponytail: line regexes like the other languages; heredoc prompt text
// is read as code (a vendor constant written in a prompt would count).

var (
	rbRequireRe = regexp.MustCompile(`^\s*require\s*\(?\s*["']([\w/.-]+)["']`)
	// rbLangchainRe: langchainrb's LLM and vector-search classes.
	rbLangchainRe = regexp.MustCompile(`\bLangchain::(?:LLM|Vectorsearch)::(\w+)\.new\b`)
	// rbLLMKeyRe: RubyLLM / ai-agents config (config.openai_api_key = ...).
	rbLLMKeyRe   = regexp.MustCompile(`\bconfig\.(\w+?)_api_key\s*=\s*\S`)
	rbLLMFileRe  = regexp.MustCompile(`\bRubyLLM\b|\bAgents\.configure\b`)
	rbProviderRe = regexp.MustCompile(`\bprovider:\s*:(\w+)`)
	rbInterpRe   = regexp.MustCompile(`#\{\s*([A-Za-z_@][\w.@]*)[^}]*\}`)
	rbPromptRe   = hinted(`(?i)\b\w*(?:prompt|content|instructions?|system|query|template|message)\w*\s*(?:[:=]|=>)\s*(?:"|<<[~-]?["']?[A-Z_]+)`)
)

// rbRequire maps require names that differ from the gem name.
var rbRequire = map[string]string{"langchain": "langchain", "qdrant": "qdrant", "cohere": "cohere", "ruby/openai": "openai"}

// rubyLLMProv: RubyLLM provider names (config keys and provider: symbols).
var rubyLLMProv = map[string]string{
	"openai": "openai", "anthropic": "anthropic", "gemini": "google-gemini", "vertexai": "google-vertex", "bedrock": "bedrock",
	"openrouter": "openrouter", "deepseek": "deepseek", "mistral": "mistral", "perplexity": "perplexity", "xai": "xai",
	"ollama": "ollama", "gpustack": "local",
}

// rubyLines blanks =begin / =end comment blocks, keeping line numbers.
func rubyLines(raw []string) []string {
	out := make([]string, len(raw))
	block := false
	for i, l := range raw {
		t := strings.TrimRight(l, "\r")
		switch {
		case !block && (t == "=begin" || strings.HasPrefix(t, "=begin ")):
			block = true
		case block:
			block = !(t == "=end" || strings.HasPrefix(t, "=end "))
		default:
			out[i] = l
		}
	}
	return out
}

// rubyFindings: the Ruby-only shapes on one line (comments already removed).
func rubyFindings(line string, lines []string, i int, llmFile bool, f func(kind, prov, match string) Finding) (out []Finding) {
	if m := rbRequireRe.FindStringSubmatch(line); m != nil {
		id := gemProviders[m[1]]
		if id == "" {
			id = rbRequire[m[1]]
		}
		if id != "" {
			out = append(out, f("import", id, m[1]))
		}
	}
	if m := rbLangchainRe.FindStringSubmatch(line); m != nil {
		if id := classProvider(m[1]); id != "" {
			out = append(out, f("vendor-call", id, strings.TrimSuffix(m[0], ".new")+".new()"))
		}
	}
	if m := rbLLMKeyRe.FindStringSubmatch(line); m != nil && llmFile {
		if id := rubyLLMProv[m[1]]; id != "" {
			v := f("vendor-call", id, "RubyLLM configured with config."+m[1]+"_api_key")
			if base := rubyLLMBase(m[1], lines, i); base != "" {
				sdkRedirect(&v, base)
			}
			out = append(out, v)
		}
	}
	return out
}

// rubyLLMBase: the literal address that config.<provider>_api_base gets in the
// block that sets the provider's key on line i, as a constructor argument. A
// value from the environment may be unset, and one behind an if may not apply:
// both keep the vendor.
func rubyLLMBase(provider string, lines []string, i int) string {
	set := regexp.MustCompile(`^\s*config\.` + provider + `_api_base\s*=\s*(["'].*)$`)
	for j := max(0, i-30); j < min(len(lines), i+30); j++ {
		if m := set.FindStringSubmatch(lines[j]); m != nil && indentOf(lines[j]) == indentOf(lines[i]) && !rbIfRe.MatchString(m[1]) {
			if host, _, _, _ := baseURL("base_url=" + m[1]); host != "" {
				return "base_url=" + m[1]
			}
		}
	}
	return ""
}

var rbIfRe = regexp.MustCompile(`\s(?:if|unless)\s`)

// rbBuiltRe: a URI built from an address and a path, URI("#{address}/chat/completions"), URI.join("#{@base_url}/", ...).
var rbBuiltRe = regexp.MustCompile(`\bURI(?:\.(?:parse|join))?\s*\(\s*"#\{\s*(?:self\.|@)?(\w+)\s*\}/`)

// rubyAddress: DEFAULT_ADDRESS = "https://api.openai.com/v1" in a class that builds URI("#{address}/chat/completions"),
// where a module it includes sends the request (Dradis). address is the constant without its DEFAULT_, or the constant.
// ponytail: that the URI is then requested is not followed, a class builds one for nothing else.
func (s *fileScan) rubyAddress() {
	built := map[string]bool{}
	for _, l := range s.lines {
		for _, m := range rbBuiltRe.FindAllStringSubmatch(l, -1) {
			built[strings.ToLower(m[1])] = true
		}
	}
	if len(built) == 0 {
		return
	}
	for i := range s.out {
		f := &s.out[i]
		if f.Kind != "endpoint" || f.assign == "" || strings.HasPrefix(f.Provider, "endpoint:") || webHost(f.Match) {
			continue
		}
		if name := strings.ToLower(f.assign); built[name] || built[strings.TrimPrefix(name, "default_")] {
			f.assign = "" // settleSent: nothing left to ask
		}
	}
}
