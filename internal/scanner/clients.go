package scanner

import (
	"path"
	"regexp"
	"strings"
)

// Clients the general rules do not see: C# and PHP have no import table, and
// some agent frameworks send to a vendor their code never names (a Strands
// Agent() runs on Amazon Bedrock, a mem0 Memory() on OpenAI). Each rule needs
// the library's import in the same file.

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

	strandsRe      = regexp.MustCompile(`(?m)^\s*from\s+strands(?:\.agent)?\s+import\b[^\n]*\bAgent\b`)
	strandsModelRe = regexp.MustCompile(`(?m)^\s*from\s+strands\.models\.(\w+)\s+import\s+(\w+)`)
	strandsVendor  = map[string]string{"openai": "openai", "openai_responses": "openai", "anthropic": "anthropic", "gemini": "google-gemini", "mistral": "mistral", "ollama": "ollama", "writer": "writer"}
	adkRe          = regexp.MustCompile(`(?m)^\s*from\s+google\.adk(?:\.agents(?:\.\w+)?)?\s+import\b[^\n]*\b(?:Llm)?Agent\b`)
	agentCtorRe    = regexp.MustCompile(`(?:^|[^\w.])((?:Llm)?Agent)\(`)
	modelArgRe     = regexp.MustCompile(`\bmodel\s*=\s*(f?["'])?`)
	adkGeminiRe    = regexp.MustCompile(`\bmodel\s*=\s*["']gemini-`)
	mem0Re         = regexp.MustCompile(`(?m)^\s*from\s+mem0\s+import\b[^\n]*\b(?:Async)?Memory\b`)
	mem0CtorRe     = regexp.MustCompile(`(?:^|[^\w.])((?:Async)?Memory)\(\s*\)`)
	mem0ProvRe     = regexp.MustCompile(`["']provider["']\s*:\s*["'](openai|azure_openai|aws_bedrock|anthropic|groq|gemini|together|deepseek|xai|ollama|vertexai)["']`)
	mem0Vendor     = map[string]string{"openai": "openai", "azure_openai": "azure-openai", "aws_bedrock": "bedrock", "anthropic": "anthropic", "groq": "groq", "gemini": "google-gemini", "together": "together", "deepseek": "deepseek", "xai": "xai", "ollama": "ollama", "vertexai": "google-vertex"}
)

// csNewRe: a C# client made with "new Name(", an object initializer, or a
// target-typed "Name x = new(".
func csNewRe(name string) *regexp.Regexp {
	return regexp.MustCompile(`\bnew\s+` + name + `\s*(?:[({]|$)|\b` + name + `\??\s+\w+\s*(?:\{[^}]*\}\s*)?=\s*new\s*\(`)
}

// libClients: which of the rules below a file switches on.
type libClients struct {
	cs, csAnth, csGenai, php, phpLaravel, strands, adk, mem0, mem0Cfg bool
	strandsCls                                                        map[string]string // OpenAIModel -> openai
}

func libClientsOf(rel, joined string) (c libClients) {
	switch strings.ToLower(path.Ext(rel)) {
	case ".cs":
		c.cs = csUsingRe.MatchString(joined) && !csAzureRe.MatchString(joined)
		c.csAnth = csAnthUseRe.MatchString(joined)
		c.csGenai = csGenaiUseRe.MatchString(joined)
	case ".php":
		c.php = strings.Contains(joined, "OpenAI::")
		c.phpLaravel = strings.Contains(joined, `OpenAI\Laravel\Facades\OpenAI`)
	case ".py", ".ipynb":
		c.strands = strandsRe.MatchString(joined)
		c.adk = adkRe.MatchString(joined)
		c.mem0 = mem0Re.MatchString(joined)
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
