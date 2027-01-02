package scanner

import (
	"regexp"
	"strings"
)

// Esperanto (Python) takes the vendor as a word: AIFactory.create_language("openai", "gpt-4o"). Read 2027-01-02 in
// esperanto 2.30.0, factory.py and providers/llm/profiles.py.
// ponytail: a vendor in a variable is not followed to its value. The repo's own "..._provider": "openai" settings say it instead.

// espVendor: Esperanto's name -> vendor. "openai-compatible" and "transformers" have no address of their own.
var espVendor = map[string]string{
	"anthropic": "anthropic", "azure": "azure-openai", "cohere": "cohere", "dashscope": "dashscope", "deepgram": "deepgram", "deepseek": "deepseek",
	"elevenlabs": "elevenlabs", "google": "google-gemini", "groq": "groq", "jina": "jina", "minimax": "minimax", "mistral": "mistral", "novita": "novita",
	"ollama": "ollama", "openai": "openai", "openrouter": "openrouter", "perplexity": "perplexity", "siliconflow": "siliconflow", "vertex": "google-vertex",
	"voyage": "voyage", "xai": "xai", "zai": "zhipu",
}

var (
	espImportRe = regexp.MustCompile(`(?m)^\s*from\s+esperanto(?:\.factory)?\s+import\b[^\n]*(?:\([^)]*)?\bAIFactory\b`)
	espCallRe   = regexp.MustCompile(`\bAIFactory\.(create_(?:language|llm|embedding|reranker|speech_to_text|stt|text_to_speech|tts))\(`)
	espArgsRe   = regexp.MustCompile(`^\s*["']([\w-]+)["']\s*(?:,\s*(["'][^"'\n]+["']))?`)
	espWordRe   = regexp.MustCompile(`^["']([\w-]+)["']$`)
	// outline_provider = x or "openai"; .get("outline_provider", "openai"); "tts_provider": "openai"; provider: str = Field("openai"
	espSettingRe = regexp.MustCompile(`(?i)\b(?:\w+_)?provider["']?\s*(?:,|:\s*[\w\[\]. ]+=|[:=])\s*(?:\w+\s+or\s+|Field\(\s*(?:default\s*=\s*)?)?["']([a-z]+)["']`)
)

var espPurpose = map[string]string{"create_embedding": "embeddings", "create_reranker": "reranking", "create_speech_to_text": "speech / audio",
	"create_stt": "speech / audio", "create_text_to_speech": "speech / audio", "create_tts": "speech / audio"}

// esperanto adds a call for each model the file asks Esperanto for.
func (s *fileScan) esperanto() {
	src := strings.Join(s.raw, "\n")
	if s.kind == "py" && strings.Contains(src, "AIFactory.create_") && espImportRe.MatchString(src) {
		code := pyCodeOnly(src)
		for _, m := range espCallRe.FindAllStringSubmatchIndex(code, maxCallsPerFn) {
			args, line := pyKeywordArgs(src, code, m[1]), 1+strings.Count(code[:m[2]], "\n")
			vendor, model := "", args["model_name"]
			if a := espArgsRe.FindStringSubmatch(src[m[1]:]); a != nil {
				vendor = a[1]
				if a[2] != "" {
					model = a[2]
				}
			} else if a := espWordRe.FindStringSubmatch(args["provider"]); a != nil {
				vendor = a[1]
			}
			if vendor == "" {
				s.add(Finding{File: s.rel, Kind: "esp-open"}) // read by resolve, never output
				continue
			}
			id := espVendor[strings.ToLower(vendor)]
			if id == "" {
				continue
			}
			purpose := espPurpose[src[m[2]:m[3]]]
			if purpose == "" {
				purpose = "chat / text generation"
			}
			s.add(Finding{File: s.rel, Line: line, Provider: id, Kind: "vendor-call", Match: "AIFactory." + src[m[2]:m[3]] + "() (Esperanto)", Purpose: purpose, apart: true})
			if a := agnoIDRe.FindStringSubmatch(model); a != nil && id != "azure-openai" { // Azure: the name of a deployment
				s.agnoModel(id, a[1], model, line)
			}
		}
	}
	for i, l := range s.lines {
		if !strings.Contains(l, "rovider") {
			continue
		}
		for _, m := range espSettingRe.FindAllStringSubmatch(l, 4) {
			if id := espVendor[strings.ToLower(m[1])]; id != "" {
				s.add(Finding{File: s.rel, Line: i + 1, Provider: id, Kind: "vendor-call", Match: strings.TrimSpace(m[0]), Purpose: "chat / text generation", espKw: true})
			}
		}
	}
}
