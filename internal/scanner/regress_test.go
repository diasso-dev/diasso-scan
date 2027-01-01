package scanner

import (
	"bytes"
	"strings"
	"testing"
)

// Regression fixtures from QA review round 2 (compat/, carrier/,
// tools/, zdr/, hostile/). Each case lists the confirmed subprocessors it must
// produce, and providers that must not be confirmed.

func scanTree(t *testing.T, files map[string]string) (*Inventory, string) {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		write(t, root, rel, body)
	}
	inv, err := Scan(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	var all bytes.Buffer
	WriteJSON(&all, inv)
	WritePage(&all, inv)
	WriteQuestionnaire(&all, inv)
	return inv, all.String()
}

func confirmed(inv *Inventory) string {
	var ids []string
	for _, p := range inv.Providers {
		if p.Subprocessor {
			ids = append(ids, p.ID)
		}
	}
	return strings.Join(ids, ",")
}

func TestRegressAnchoring(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string // confirmed subprocessors, sorted by name
		tiers map[string]string
	}{
		{"H3 OpenAI SDK pointed at Moonshot", map[string]string{"app.py": "from openai import OpenAI\n" +
			"client = OpenAI(base_url=\"https://api.moonshot.ai/v1\", api_key=os.environ[\"MOONSHOT_API_KEY\"])\n" +
			"resp = client.chat.completions.create(model=\"kimi-k2-0905-preview\", messages=messages)\n"},
			"moonshot", map[string]string{"openai": ""}},
		{"H3 ChatOpenAI pointed at DashScope", map[string]string{"app.py": "from langchain_openai import ChatOpenAI\n" +
			"llm = ChatOpenAI(openai_api_base=\"https://dashscope.aliyuncs.com/compatible-mode/v1\", model=\"qwen-max\")\n"},
			"dashscope", map[string]string{"openai": ""}},
		{"H3 base URL from env", map[string]string{"app.py": "from openai import OpenAI\n" +
			"client = OpenAI(base_url=os.environ[\"LLM_BASE_URL\"])\n" +
			"client.chat.completions.create(model=os.environ[\"LLM_MODEL\"], messages=m)\n"},
			"", map[string]string{configEndpoint: TierUnlisted, "openai": ""}},
		{"H3 unknown host, getenv default", map[string]string{"app.py": "from openai import OpenAI\n" +
			"client = OpenAI(\n    base_url=os.getenv(\"X\", \"https://llm.corp-example.com/v1\"),\n)\n"},
			"", map[string]string{"endpoint:llm.corp-example.com": TierUnlisted, "openai": ""}},
		{"H3 Azure deployment URL from config", map[string]string{"route.ts": "import OpenAI from \"openai\";\n" +
			"const c = new OpenAI({\n  baseURL: `${ENDPOINT}/openai/deployments/${ID}`,\n});\n"},
			"azure-openai", map[string]string{"openai": "", configEndpoint: ""}},
		{"H3 localhost is self-hosted", map[string]string{"app.ts": "import OpenAI from \"openai\";\n" +
			"const c = new OpenAI({ baseURL: \"http://localhost:8000/v1\" });\n"},
			"", map[string]string{"local": TierCalled, "openai": ""}},
		{"M6 langchain_aws", map[string]string{"requirements.txt": "langchain-aws\n", "app.py": "from langchain_aws import ChatBedrockConverse\n" +
			"llm = ChatBedrockConverse(model=\"anthropic.claude-3-5-sonnet-20240620-v1:0\")\n"},
			"bedrock", nil},
		{"M6 partner packages, imports only", map[string]string{"lc.py": "from langchain_deepseek import ChatDeepSeek\nfrom langchain_aws import ChatBedrock\n" +
			"from langchain_xai import ChatXAI\nfrom langchain_huggingface import ChatHuggingFace\nfrom langchain_openai import ChatOpenAI\n" +
			"llm = ChatOpenAI(model=\"gpt-4o\")\n"},
			"openai", map[string]string{"deepseek": TierMentioned, "xai": TierMentioned, "bedrock": TierMentioned}},
		{"M6 partner constructors", map[string]string{"lc.py": "from langchain_deepseek import ChatDeepSeek\nfrom langchain_xai import ChatXAI\n" +
			"a = ChatDeepSeek(model=\"deepseek-chat\")\nb = ChatXAI(model=\"grok-4\")\n"},
			"deepseek,xai", nil},
		{"H1 vector_stores import is not storage", map[string]string{"app.py": "import openai\n" +
			"from llama_index.core.vector_stores import VectorStoreQuery\nfrom llama_index.vector_stores.postgres import PGVectorStore\n" +
			"client = openai.OpenAI()\nclient.chat.completions.create(model=\"gpt-4o\", messages=m, store=False)\n"},
			"openai", nil},
		{"H4 carrier stays without a redirect", map[string]string{"requirements.txt": "openai>=1.0\n", "app.py": "import openai\nimport requests\n\n" +
			"def search(q):\n    return requests.post(\"https://api.perplexity.ai/chat/completions\", json={\"model\": \"sonar\"})\n\n" +
			"def answer(q):\n    return openai.chat.completions.create(model=MODEL, messages=[{\"role\": \"user\", \"content\": q}])\n"},
			"openai,perplexity", nil},
		{"H2 gpt-oss in a Bedrock id map", map[string]string{"bedrock.py": "import boto3\nclient = boto3.client(\"bedrock-runtime\")\n" +
			"MODELS = {\n    \"gpt-oss-20b\": \"openai.gpt-oss-20b-1:0\",\n}\n"},
			"bedrock", map[string]string{"openai": ""}},
		{"H2 gpt-oss id in a file without the client", map[string]string{"bedrock.py": "import boto3\nclient = boto3.client(\"bedrock-runtime\")\n",
			"pricing.py": "PRICES = {\"gpt-oss-120b\": 0.15}\n"},
			"bedrock", map[string]string{"openai": ""}},
		{"H2 AI SDK call with a model id only", map[string]string{"route.ts": "import { generateText } from \"ai\";\nawait generateText({ model: \"grok-4\", prompt });\n"},
			"", map[string]string{"xai": TierMentioned}},
		{"H2 another vendor's model id in a Groq file", map[string]string{"app.py": "from groq import Groq\nc = Groq()\nPRICES = {\"gpt-4o\": 2.5}\n"},
			"groq", map[string]string{"openai": ""}},
		{"H2 model-only dict", map[string]string{"utils.py": "import os\nLIMITS = {\n    \"anthropic.claude-3-haiku-20240307-v1:0\": 200000,\n    \"command-r-plus\": 128000,\n}\n"},
			"", map[string]string{"bedrock": TierMentioned, "cohere": TierMentioned}},
		{"L8 env template only", map[string]string{".env.example": "HELICONE_API_KEY=\n"},
			"", map[string]string{"helicone": TierMentioned}},
		{"M4 eval code is mentioned", map[string]string{"eval/judge.py": "import anthropic\nc = anthropic.Anthropic()\nc.messages.create(model=\"claude-sonnet-4-5\", messages=m)\n"},
			"", map[string]string{"anthropic": TierMentioned}},
		{"init_chat_model naming its vendor", map[string]string{"agent.py": "from langchain.chat_models import init_chat_model\n" +
			"llm = init_chat_model(\"anthropic:claude-sonnet-4-5\", temperature=0)\n" +
			"ft = init_chat_model(model_id, model_provider=\"fireworks\")\nx = init_chat_model(cfg.model)\n",
			"limits.py": "LIMITS = {\"bedrock:anthropic.claude-3-haiku-20240307-v1:0\": 1, \"cohere:command-r-plus\": 2}\n"},
			"anthropic,fireworks", map[string]string{"bedrock": TierMentioned, "cohere": TierMentioned}},
		{"config-driven call is not placed by an env name", map[string]string{"config.py": "import os\nfrom langchain.chat_models import init_chat_model\n" +
			"KEY = os.environ[\"ANTHROPIC_API_KEY\"]\nllm = init_chat_model(model=cfg.model_id)\n"},
			"", map[string]string{"anthropic": TierMentioned}},
		{"AI SDK provider factory is a call", map[string]string{"ai/index.ts": "import { google } from \"@ai-sdk/google\";\nexport const m = google(\"gemini-2.5-pro\");\n"},
			"google-gemini", nil},
	}
	for _, c := range cases {
		inv, _ := scanTree(t, c.files)
		if got := confirmed(inv); got != c.want {
			t.Errorf("%s: confirmed = %q, want %q", c.name, got, c.want)
		}
		for id, want := range c.tiers {
			if got := tierOf(inv, id); got != want {
				t.Errorf("%s: %s tier = %q, want %q", c.name, id, got, want)
			}
		}
	}
}

