package scanner

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

// Regression fixtures from QA review round 3 (fx/c1-c12, hostile/repo2)
// and the Langfuse dry run (customer keys, tests / price tables, outbound
// hosts). Each test is named after its fixture.

func wantTiers(t *testing.T, inv *Inventory, want map[string]string) {
	t.Helper()
	for id, tier := range want {
		if got := tierOf(inv, id); got != tier {
			t.Errorf("%s tier = %q, want %q", id, got, tier)
		}
	}
}

func modelsOf(inv *Inventory, id string) []string {
	for _, p := range inv.Providers {
		if p.ID == id {
			return p.Models
		}
	}
	return nil
}

// H1: CrewAI / LiteLLM / DSPy model ids name the vendor; LLM(model=) is not vLLM.
func TestGate3C1toC4LiteLLMPrefixes(t *testing.T) {
	cases := map[string]struct{ file, want string }{
		"c1":   {"from crewai import Agent, LLM\nllm = LLM(model=\"anthropic/claude-sonnet-4-5\")\nagent = Agent(role=\"r\", llm=llm)\n", "anthropic"},
		"c2":   {"import os\nfrom crewai import LLM\nllm = LLM(model=\"gpt-4o\", api_key=os.environ[\"OPENAI_API_KEY\"])\n", "openai"},
		"c3":   {"import litellm\nr = litellm.completion(model=\"anthropic/claude-sonnet-4-5\", messages=m)\n", "anthropic"},
		"c4":   {"import dspy\nlm = dspy.LM(\"openai/gpt-4o-mini\")\ndspy.configure(lm=lm)\n", "openai"},
		"bare": {"from litellm import completion\ncompletion(model=\"groq/llama-3.1-8b-instant\", messages=m)\n", "groq"},
	}
	for name, c := range cases {
		inv, _ := scanTree(t, map[string]string{"app.py": c.file})
		if got := confirmed(inv); got != c.want {
			t.Errorf("%s: confirmed = %q, want %q", name, got, c.want)
		}
		if tierOf(inv, "vllm") != "" {
			t.Errorf("%s: vLLM reported", name)
		}
	}
	// An unrelated LLM( in a file without litellm / crewai / dspy is nothing.
	inv, _ := scanTree(t, map[string]string{"app.py": "x = LLM(model=\"anthropic/claude-sonnet-4-5\")\n"})
	if confirmed(inv) != "" {
		t.Errorf("LLM( without a LiteLLM-style import confirmed %q", confirmed(inv))
	}
	// The real vLLM shape still counts.
	inv, _ = scanTree(t, map[string]string{"serve.py": "from vllm import LLM\nllm = LLM(model=\"meta-llama/Llama-3.1-8B-Instruct\")\n"})
	wantTiers(t, inv, map[string]string{"vllm": TierCalled})
}

// H1 gate: adding a vendor through LiteLLM / CrewAI / a direct SDK is "added".
func TestGate3C8toC10FailOnAdded(t *testing.T) {
	base := map[string]string{"requirements.txt": "openai\n", ".env.example": "LLM_PROVIDER=openai\nLLM_MODEL=gpt-4o-mini\n",
		"app.py": "import openai\nr = openai.chat.completions.create(model=\"gpt-4o-mini\", messages=m)\n"}
	added := map[string]string{
		"c8":  "import anthropic\nanthropic.Anthropic().messages.create(model=\"claude-sonnet-4-5\", max_tokens=5, messages=m)\n",
		"c9":  "import litellm\nlitellm.completion(model=\"anthropic/claude-sonnet-4-5\", messages=m)\n",
		"c10": "from crewai import LLM\nllm = LLM(model=\"anthropic/claude-sonnet-4-5\")\n",
	}
	old, _ := scanTree(t, base)
	for name, body := range added {
		files := map[string]string{"new.py": body}
		for k, v := range base {
			files[k] = v
		}
		cur, _ := scanTree(t, files)
		ch := Diff(old, cur)
		if len(ch) != 1 || ch[0].Op != "added" || ch[0].Provider.ID != "anthropic" {
			t.Errorf("%s: diff = %+v, want Anthropic added", name, ch)
		}
	}
}

// M3: a model id in .env.example is a default, not a secret: keep it in code.
func TestGate3C5C7TemplateModelKept(t *testing.T) {
	inv, out := scanTree(t, map[string]string{".env.example": "MODEL=claude-sonnet-4-5\nPORT=8080\n",
		"app.py": "from anthropic import Anthropic\nc = Anthropic()\nc.messages.create(model=\"claude-sonnet-4-5\", max_tokens=10, messages=m)\n"})
	if !contains(modelsOf(inv, "anthropic"), "claude-sonnet-4-5") || strings.Contains(out, "models not set in code") {
		t.Errorf("c5: model scrubbed: %v", modelsOf(inv, "anthropic"))
	}
	inv, _ = scanTree(t, map[string]string{".env.example": "LLM_PROVIDER=openai\nLLM_MODEL=gpt-4o-mini\n",
		"app.py": "import openai\nr = openai.chat.completions.create(model=\"gpt-4o-mini\", messages=m)\n"})
	if !contains(modelsOf(inv, "openai"), "gpt-4o-mini") {
		t.Errorf("c7: model scrubbed: %v", modelsOf(inv, "openai"))
	}
}

