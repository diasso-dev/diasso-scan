package scanner

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Agno (Python) has a class per vendor: Agent(model=OpenAIChat(id="gpt-4o")).
// The class picks the address, so the file names no SDK and no host. Read
// 2027-01-01 in agno 3.3.7, agno/models/utils.py and the classes themselves.
// ponytail: a class kept in a table and called under another name, and a
// subclass of one in the repo, are not followed. Ollama, AzureOpenAI and the servers on your own machine are left to the general rules.

var (
	agnoImportRe = regexp.MustCompile(`^\s*from\s+agno\.(?:models|embedder|knowledge\.embedder)\.(\w+)(?:\.\w+)*\s+import\s+(.*)`)
	agnoAgentRe  = regexp.MustCompile(`^\s*from\s+agno\.(?:agent|team)(?:\.\w+)?\s+import\s+(.*)`)
	agnoIDRe     = regexp.MustCompile(`^["']([\w./:@#-]{2,120})["']$`)
	agnoFirstRe  = regexp.MustCompile(`^\s*(["'][^"'\n]*["'])\s*[,)]`)
	agnoStringRe = regexp.MustCompile(`^["']([\w-]+):([\w./:@#-]{2,120})["']$`)
)

// agnoClass: folder of agno.models (or the embedder's file) and class -> vendor.
var agnoClass = map[string]string{
	"aimlapi.AIMLAPI": "aimlapi", "anthropic.Claude": "anthropic", "aws.AwsBedrock": "bedrock", "aws.Claude": "bedrock",
	"azure.AzureAIFoundry": "azure-openai", "azure.AzureFoundryClaude": "azure-openai", "azure.Claude": "azure-openai", "azure.AzureOpenAIResponses": "azure-openai",
	"cerebras.Cerebras": "cerebras", "cerebras.CerebrasOpenAI": "cerebras", "cloudflare.Cloudflare": "cloudflare-ai", "cohere.Cohere": "cohere",
	"cometapi.CometAPI": "cometapi", "dashscope.DashScope": "dashscope", "deepinfra.DeepInfra": "deepinfra", "deepseek.DeepSeek": "deepseek",
	"fireworks.Fireworks": "fireworks", "google.Gemini": "google-gemini", "google.GeminiInteractions": "google-gemini", "groq.Groq": "groq",
	"huggingface.HuggingFace": "huggingface", "ibm.WatsonX": "ibm-watsonx", "inception.Inception": "inception", "meta.Llama": "meta-llama",
	"meta.LlamaOpenAI": "meta-llama", "minimax.MiniMax": "minimax", "mistral.MistralChat": "mistral", "moonshot.MoonShot": "moonshot",
	"nebius.Nebius": "nebius", "nvidia.Nvidia": "nvidia", "openai.OpenAIChat": "openai", "openai.OpenAIResponses": "openai",
	"openai.OpenAILike": agnoLike, "openai.OpenResponses": agnoLike, "openrouter.OpenRouter": "openrouter", "openrouter.OpenRouterResponses": "openrouter",
	"perplexity.Perplexity": "perplexity", "portkey.Portkey": "portkey", "requesty.Requesty": "requesty", "sambanova.Sambanova": "sambanova",
	"sarvam.Sarvam": "sarvam", "siliconflow.Siliconflow": "siliconflow", "together.Together": "together", "vercel.V0": "v0",
	"litellm.LiteLLM": agnoLite, "vertexai.Claude": "google-vertex", "xai.xAI": "xai", "xai.xAIResponses": "xai", "xiaomi.MiMo": "xiaomi-mimo",

	"aws_bedrock.AwsBedrockEmbedder": "bedrock", "azure_openai.AzureOpenAIEmbedder": "azure-openai", "cohere.CohereEmbedder": "cohere",
	"fireworks.FireworksEmbedder": "fireworks", "google.GeminiEmbedder": "google-gemini", "huggingface.HuggingfaceCustomEmbedder": "huggingface",
	"jina.JinaEmbedder": "jina", "mistral.MistralEmbedder": "mistral", "nebius.NebiusEmbedder": "nebius", "openai.OpenAIEmbedder": "openai",
	"openai_like.OpenAILikeEmbedder": agnoLike, "together.TogetherEmbedder": "together", "voyageai.VoyageAIEmbedder": "voyage",
}

const (
	agnoLike = "*"    // sends to the address it is given and has none of its own
	agnoLite = "lite" // LiteLLM sends it: the model's name says where
)

