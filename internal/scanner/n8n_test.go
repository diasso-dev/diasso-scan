package scanner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// n8nExport builds a workflow export as n8n writes it, two-space indented.
func n8nExport(nodes ...string) string {
	var b bytes.Buffer
	json.Indent(&b, []byte(`{"name":"Support bot","nodes":[`+strings.Join(nodes, ",")+`],"pinData":{"Start":[{"json":{"model":"gpt-4o-mini"}}]},"connections":{"Start":{"main":[[{"node":"A","type":"main","index":0}]]}},"active":false}`), "", "  ")
	return b.String()
}

// n8nNode is one node; extra holds more keys (`,"disabled":true`).
func n8nNode(typ, params, extra string) string {
	return `{"parameters":` + params + `,"id":"n-1","name":"Acme private node","type":"` + typ + `","typeVersion":1.2,"position":[0,0],"credentials":{"openAiApi":{"id":"FAKEcredID123","name":"Acme secret account"}}` + extra + `}`
}

const (
	n8nChat  = "@n8n/n8n-nodes-langchain.lmChatOpenAi"
	n8nGPT4o = `{"model":{"__rl":true,"value":"gpt-4o","mode":"list","cachedResultName":"gpt-4o"},"options":{}}`
)

// n8nRows: "line provider model" of every AI call.
func n8nRows(inv *Inventory) (out []string) {
	for _, f := range inv.Findings {
		if f.Kind == "call" {
			out = append(out, strings.TrimSpace(fmt.Sprintf("%d %s %s", f.Line, f.Provider, f.Model)))
		}
	}
	return out
}