func TestRegressFlags(t *testing.T) {
	// H1: no vendor-side storage from an import line.
	inv, _ := scanTree(t, map[string]string{"app.py": "import openai\nfrom llama_index.vector_stores.postgres import PGVectorStore\n" +
		"openai.OpenAI().chat.completions.create(model=\"gpt-4o\", messages=m, store=False)\n"})
	for _, p := range inv.Providers {
		if contains(p.Flags, "provider-side-storage") {
			t.Errorf("H1: %s has provider-side-storage", p.ID)
		}
	}
	// M2: trailing comments never set flags.
	inv, _ = scanTree(t, map[string]string{"a.py": "from together import Together\nc = Together()\n" +
		"c.chat.completions.create(model=\"x\", messages=m, zero_data_retention=False)\n" +
		"c.chat.completions.create(model=\"x\", messages=m, extra_body={\"zero_data_retention\": \"false\"})\n" +
		"c.chat.completions.create(model=\"x\", messages=m, store=False)  # zero_data_retention=True in comment\n"})
	for _, p := range inv.Providers {
		if contains(p.Flags, "zdr-requested") {
			t.Error("M2: zero_data_retention in a trailing comment reported as ZDR")
		}
	}
	// M1: a type annotation or tools=None is not tool use.
	_, out := scanTree(t, map[string]string{"llm.py": "from openai import OpenAI\nfrom typing import Optional\nclient = OpenAI()\n\n" +
		"def complete(prompt: str, tools: Optional[list] = None):\n" +
		"    return client.chat.completions.create(model=\"gpt-4o\", tools=None, messages=[{\"role\": \"user\", \"content\": prompt}])\n"})
	if strings.Contains(out, "Yes: the code defines tools") || strings.Contains(out, "tool-definition") || strings.Contains(out, "tool / function calling") {
		t.Error("M1: type annotation or tools=None reported as tools")
	}
	// The real thing still counts.
	_, out = scanTree(t, map[string]string{"agent.py": "from openai import OpenAI\nclient = OpenAI()\n" +
		"client.chat.completions.create(model=\"gpt-4o\", tools=[search_tool], messages=m)\n"})
	if !strings.Contains(out, "Yes: the code defines tools") {
		t.Error("M1: a real tools list is not reported")
	}
}

