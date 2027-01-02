package scanner

import (
	"path"
	"regexp"
	"strings"
)

// Clients the general rules do not see: C#, PHP, Java and Kotlin have no import
// table, and some agent frameworks send to a vendor their code never names (a
// Strands Agent() runs on Amazon Bedrock, a mem0 Memory() on OpenAI). Each rule
// needs the library's import in the same file.

var (
	csUsingRe   = regexp.MustCompile(`(?m)^\s*(?:global\s+)?using\s+OpenAI(?:\.\w+)*\s*;`)
	csAzureRe   = regexp.MustCompile(`(?m)^\s*(?:global\s+)?using\s+Azure\.AI\.OpenAI\b`)
	csClientRe  = regexp.MustCompile(`\bnew\s+((?:OpenAI|Chat|Embedding|Image|Audio|Responses?|OpenAIResponse|Assistant|Moderation|Realtime)Client)\s*\(|\b((?:OpenAI|Chat|Embedding|Image|Audio|Responses?|OpenAIResponse|Assistant|Moderation|Realtime)Client)\s+\w+\s*=\s*new\s*\(`)
	csEndpRe    = regexp.MustCompile(`\bEndpoint\s*=\s*`)
	csOptArgRe  = regexp.MustCompile(`,\s*(?:options\s*:\s*)?([A-Za-z_]\w*)\s*\)`)
	csURIRe     = regexp.MustCompile(`^new(?:\s+Uri)?\s*\(\s*`)
	phpClientRe = regexp.MustCompile(`(?:^|[^\w\\])\\?OpenAI::(client\(|factory\(\)|(?:chat|responses|completions|embeddings|images|audio|moderations)\(\))`)
	phpBaseRe   = regexp.MustCompile(`->withBaseUri\(\s*(?:["'](?:https?://)?([\w.-]+)[^"']*["'])?`)

	csAnthUseRe  = regexp.MustCompile(`(?m)^\s*(?:global\s+)?using\s+Anthropic(?:\.\w+)*\s*;`)
	csAnthRe     = csNewRe("AnthropicClient")
	csGenaiUseRe = regexp.MustCompile(`(?m)^\s*(?:global\s+)?using\s+Google\.GenAI\s*;`)
	csGenaiRe    = csNewRe("Client")
	csVertexRe   = regexp.MustCompile(`\b(?:enterprise|vertexAI)\s*:\s*true\b`)
	csLastArgRe  = regexp.MustCompile(`[(,]\s*(?:\w+\s*:\s*)?([A-Za-z_]\w*)\s*\)`)

	jvmGenaiUseRe    = regexp.MustCompile(`(?m)^\s*import\s+com\.google\.genai\.(?:Client|\*)\s*(?:;|$)`)
	jvmGenaiRe       = regexp.MustCompile(`(?:^|[^\w.$@])(Client(?:\.builder)?)\(`)
	jvmVertexRe      = regexp.MustCompile(`\.(?:enterprise|vertexAI)\(\s*true\s*\)`)
	jvmOptionsRe     = regexp.MustCompile(`\.httpOptions\(\s*([A-Za-z_]\w*)\s*\)`)
	jvmCohereUseRe   = regexp.MustCompile(`(?m)^\s*import\s+com\.cohere\.api\.(?:Cohere|AsyncCohere|\*)\s*(?:;|$)`)
	jvmCohereRe      = regexp.MustCompile(`(?:^|[^\w.$])((?:Async)?Cohere\.builder)\(`)
	jvmCohereBaseRe  = regexp.MustCompile(`\.url\(|\bEnvironment\.custom\(`)
	jvmCohereNamesRe = regexp.MustCompile(`\b(?:Async)?Cohere[ \t]+(\w+)\s*[=;,)]|\b(\w+)\s*(?::\s*(?:Async)?Cohere\b|=\s*(?:Async)?Cohere\.builder\()`)

	strandsRe      = regexp.MustCompile(`(?m)^\s*from\s+strands(?:\.agent)?\s+import\b[^\n]*\bAgent\b`)
	strandsModelRe = regexp.MustCompile(`(?m)^\s*from\s+strands\.models\.(\w+)\s+import\s+(\w+)`)
	strandsVendor  = map[string]string{"openai": "openai", "openai_responses": "openai", "anthropic": "anthropic", "gemini": "google-gemini", "mistral": "mistral", "ollama": "ollama", "writer": "writer"}
	adkRe          = regexp.MustCompile(`(?m)^\s*from\s+google\.adk(?:\.agents(?:\.\w+)?)?\s+import\b[^\n]*\b(?:Llm)?Agent\b`)
	agentCtorRe    = regexp.MustCompile(`(?:^|[^\w.])((?:Llm)?Agent)\(`)
	modelArgRe     = regexp.MustCompile(`\bmodel\s*=\s*(f?["'])?`)
	adkGeminiRe    = regexp.MustCompile(`\bmodel\s*=\s*["']gemini-`)
	// langchain_openai's OpenAI() with no model runs on gpt-3.5-turbo-instruct in all 165 releases, 0.0.1 to 1.8.11 (read
	// 2026-12-30). langchain_community's own OpenAI() had another default up to 0.0.4, so it is not read.
	lcOpenAIRe    = regexp.MustCompile(`(?m)^\s*from\s+langchain_openai\s+import\s+(?:\([^)]*|[^\n(]*)\bOpenAI[ \t]*(?:[,)#\r]|$)`)
	oaiOpenAIRe   = regexp.MustCompile(`(?m)^\s*from\s+(?:openai|langchain[\w.]*\.llms[\w.]*)\s+import\s+(?:\([^)]*|[^\n(]*)\bOpenAI\b`)
	lcOpenAICtor  = regexp.MustCompile(`(?:^|[^\w.])OpenAI\(`)
	lcOpenAIArgRe = regexp.MustCompile(`\*\*|\b(?:model|model_name|base_url|openai_api_base)\s*=`)
	mem0Re        = regexp.MustCompile(`(?m)^\s*from\s+mem0\s+import\b[^\n]*\b(?:Async)?Memory\b`)
	mem0CtorRe    = regexp.MustCompile(`(?:^|[^\w.])((?:Async)?Memory)\(\s*\)`)
	mem0ProvRe    = regexp.MustCompile(`["']provider["']\s*:\s*["'](openai|azure_openai|aws_bedrock|anthropic|groq|gemini|together|deepseek|xai|ollama|vertexai)["']`)
	mem0Vendor    = map[string]string{"openai": "openai", "azure_openai": "azure-openai", "aws_bedrock": "bedrock", "anthropic": "anthropic", "groq": "groq", "gemini": "google-gemini", "together": "together", "deepseek": "deepseek", "xai": "xai", "ollama": "ollama", "vertexai": "google-vertex"}
)

