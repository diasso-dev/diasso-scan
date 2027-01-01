package scanner

import "testing"

// Cases from lab/quickstart-corpus (MISSES.md, run of 12-26): code written the
// way each vendor's own docs show it. One test per cause.

type qsCase struct {
	files map[string]string
	want  map[string]string // provider -> tier ("" = no row)
}

func runQS(t *testing.T, cases map[string]qsCase) {
	t.Helper()
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			wantTiers(t, inv, c.want)
		})
	}
}

// G1: a Python import written over several lines (what black / ruff produce
// for any import longer than the line limit) bound no name, so the
// constructor below it was not seen.
func TestQSPythonMultiLineImport(t *testing.T) {
	runQS(t, map[string]qsCase{
		"parenthesised, one name a line": {map[string]string{"app/stt.py": "import os\n\nfrom deepgram import (\n    DeepgramClient,\n    PrerecordedOptions,\n)\n\n" +
			"listener = DeepgramClient(api_key=os.getenv(\"DEEPGRAM_API_KEY\"))\n"},
			map[string]string{"deepgram": TierCalled}},
		"parenthesised, several names a line, comments": {map[string]string{"app/judge.py": "import os\nfrom mistralai.evaluations import (\n    Evaluation, Evaluator,  # the run\n    Mistral, System,\n)\n\n" +
			"llm = Mistral(api_key=os.environ[\"MISTRAL_API_KEY\"])\n"},
			map[string]string{"mistral": TierCalled}},
		"backslash continuation": {map[string]string{"app/chat.py": "from groq import \\\n    Groq, \\\n    AsyncGroq\n\nclient = Groq(api_key=\"fake-key\")\n"},
			map[string]string{"groq": TierCalled}},
		"alias inside the parentheses": {map[string]string{"app/rerank.py": "from cohere import (\n    ClientV2 as Co,\n)\n\nco = Co(api_key=\"fake-key\")\n"},
			map[string]string{"cohere": TierCalled}},
		"haystack integration class": {map[string]string{"app/rag.py": "from haystack.dataclasses import ChatMessage\nfrom haystack_integrations.components.generators.togetherai import (\n    TogetherAIChatGenerator,\n)\n\n" +
			"client = TogetherAIChatGenerator()\nclient.run([ChatMessage.from_user(\"hi\")])\n"},
			map[string]string{"together": TierCalled}},
		// Haystack's Google generator serves both Google APIs; api="vertex" picks Vertex AI.
		"haystack google generator on vertex": {map[string]string{"app/gen.py": "from haystack_integrations.components.generators.google_genai import (\n    GoogleGenAIChatGenerator,\n)\n\n" +
			"gen = GoogleGenAIChatGenerator(\n    api=\"vertex\",\n    vertex_ai_project=\"my-gcp-project\",\n    vertex_ai_location=\"us-central1\",\n)\n"},
			map[string]string{"google-vertex": TierCalled, "google-gemini": ""}},
		"haystack google generator on the gemini api": {map[string]string{"app/gen.py": "from haystack_integrations.components.generators.google_genai import (\n    GoogleGenAIChatGenerator,\n)\n\ngen = GoogleGenAIChatGenerator()\n"},
			map[string]string{"google-gemini": TierCalled, "google-vertex": ""}},
		// The evidence rule holds: names imported over several lines and never
		// used are still an import only.
		"import alone stays a mention": {map[string]string{"app/types.py": "from cohere import (\n    ClientV2,\n    ChatResponse,\n)\n"},
			map[string]string{"cohere": TierMentioned}},
		// A parenthesis that opens a tuple, not an import list, joins nothing.
		"parenthesis outside an import": {map[string]string{"app/a.py": "import os\nx = (\n    1,\n)\nfrom cohere import ClientV2\n"},
			map[string]string{"cohere": TierMentioned}},
	})
}

// qsOne: one file, one vendor that must be called in code.
func qsOne(file, src, vendor string) qsCase {
	return qsCase{map[string]string{file: src}, map[string]string{vendor: TierCalled}}
}