// H3: Google Drive files.create is not an OpenAI file upload.
func TestGate3C11GenericFilesCreate(t *testing.T) {
	inv, out := scanTree(t, map[string]string{
		"package.json": `{"dependencies":{"openai":"4","googleapis":"1"}}`,
		"src/drive.ts": "import { google } from \"googleapis\";\nconst drive = google.drive({ version: \"v3\" });\n" +
			"export async function up(name, body) {\n  return drive.files.create({ requestBody: { name }, media: { body } });\n}\n",
		"src/ai.ts": "import OpenAI from \"openai\";\nconst c = new OpenAI();\nexport const r = c.chat.completions.create({ model: \"gpt-4o\", messages: [] });\n",
	})
	if confirmed(inv) != "openai" || strings.Contains(out, "file upload") || strings.Contains(out, "Yes: files or images are sent") {
		t.Errorf("c11: Drive upload attributed to OpenAI")
	}
	// The same call on an OpenAI client in its own file still counts.
	_, out = scanTree(t, map[string]string{"up.py": "from openai import OpenAI\nc = OpenAI()\nc.files.create(file=f, purpose=\"batch\")\n"})
	if !strings.Contains(out, "file upload") {
		t.Error("c11: a real OpenAI files.create is lost")
	}
}

// H2: LlamaParse / LlamaCloud is a hosted vendor, not a local library.
func TestGate3C12LlamaCloud(t *testing.T) {
	inv, out := scanTree(t, map[string]string{"requirements.txt": "llama-cloud-services\nllama-index-indices-managed-llama-cloud\n",
		"ingest.py": "import os\nfrom llama_cloud_services import LlamaParse\nfrom llama_index.indices.managed.llama_cloud import LlamaCloudIndex\n" +
			"parser = LlamaParse(api_key=os.environ[\"LLAMA_CLOUD_API_KEY\"], result_type=\"markdown\")\ndocs = parser.load_data(\"contract.pdf\")\n" +
			"index = LlamaCloudIndex.from_documents(docs, \"idx\", api_key=os.environ[\"LLAMA_CLOUD_API_KEY\"])\n"})
	if confirmed(inv) != "llamacloud" || strings.Contains(out, "No AI provider was found") || !strings.Contains(out, "document parsing") {
		t.Errorf("c12: confirmed = %q", confirmed(inv))
	}
}

// M5: file names never render as HTML, links or reordered text.
func TestGate3HostileRepo2FileNames(t *testing.T) {
	body := "from langchain_core.prompts import ChatPromptTemplate\nimport ollama\nollama.chat(model=\"llama3\", messages=m)\n"
	files := map[string]string{
		"src/<img src=x onerror=alert(1)>.py":  body,
		"src/[click](https:__evil.example).py": body,
		"src/evil\u202etxt.py":                 body,
	}
	if runtime.GOOS == "windows" { // NTFS refuses < > : in names; the bidi one still runs
		delete(files, "src/<img src=x onerror=alert(1)>.py")
		delete(files, "src/[click](https:__evil.example).py")
	}
	inv, _ := scanTree(t, files)
	var md bytes.Buffer // the Markdown reports (JSON escapes nothing it needs to)
	WritePage(&md, inv)
	WriteQuestionnaire(&md, inv)
	out := md.String()
	for _, l := range strings.Split(out, "\n") {
		for _, bad := range []string{"<img", "[click]("} {
			if i := strings.Index(l, bad); i >= 0 && strings.Count(l[:i], "`")%2 == 0 {
				t.Errorf("%q outside a code span: %s", bad, l)
			}
		}
	}
	if strings.ContainsRune(out, '\u202e') {
		t.Error("bidi override reached the output")
	}
}

// M1: an OpenAI SDK pointed at Azure through a templated host; Go openai-go/azure.
func TestGate3AzureViaOpenAISDK(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"svc.py": "from openai import AsyncOpenAI\n" +
		"endpoint = f\"https://{azure_openai_service}.openai.azure.com\"\nbase_url = f\"{endpoint}/openai/v1\"\nc = AsyncOpenAI(base_url=base_url)\n"})
	wantTiers(t, inv, map[string]string{"azure-openai": TierCalled})
	inv, _ = scanTree(t, map[string]string{"main.go": "package main\n\nimport (\n\t\"github.com/openai/openai-go\"\n\t\"github.com/openai/openai-go/azure\"\n)\n\n" +
		"func f() { openai.NewClient(azure.WithEndpoint(ep, \"2024-06-01\"), azure.WithAPIKey(k)) }\n"})
	wantTiers(t, inv, map[string]string{"azure-openai": TierCalled})
}