const lcOpenAIModel = "gpt-3.5-turbo-instruct"

// csNewRe: a C# client made with "new Name(", an object initializer, or a
// target-typed "Name x = new(".
func csNewRe(name string) *regexp.Regexp {
	return regexp.MustCompile(`\bnew\s+` + name + `\s*(?:[({]|$)|\b` + name + `\??\s+\w+\s*(?:\{[^}]*\}\s*)?=\s*new\s*\(`)
}

// libClients: which of the rules below a file switches on.
type libClients struct {
	cs, csAnth, csGenai, php, phpLaravel, strands, adk, mem0, mem0Cfg, lcOpenAI bool
	jvmGenai, jvmCohere, c, cOAI                                                bool
	strandsCls                                                                  map[string]string // OpenAIModel -> openai
	phpSDK                                                                      *phpFile
}

func libClientsOf(rel, joined string) (c libClients) {
	if cFile(rel) {
		c.cOAI = cOAIUseRe.MatchString(joined)
		c.c = c.cOAI || strings.Contains(joined, "openai_speech")
		return c
	}
	switch strings.ToLower(path.Ext(rel)) {
	case ".cs":
		c.cs = csUsingRe.MatchString(joined) && !csAzureRe.MatchString(joined)
		c.csAnth = csAnthUseRe.MatchString(joined)
		c.csGenai = csGenaiUseRe.MatchString(joined)
	case ".java", ".kt", ".kts":
		c.jvmGenai = jvmGenaiUseRe.MatchString(joined)
		c.jvmCohere = jvmCohereUseRe.MatchString(joined)
	case ".php":
		c.php = strings.Contains(joined, "OpenAI::")
		c.phpLaravel = strings.Contains(joined, `OpenAI\Laravel\Facades\OpenAI`)
		c.phpSDK = phpFileOf(joined)
	case ".py", ".ipynb":
		c.strands = strandsRe.MatchString(joined)
		c.adk = adkRe.MatchString(joined)
		c.mem0 = mem0Re.MatchString(joined)
		c.lcOpenAI = lcOpenAIRe.MatchString(joined) && !oaiOpenAIRe.MatchString(joined)
		c.mem0Cfg = c.mem0 && strings.Contains(joined, "Memory.from_config(")
		for _, m := range strandsModelRe.FindAllStringSubmatch(joined, -1) {
			if id := strandsVendor[m[1]]; id != "" {
				if c.strandsCls == nil {
					c.strandsCls = map[string]string{}
				}
				c.strandsCls[m[2]] = id
			}
		}
	}
	return c
}