// P / F: packages, modules and framework integration classes that were not in
// the table. Every name here was seen on its registry (PyPI, npm, the Go
// proxy) and on the vendor's or framework's docs page on 12-27.
func TestQSPackages(t *testing.T) {
	runQS(t, map[string]qsCase{
		// Vendor SDKs.
		"ai21 npm":             qsOne("src/a.ts", "import { AI21 } from 'ai21';\nconst client = new AI21({ apiKey: process.env.AI21_API_KEY });\n", "ai21"),
		"daytona npm":          qsOne("src/a.ts", "import { Daytona } from \"@daytona/sdk\";\nconst daytona = new Daytona();\nconst box = await daytona.create();\n", "daytona"),
		"daytona go":           qsOne("cmd/a.go", "package main\n\nimport \"github.com/daytona/clients/sdk-go/pkg/daytona\"\n\nfunc main() {\n\tclient, _ := daytona.NewClient()\n\t_ = client\n}\n", "daytona"),
		"elevenlabs client":    qsOne("src/a.ts", "import { Conversation } from \"@elevenlabs/client\";\nconst talk = await Conversation.startSession({ agentId: \"a1\" });\n", "elevenlabs"),
		"elevenlabs go":        qsOne("cmd/a.go", "package main\n\nimport (\n\t\"os\"\n\n\televenlabsclient \"github.com/elevenlabs/elevenlabs-go/client\"\n)\n\nfunc main() {\n\tc := elevenlabsclient.NewClient(os.Getenv(\"ELEVENLABS_API_KEY\"))\n\t_ = c\n}\n", "elevenlabs"),
		"heygen streaming":     qsOne("src/a.ts", "import StreamingAvatar, { AvatarQuality } from \"@heygen/streaming-avatar\";\nconst avatar = new StreamingAvatar({ token: \"fake-key\" });\n", "heygen"),
		"llamacloud npm":       qsOne("src/a.ts", "import LlamaCloud from \"@llamaindex/llama-cloud\";\nconst client = new LlamaCloud();\n", "llamacloud"),
		"llamacloud go":        qsOne("cmd/a.go", "package main\n\nimport \"github.com/run-llama/llama-parse-go\"\n\nfunc main() {\n\tclient := llamacloud.NewClient()\n\t_ = client\n}\n", "llamacloud"),
		"olostep py":           qsOne("app/a.py", "from olostep import Olostep\n\nclient = Olostep()\n", "olostep"),
		"olostep npm":          qsOne("src/a.ts", "import Olostep from \"olostep\";\nconst client = new Olostep();\n", "olostep"),
		"parallel npm":         qsOne("src/a.ts", "import Parallel from \"parallel-web\";\nconst client = new Parallel();\n", "parallel"),
		"replicate stainless":  qsOne("src/a.ts", "import { Replicate } from 'replicate-stainless';\nconst replicate = new Replicate();\n", "replicate"),
		"unstructured py":      qsOne("app/a.py", "from unstructured_transform_client import TransformClient\n\nclient = TransformClient()\n", "unstructured"),
		"unstructured npm":     qsOne("src/a.ts", "import { TransformClient } from \"unstructured-transform-client\";\nconst client = new TransformClient();\n", "unstructured"),
		"you py":               qsOne("app/a.py", "from youdotcom import You\n\nwith You(api_key_auth=\"fake-key\") as you:\n    you.search.unified(query=\"tides\")\n", "you"),
		"zhipu zai":            qsOne("app/a.py", "from zai import ZaiClient\n\nclient = ZaiClient(api_key=\"fake-key\")\n", "zhipu"),
		"kagi py":              qsOne("app/a.py", "from kagiapi import KagiClient\n\nkagi = KagiClient(\"fake-key\")\n", "kagi"),
		"zep go":               qsOne("cmd/a.go", "package main\n\nimport (\n\tzepclient \"github.com/getzep/zep-go/v4/client\"\n\t\"github.com/getzep/zep-go/v4/option\"\n)\n\nfunc main() {\n\tc := zepclient.NewClient(option.WithAPIKey(\"fake-key\"))\n\t_ = c\n}\n", "zep"),
		"turbopuffer go":       qsOne("cmd/a.go", "package main\n\nimport \"github.com/turbopuffer/turbopuffer-go/v2\"\n\nfunc main() {\n\ttpuf := turbopuffer.NewClient()\n\t_ = tpuf\n}\n", "turbopuffer"),
		"upstash go":           qsOne("cmd/a.go", "package main\n\nimport \"github.com/upstash/vector-go\"\n\nfunc main() {\n\tindex := vector.NewIndex(\"https://x.upstash.io\", \"fake-key\")\n\t_ = index\n}\n", "upstash"),
		"serpapi go":           qsOne("cmd/a.go", "package main\n\nimport \"github.com/serpapi/serpapi-golang\"\n\nfunc main() {\n\tclient := serpapi.NewClient(map[string]string{\"engine\": \"google\"})\n\t_ = client\n}\n", "serpapi"),
		"firecrawl go":         qsOne("cmd/a.go", "package main\n\nimport firecrawl \"github.com/firecrawl/firecrawl/apps/go-sdk\"\n\nfunc main() {\n\tclient, _ := firecrawl.NewClient()\n\t_ = client\n}\n", "firecrawl"),
		"deepgram go":          qsOne("cmd/a.go", "package main\n\nimport client \"github.com/deepgram/deepgram-go-sdk/v3/pkg/client/listen\"\n\nfunc main() {\n\tc := client.NewRESTWithDefaults()\n\t_ = c\n}\n", "deepgram"),
		"sagemaker serve":      qsOne("app/a.py", "from sagemaker.serve import ModelBuilder\n\nbuilder = ModelBuilder(model=\"reviews\", model_path=\"s3://b/m.tar.gz\")\n", "sagemaker"),
		"sagemaker predictor":  qsOne("app/a.py", "from sagemaker.predictor import Predictor\n\npredictor = Predictor(endpoint_name=\"reviews-endpoint\")\n", "sagemaker"),
		"snowflake cortex py":  qsOne("app/a.py", "from snowflake.cortex import complete\n\nprint(complete(\"llama3.1-8b\", \"Why do icicles form?\"))\n", "snowflake-cortex"),
		"oci async client":     qsOne("app/a.py", "import oci\n\nconfig = oci.config.from_file()\nclient = oci.generative_ai_inference.AsyncGenerativeAiInferenceClient(\n    config)\n", "oci-genai"),
		"vertex agentplatform": qsOne("src/a.ts", "import { Client } from \"@google-cloud/agentplatform\";\nconst client = new Client({ project: \"p\", location: \"us-central1\" });\n", "google-vertex"),
		"arize otel go":        qsOne("cmd/a.go", "package main\n\nimport arizeotel \"github.com/Arize-ai/arize-otel-go\"\n\nfunc main() {\n\ttp, _ := arizeotel.Register(arizeotel.WithProjectName(\"p\"))\n\t_ = tp\n}\n", "arize-phoenix"),
		"braintrust otel":      qsOne("src/a.ts", "import { braintrustOtlpConfig } from \"@braintrust/otel\";\nconst cfg = braintrustOtlpConfig({ parent: \"project_name:p\" });\n", "braintrust"),
		"datadog llmobs go":    qsOne("cmd/a.go", "package main\n\nimport (\n\t\"context\"\n\n\t\"github.com/DataDog/dd-trace-go/v2/llmobs\"\n)\n\nfunc main() {\n\tspan, _ := llmobs.StartLLMSpan(context.Background(), \"answer\")\n\tdefer span.Finish()\n}\n", "datadog-llmobs"),
		"opik openai npm":      qsOne("src/a.ts", "import OpenAI from \"openai\";\nimport { trackOpenAI } from \"opik-openai\";\nconst client = trackOpenAI(new OpenAI());\n", "opik"),
		// Framework integration packages.
		"langchain openrouter py":   qsOne("app/a.py", "from langchain_openrouter import ChatOpenRouter\n\nllm = ChatOpenRouter(model=\"anthropic/claude-sonnet-4.5\")\n", "openrouter"),
		"langchain openrouter js":   qsOne("src/a.ts", "import { ChatOpenRouter } from \"@langchain/openrouter\";\nconst llm = new ChatOpenRouter({ model: \"anthropic/claude-sonnet-4.5\" });\n", "openrouter"),
		"langchain together js":     qsOne("src/a.ts", "import { ChatTogetherAI } from \"@langchain/together-ai\";\nconst llm = new ChatTogetherAI({ model: \"meta-llama/Llama-3.3-70B-Instruct-Turbo\" });\n", "together"),
		"langchain qdrant js":       qsOne("src/a.ts", "import { QdrantVectorStore } from \"@langchain/qdrant\";\nconst store = await QdrantVectorStore.fromExistingCollection(emb, { url: process.env.QDRANT_URL });\n", "qdrant"),
		"langchain google js":       qsOne("src/a.ts", "import { ChatGoogle } from \"@langchain/google\";\nconst llm = new ChatGoogle({ apiKey: \"fake-key\", model: \"gemini-2.5-flash\" });\n", "google-gemini"),
		"langchain nebius":          qsOne("app/a.py", "from langchain_nebius import ChatNebius\n\nllm = ChatNebius(model=\"Qwen/Qwen3-14B\")\n", "nebius"),
		"langchain linkup":          qsOne("app/a.py", "from langchain_linkup import LinkupSearchRetriever\n\nr = LinkupSearchRetriever(depth=\"standard\")\n", "linkup"),
		"langchain firecrawl":       qsOne("app/a.py", "from langchain_firecrawl import FirecrawlLoader\n\nloader = FirecrawlLoader(url=\"https://example.com\", mode=\"scrape\")\n", "firecrawl"),
		"langchain olostep":         qsOne("app/a.py", "from langchain_olostep import scrape_website\n\npage = scrape_website.invoke({\"url\": \"https://example.com\"})\n", "olostep"),
		"langchain parallel":        qsOne("app/a.py", "from langchain_parallel import ParallelSearchTool\n\ntool = ParallelSearchTool()\n", "parallel"),
		"langchain unstructured":    qsOne("app/a.py", "from langchain_unstructured import UnstructuredLoader\n\nloader = UnstructuredLoader(\n    file_path=\"lease.pdf\",\n    partition_via_api=True,\n)\n", "unstructured"),
		"llamaindex tavily":         qsOne("app/a.py", "from llama_index.tools.tavily_research.base import TavilyToolSpec\n\ntools = TavilyToolSpec(api_key=\"fake-key\")\n", "tavily"),
		"llamaindex exa":            qsOne("app/a.py", "from llama_index.tools.exa import ExaToolSpec\n\ntools = ExaToolSpec(api_key=\"fake-key\")\n", "exa"),
		"llamaindex brave":          qsOne("app/a.py", "from llama_index.tools.brave_search import BraveSearchToolSpec\n\ntools = BraveSearchToolSpec(api_key=\"fake-key\")\n", "brave"),
		"llamaindex cohere rerank":  qsOne("app/a.py", "from llama_index.postprocessor.cohere_rerank import CohereRerank\n\nrerank = CohereRerank(api_key=\"fake-key\", top_n=2)\n", "cohere"),
		"llamaindex nebius":         qsOne("app/a.py", "from llama_index.llms.nebius import NebiusLLM\n\nllm = NebiusLLM(api_key=\"fake-key\", model=\"meta-llama/Llama-3.3-70B-Instruct\")\n", "nebius"),
		"llamaindex helicone":       qsOne("app/a.py", "from llama_index.llms.helicone import Helicone\n\nllm = Helicone(model=\"gpt-4o-mini\")\n", "helicone"),
		"llamaindex vercel gateway": qsOne("app/a.py", "from llama_index.llms.vercel_ai_gateway import VercelAIGateway\n\nllm = VercelAIGateway(model=\"anthropic/claude-4-sonnet\")\n", "vercel-ai-gateway"),
		"llamaindex mem0 hosted":    qsOne("app/a.py", "from llama_index.memory.mem0 import Mem0Memory\n\nmemory = Mem0Memory.from_client(context={\"user_id\": \"rider-7\"})\n", "mem0"),
		"llamaindex you":            qsOne("app/a.py", "from llama_index.retrievers.you import YouRetriever\n\nr = YouRetriever(api_key=\"fake-key\")\n", "you"),
		"llamaindex ts openai":      qsOne("src/a.ts", "import { openai } from \"@llamaindex/openai\";\nimport { agent } from \"@llamaindex/workflow\";\nconst a = agent({ llm: openai({ model: \"gpt-4o-mini\" }) });\n", "openai"),
		"llamaindex ts embedding":   qsOne("src/a.ts", "import { OpenAIEmbedding } from \"@llamaindex/openai\";\nconst e = new OpenAIEmbedding({ model: \"text-embedding-3-small\" });\n", "openai"),
		"haystack bedrock":          qsOne("app/a.py", "from haystack_integrations.components.generators.amazon_bedrock import (\n    AmazonBedrockChatGenerator,\n)\n\ngen = AmazonBedrockChatGenerator(model=\"anthropic.claude-3-5-sonnet-20240620-v1:0\")\n", "bedrock"),
		"haystack mistral":          qsOne("app/a.py", "from haystack_integrations.components.generators.mistral import MistralChatGenerator\n\ngen = MistralChatGenerator(model=\"mistral-large-latest\")\n", "mistral"),
		"haystack openai responses": qsOne("app/a.py", "from haystack.components.generators.chat import OpenAIResponsesChatGenerator\n\ngen = OpenAIResponsesChatGenerator()\n", "openai"),
		"haystack azure responses":  qsOne("app/a.py", "from haystack.components.generators.chat import AzureOpenAIResponsesChatGenerator\n\ngen = AzureOpenAIResponsesChatGenerator(azure_endpoint=\"https://x.openai.azure.com\")\n", "azure-openai"),
		"haystack hf api":           qsOne("app/a.py", "from haystack_integrations.components.generators.huggingface_api import (\n    HuggingFaceAPIChatGenerator,\n)\n\ngen = HuggingFaceAPIChatGenerator(\n    api_type=\"serverless_inference_api\",\n    api_params={\"model\": \"google/gemma-3-27b-it\"},\n)\n", "huggingface"),
		"haystack google ai":        qsOne("app/a.py", "from haystack_integrations.components.generators.google_ai import (\n    GoogleAIGeminiChatGenerator,\n)\n\ngen = GoogleAIGeminiChatGenerator()\n", "google-gemini"),
		"haystack vertex gemini":    qsOne("app/a.py", "from haystack_integrations.components.generators.google_vertex import (\n    VertexAIGeminiChatGenerator,\n)\n\ngen = VertexAIGeminiChatGenerator(project_id=\"p\")\n", "google-vertex"),
		"haystack assemblyai":       qsOne("app/a.py", "from assemblyai_haystack.transcriber import AssemblyAITranscriber\n\nt = AssemblyAITranscriber(api_key=\"fake-key\")\n", "assemblyai"),
		"ai sdk exa":                qsOne("src/a.ts", "import { generateText } from \"ai\";\nimport { webSearch } from \"@exalabs/ai-sdk\";\nconst tools = { webSearch: webSearch() };\n", "exa"),
		"ai sdk tavily":             qsOne("src/a.ts", "import { tavilySearch } from \"@tavily/ai-sdk\";\nconst tools = { search: tavilySearch() };\n", "tavily"),
		"ai sdk firecrawl":          qsOne("src/a.ts", "import { FirecrawlTools } from \"firecrawl-aisdk\";\nconst tools = FirecrawlTools();\n", "firecrawl"),
		"ai sdk linkup":             qsOne("src/a.ts", "import { webSearch } from \"linkup-ai-sdk\";\nconst tools = { webSearch: webSearch() };\n", "linkup"),
		"ai sdk sambanova":          qsOne("src/a.ts", "import { sambanova } from 'sambanova-ai-provider';\nconst model = sambanova('Meta-Llama-3.3-70B-Instruct');\n", "sambanova"),
		"ai sdk voyage":             qsOne("src/a.ts", "import { voyage } from 'voyage-ai-provider';\nconst model = voyage.textEmbeddingModel('voyage-3');\n", "voyage"),
		"ai sdk workers ai":         qsOne("src/a.ts", "import { createWorkersAI } from \"workers-ai-provider\";\nconst workersai = createWorkersAI({ accountId: \"a\", apiKey: \"fake-key\" });\n", "cloudflare-ai"),
		"ai sdk mem0":               qsOne("src/a.ts", "import { createMem0 } from \"@mem0/vercel-ai-provider\";\nconst mem0 = createMem0();\n", "mem0"),
		"ai sdk portkey":            qsOne("src/a.ts", "import { createPortkey } from '@portkey-ai/vercel-provider';\nconst portkey = createPortkey({ apiKey: \"fake-key\" });\n", "portkey"),
		"ai sdk ollama v2":          qsOne("src/a.ts", "import { ollama } from \"ollama-ai-provider-v2\";\nconst model = ollama(\"phi3\");\n", "ollama"),
		// Classes of a shared framework module, and SDK calls of a general SDK.
		"langchain js novita":              qsOne("src/a.ts", "import { ChatNovitaAI } from \"@langchain/community/chat_models/novita\";\nconst llm = new ChatNovitaAI({ model: \"deepseek/deepseek-v3\" });\n", "novita"),
		"langchain js serper":              qsOne("src/a.ts", "import { Serper } from \"@langchain/community/tools/serper\";\nconst tool = new Serper();\n", "serper"),
		"langchain js apify":               qsOne("src/a.ts", "import { ApifyDatasetLoader } from \"@langchain/community/document_loaders/web/apify_dataset\";\nconst loader = new ApifyDatasetLoader(\"ds\", { clientOptions: { token: \"fake-key\" } });\n", "apify"),
		"langchain js assemblyai":          qsOne("src/a.ts", "import { AudioTranscriptLoader } from \"@langchain/community/document_loaders/web/assemblyai\";\nconst loader = new AudioTranscriptLoader({ audio: \"https://example.com/a.mp3\" }, { apiKey: \"fake-key\" });\n", "assemblyai"),
		"langchain js tracer":              qsOne("src/a.ts", "import { LangChainTracer } from \"@langchain/core/tracers/tracer_langchain\";\nconst tracer = new LangChainTracer();\n", "langsmith"),
		"langchain assemblyai":             qsOne("app/a.py", "from langchain.document_loaders import AssemblyAIAudioTranscriptLoader\n\nloader = AssemblyAIAudioTranscriptLoader(file_path=\"a.mp3\")\n", "assemblyai"),
		"langchain spider":                 qsOne("app/a.py", "from langchain_community.document_loaders import SpiderLoader\n\nloader = SpiderLoader(url=\"https://example.com\", mode=\"scrape\")\n", "spider"),
		"langchain brave classmethod":      qsOne("app/a.py", "from langchain_community.tools.brave_search.tool import BraveSearch\n\ntool = BraveSearch.from_search_kwargs({\"max_results\": 3})\n", "brave"),
		"langchain opensearch classmethod": qsOne("app/a.py", "from langchain_community.vectorstores import OpenSearchVectorSearch\n\nstore = OpenSearchVectorSearch.from_documents(docs, emb, opensearch_url=\"https://x.aoss.amazonaws.com\")\n", "opensearch"),
		"llamaindex firecrawl reader":      qsOne("app/a.py", "from llama_index.readers.web import FireCrawlWebReader\n\nreader = FireCrawlWebReader(api_key=\"fake-key\", mode=\"scrape\")\n", "firecrawl"),
		"llamaindex spider reader":         qsOne("app/a.py", "from llama_index.readers.web import SpiderWebReader\n\nreader = SpiderWebReader(api_key=\"fake-key\", mode=\"scrape\")\n", "spider"),
		"cloudflare sdk py":                qsOne("app/a.py", "import os\nfrom cloudflare import Cloudflare\n\nclient = Cloudflare()\nanswer = client.ai.run(\n    model_name=\"@cf/meta/llama-3.1-8b-instruct\",\n    account_id=os.environ[\"CLOUDFLARE_ACCOUNT_ID\"],\n)\n", "cloudflare-ai"),
		"cloudflare sdk ts":                qsOne("src/a.ts", "import Cloudflare from 'cloudflare';\nconst client = new Cloudflare();\nconst answer = await client.ai.run('@cf/meta/llama-3.1-8b-instruct', { account_id: \"a\" });\n", "cloudflare-ai"),
		"cloudflare sdk go":                qsOne("cmd/a.go", "package main\n\nimport (\n\t\"context\"\n\n\t\"github.com/cloudflare/cloudflare-go/v7\"\n\t\"github.com/cloudflare/cloudflare-go/v7/ai\"\n)\n\nfunc main() {\n\tclient := cloudflare.NewClient()\n\tanswer, _ := client.AI.Run(context.TODO(), \"@cf/meta/llama-3.1-8b-instruct\", ai.AIRunParams{})\n\t_ = answer\n}\n", "cloudflare-ai"),
		"cloudflare ai binding":            qsOne("src/a.ts", "import { createAI } from \"agents/models/ai-sdk\";\nexport default {\n\tasync fetch(request: Request, env: Env) {\n\t\tconst ai = createAI({ binding: env.AI });\n\t\treturn new Response(\"ok\");\n\t},\n};\n", "cloudflare-ai"),
		"datadog llmobs node":              qsOne("src/a.ts", "import tracer from \"dd-trace\";\ntracer.init({ llmobs: { mlApp: \"moon-bot\" } });\n", "datadog-llmobs"),
		"firebase ai logic":                qsOne("src/a.js", "import { getAI, getGenerativeModel, GoogleAIBackend } from \"firebase/ai\";\nconst ai = getAI(app, { backend: new GoogleAIBackend() });\n", "google-gemini"),
		"google pse js":                    qsOne("src/a.js", "const { google } = require(\"googleapis\");\nconst customsearch = google.customsearch(\"v1\");\n", "google-pse"),
		"google pse py":                    qsOne("app/a.py", "from googleapiclient.discovery import build\n\nservice = build(\"customsearch\", \"v1\", developerKey=\"fake-key\")\n", "google-pse"),
		"assemblyai go":                    qsOne("cmd/a.go", "package main\n\nimport (\n\t\"os\"\n\n\t\"github.com/AssemblyAI/assemblyai-go-sdk\"\n)\n\nfunc main() {\n\tc := assemblyai.NewClient(os.Getenv(\"ASSEMBLYAI_API_KEY\"))\n\t_ = c\n}\n", "assemblyai"),
		"ai sdk for python":                qsOne("app/a.py", "import ai\n\nmodel = ai.get_model(\"openai:gpt-4o\")\n", "openai"),
		"cortex sql function":              qsOne("app/a.py", "import snowflake.connector\n\ncur = con.cursor()\ncur.execute(\"SELECT AI_COMPLETE('claude-4-sonnet', 'What is a data warehouse?')\")\n", "snowflake-cortex"),
		"posthog ai wrapper js":            qsOne("src/a.ts", "import { OpenAI } from \"@posthog/ai/openai\";\nimport { PostHog } from \"posthog-node\";\nconst ph = new PostHog(\"phc_x\");\nconst client = new OpenAI({ apiKey: \"fake-key\", posthog: ph });\n", "posthog-ai"),
	})
}