// M2: source in a language the scanner does not read (Scala, Elixir, Dart) is
// counted and the reports say it was not analysed. PHP, Java, Kotlin, C#, C, C++ and
// Swift are read with the line rules since v0.5.7, so they are not counted.
func TestGate3UnanalysedLanguages(t *testing.T) {
	inv, out := scanTree(t, map[string]string{"app/models/ApiService.php": "<?php $URL_OPEN_AI = \"https://api.openai.com/\";\n",
		"app/models/A.php": "x\n", "src/Main.java": "class Main {}\n", "config/x.yml": "a: b\n"})
	if len(inv.Unanalysed) != 0 || strings.Contains(out, "not analysed") || tierOf(inv, "openai") == "" {
		t.Errorf("PHP / Java read as unanalysed: %v, openai %q", inv.Unanalysed, tierOf(inv, "openai"))
	}
	inv, out = scanTree(t, map[string]string{"app/A.scala": "object A\n", "lib/B.ex": "x\n", "lib/C.ex": "y\n", "config/x.yml": "a: b\n"})
	if inv.Unanalysed["Elixir"] != 2 || inv.Unanalysed["Scala"] != 1 || strings.Contains(out, "No AI provider was found") || !strings.Contains(out, "2 Elixir file(s)") {
		t.Errorf("unanalysed = %v", inv.Unanalysed)
	}
	if !strings.Contains(out, notDetermined) {
		t.Error("questionnaire answers 'not detected' for a mostly-Elixir repo")
	}
}

// M4: a developer's .mcp.json is not product MCP; split SDK packages are.
func TestGate3MCPDevConfig(t *testing.T) {
	_, out := scanTree(t, map[string]string{".mcp.json": "{\n  \"mcpServers\": {\"next-devtools\": {}}\n}\n",
		"app/layout.tsx": "import OpenAI from \"openai\";\nconst c = new OpenAI();\nconst doc = \"https://docs.example.com/essentials/mcp\";\n"})
	if strings.Contains(out, "MCP use was found") {
		t.Error("dev .mcp.json / docs URL counted as product MCP")
	}
	_, out = scanTree(t, map[string]string{"src/lib/server/mcp/client.ts": "import { Client } from \"@modelcontextprotocol/client\";\nimport OpenAI from \"openai\";\nconst c = new OpenAI();\n"})
	if !strings.Contains(out, "MCP use was found") {
		t.Error("@modelcontextprotocol/client not detected")
	}
}

// M8: vendors outside the LLM table and a catch-all for api.*.ai hosts.
func TestGate3UnlistedAIHosts(t *testing.T) {
	inv, out := scanTree(t, map[string]string{
		"utils/decision.ts": "import { createOpenAI } from \"@ai-sdk/openai\";\nconst o = createOpenAI({});\n" +
			"const r = await fetch(\"https://api.acme-llm.ai/v1/systemone\", { method: \"POST\" });\n",
		"audio.py":   "import os\nfrom elevenlabs import AsyncElevenLabs\nEL = AsyncElevenLabs(api_key=os.getenv(\"ELEVENLABS_API_KEY\"))\n",
		"billing.ts": "const r = await fetch(\"https://api.stripe-like.ai/v1/charges\");\n", // not AI-related code
	})
	wantTiers(t, inv, map[string]string{"endpoint:api.acme-llm.ai": TierUnlisted, "elevenlabs": TierCalled, "endpoint:api.stripe-like.ai": ""})
	if !strings.Contains(out, "Unlisted AI endpoint api.acme-llm.ai") {
		t.Error("catch-all host not shown under not confirmed")
	}
}