// TestRegressNoLeaks: env-file values and model-shaped junk never reach any
// output (M3, L1, L2). The one exception since 2026-12-31: a model id under a
// setting named for a model (LLM_MODEL), when the code has it too. It is read
// from the code; one that only the env file has stays out. Secret-looking values are assembled at runtime.
func TestRegressNoLeaks(t *testing.T) {
	key := "sk-" + "proj-" + strings.Repeat("Q7x", 14)
	inv, out := scanTree(t, map[string]string{
		".env.production": "OPENAI_API_KEY=" + key + "\nDB_PASSWORD=claude-s3cr3t-Passw0rd\nLLM_MODEL=gpt-4o-2024-08-06\nFALLBACK_MODEL=gpt-4o-2024-05-13\nPLAIN=claude-3-opus-20240229\n",
		"src/models.py": "import openai\nc = openai.OpenAI()\n" +
			"a = \"huggingface/SECRET-VALUE-C3x9\"\nb = \"openrouter/Passw0rd-xyz-secret\"\nd = \"openai/v1.0\"\n" +
			"e = \"gpt-4o-hunter2-db-password\"\nf = \"claude-internal-ticket-PROJ-1234\"\ng = \"gemini-SECRET-token-xyz9\"\n" +
			"i = \"meta-llama/Llama-3-8b-instruct:SECRETCOLON-9\"\nm = \"claude-3-opus-20240229\"\nn = \"gpt-4o-2024-08-06\"\n",
		"package.json":                 "{\n  \"name\": \"gemini-chatbot\"\n}\n",
		".github/workflows/review.yml": "jobs:\n  r:\n    steps:\n      - id: claude-review\n",
		"docker-compose.yml":           "services:\n  app:\n    image: gemini-fullstack-langgraph\n",
	})
	for _, leak := range []string{key[8:], "s3cr3t", "SECRET", "Passw0rd", "hunter2", "PROJ-1234", "openai/v1.0",
		"claude-3-opus-20240229", "gpt-4o-2024-05-13", "gemini-chatbot", "claude-review", "gemini-fullstack"} {
		if strings.Contains(out, leak) {
			t.Errorf("output contains %q", leak)
		}
	}
	if !contains(modelsOf(inv, "openai"), "gpt-4o-2024-08-06") {
		t.Error("LLM_MODEL in .env.production hides the same model in the code")
	}
	if !strings.Contains(out, "OpenAI-format API key literal") {
		t.Error("key in .env.production not reported by type")
	}
	if confirmed(inv) != "openai" {
		t.Errorf("confirmed = %q", confirmed(inv))
	}
}