// The shapes next to those rules that must not count.
func TestQSPackagesNotCalled(t *testing.T) {
	runQS(t, map[string]qsCase{
		// The Cloudflare SDK is the whole Cloudflare API: only ai.run counts.
		"cloudflare sdk without ai": {map[string]string{"app/dns.py": "from cloudflare import Cloudflare\n\nclient = Cloudflare()\nzones = client.zones.list()\n", "src/dns.ts": "import Cloudflare from 'cloudflare';\nconst client = new Cloudflare();\nconst zones = await client.zones.list();\n"},
			map[string]string{"cloudflare-ai": ""}},
		// dd-trace is Datadog APM: only the llmobs option counts.
		"dd-trace without llmobs": {map[string]string{"src/t.ts": "import tracer from \"dd-trace\";\ntracer.init({ service: \"api\" });\n"},
			map[string]string{"datadog-llmobs": ""}},
		// Mem0's LlamaIndex memory from a local config runs on your own stores.
		"mem0 llamaindex local config": {map[string]string{"app/m.py": "from llama_index.memory.mem0 import Mem0Memory\n\nmemory = Mem0Memory.from_config(context={\"user_id\": \"u\"}, config={\"vector_store\": {\"provider\": \"qdrant\"}})\n"},
			map[string]string{"mem0": ""}},
		// langchain-unstructured partitions locally unless partition_via_api is set.
		"unstructured loader, local": {map[string]string{"app/u.py": "from langchain_unstructured import UnstructuredLoader\n\nloader = UnstructuredLoader(file_path=\"lease.pdf\")\n"},
			map[string]string{"unstructured": ""}},
		// googleapis is every Google API: another service is not Programmable Search.
		"googleapis drive": {map[string]string{"src/d.js": "const { google } = require(\"googleapis\");\nconst drive = google.drive(\"v3\");\n", "app/d.py": "from googleapiclient.discovery import build\n\nservice = build(\"drive\", \"v3\")\n"},
			map[string]string{"google-pse": ""}},
		// A Snowflake query that calls no Cortex function, and the function named in prose.
		"snowflake plain query": {map[string]string{"app/q.py": "import snowflake.connector\n\ncur.execute(\"SELECT name FROM ai_complete_log\")\nhelp = \"Use AI_COMPLETE( to call a model\"\n"},
			map[string]string{"snowflake-cortex": ""}},
		// An import of an integration package alone is a mention.
		"integration import only": {map[string]string{"app/i.py": "from llama_index.tools.exa import ExaToolSpec\nfrom langchain_nebius import ChatNebius\n", "package.json": "{\"dependencies\": {\"@tavily/ai-sdk\": \"^0.5.0\"}}\n"},
			map[string]string{"exa": TierMentioned, "nebius": TierMentioned, "tavily": TierMentioned}},
	})
}