// agnoKey: what Agno calls the vendor in a model string, "groq:llama-3.3-70b-versatile".
var agnoKey = map[string]string{
	"aimlapi": "aimlapi", "anthropic": "anthropic", "aws-bedrock": "bedrock", "aws-claude": "bedrock", "azure": "azure-openai", "azure-ai-foundry": "azure-openai",
	"azure-foundry-claude": "azure-openai", "azure-openai": "azure-openai", "azure-openai-responses": "azure-openai", "cerebras": "cerebras", "cerebras-openai": "cerebras",
	"cloudflare": "cloudflare-ai", "cohere": "cohere", "cometapi": "cometapi", "dashscope": "dashscope", "deepinfra": "deepinfra", "deepseek": "deepseek",
	"fireworks": "fireworks", "google": "google-gemini", "google-interactions": "google-gemini", "groq": "groq", "huggingface": "huggingface", "ibm": "ibm-watsonx",
	"inception": "inception", "llama-openai": "meta-llama", "meta": "meta-llama", "minimax": "minimax", "mistral": "mistral", "moonshot": "moonshot", "nebius": "nebius",
	"nvidia": "nvidia", "ollama": "ollama", "openai": "openai", "openai-chat": "openai", "openai-responses": "openai", "openrouter": "openrouter",
	"openrouter-responses": "openrouter", "perplexity": "perplexity", "portkey": "portkey", "requesty": "requesty", "sambanova": "sambanova", "sarvam": "sarvam",
	"siliconflow": "siliconflow", "together": "together", "vercel": "v0", "vertexai-claude": "google-vertex", "vllm": "vllm", "xai": "xai", "xai-responses": "xai",
	"xiaomi": "xiaomi-mimo",
}

// agnoDefault: a class whose own default has ended, and since which release it is the default. Older releases had
// llama-v3p1-405b-instruct, which is off serverless too, but Fireworks gives no day for it.
var agnoDefault = map[string][2]string{"fireworks.Fireworks": {"accounts/fireworks/models/gpt-oss-120b", "2.6.2"}}

// agnoNames: what "a, b as c" binds, local name -> the name it has in its module.
func agnoNames(list string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(strings.Trim(strings.TrimSpace(list), "()"), ",") {
		if fs := strings.Fields(part); len(fs) == 1 || len(fs) == 3 && fs[1] == "as" {
			out[fs[len(fs)-1]] = fs[0]
		}
	}
	return out
}

// agnoModels adds a call for each Agno model class the file builds, and for each model string it gives an Agent or Team.
func (s *fileScan) agnoModels() {
	classes, agents := map[string]string{}, map[string]bool{} // local name -> key of agnoClass; local names of Agent and Team
	for _, l := range s.bind {
		if !strings.Contains(l, "agno.") {
			continue
		}
		if m := agnoImportRe.FindStringSubmatch(l); m != nil {
			for local, name := range agnoNames(m[2]) {
				if agnoClass[m[1]+"."+name] != "" {
					classes[local] = m[1] + "." + name
				}
			}
		} else if m := agnoAgentRe.FindStringSubmatch(l); m != nil {
			for local, name := range agnoNames(m[1]) {
				if name == "Agent" || name == "Team" {
					agents[local] = true
				}
			}
		}
	}
	var names []string
	for n := range classes {
		names = append(names, regexp.QuoteMeta(n))
	}
	for n := range agents {
		names = append(names, regexp.QuoteMeta(n))
	}
	if len(names) == 0 {
		return
	}
	slices.Sort(names)
	src := strings.Join(s.raw, "\n")
	code := pyCodeOnly(src)
	var envLines []string
	for _, l := range s.lines {
		if envRefRe.MatchString(l) {
			envLines = append(envLines, l)
		}
	}
	for _, m := range regexp.MustCompile(`(?:^|[^\w.])(`+strings.Join(names, "|")+`)\(`).FindAllStringSubmatchIndex(code, maxCallsPerFn) {
		if len(s.out) >= maxPerFile {
			s.cut = true
			return
		}
		name, line := code[m[2]:m[3]], 1+strings.Count(code[:m[2]], "\n")
		args := pyKeywordArgs(src, code, m[1])
		if agents[name] {
			s.agnoStrings(name, line, args)
			continue
		}
		s.agnoClient(classes[name], line, args, src[m[1]:], code[m[1]:], envLines)
	}
}

// agnoStrings: Agent(model="openai:gpt-4o").
func (s *fileScan) agnoStrings(name string, line int, args map[string]string) {
	for _, arg := range []string{"model", "reasoning_model", "parser_model", "output_model"} {
		m := agnoStringRe.FindStringSubmatch(args[arg])
		if m == nil || agnoKey[strings.ToLower(m[1])] == "" {
			continue
		}
		id := agnoKey[strings.ToLower(m[1])]
		s.add(Finding{File: s.rel, Line: line, Provider: id, Kind: "vendor-call", Match: name + "() (Agno)", Purpose: "chat / text generation", apart: true})
		s.agnoModel(id, m[2], args[arg], line)
	}
}