// find: the vendor-calls of those libraries on line i.
func (c libClients) find(line string, lines []string, i int, f func(kind, prov, match string) Finding) (out []Finding) {
	emit := func(at int, id, match string) *Finding {
		if inText(line[:at]) {
			return nil
		}
		out = append(out, f("vendor-call", id, match))
		return &out[len(out)-1]
	}
	if c.c {
		return cClient(line, lines, c.cOAI, f)
	}
	if c.cs {
		if m := csClientRe.FindStringSubmatchIndex(line); m != nil {
			name := line[max(m[2], m[4]):max(m[3], m[5])]
			w := window(lines, i, m[1]-1)
			if o := csOptArgRe.FindStringSubmatch(w); o != nil && !csEndpRe.MatchString(w) {
				w += csOptions(lines, o[1], "Endpoint")
			}
			host, port, set := "", "", false
			if e := csEndpRe.FindStringIndex(w); e != nil {
				set = true
				if u := csURIRe.FindStringIndex(w[e[1]:]); u != nil {
					host, port, _, _ = baseURL("base_url=" + w[e[1]+u[1]:])
				}
			}
			if !inText(line[:m[0]]) {
				out = append(out, carrierCall(f, "new "+name, host, port, set))
			}
		}
	}
	if c.csAnth {
		if m := csAnthRe.FindStringIndex(line); m != nil && !inText(line[:m[0]]) {
			w := csArgs(lines, i, m[0])
			host, port, set, optional := baseURL(w)
			if host == "" && (optional || ownBaseVarRe[true].MatchString(w)) {
				set = false
			}
			out = append(out, carrierCall(f, "new AnthropicClient", host, port, set))
		}
	}
	if c.csGenai {
		if m := csGenaiRe.FindStringIndex(line); m != nil {
			w := csArgs(lines, i, m[0])
			if csVertexRe.MatchString(w) {
				if v := emit(m[0], "google-vertex", "new Client() on Vertex AI (Google.GenAI)"); v != nil {
					v.carrier = "google-gemini"
				}
			} else if v := emit(m[0], "google-gemini", "new Client() (Google.GenAI)"); v != nil {
				v.defEP = "google-gemini" // GOOGLE_GENAI_USE_VERTEXAI moves it
				sdkRedirect(v, w)
			}
		}
	}
	if c.jvmGenai {
		if m := jvmGenaiRe.FindStringSubmatchIndex(line); m != nil {
			name, w := line[m[2]:m[3]]+"()", ""
			if strings.HasSuffix(line[m[2]:m[3]], ".builder") { // new Client() takes no arguments
				w = jvmChain(lines, i, m[2])
			}
			if o := jvmOptionsRe.FindStringSubmatch(w); o != nil { // the options object is built elsewhere in the file
				def := regexp.MustCompile(`\b` + o[1] + `\s*=(?:[^=]|$)`)
				for j, l := range lines {
					if at := def.FindStringIndex(l); at != nil {
						w += "\n" + jvmChain(lines, j, at[0])
					}
				}
			}
			id := "google-gemini"
			if jvmVertexRe.MatchString(w) {
				id, name = "google-vertex", name+" on Vertex AI"
			}
			if v := emit(m[2], id, name+" (com.google.genai)"); v != nil {
				if id == "google-vertex" {
					v.carrier = "google-gemini"
				} else {
					v.defEP = id // GOOGLE_GENAI_USE_VERTEXAI moves it
				}
				if b := baseURLCallRe.FindStringIndex(w); b != nil {
					sdkRedirect(v, "baseUrl="+w[b[1]:])
				}
			}
		}
	}
	if c.jvmCohere {
		if m := jvmCohereRe.FindStringSubmatchIndex(line); m != nil {
			if v := emit(m[2], "cohere", line[m[2]:m[3]]+"()"); v != nil {
				w := jvmChain(lines, i, m[2])
				if b := jvmCohereBaseRe.FindStringIndex(w); b != nil {
					sdkRedirect(v, "baseUrl="+w[b[1]:])
				}
			}
		}
	}
	if c.phpSDK != nil {
		out = append(out, c.phpSDK.find(line, lines, i, f)...)
	}
	if c.php {
		if m := phpClientRe.FindStringSubmatchIndex(line); m != nil {
			id, match := "openai", "OpenAI::"+strings.TrimRight(line[m[2]:m[3]], "()")+"()"
			if strings.HasPrefix(line[m[2]:m[3]], "factory") {
				chain := line[m[3]:]
				for j := i + 1; j < len(lines) && j < i+15 && !strings.Contains(chain, "->make("); j++ {
					chain += "\n" + lines[j]
				}
				if b := phpBaseRe.FindStringSubmatch(chain); b != nil {
					out = append(out, carrierCall(f, "OpenAI::factory", strings.ToLower(b[1]), "", true))
					return out
				}
			}
			// The Laravel package reads OPENAI_BASE_URL. OpenAI::client() of the plain
			// package does not.
			if v := emit(m[2], id, match); v != nil && c.phpLaravel && !strings.HasPrefix(line[m[2]:m[3]], "client") && !strings.HasPrefix(line[m[2]:m[3]], "factory") {
				v.defEP = "openai"
			}
		}
	}
	for name, id := range c.strandsCls {
		if at := strings.Index(line, name+"("); at >= 0 && (at == 0 || !isWordByte(line[at-1])) {
			if v := emit(at, id, name+"() (Strands Agents)"); v != nil {
				sdkRedirect(v, window(lines, i, at+len(name)))
			}
		}
	}
	if c.strands || c.adk {
		if m := agentCtorRe.FindStringSubmatchIndex(line); m != nil {
			w := window(lines, i, m[1]-1)
			// Strands: no model, or a model id as a string, is Amazon Bedrock.
			if a := modelArgRe.FindStringSubmatch(w); c.strands && (a == nil || a[1] != "") && !strings.Contains(w, "**") {
				emit(m[2], "bedrock", "Agent() on Strands' default provider")
			}
			if c.adk && adkGeminiRe.MatchString(w) {
				if v := emit(m[2], "google-gemini", line[m[2]:m[3]]+"() with a Gemini model (Google ADK)"); v != nil {
					v.defEP = "google-gemini" // GOOGLE_GENAI_USE_VERTEXAI moves it
				}
			}
		}
	}
	if c.lcOpenAI {
		if m := lcOpenAICtor.FindStringIndex(line); m != nil && !inText(line[:m[0]]) {
			if w := window(lines, i, m[1]-1); strings.HasSuffix(w, ")") && !lcOpenAIArgRe.MatchString(w) {
				d := f("model", "", lcOpenAIModel)
				d.family, d.lcDefault = "openai", true
				out = append(out, d)
			}
		}
	}
	if c.mem0 {
		if m := mem0CtorRe.FindStringSubmatchIndex(line); m != nil {
			emit(m[2], "openai", line[m[2]:m[3]]+"() on mem0's default models")
		}
		if m := mem0ProvRe.FindStringSubmatchIndex(line); c.mem0Cfg && m != nil {
			out = append(out, f("vendor-call", mem0Vendor[line[m[2]:m[3]]], "mem0 provider "+line[m[2]:m[3]]))
		}
	}
	return out
}