// TestRegressLimits: oversized files are skipped and dense files cut short,
// both recorded (L3/L4 in the review).
func TestRegressLimits(t *testing.T) {
	dense := "import openai\n" + strings.Repeat("x = client.chat.completions.create(model=\"gpt-4o\", messages=m, store=False)\n", 600)
	inv, _ := scanTree(t, map[string]string{
		"big.py":   "import groq\n" + strings.Repeat("#", maxFileSize),
		"dense.py": dense,
	})
	if tierOf(inv, "groq") != "" {
		t.Error("file over the size limit was scanned")
	}
	calls := 0
	for _, f := range inv.Findings {
		if f.Kind == "call" {
			calls++
		}
	}
	if calls > maxCallsPerFn {
		t.Errorf("%d call findings, cap is %d", calls, maxCallsPerFn)
	}
	if len(inv.Truncated) != 2 {
		t.Errorf("truncated = %v, want the big and the dense file", inv.Truncated)
	}
}

// TestRegressDiffUnlisted: a new unlisted endpoint is a change too.
func TestRegressDiffUnlisted(t *testing.T) {
	cur, _ := scanTree(t, map[string]string{"app.py": "from openai import OpenAI\nc = OpenAI(base_url=\"https://llm.corp-example.com/v1\")\n"})
	ch := Diff(&Inventory{Schema: Schema}, cur)
	if len(ch) != 1 || ch[0].Op != "added" || ch[0].Provider.ID != "endpoint:llm.corp-example.com" {
		t.Errorf("diff = %+v", ch)
	}
}

func TestEmptyProvidersIsArray(t *testing.T) {
	inv, out := scanTree(t, map[string]string{"main.go": "package main\n"})
	if inv.Providers == nil || !strings.Contains(out, `"providers": []`) {
		t.Error("providers must be [] when nothing is found")
	}
}