func TestN8nWorkflow(t *testing.T) {
	cases := []struct {
		name  string
		nodes []string
		want  []string // for the export minified to line 1
	}{
		{"model locator", []string{n8nNode(n8nChat, n8nGPT4o, "")}, []string{"1 openai gpt-4o"}},
		{"two models on one line", []string{n8nNode(n8nChat, n8nGPT4o, ""), n8nNode(n8nChat, `{"model":"gpt-4.1"}`, "")}, []string{"1 openai gpt-4o", "1 openai gpt-4.1"}},
		{"string model", []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatAnthropic", `{"model":"claude-sonnet-4-20250514"}`, "")}, []string{"1 anthropic claude-sonnet-4-20250514"}},
		{"old OpenAI node", []string{n8nNode("n8n-nodes-base.openAi", `{"resource":"chat","chatModel":"gpt-4"}`, "")}, []string{"1 openai gpt-4"}},
		{"models/ prefix", []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatGoogleGemini", `{"modelName":"models/gemini-2.0-flash"}`, "")}, []string{"1 google-gemini gemini-2.0-flash"}},
		{"given to an agent as a tool", []string{n8nNode("n8n-nodes-base.perplexityTool", `{"model":"sonar-pro"}`, "")}, []string{"1 perplexity sonar-pro"}},
		{"default model", []string{n8nNode(n8nChat, `{"options":{}}`, "")}, []string{"1 openai"}},
		{"expression model", []string{n8nNode(n8nChat, `{"model":"={{ $json.model || 'gpt-4o' }}"}`, "")}, []string{"1 openai"}},
		{"fixed text in expression mode", []string{n8nNode(n8nChat, `{"model":{"__rl":true,"mode":"id","value":"=gpt-4o"}}`, "")}, []string{"1 openai gpt-4o"}},
		{"disabled", []string{n8nNode(n8nChat, n8nGPT4o, `,"disabled":true`)}, nil},
		{"base URL of another vendor", []string{n8nNode(n8nChat, `{"model":"gpt-4o","options":{"baseURL":"https://openrouter.ai/api/v1"}}`, "")}, []string{"1 openrouter gpt-4o"}},
		{"base URL of an unknown host", []string{n8nNode(n8nChat, `{"model":"gpt-4o","options":{"baseURL":"https://user:pw`+"@"+`llm.acme.example/v1"}}`, "")}, []string{"1 endpoint:llm.acme.example gpt-4o"}},
		{"base URL on this machine", []string{n8nNode(n8nChat, `{"model":"gpt-4o","options":{"baseURL":"http://localhost:8000/v1"}}`, "")}, []string{"1 local gpt-4o"}},
		{"base URL expression", []string{n8nNode(n8nChat, `{"model":"gpt-4o","options":{"baseURL":"={{ $env.LLM_URL }}"}}`, "")}, []string{"1 " + configEndpoint + " gpt-4o"}},
		{"OpenAI's own base URL", []string{n8nNode(n8nChat, `{"model":"gpt-4o","options":{"baseURL":"https://api.openai.com/v1"}}`, "")}, []string{"1 openai gpt-4o"}},
		{"another maker's model", []string{n8nNode(n8nChat, `{"model":"deepseek-chat"}`, "")}, []string{"1 " + configEndpoint + " deepseek-chat"}},
		{"Azure", []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatAzureOpenAi", `{"model":"gpt-4o"}`, "")}, []string{"1 azure-openai gpt-4o"}},
		{"Bedrock", []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatAwsBedrock", `{"model":"anthropic.claude-3-haiku-20240307-v1:0"}`, "")}, []string{"1 bedrock anthropic.claude-3-haiku-20240307-v1:0"}},
		{"Ollama", []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatOllama", `{"model":"llama3.2"}`, "")}, []string{"1 ollama"}},
		{"unknown text is no model", []string{n8nNode(n8nChat, `{"model":"Acme private model"}`, "")}, []string{"1 openai"}},
		{"no AI node", []string{n8nNode("n8n-nodes-base.set", `{"note":"@n8n/n8n-nodes-langchain.lmChatOpenAi"}`, "")}, nil},
	}
	for _, c := range cases {
		var min bytes.Buffer
		json.Compact(&min, []byte(n8nExport(c.nodes...)))
		for _, body := range []string{min.String(), "[" + min.String() + "]", `{"id":7,"nodes":[{"id":1,"name":"` + n8nChat + `"}],"workflow":` + min.String() + `}`} { // one workflow, n8n's list of all workflows, a template download
			inv, out := scanTree(t, map[string]string{"flows/bot.json": body})
			got := n8nRows(inv)
			slices.Sort(got)
			slices.Sort(c.want)
			if !slices.Equal(got, c.want) {
				t.Errorf("%s: calls %q, want %q", c.name, got, c.want)
			}
			for _, secret := range []string{"FAKEcredID123", "Acme", "user:pw"} {
				if strings.Contains(out, secret) {
					t.Errorf("%s: the report shows %q", c.name, secret)
				}
			}
			for _, p := range inv.Providers {
				if (p.Shutdowns != nil) != (p.Subprocessor && (p.ID == "openai" || p.ID == "anthropic" || p.ID == "google-gemini" || p.ID == "azure-openai" || p.ID == "bedrock") && len(p.Models) > 0) {
					t.Errorf("%s: %s models %v have end dates %v", c.name, p.ID, p.Models, p.Shutdowns)
				}
			}
		}
	}
}

// An indented export: the node's own line, and no model id read twice or from
// a disabled node, another vendor's node or pinned output.
func TestN8nWorkflowLines(t *testing.T) {
	body := n8nExport(n8nNode("n8n-nodes-base.set", `{}`, ""), n8nNode(n8nChat, n8nGPT4o, ""),
		n8nNode(n8nChat, `{"model":"gpt-4.1"}`, `,"disabled":true`),
		n8nNode("n8n-nodes-base.httpRequest", `{"url":"https://api.openai.com/v1/audio/transcriptions","model":"whisper-1"}`, `,"disabled":true`), n8nNode("@n8n/n8n-nodes-langchain.lmChatAzureOpenAi", `{"model":"gpt-4"}`, ""))
	body = strings.Replace(body, `"https://api.openai.com/v1/audio/transcriptions"`, `"https://generativelanguage.googleapis.com/v1beta/models/gemini-2.0-flash:generateContent"`, 1)
	inv, _ := scanTree(t, map[string]string{"flows/bot.json": body})
	if p := providerOf(inv, "google-gemini"); p != nil && len(p.Models) > 0 {
		t.Errorf("a disabled node's address gives models %v", p.Models)
	}
	line := func(s string) int { return strings.Count(body[:strings.Index(body, s)], "\n") + 1 }
	want := []string{fmt.Sprint(line(n8nChat), " openai gpt-4o"), fmt.Sprint(line("@n8n/n8n-nodes-langchain.lmChatAzureOpenAi"), " azure-openai gpt-4")}
	if got := n8nRows(inv); !slices.Equal(got, want) {
		t.Errorf("calls %q, want %q", got, want)
	}
	if p := providerOf(inv, "openai"); p == nil || !p.Subprocessor || !slices.Equal(p.Models, []string{"gpt-4o"}) || len(p.Shutdowns) != 1 {
		t.Errorf("openai = %+v", p)
	}
}

// JSON that names a node type but is no workflow export reads as before.
func TestN8nNotAWorkflow(t *testing.T) {
	node := n8nNode(n8nChat, n8nGPT4o, "")
	for name, body := range map[string]string{
		"node list only":   `{"nodes":[` + node + `]}`,
		"no nodes":         `{"connections":{},"supported":["` + n8nChat + `"]}`,
		"other graph":      `{"connections":{},"nodes":[{"type":"llm","data":{"use":"` + n8nChat + `"}}]}`,
		"type without use": `{"connections":{},"nodes":[{"type":"` + n8nChat + `","label":"OpenAI"}]}`,
	} {
		if inv, _ := scanTree(t, map[string]string{"data/x.json": body}); len(n8nRows(inv)) != 0 {
			t.Errorf("%s: calls %q", name, n8nRows(inv))
		}
	}
}

func TestN8nVendorsInTable(t *testing.T) {
	for name, id := range n8nVendors {
		if byID[id] == nil && id != configEndpoint {
			t.Errorf("%s: no provider %q", name, id)
		}
	}
}

// A workflow next to code says nothing about where the code's own calls go.
func TestN8nLeavesCodeAlone(t *testing.T) {
	code := map[string]string{"app.py": "def ask(client):\n    return client.chat.completions.create(model=pick())\n"}
	before, _ := scanTree(t, code)
	code["flows/bot.json"] = n8nExport(n8nNode("@n8n/n8n-nodes-langchain.lmChatOpenRouter", `{"model":"openai/gpt-4o"}`, ""))
	after, _ := scanTree(t, code)
	var rest []Finding
	for _, f := range after.Findings {
		if f.File == "app.py" {
			rest = append(rest, f)
		}
	}
	if len(rest) != len(before.Findings) {
		t.Errorf("app.py: %+v, before %+v", rest, before.Findings)
	}
	if tierOf(after, "openrouter") != TierCalled {
		t.Error("openrouter is not called")
	}
}

// n8nHTTP is an HTTP Request node with fakes in every field that must not be shown.
func n8nHTTPNode(url, rest string) string {
	return n8nNode("n8n-nodes-base.httpRequest", `{"method":"POST","url":"`+url+`","sendHeaders":true,"headerParameters":{"parameters":[{"name":"x-api-key","value":"FAKEheader99"}]}`+rest+`}`, "")
}

func TestN8nHTTPRequest(t *testing.T) {
	const chat = "https://api.openai.com/v1/chat/completions"
	cases := []struct{ name, node, want string }{
		{"JSON body", n8nHTTPNode(chat, `,"specifyBody":"json","jsonBody":"={\n  \"model\": \"gpt-4o\",\n  \"messages\": [{\"content\": \"Acme prompt {{ $json.text }}\"}]\n}"`), "openai gpt-4o"},
		{"JavaScript body", n8nHTTPNode(chat, `,"jsonBody":"={{ JSON.stringify({ model: 'gpt-4o', messages: $json.m }) }}"`), "openai gpt-4o"},
		{"model from an expression in a body", n8nHTTPNode(chat, `,"jsonBody":"={\"model\": \"{{ $json.model || 'gpt-4o' }}\", \"a\": {\"model\": \"gpt-4\"}}"`), "openai"},
		{"model from a variable in a body", n8nHTTPNode(chat, `,"jsonBody":"={{ { model: $json.model, a: 'gpt-4o' } }}"`), "openai"},
		{"a prompt about models", n8nHTTPNode(chat, `,"jsonBody":"={\"messages\": [{\"content\": \"Say {\\\"model\\\": \\\"gpt-4\\\"}\"}]}"`), "openai"},
		{"body fields", n8nHTTPNode("https://api.openai.com/v1/audio/transcriptions", `,"bodyParameters":{"parameters":[{"name":"file"},{"name":"model","value":"whisper-1"}]}`), "openai whisper-1"},
		{"body fields of old versions", n8nHTTPNode(chat, `,"bodyParametersUi":{"parameter":[{"name":"model","value":"=gpt-4o"}]}`), "openai gpt-4o"},
		{"JSON body of old versions", n8nHTTPNode(chat, `,"bodyParametersJson":"{\"model\":\"gpt-4o\"}"`), "openai gpt-4o"},
		{"Gemini path", n8nHTTPNode("=https://generativelanguage.googleapis.com/v1beta/models/gemini-2.0-flash:generateContent?key=FAKEquery77", ""), "google-gemini gemini-2.0-flash"},
		{"Gemini path from an expression", n8nHTTPNode("=https://generativelanguage.googleapis.com/v1beta/models/{{ $json.model }}:generateContent", ""), "google-gemini"},
		{"Anthropic", n8nHTTPNode("https://api.anthropic.com/v1/messages", `,"jsonBody":"{\"model\":\"claude-sonnet-4-20250514\"}"`), "anthropic claude-sonnet-4-20250514"},
		{"Mistral", n8nHTTPNode("https://api.mistral.ai/v1/ocr", `,"jsonBody":"{\"model\":\"mistral-ocr-2505\"}"`), "mistral mistral-ocr-2505"},
		{"ElevenLabs", n8nHTTPNode("https://api.elevenlabs.io/v1/text-to-speech/{{ $json.voice }}", ""), "elevenlabs"},
		{"OpenRouter", n8nHTTPNode("https://openrouter.ai/api/v1/chat/completions", `,"bodyParameters":{"parameters":[{"name":"model","value":"openai/gpt-4o"}]}`), "openrouter openai/gpt-4o"},
		{"Azure resource from an expression", n8nHTTPNode("=https://{{ $json.r }}.openai.azure.com/openai/deployments/gpt-4o/chat/completions", ""), "azure-openai gpt-4o"},
		{"login in the address", n8nHTTPNode("https://FAKEuser:pw"+"@"+"api.openai.com/v1/files", ""), "openai"},
		{"as an agent's tool", strings.Replace(n8nHTTPNode(chat, ""), "httpRequest", "httpRequestTool", 1), "openai"},
		{"another host", n8nHTTPNode("https://api.acme.example/v1/chat/completions", `,"jsonBody":"{\"model\":\"gpt-4o\"}"`), ""},
		{"no host written", n8nHTTPNode("={{ $json.base || 'https://api.openai.com' }}/v1/chat/completions", ""), ""},
		{"a vendor host in the query", n8nHTTPNode("https://proxy.acme.example/?to=https://api.openai.com/v1", ""), ""},
	}
	for _, c := range cases {
		body := n8nExport(c.node)
		var min bytes.Buffer
		json.Compact(&min, []byte(body))
		at := fmt.Sprint(strings.Count(body[:strings.Index(body, `"type": "n8n-nodes-base`)], "\n")+1, " ")
		for pre, b := range map[string]string{at: body, "1 ": min.String()} {
			var want []string
			if c.want != "" {
				want = []string{pre + c.want}
			}
			inv, out := scanTree(t, map[string]string{"flows/bot.json": b})
			if got := n8nRows(inv); !slices.Equal(got, want) {
				t.Errorf("%s: calls %q, want %q", c.name, got, want)
			}
			for _, secret := range []string{"FAKE", "Acme"} {
				if strings.Contains(out, secret) {
					t.Errorf("%s: the report shows %q", c.name, secret)
				}
			}
			id, model, _ := strings.Cut(c.want, " ")
			if p := providerOf(inv, id); model != "" && (len(p.Shutdowns) > 0) != (id != "openrouter") {
				t.Errorf("%s: end dates %v", c.name, p.Shutdowns)
			}
		}
	}
}

// Model ids typed in Set and Code nodes are mentions, the same in an indented and a one-line export.
func TestN8nTypedModels(t *testing.T) {
	set := n8nNode("n8n-nodes-base.set", `{"assignments":{"assignments":[{"id":"1","name":"model","value":"gpt-4o","type":"string"},{"id":"2","name":"tts","value":"=tts-1","type":"string"}]}}`, "")
	code := n8nNode("n8n-nodes-base.code", `{"jsCode":"// was 'gpt-4'\nconst model = \"gpt-4.1\"; // not 'gpt-4-0613'\nreturn [{ json: { u: 'https://x.example/a', m: 'gpt-4o-mini' } }];"}`, "")
	py := n8nNode("n8n-nodes-base.code", `{"language":"python","pythonCode":"# was 'gpt-4'\nmodel = 'o1-mini'"}`, "")
	off := n8nNode("n8n-nodes-base.set", `{"value":"gpt-4-turbo"}`, `,"disabled":true`)
	want := []string{"gpt-4.1", "gpt-4o", "gpt-4o-mini", "o1-mini", "tts-1"}
	for _, tail := range []struct {
		id, tier string
		nodes    []string
	}{
		{"openai", TierMentioned, nil},
		{"openai", TierCalled, []string{n8nNode(n8nChat, `{"model":"={{ $json.model }}"}`, "")}},
		{"azure-openai", TierCalled, []string{n8nNode("@n8n/n8n-nodes-langchain.lmChatAzureOpenAi", `{"model":"={{ $json.model }}"}`, "")}},
	} {
		body := n8nExport(append([]string{set, code, py, off}, tail.nodes...)...)
		var min bytes.Buffer
		json.Compact(&min, []byte(body))
		for _, b := range []string{body, min.String()} {
			inv, _ := scanTree(t, map[string]string{"flows/bot.json": b, "requirements.txt": "litellm\n"})
			p := providerOf(inv, tail.id)
			if p == nil || p.Tier != tail.tier || !slices.Equal(p.Models, want) {
				t.Errorf("%s: %+v", tail.id, p)
			} else if (len(p.Shutdowns) > 0) != (tail.tier == TierCalled) {
				t.Errorf("%s %s: end dates %v", tail.id, tail.tier, p.Shutdowns)
			}
			for _, f := range inv.Findings {
				if f.Kind == "model" && !strings.Contains(strings.Split(b, "\n")[f.Line-1], f.Match) {
					t.Errorf("%s is not on line %d", f.Match, f.Line)
				}
			}
		}
	}
}

// n8nCode is a Code node holding source.
func n8nCode(typ, key, source string) string {
	b, _ := json.Marshal(map[string]string{key: source})
	return n8nNode(typ, string(b), "")
}

// A Code node that calls a vendor by itself is a call, with its model and end
// date, as an HTTP Request node is (asked by a reader on Bluesky, 12-31). The
// shapes are the ones public workflows use (nusquama/n8nworkflows.xyz 15885614).
func TestN8nCodeNodeCalls(t *testing.T) {
	const code, tool, fn = "n8n-nodes-base.code", "@n8n/n8n-nodes-langchain.toolCode", "n8n-nodes-base.function"
	const helper = "const r = await this.helpers.httpRequest({\n  method: 'POST',\n  url: 'https://api.openai.com/v1/chat/completions',\n  headers: { Authorization: `Bearer ${$env.KEY}` },\n  body: { model: 'gpt-4o', messages: [{ role: 'user', content: $json.text }] },\n  json: true\n});\nreturn [{ json: r }];"
	cases := []struct {
		name, node, id, model string // id "": no call
	}{
		{"helpers.httpRequest", n8nCode(code, "jsCode", helper), "openai", "gpt-4o"},
		{"code tool of an agent", n8nCode(tool, "jsCode", helper), "openai", "gpt-4o"},
		{"old Function node", n8nCode(fn, "functionCode", helper), "openai", "gpt-4o"},
		{"options object, helpers.request", n8nCode(code, "jsCode", "const body = { model: \"claude-sonnet-4-20250514\", messages };\nconst options = {\n  method: 'POST',\n  url: 'https://api.anthropic.com/v1/messages',\n  body: body, json: true\n};\nconst r = await this.helpers.request(options);\nreturn r;"), "anthropic", "claude-sonnet-4-20250514"},
		{"$http", n8nCode(code, "jsCode", "const r = await $http.request({ method: 'POST', url: 'https://api.anthropic.com/v1/messages', body: { model: 'claude-sonnet-4-20250514' } });"), "anthropic", "claude-sonnet-4-20250514"},
		{"fetch", n8nCode(code, "jsCode", "const r = await fetch('https://api.openai.com/v1/chat/completions', { method: 'POST', body: JSON.stringify({ model: 'gpt-4o' }) });"), "openai", "gpt-4o"},
		{"constant, then fetch", n8nCode(code, "jsCode", "const AI = 'https://api.openai.com/v1/chat/completions';\nconst r = await fetch(AI, { method: 'POST', body: JSON.stringify({ model: 'gpt-4o' }) });"), "openai", "gpt-4o"},
		{"Python", n8nCode(code, "pythonCode", "import requests\nr = requests.post('https://api.openai.com/v1/chat/completions', json={'model': 'gpt-4o'})\nreturn [{'json': r.json()}]"), "openai", "gpt-4o"},
		{"SDK", n8nCode(code, "jsCode", "const OpenAI = require('openai');\nconst c = new OpenAI({ apiKey: $env.KEY });\nconst r = await c.chat.completions.create({ model: 'gpt-4o', messages });"), "openai", "gpt-4o"},
		{"commented out", n8nCode(code, "jsCode", "// "+strings.ReplaceAll(helper, "\n", "\n// ")+"\nreturn items;"), "", ""},
		{"a link in text", n8nCode(code, "jsCode", "const note = 'Get a key: https://api.openai.com/v1 and pay';\nreturn [{ json: { note, model: 'gpt-4o' } }];"), "", ""},
		{"disabled", strings.TrimSuffix(n8nCode(code, "jsCode", helper), "}") + `,"disabled":true}`, "", ""},
		{"another service", n8nCode(code, "jsCode", "return await this.helpers.httpRequest({ url: 'https://api.acme.example/v1/orders' });"), "", ""},
	}
	for _, c := range cases {
		indented := n8nExport(c.node)
		var min bytes.Buffer
		json.Compact(&min, []byte(indented))
		for _, body := range []string{indented, min.String()} {
			inv, _ := scanTree(t, map[string]string{"flows/bot.json": body})
			got := n8nRows(inv)
			if c.id == "" {
				if len(got) != 0 {
					t.Errorf("%s: calls %q, want none", c.name, got)
				}
				continue
			}
			line := strings.Count(body[:strings.Index(body, `Code":`)], "\n") + 1
			if len(got) == 0 || !strings.HasPrefix(got[0], fmt.Sprint(line, " ", c.id)) {
				t.Errorf("%s: calls %q, want %s on line %d", c.name, got, c.id, line)
			}
			if p := providerOf(inv, c.id); p == nil || !p.Subprocessor || !slices.Equal(p.Models, []string{c.model}) || len(p.Shutdowns) != 1 {
				t.Errorf("%s: %s = %+v", c.name, c.id, p)
			}
		}
	}
}

// An address a Code node only writes down is a call when an HTTP Request node
// takes its address from the data, and a link when nothing requests it
// (nusquama/n8nworkflows.xyz: a Langfuse prompt link in a chat message).
func TestN8nCodeNodeAddressPassedOn(t *testing.T) {
	node := n8nCode("n8n-nodes-base.code", "jsCode", "const apiUrl = 'https://api.openai.com/v1/chat/completions';\nreturn [{ json: { apiUrl, body: { model: 'gpt-4o' } } }];")
	link := n8nCode("n8n-nodes-base.code", "jsCode", "const promptBaseUrl = 'https://cloud.langfuse.com/project/x1/prompts/';\nreturn [{ json: { link: promptBaseUrl + $json.name } }];")
	const http = "n8n-nodes-base.httpRequest"
	for _, c := range []struct {
		name  string
		nodes []string
		calls int
	}{
		{"requested by the next node", []string{node, n8nNode(http, `{"url":"={{ $json.apiUrl }}"}`, "")}, 1},
		{"that node is disabled", []string{node, n8nNode(http, `{"url":"={{ $json.apiUrl }}"}`, `,"disabled":true`)}, 0},
		{"the only request goes elsewhere", []string{node, n8nNode(http, `{"url":"=https://api.acme.example/{{ $json.id }}"}`, "")}, 0},
		{"a link", []string{link}, 0},
	} {
		inv, _ := scanTree(t, map[string]string{"flows/bot.json": n8nExport(c.nodes...)})
		if got := n8nRows(inv); len(got) != c.calls {
			t.Errorf("%s: calls %q, want %d", c.name, got, c.calls)
		}
	}
}