// agnoClient: one model class built on this line. src and code start at its arguments.
func (s *fileScan) agnoClient(class string, line int, args map[string]string, src, code string, envLines []string) {
	_, cls, _ := strings.Cut(class, ".")
	v := Finding{File: s.rel, Line: line, Provider: agnoClass[class], Kind: "vendor-call", Match: cls + "() (Agno)", Purpose: "chat / text generation", apart: true}
	if strings.HasSuffix(cls, "Embedder") {
		v.Purpose = "embeddings"
	}
	id := args["id"]
	if m := agnoFirstRe.FindStringSubmatch(src); id == "" && m != nil {
		id = m[1]
	}
	switch v.Provider {
	case agnoLite:
		v.Kind, v.Provider, v.lite = "call", "", true
		w := "model=" + id
		if base := args["api_base"]; base != "" && base != "None" {
			w += ", base_url=" + base
			if host, _, _, _ := baseURL(w); host == "" {
				return // an address we can't read: it may be anybody's
			}
		}
		v.liteTarget(w)
		v.open = v.cands == nil && args["api_base"] == ""
		s.add(v)
		s.add(Finding{File: s.rel, Kind: "lite-pin"}) // read by resolve, never output
		return
	case agnoLike:
		if args["base_url"] == "" {
			return
		}
		v.Provider = "openai" // the SDK it sends with
	}
	if v.Provider == "google-gemini" && args["vertexai"] == "True" {
		v.Provider = "google-vertex"
	}
	sdk := v.Provider
	w := "(api_key=" + args["api_key"]
	if args["base_url"] != "" {
		w += ", base_url=" + args["base_url"]
	}
	if host, port, set, optional := baseURL(w); sdk == "openai" && set && !optional {
		f := func(kind, prov, match string) Finding { return Finding{Kind: kind, Provider: prov, Match: match} }
		c := carrierCall(f, cls, host, port, set)
		v.Provider, v.Match, v.carrier, v.defEP = c.Provider, c.Match+" (Agno)", c.carrier, c.defEP
	} else {
		sdkRedirect(&v, w+")")
	}
	v.byok = args["api_key"] != "" && keyPassedIn(w+")", envLines)
	if v.Provider == sdk && carriers[sdk] {
		v.defEP = sdk // OPENAI_BASE_URL and the like move it
	}
	s.add(v)

	if m := agnoIDRe.FindStringSubmatch(id); m != nil && v.defEP == "" && sdk != "azure-openai" && byID[v.Provider] != nil { // Azure: the name of a deployment
		s.agnoModel(v.Provider, m[1], id, line)
	}
	if d := agnoDefault[class]; d[0] != "" && v.Provider == sdk && agnoNoModel(args, code) {
		s.add(Finding{File: s.rel, Line: line, Provider: sdk, Kind: "model", Match: d[0], ownModel: true,
			libNote: "Agno's " + cls + "() is called without a model at " + s.rel + ":" + strconv.Itoa(line) + ". It uses its default there, " + d[0] + " since Agno " + d[1] + "."})
	}
}

// agnoNoModel: the call gives no model, by name, by place or in **arguments.
func agnoNoModel(args map[string]string, code string) bool {
	first := strings.TrimSpace(code)
	return args["id"] == "" && (strings.HasPrefix(first, ")") || swarmsArgRe.MatchString(strings.SplitN(first, "\n", 2)[0])) && !strings.Contains(callArgs(code), "**")
}

// callArgs is code up to the bracket that closes the call it starts in.
func callArgs(code string) string {
	code = code[:min(len(code), 64<<10)]
	for i, depth := 0, 0; i < len(code); i++ {
		switch code[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth < 0 {
				return code[:i]
			}
		}
	}
	return code
}

// agnoModel lists the model under the vendor its class sends to, in place of what the general rules made of the same text.
func (s *fileScan) agnoModel(vendor, id, arg string, line int) {
	at := line
	for i := line - 1; i < len(s.raw) && i < line+60; i++ {
		if strings.Contains(s.raw[i], arg) {
			at = i + 1
			break
		}
	}
	whole := strings.Trim(arg, `"'`)
	s.out = slices.DeleteFunc(s.out, func(f Finding) bool {
		return f.Kind == "model" && f.Line == at && (f.Match == id || f.Match == whole)
	})
	s.add(Finding{File: s.rel, Line: at, Provider: vendor, Kind: "model", Match: id, ownModel: true})
}