// A Google client switched to Vertex AI by an argument: the switch counts
// inside that client's call only.
func TestQSVertexSwitchArgument(t *testing.T) {
	runQS(t, map[string]qsCase{
		"langchain js ChatGoogle on gcp": {map[string]string{"src/llm.ts": "import { ChatGoogle } from \"@langchain/google\";\nconst llm = new ChatGoogle({\n  model: \"gemini-2.5-flash\",\n  platformType: \"gcp\",\n});\n"},
			map[string]string{"google-vertex": TierCalled, "google-gemini": ""}},
		"the same words outside a google client": {map[string]string{"src/infra.ts": "export const cluster = { name: \"a\", platformType: \"gcp\" };\n", "app/infra.py": "deploy(api=\"vertex\")\n"},
			map[string]string{"google-vertex": "", "google-gemini": ""}},
	})
}

// H: current documented hosts of vendors already in the table.
func TestQSHosts(t *testing.T) {
	post := func(url string) string {
		return "import requests\n\nr = requests.post(\n    \"" + url + "\",\n    headers={\"Authorization\": \"Bearer fake-key\"},\n    json={\"model\": \"m\", \"messages\": []},\n)\n"
	}
	runQS(t, map[string]qsCase{
		"nebius regional":           qsOne("app/a.py", post("https://api.tokenfactory.eu-south1.nebius.com/v1/chat/completions"), "nebius"),
		"mistral regional":          qsOne("app/a.py", post("https://api.eu.mistral.ai/v1/chat/completions"), "mistral"),
		"model studio workspace":    qsOne("app/a.py", "from openai import OpenAI\n\nclient = OpenAI(api_key=\"fake-key\", base_url=\"https://my-workspace.ap-southeast-1.maas.aliyuncs.com/compatible-mode/v1\")\n", "dashscope"),
		"model studio templated":    qsOne("src/a.ts", "import OpenAI from \"openai\";\nconst client = new OpenAI({ apiKey: \"fake-key\", baseURL: `https://${process.env.WORKSPACE_ID}.ap-southeast-1.maas.aliyuncs.com/compatible-mode/v1` });\n", "dashscope"),
		"hyperbolic .ai":            qsOne("app/a.py", post("https://api.hyperbolic.ai/inference/v1/chat/completions"), "hyperbolic"),
		"assemblyai llm gateway":    qsOne("app/a.py", post("https://llmgw.us.assemblyai.com/v1/chat/completions"), "assemblyai"),
		"assemblyai tts":            qsOne("app/a.py", post("https://tts.eu.assemblyai.com/v1/speech"), "assemblyai"),
		"unstructured transform":    qsOne("app/a.py", post("https://transform.unstructured.io/api/v2/parse"), "unstructured"),
		"you.com bare host":         qsOne("app/a.py", post("https://ydc-index.io/v1/search"), "you"),
		"langfuse gateway":          qsOne("app/a.py", "from openai import OpenAI\n\nclient = OpenAI(api_key=\"fake-key\", base_url=\"https://gateway.us.cloud.langfuse.com/openai/v1\")\n", "langfuse"),
		"datadog llm obs intake":    qsOne("app/a.py", post("https://api.datadoghq.com/api/intake/llm-obs/v1/trace/spans"), "datadog-llmobs"),
		"cortex base url, no slash": qsOne("app/a.py", "from anthropic import Anthropic\n\nclient = Anthropic(api_key=\"fake-key\", base_url=\"https://myorg-myaccount.snowflakecomputing.com/api/v2/cortex\")\n", "snowflake-cortex"),
		"apify hosted mcp":          qsOne("src/a.ts", "const transport = new StreamableHTTPClientTransport(new URL(\"https://mcp.apify.com\"), {\n  requestInit: { headers: { Authorization: `Bearer ${process.env.APIFY_TOKEN}` } },\n});\n", "apify"),
		// Another Datadog API on the same host is not LLM Observability.
		"datadog metrics api": {map[string]string{"app/m.py": post("https://api.datadoghq.com/api/v2/series")},
			map[string]string{"datadog-llmobs": ""}},
	})
}