var (
	awsClientRe  = regexp.MustCompile(`\b(?:create_)?client\(`)
	awsServiceRe = regexp.MustCompile(`^\(\s*["']([\w-]+)["']|\bservice_name\s*=\s*["']([\w-]+)["']`)
)

// awsClient: a boto3, aioboto3 or aiobotocore client made on line i, written
// the short way the vendor table knows (client("bedrock-runtime"), wherever
// its arguments name the service: on a line below, or after another argument.
func awsClient(lines []string, i int, line string) string {
	loc := awsClientRe.FindStringIndex(line)
	if loc == nil || inText(line[:loc[0]]) {
		return ""
	}
	if m := awsServiceRe.FindStringSubmatch(window(lines, i, loc[1]-1)); m != nil {
		return `client("` + m[1] + m[2] + `"`
	}
	return ""
}

// csArgs: a C# client made at column at of line i, with its arguments, its
// object initializer and the options object it is given by name.
func csArgs(lines []string, i, at int) string {
	w := statement(lines, i)
	w, _, _ = strings.Cut(w[min(at, len(w)):], ";")
	if o := csLastArgRe.FindStringSubmatch(w); o != nil && !baseArgRe.MatchString(w) {
		w += csOptions(lines, o[1], "BaseUrl")
	}
	return w
}