// Langfuse dry run: providers customers connect with their own keys are a
// separate class, not subprocessors; the service's own client stays confirmed.
func TestDryrunCustomerKeyProviders(t *testing.T) {
	byok := map[string]string{
		"server/llmApiKeys.ts": "export async function getKey(projectId) {\n  const k = await prisma.llmApiKeys.findFirst({ where: { projectId } });\n  return decrypt(k.secretKey);\n}\n",
		"providers/anthropic.ts": "import { createAnthropic } from \"@ai-sdk/anthropic\";\nexport function build(params) {\n" +
			"  const p = createAnthropic({ apiKey: params.apiKey });\n  return p(params.modelId);\n}\n",
		"providers/google.ts": "import { createGoogleGenerativeAI } from \"@ai-sdk/google\";\nexport function build(params) {\n" +
			"  return createGoogleGenerativeAI({\n    apiKey: params.apiKey,\n  });\n}\n",
		"providers/presets.ts": "export const OPENAI = \"https://api.openai.com/v1\";\n",
		"agent/model.ts":       "import { createAmazonBedrock } from \"@ai-sdk/amazon-bedrock\";\nexport const bedrock = createAmazonBedrock({ region });\n",
		"agent/own.ts":         "import OpenAI from \"openai\";\nconst apiKey = process.env.OPENAI_ADMIN_KEY;\nconst c = new OpenAI({ apiKey });\n",
	}
	inv, out := scanTree(t, byok)
	wantTiers(t, inv, map[string]string{"anthropic": TierCustomerKey, "google-gemini": TierCustomerKey,
		"bedrock": TierCalled, "openai": TierCalled})
	if confirmed(inv) != "bedrock,openai" || !strings.Contains(out, "connect with their own keys") {
		t.Errorf("confirmed = %q", confirmed(inv))
	}
	// A vendor the server reads its own env key for stays confirmed, even
	// when the call is in another file (inbox-zero perplexity.ts).
	byok["ai/perplexity.ts"] = "export const r = await fetch(\"https://api.perplexity.ai/chat/completions\", { headers });\n"
	byok["ai/briefing.ts"] = "import { env } from \"@/env\";\nconst key = env.PERPLEXITY_API_KEY;\n"
	inv, _ = scanTree(t, byok)
	wantTiers(t, inv, map[string]string{"perplexity": TierCalled, "anthropic": TierCustomerKey})
	// Without a per-customer key store (one LLM_API_KEY setting is not one),
	// a key passed in is the service's own.
	delete(byok, "server/llmApiKeys.ts")
	byok["env.ts"] = "export const LLM_API_KEY = process.env.LLM_API_KEY;\n"
	inv, _ = scanTree(t, byok)
	wantTiers(t, inv, map[string]string{"anthropic": TierCalled, "google-gemini": TierCalled})
}

// Langfuse dry run: tests, e2e, stories and model price tables are not evidence.
func TestDryrunTestsAndPriceTablesSkipped(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"web/src/registry.servertest.ts":   "import OpenAI from \"openai\";\nnew OpenAI({ baseURL: \"https://api.x.ai/v1\" });\n",
		"web/src/__e2e__/bedrock.ts":       "import { createAmazonBedrock } from \"@ai-sdk/amazon-bedrock\";\ncreateAmazonBedrock({});\n",
		"web/src/topics.clienttest.ts":     "import { createDeepSeek } from \"@ai-sdk/deepseek\";\ncreateDeepSeek({});\n",
		"web/src/Field.stories.tsx":        "const u = \"https://your-instance.openai.azure.com\";\n",
		"worker/default-model-prices.json": "[{\"modelName\": \"gpt-4o\", \"url\": \"https://api.anthropic.com\"}]\n",
		"web/src/modelPricing.ts":          "export const P = { \"claude-sonnet-4-5\": 3, url: \"https://generativelanguage.googleapis.com\" };\n",
	})
	if len(inv.Providers) != 0 {
		t.Errorf("providers from tests / price tables: %+v", inv.Providers)
	}
}

// Langfuse dry run: a host the assistant calls (docs search over MCP) is listed.
func TestDryrunOutboundHostsFromAICode(t *testing.T) {
	_, out := scanTree(t, map[string]string{
		"worker/agent.ts": "import { Agent } from \"@mastra/core/agent\";\nimport { MCPClient } from \"@mastra/mcp\";\n" +
			"const DOCS_MCP_URL = \"https://docs-site.example.com/api/mcp\";\nconst LF = \"https://langfuse.com/api/mcp\";\nconst help = \"see https://help.example.org for more\";\n",
		"web/footer.ts": "export const SITE = \"https://www.unrelated.example.net\";\n",
		// A template default ("langfuse") must not scrub the host; a
		// secret-shaped template value still never reaches the output.
		".env.example": "BUCKET=langfuse\nADMIN_PASSWORD=Hunter2Hunter2xyz\n",
		"worker/x.ts":  "import { Agent } from \"@mastra/core/agent\";\nconst p = \"Hunter2Hunter2xyz\";\nconst u = \"https://Hunter2Hunter2xyz.example.com/api\";\n",
	})
	if !strings.Contains(out, "docs-site.example.com") || !strings.Contains(out, "langfuse.com") || strings.Contains(strings.ToLower(out), "hunter2") {
		t.Error("assistant's outbound host not listed")
	}
	for _, h := range []string{"help.example.org", "unrelated.example.net"} {
		if strings.Contains(out, h) {
			t.Errorf("%s listed (prose URL or non-AI file)", h)
		}
	}
}