// Joining a multi-line import is for binding names only: every finding keeps
// the line its text is on (mails cite file:line). onyx, tracing/provider_config.py.
func TestQSMultiLineImportKeepsLines(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"app/tracing.py": "from app.configs import (\n    BRAINTRUST_API_KEY,\n    LANGFUSE_HOST,\n    LANGFUSE_SECRET_KEY,\n)\n\n" +
		"from deepgram import (\n    DeepgramClient,\n)\n\nlistener = DeepgramClient(api_key=\"fake-key\")\n"})
	want := map[string]int{"env BRAINTRUST_API_KEY": 2, "env LANGFUSE_SECRET_KEY": 4, "import deepgram": 7, "vendor-call DeepgramClient()": 11}
	for _, f := range inv.Findings {
		if l, ok := want[f.Kind+" "+f.Match]; ok {
			if f.Line != l {
				t.Errorf("%s %s: line %d, want %d", f.Kind, f.Match, f.Line, l)
			}
			delete(want, f.Kind+" "+f.Match)
		}
	}
	for k := range want {
		t.Errorf("no finding %q in %+v", k, inv.Findings)
	}
}

// A class that extends an SDK data, event or callback type is not a call and
// not a client construction (khoj ThoughtDeltaEvent, QwenPaw _Collector). A
// subclass of a client class still counts (regress14, bench run 7 W2).
func TestQSSubclassOfSDKType(t *testing.T) {
	runQS(t, map[string]qsCase{
		"event type, multi-line import": {map[string]string{"app/utils.py": "from openai.lib.streaming.chat import (\n    ChatCompletionStream,\n    ContentDeltaEvent,\n)\n\n\n" +
			"class ThoughtDeltaEvent(ContentDeltaEvent):\n    type = \"thought.delta\"\n"},
			map[string]string{"openai": TierMentioned}},
		"callback type": {map[string]string{"app/tts.py": "from dashscope.audio.tts_v2 import (\n    AudioFormat,\n    ResultCallback,\n)\n\n\n" +
			"class _Collector(ResultCallback):\n    def on_data(self, data: bytes) -> None:\n        pass\n"},
			map[string]string{"dashscope": TierMentioned}},
		"event handler, one-line import": {map[string]string{"app/h.py": "from openai import AssistantEventHandler\n\n\nclass Handler(AssistantEventHandler):\n    pass\n"},
			map[string]string{"openai": TierMentioned}},
		"client class still counts": {map[string]string{"app/llm.py": "from cohere import (\n    ClientV2,\n)\n\n\nclass RetryingCohere(ClientV2):\n    pass\n"},
			map[string]string{"cohere": TierCalled}},
	})
}