// csOptions: the statements that build the C# options object name, or set prop on it.
func csOptions(lines []string, name, prop string) (w string) {
	def := regexp.MustCompile(`\b` + name + `\s*=\s*new\b|\b` + name + `\.` + prop + `\s*=`)
	for j, l := range lines {
		if def.MatchString(l) {
			w += "\n" + statement(lines, j)
		}
	}
	return w
}

// jvmChain: a Java or Kotlin builder chain from column at of line i, up to its
// own .build() or the end of the statement, at most 30 lines. ponytail: a
// parenthesis or semicolon inside a string counts.
func jvmChain(lines []string, i, at int) string {
	w, depth := strings.Join(lines[i:min(i+30, len(lines))], "\n"), 0
	w = w[min(at, len(w)):]
	for k := 0; k < len(w); k++ {
		switch w[k] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 || depth == 0 && strings.HasSuffix(w[:k], ".build(") {
				return w[:k]
			}
		case ';':
			if depth == 0 {
				return w[:k]
			}
		}
	}
	return w
}

// jvmCohereCalls: the calls on the Cohere clients that a Java or Kotlin file
// names, unless it points one at another host.
func jvmCohereCalls(joined string) []genericCall {
	var names []string
	for _, m := range jvmCohereNamesRe.FindAllStringSubmatch(joined, -1) {
		names = addU(names, m[1]+m[2])
	}
	if len(names) == 0 || jvmCohereBaseRe.MatchString(joined) {
		return nil
	}
	call := `\b(?:` + strings.Join(names, "|") + `)(?:\.v2\(\))?\.`
	return []genericCall{
		{re: regexp.MustCompile(call + `(?:chat|chatStream|generate|generateStream)\(`), purpose: "chat / text generation", cands: []string{"cohere"}},
		{re: regexp.MustCompile(call + `embed\(`), purpose: "embeddings", cands: []string{"cohere"}},
	}
}

// statement: line i up to the line that ends with ";", at most 15 lines.
func statement(lines []string, i int) string {
	var b strings.Builder
	for j := i; j < len(lines) && j < i+15; j++ {
		b.WriteString(lines[j] + "\n")
		if strings.HasSuffix(strings.TrimSpace(lines[j]), ";") {
			break
		}
	}
	return b.String()
}
