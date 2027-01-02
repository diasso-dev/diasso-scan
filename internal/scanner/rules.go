package scanner

import (
	"regexp"
	"regexp/syntax"
	"strings"
)

// provider is one AI vendor (or a local framework) and the code signals that
// point at it. Every signal is a literal name: an import, a package, an env var
// name, a host pattern or a vendor-specific constructor.
type provider struct {
	ID, Name, Kind string   // Kind: llm | web | vector-db | observability | framework | self-hosted
	Py             []string // python module prefixes (pip names are derived from these)
	Pip            []string // extra pip distribution names
	NPM            []string // exact npm package names
	Go             []string // go import path prefixes
	Env            []string // env var names
	Hosts          []string // anchored host regexes; group 1 (optional) is a region
	Web            []string // consumer / web-app hosts: count only where used as a request URL, never as a mention
	Calls          []string // vendor-specific constructors/calls
	Note           string
	Local          bool // runs inside your own infrastructure (a database extension): never a subprocessor
}

// RulesVersion is the version of the detection rules, written into every
// inventory. Bump it in any release that changes what a rule detects or how
// a finding is credited: --diff uses it to tell a rule change from a code
// change. 1 = v0.2.0, 2 = v0.2.1, 3 = v0.3.0, 4 = v0.3.1,
// 5 = v0.3.2,
// 6 = v0.3.3, 7 = v0.3.4, 8 = v0.4.1, 9 = v0.4.2, 10 = v0.5.1, 11 = v0.5.2,
// 12 = v0.5.3, 13 = v0.5.4, 14 = v0.5.7, 15 = v0.5.8, 16 = v0.5.10, 17 = v0.5.11,
// 18 = v0.5.12, 19 = v0.5.13, 20 = v0.5.14, 21 = v0.5.15, 22 = v0.5.16,
// 23 = v0.5.17, 24 = v0.5.18, 25 = v0.5.19, 26 = v0.5.20, 27 = v0.5.21,
// 28 = v0.5.22,
// 29 = v0.5.23,
// 30 = v0.5.24,
// 31 = v0.5.25,
// 32 = v0.5.26,
// 33 = v0.5.27,
// 34 = v0.5.28,
// 35 = v0.5.29,
// 36 = v0.5.30,
// 37 = v0.5.31,
// 38 = v0.5.32,
// 39 = v0.5.33,
// 40 = v0.5.35,
// 41 = v0.5.36,
// 42 = v0.5.37,
// 43 = v0.5.38,
// 44 = v0.5.39,
// 45 = v0.5.40,
// 46 = v0.5.41,
// 47 = v0.5.42,
// 48 = v0.5.43,
// 49 = v0.5.44,
// 50 = v0.5.45,
// 51 = v0.5.46,
// 52 = v0.5.47,
// 53 = v0.5.49,
// 54 = v0.5.50
// (inventories before v0.2.0 carry no version).
const RulesVersion = 54

// ponytail: a static table, not a plugin system. Adding a vendor = one entry
// here (+ a model family below if it has proprietary model ids).
var providers = []provider{
	{ID: "openai", Name: "OpenAI", Kind: "llm",
		Py:    []string{"openai", "langchain_openai", "llama_index.llms.openai", "llama_index.embeddings.openai", "livekit.plugins.openai"},
		NPM:   []string{"openai", "@langchain/openai", "@ai-sdk/openai", "@tanstack/ai-openai"},
		Go:    []string{"github.com/openai/openai-go", "github.com/sashabaranov/go-openai", "github.com/tmc/langchaingo/llms/openai", "charm.land/fantasy/providers/openai"},
		Env:   []string{"OPENAI_API_KEY", "OPENAI_ORG_ID", "OPENAI_ORGANIZATION", "OPENAI_PROJECT_ID"},
		Hosts: []string{`(?:(eu|us)\.)?api\.openai\.com`}, Web: []string{`chat\.openai\.com`, `(?:gov\.)?chatgpt\.com`}, // constructors: carrierCtorRe (they may point elsewhere)
		Calls: []string{skConnector("OpenAI")}}, // an endpoint argument moves it (skEndpointRe)
	{ID: "azure-openai", Name: "Azure OpenAI / Azure AI Foundry", Kind: "llm",
		Py:    []string{"azure.ai.inference", "azure.ai.openai", "azure.ai.projects", "azure.ai.agents", "llama_index.llms.azure_openai", "llama_index.embeddings.azure_openai", "llama_index.llms.azure_inference", "llama_index.embeddings.azure_inference", "langchain_azure_ai", "mistralai_azure", "mistralai.azure"},
		NPM:   []string{"@azure/openai", "@ai-sdk/azure", "@azure-rest/ai-inference", "@azure/ai-projects", "@azure/ai-agents", "@mistralai/mistralai-azure"},
		Go:    []string{"github.com/Azure/azure-sdk-for-go/sdk/ai/azopenai", "github.com/openai/openai-go/azure", "charm.land/fantasy/providers/azure"},
		Env:   []string{"AZURE_OPENAI_API_KEY", "AZURE_OPENAI_ENDPOINT", "AZURE_OPENAI_DEPLOYMENT", "AZURE_OPENAI_DEPLOYMENT_NAME"},
		Hosts: []string{`[a-z0-9-]+\.openai\.azure\.com`, `[a-z0-9-]+\.services\.ai\.azure\.com`, `[a-z0-9-]+\.cognitiveservices\.azure\.com`},
		Calls: []string{`\b(?:Async)?AzureOpenAI\(`, `\bAzureChatOpenAI\(`, `\b(?:openai\.)?DefaultAzureConfig\(`, `\bAzureOpenAIEmbeddings\(`, `\bAzureOpenAIChatCompletionClient\(`, `\bAzure(?:Chat|Text)(?:Completion|Embedding)\(`, `\bnew AzureOpenAIClient\(`, `\bcreateAzure\(`, `\bAzureAI(?:Embeddings|ChatCompletions)Model\(`, skConnector("AzureOpenAI")}},
	{ID: "azure-translator", Name: "Azure Translator", Kind: "llm",
		Py:    []string{"azure.ai.translation.text"},
		NPM:   []string{"@azure-rest/ai-translation-text"},
		Hosts: []string{`api\.cognitive\.microsofttranslator\.com`}},
	{ID: "anthropic", Name: "Anthropic", Kind: "llm",
		Py: []string{"anthropic", "langchain_anthropic", "llama_index.llms.anthropic", "claude_agent_sdk"},
		// claude_agent_sdk / @anthropic-ai/claude-agent-sdk: the Claude Agent SDK runs
		// Claude Code, which sends to Anthropic unless the environment routes it
		// to a cloud (CLAUDE_CODE_USE_BEDROCK / _VERTEX / _FOUNDRY).
		NPM:   []string{"@anthropic-ai/sdk", "@langchain/anthropic", "@ai-sdk/anthropic", "@anthropic-ai/claude-agent-sdk", "@tanstack/ai-anthropic"},
		Go:    []string{"github.com/anthropics/anthropic-sdk-go", "github.com/liushuangls/go-anthropic", "github.com/tmc/langchaingo/llms/anthropic", "charm.land/fantasy/providers/anthropic"},
		Env:   []string{"ANTHROPIC_API_KEY"},
		Hosts: []string{`api\.anthropic\.com`, `aws-external-anthropic\.(?:([a-z]{2}(?:-[a-z]+)+-\d)|x0tmpl)\.api\.aws`}, Web: []string{`claude\.ai`}},
	{ID: "google-gemini", Name: "Google Gemini API", Kind: "llm",
		Py:    []string{"google.genai", "google.generativeai", "langchain_google_genai", "llama_index.llms.gemini", "llama_index.llms.google_genai"},
		NPM:   []string{"@google/genai", "@google/generative-ai", "@langchain/google-genai", "@ai-sdk/google", "@langchain/google"},
		Go:    []string{"google.golang.org/genai", "github.com/google/generative-ai-go", "charm.land/fantasy/providers/google"},
		Env:   []string{"GEMINI_API_KEY", "GOOGLE_GENERATIVE_AI_API_KEY"},
		Hosts: []string{`generativelanguage\.googleapis\.com`},
		Calls: []string{`\bChatGoogleGenerativeAI\(`, `\bGemini\.new\(`, skConnector("GoogleAI"), `\bnew GoogleAIBackend\(`}},
	{ID: "google-vertex", Name: "Google Vertex AI", Kind: "llm",
		Py:    []string{"vertexai", "google.cloud.aiplatform", "langchain_google_vertexai", "llama_index.llms.vertex", "mistralai_gcp", "mistralai.gcp"},
		NPM:   []string{"@google-cloud/vertexai", "@google-cloud/aiplatform", "@langchain/google-vertexai", "@ai-sdk/google-vertex", "@google-cloud/agentplatform", "@mistralai/mistralai-gcp"},
		Go:    []string{"cloud.google.com/go/vertexai", "cloud.google.com/go/aiplatform", "github.com/anthropics/anthropic-sdk-go/vertex"},
		Env:   []string{"GOOGLE_VERTEX_PROJECT", "GOOGLE_GENAI_USE_VERTEXAI"},
		Hosts: []string{`(?:([a-z]+-[a-z]+\d+)-)?aiplatform\.googleapis\.com`, `aiplatform\.(?:x0tmpl|([a-z]+))\.rep\.googleapis\.com`}, // the second: multi-region endpoints (us, eu)
		Calls: []string{`\bvertexai\s*=\s*True\b`, `\bvertexai\s*:\s*true\b`, `\bChatVertexAI\(`, `\b(?:Async)?AnthropicVertex\(`, `\bAnthropic::VertexClient\.new\b`, `\bcreateVertex\(`, `\bVertexAIConfig\(`, skConnector("VertexAI")}},
	{ID: "bedrock", Name: "Amazon Bedrock", Kind: "llm",
		Py:  []string{"langchain_aws", "llama_index.llms.bedrock", "llama_index.llms.bedrock_converse", "agno.models.aws", "strands.models.bedrock"},
		NPM: []string{"@aws-sdk/client-bedrock-runtime", "@aws-sdk/client-bedrock-agent-runtime", "@ai-sdk/amazon-bedrock"},
		Go:  []string{"github.com/aws/aws-sdk-go-v2/service/bedrockruntime", "github.com/aws/aws-sdk-go-v2/service/bedrockagentruntime", "github.com/aws/aws-sdk-go/service/bedrockruntime", "github.com/anthropics/anthropic-sdk-go/bedrock", "github.com/openai/openai-go/bedrock", "charm.land/fantasy/providers/bedrock"},
		Env: []string{"AWS_BEARER_TOKEN_BEDROCK"},
		// x0tmpl: a templated region (`bedrock-runtime.${region}.amazonaws.com`).
		Hosts: []string{`bedrock(?:-agent)?-runtime(?:-fips)?\.(?:([a-z]{2}(?:-[a-z]+)+-\d)|x0tmpl)\.amazonaws\.com`, `bedrock-mantle\.(?:([a-z]{2}(?:-[a-z]+)+-\d)|x0tmpl)\.api\.aws`},
		Calls: []string{`\bclient\(\s*(?:service_name\s*=\s*)?["']bedrock(?:-runtime|-agent-runtime)?["']`, `\bChatBedrock(?:Converse)?\(`, `\bBedrockEmbeddings\(`, `\b(?:Async)?AnthropicBedrock(?:Mantle)?\(`, `\b(?:Async)?BedrockOpenAI\(`, `\bBedrockModel\(`, `\bAwsBedrock\(`, `\bAmazonBedrockModel\(`, `\bAnthropic::Bedrock(?:Mantle)?Client\.new\b`, `\bcreateAmazonBedrock\(`, `\bBedrockRuntimeClient(?:\(|\s*\{|\.fromEnvironment\b)`, `\bBedrock(?:Agent)?Runtime(?:Async)?Client\.(?:builder|create)\(`, `\bAws::Bedrock(?:Agent)?Runtime::Client\.new\b`, `\baws_sdk_bedrock(?:agent)?runtime::Client::(?:new|from_conf)\(`}},
	{ID: "sagemaker", Name: "Amazon SageMaker AI endpoints", Kind: "llm", Py: []string{"sagemaker.serve", "sagemaker.predictor"},
		NPM:   []string{"@aws-sdk/client-sagemaker-runtime"},
		Go:    []string{"github.com/aws/aws-sdk-go-v2/service/sagemakerruntime", "github.com/aws/aws-sdk-go/service/sagemakerruntime"},
		Hosts: []string{`runtime\.sagemaker`, `runtime\.sagemaker\.(?:([a-z]{2}(?:-[a-z]+)+-\d)|x0tmpl)\.amazonaws\.com`},
		Calls: []string{`\bclient\(\s*(?:service_name\s*=\s*)?["']sagemaker-runtime["']`, `\bSagemakerEndpoint(?:Embeddings)?\(`, `\bSageMakerRuntime(?:Async)?Client(?:\(|\.(?:builder|create)\()`, `\bAws::SageMakerRuntime::Client\.new\b`},
		Note:  "Runs a model you deployed to a SageMaker endpoint in your AWS account; AWS processes the requests."},
	{ID: "oci-genai", Name: "OCI Generative AI (Oracle Cloud)", Kind: "llm",
		Py: []string{"oci.generative_ai_inference", "langchain_oci"}, NPM: []string{"oci-generativeaiinference"},
		Go:    []string{"github.com/oracle/oci-go-sdk/v65/generativeaiinference"},
		Hosts: []string{`inference\.generativeai\.([a-z]{2}-[a-z]+-\d)\.oci\.oraclecloud\.com`},
		Calls: []string{`\bChatOCIGenAI\(`, `\bOCIGenAI(?:Embeddings)?\(`, `\b(?:Async)?GenerativeAiInferenceClient(?:\(|\.builder\()`}},
	{ID: "transcribe", Name: "Amazon Transcribe", Kind: "llm", NPM: []string{"@aws-sdk/client-transcribe", "@aws-sdk/client-transcribe-streaming"}, Calls: []string{`\bclient\(\s*(?:service_name\s*=\s*)?["']transcribe["']`}},
	{ID: "cohere", Name: "Cohere", Kind: "llm",
		Py: []string{"cohere", "langchain_cohere", "llama_index.postprocessor.cohere_rerank"}, NPM: []string{"cohere-ai", "@langchain/cohere", "@ai-sdk/cohere"},
		Go: []string{"github.com/cohere-ai/cohere-go"}, Env: []string{"COHERE_API_KEY", "CO_API_KEY"},
		Hosts: []string{`api\.cohere\.(?:ai|com)`}, Calls: []string{`\bChatCohere\(`, `\bCohereEmbeddings\(`, `\bCohere::Client\.new\b`}},
	{ID: "mistral", Name: "Mistral AI", Kind: "llm",
		Py: []string{"mistralai", "langchain_mistralai"}, NPM: []string{"@mistralai/mistralai", "@langchain/mistralai", "@ai-sdk/mistral"},
		Go:  []string{"github.com/tmc/langchaingo/llms/mistral"},
		Env: []string{"MISTRAL_API_KEY"}, Hosts: []string{`(?:api(?:\.(eu|us))?|codestral)\.mistral\.ai`}, Calls: []string{`\bChatMistralAI\(`, `\bMistral\.new\(`, skConnector("Mistral")}},
	{ID: "supermemory", Name: "Supermemory", Kind: "llm", Py: []string{"supermemory"}, NPM: []string{"supermemory"}, Env: []string{"SUPERMEMORY_API_KEY"}, Hosts: []string{`api\.supermemory\.ai`}, Note: "Can be self-hosted: a subprocessor only if you use Supermemory's hosted API."},
	{ID: "wavespeed", Name: "WaveSpeedAI", Kind: "llm", Py: []string{"wavespeed"}, NPM: []string{"wavespeed"}, Env: []string{"WAVESPEED_API_KEY"}, Hosts: []string{`api\.wavespeed\.ai`}},
	{ID: "groq", Name: "Groq", Kind: "llm",
		Py: []string{"groq", "langchain_groq"}, NPM: []string{"groq-sdk", "@langchain/groq", "@ai-sdk/groq", "@tanstack/ai-groq"},
		Env: []string{"GROQ_API_KEY"}, Hosts: []string{`api\.groq\.com`}, Calls: []string{`\bChatGroq\(`, `\bGroq::Client\.new\b`}},
	{ID: "databricks", Name: "Databricks model serving", Kind: "llm", Py: []string{"databricks_openai"}, Calls: []string{`\bDatabricksOpenAI\(`}},
	{ID: "together", Name: "Together AI", Kind: "llm",
		Py: []string{"together", "langchain_together"}, NPM: []string{"together-ai", "@ai-sdk/togetherai", "@langchain/together-ai"},
		Env: []string{"TOGETHER_API_KEY", "TOGETHER_AI_API_KEY"}, Hosts: []string{`api\.together\.(?:xyz|ai)`}, Calls: []string{`\bChatTogether\(`}},
	{ID: "fireworks", Name: "Fireworks AI", Kind: "llm",
		Py: []string{"fireworks", "langchain_fireworks"}, Pip: []string{"fireworks-ai"}, NPM: []string{"@ai-sdk/fireworks"},
		Env: []string{"FIREWORKS_API_KEY"}, Hosts: []string{`api\.fireworks\.ai`}, Calls: []string{`\bChatFireworks\(`}},
	{ID: "vercel-ai-gateway", Name: "Vercel AI Gateway", Kind: "llm", Py: []string{"llama_index.llms.vercel_ai_gateway", "pydantic_ai.providers.vercel"},
		// gateway( / createGateway( count only when imported from "ai" or
		// @ai-sdk/gateway in the same file (sdkNames): "gateway" is a common name.
		NPM: []string{"@ai-sdk/gateway"}, Go: []string{"charm.land/fantasy/providers/vercel"}, Env: []string{"AI_GATEWAY_API_KEY"}, Hosts: []string{`ai-gateway\.vercel\.sh`},
		Note: "Gateway: forwards prompts to the upstream model vendor it routes to."},
	{ID: "openrouter", Name: "OpenRouter", Kind: "llm", Py: []string{"langchain_openrouter", "openrouter"},
		NPM: []string{"@openrouter/ai-sdk-provider", "@langchain/openrouter", "@openrouter/sdk"}, Go: []string{"charm.land/fantasy/providers/openrouter", "github.com/OpenRouterTeam/go-sdk"}, Env: []string{"OPENROUTER_API_KEY"}, Hosts: []string{`openrouter\.ai`},
		Note: "Gateway: forwards prompts to the upstream model vendor it routes to."},
	{ID: "vapi", Name: "Vapi", Kind: "llm", NPM: []string{"@vapi-ai/server-sdk"}, Env: []string{"VAPI_API_KEY"}, Hosts: []string{`api\.vapi\.ai`}},
	{ID: "ultravox", Name: "Ultravox", Kind: "llm", Py: []string{"ultravox_client"}, Pip: []string{"ultravox-client"}, NPM: []string{"ultravox-client"}, Env: []string{"ULTRAVOX_API_KEY"}, Hosts: []string{`api\.ultravox\.ai`}},
	{ID: "portkey", Name: "Portkey", Kind: "llm", Py: []string{"portkey_ai"}, Pip: []string{"portkey-ai"}, NPM: []string{"portkey-ai", "@portkey-ai/vercel-provider"},
		Env: []string{"PORTKEY_API_KEY"}, Hosts: []string{`api\.portkey\.ai`}, Calls: []string{`\b(?:Async)?Portkey\(`},
		Note: "Gateway: forwards prompts to the upstream model vendor it routes to."},
	{ID: "replicate", Name: "Replicate", Kind: "llm",
		Py: []string{"replicate"}, NPM: []string{"replicate", "@ai-sdk/replicate", "replicate-stainless"}, Go: []string{"github.com/replicate/replicate-go"},
		Env: []string{"REPLICATE_API_TOKEN"}, Hosts: []string{`api\.replicate\.com`}, Calls: []string{`\bReplicate::Client\.new\b`}},
	{ID: "huggingface", Name: "Hugging Face Inference", Kind: "llm",
		NPM: []string{"@huggingface/inference", "@ai-sdk/huggingface"}, Go: []string{"github.com/hupe1980/go-huggingface"}, Env: []string{"HUGGINGFACEHUB_API_TOKEN"},
		Hosts: []string{`api-inference\.huggingface\.co`, `router\.huggingface\.co`, `[a-z0-9.-]+\.endpoints\.huggingface\.cloud`, `[a-z0-9-]+\.hf\.space`},
		Calls: []string{`\b(?:Async)?InferenceClient\(`, `\bHuggingFaceEndpoint\(`, `\bHuggingFaceInferenceAPIEmbeddings\(`, `\bChatHuggingFace\(`}},
	{ID: "deepseek", Name: "DeepSeek", Kind: "llm",
		Py: []string{"langchain_deepseek"}, NPM: []string{"@ai-sdk/deepseek"}, Env: []string{"DEEPSEEK_API_KEY"}, Hosts: []string{`api\.deepseek\.com`}, Web: []string{`chat\.deepseek\.com`},
		Calls: []string{`\bChatDeepSeek\(`}},
	{ID: "xai", Name: "xAI", Kind: "llm",
		Py: []string{"xai_sdk", "langchain_xai"}, NPM: []string{"@ai-sdk/xai", "@grok/sdk", "@xai-official/sdk"}, Env: []string{"XAI_API_KEY"}, Hosts: []string{`api\.x\.ai`, `api\.grok\.com`},
		Calls: []string{`\bChatXAI\(`}},
	{ID: "perplexity", Name: "Perplexity", Kind: "llm",
		Py: []string{"perplexity", "langchain_perplexity"}, Pip: []string{"perplexityai"},
		NPM: []string{"@perplexity-ai/perplexity_ai", "@ai-sdk/perplexity"},
		Env: []string{"PERPLEXITY_API_KEY", "PPLX_API_KEY"}, Hosts: []string{`api\.perplexity\.ai`},
		Calls: []string{`\bChatPerplexity\(`}},
	{ID: "reducto", Name: "Reducto", Kind: "llm", Py: []string{"reducto"}, Pip: []string{"reductoai"}, NPM: []string{"reductoai"}, Env: []string{"REDUCTO_API_KEY"}, Hosts: []string{`platform\.reducto\.ai`}},
	{ID: "landingai", Name: "LandingAI", Kind: "llm", Py: []string{"landingai_ade"}, Pip: []string{"landingai-ade"}, NPM: []string{"landingai-ade"}, Env: []string{"VISION_AGENT_API_KEY"}, Hosts: []string{`api\.(?:va|ade)\.(?:eu-west-1\.)?landing\.ai`}},
	{ID: "datalab", Name: "Datalab", Kind: "llm", Py: []string{"datalab_sdk"}, Pip: []string{"datalab-python-sdk"}, Env: []string{"DATALAB_API_KEY"}, Web: []string{`www\.datalab\.to`}},
	{ID: "voyage", Name: "Voyage AI", Kind: "llm",
		Py: []string{"voyageai", "langchain_voyageai"}, NPM: []string{"voyageai", "@ai-sdk/voyage", "voyage-ai-provider"}, Env: []string{"VOYAGE_API_KEY"}, Hosts: []string{`api\.voyageai\.com`}},
	// OpenAI-compatible hosts: an OpenAI / Anthropic SDK pointed at one of these
	// sends data to that vendor, not to OpenAI (see carrierCtorRe).
	{ID: "moonshot", Name: "Moonshot AI (Kimi)", Kind: "llm", NPM: []string{"@ai-sdk/moonshotai"}, Env: []string{"KIMI_API_KEY", "MOONSHOT_API_KEY"}, Hosts: []string{`api\.moonshot\.(?:ai|cn)`}, Web: []string{`kimi\.moonshot\.cn`, `(?:(?:www|auth)\.)?kimi\.(?:com|ai)`}},
	{ID: "dashscope", Name: "Alibaba Cloud Model Studio (DashScope / Qwen)", Kind: "llm",
		Py: []string{"dashscope"}, NPM: []string{"@ai-sdk/alibaba"}, Env: []string{"DASHSCOPE_API_KEY"}, Hosts: []string{`(?:[a-z0-9-]+\.)?dashscope(?:-intl|-us)?\.aliyuncs\.com`, `[a-z0-9-]+\.([a-z]+-[a-z]+-\d)\.maas\.aliyuncs\.com`}, Calls: []string{`\bChatTongyi\(`}},
	{ID: "minimax", Name: "MiniMax", Kind: "llm", NPM: []string{"@ai-sdk/minimax"}, Env: []string{"MINIMAX_API_KEY"}, Hosts: []string{`api\.minimaxi?\.(?:io|com|chat|cn)`}},
	{ID: "nebius", Name: "Nebius AI Studio", Kind: "llm", Py: []string{"langchain_nebius", "llama_index.llms.nebius"}, Env: []string{"NEBIUS_API_KEY"}, Hosts: []string{`api\.(?:tokenfactory(?:\.[a-z0-9-]+)?|studio)\.nebius\.(?:com|ai)`}},
	{ID: "siliconflow", Name: "SiliconFlow", Kind: "llm", Env: []string{"SILICONFLOW_API_KEY"}, Hosts: []string{`api\.siliconflow\.(?:cn|com)`}},
	{ID: "zhipu", Name: "Zhipu AI / Z.ai (GLM)", Kind: "llm", Pip: []string{"zai-sdk"}, Py: []string{"zhipuai", "zai"}, NPM: []string{"@ai-sdk/zai"}, Env: []string{"ZHIPU_API_KEY", "ZHIPUAI_API_KEY", "ZAI_API_KEY"}, Hosts: []string{`open\.bigmodel\.cn`, `api\.z\.ai`}, Web: []string{`chatglm\.cn`}},
	{ID: "baichuan", Name: "Baichuan", Kind: "llm", Hosts: []string{`api\.baichuan-ai\.com`}},
	{ID: "cerebras", Name: "Cerebras", Kind: "llm", Py: []string{"cerebras.cloud", "langchain_cerebras"}, NPM: []string{"@ai-sdk/cerebras", "@cerebras/cerebras_cloud_sdk"},
		Env: []string{"CEREBRAS_API_KEY"}, Hosts: []string{`api\.cerebras\.ai`}, Calls: []string{`\bChatCerebras\(`}},
	{ID: "sambanova", Name: "SambaNova Cloud", Kind: "llm", NPM: []string{"sambanova-ai-provider", "sambanova"}, Py: []string{"sambanova", "langchain_sambanova"}, Env: []string{"SAMBANOVA_API_KEY"},
		Hosts: []string{`api\.sambanova\.ai`}, Calls: []string{`\bChatSambaNova\w*\(`}},
	{ID: "deepinfra", Name: "DeepInfra", Kind: "llm", Py: []string{"llama_index.embeddings.deepinfra"}, NPM: []string{"@ai-sdk/deepinfra", "deepinfra"}, Env: []string{"DEEPINFRA_API_KEY", "DEEPINFRA_API_TOKEN"},
		Hosts: []string{`api\.deepinfra\.com`}, Calls: []string{`\bChatDeepInfra\(`}},
	{ID: "novita", Name: "Novita AI", Kind: "llm", Calls: []string{`\bChatNovitaAI\(`}, Env: []string{"NOVITA_API_KEY"}, Hosts: []string{`api\.novita\.ai`}},
	{ID: "hyperbolic", Name: "Hyperbolic", Kind: "llm", Env: []string{"HYPERBOLIC_API_KEY"}, Hosts: []string{`api\.hyperbolic\.(?:xyz|ai)`}},
	{ID: "baseten", Name: "Baseten", Kind: "llm", Env: []string{"BASETEN_API_KEY"}, Hosts: []string{`inference\.baseten\.co`, `(?:model|chain)-[a-z0-9]+\.api\.baseten\.co`}},
	{ID: "upstage", Name: "Upstage", Kind: "llm", Env: []string{"UPSTAGE_API_KEY"}, Hosts: []string{`api\.upstage\.ai`}},
	{ID: "extend", Name: "Extend", Kind: "llm", Py: []string{"extend_ai"}, Pip: []string{"extend-ai"}, NPM: []string{"extend-ai"}, Env: []string{"EXTEND_API_KEY"}, Hosts: []string{`api\.(?:eu1\.)?extend\.ai`, `api\.us2\.extend\.app`}},
	{ID: "aimlapi", Name: "AI/ML API", Kind: "llm", Env: []string{"AIMLAPI_API_KEY"}, Hosts: []string{`api\.aimlapi\.com`}},
	{ID: "atlascloud", Name: "Atlas Cloud", Kind: "llm", Env: []string{"ATLASCLOUD_API_KEY"}, Hosts: []string{`api\.atlascloud\.ai`}},
	{ID: "avian", Name: "Avian", Kind: "llm", Env: []string{"AVIAN_API_KEY"}, Hosts: []string{`api\.avian\.io`}},
	{ID: "forge", Name: "Forge (TensorBlock)", Kind: "llm", Env: []string{"FORGE_API_KEY"}, Hosts: []string{`api\.forge\.tensorblock\.co`}},
	{ID: "gigachat", Name: "GigaChat (Sber)", Kind: "llm", Py: []string{"gigachat", "langchain_gigachat"}, Env: []string{"GIGACHAT_CREDENTIALS"},
		Hosts: []string{`gigachat\.devices\.sberbank\.ru`}, Calls: []string{`\bGigaChat(?:Embeddings)?\(`}},
	{ID: "netmind", Name: "NetMind", Kind: "llm", Py: []string{"langchain_netmind"}, Env: []string{"NETMIND_API_KEY"},
		Hosts: []string{`api\.netmind\.ai`}, Calls: []string{`\bChatNetmind\(`, `\bNetmindEmbeddings\(`}},
	{ID: "nomic", Name: "Nomic", Kind: "llm", Py: []string{"nomic", "langchain_nomic"}, Env: []string{"NOMIC_API_KEY"},
		Hosts: []string{`api-atlas\.nomic\.ai`}, Calls: []string{`\bNomicEmbeddings\(`}},
	{ID: "mixedbread", Name: "Mixedbread", Kind: "llm", Py: []string{"mixedbread", "mixedbread_ai", "llama_index.postprocessor.mixedbreadai_rerank", "llama_index.embeddings.mixedbreadai"},
		NPM: []string{"@mixedbread/sdk", "@mixedbread-ai/sdk", "mixedbread-ai-provider", "@langchain/mixedbread-ai"}, Env: []string{"MXBAI_API_KEY", "MIXEDBREAD_API_KEY"}, Hosts: []string{`api\.mixedbread\.(?:com|ai)`},
		Calls: []string{`\b(?:Async)?Mixedbread\(`, `\b(?:Async)?MixedbreadAI(?:Client|Rerank|Reranker|Embeddings?)?\(`}},
	{ID: "nvidia", Name: "NVIDIA API Catalog (NIM)", Kind: "llm", Py: []string{"langchain_nvidia_ai_endpoints"}, Env: []string{"NVIDIA_API_KEY"},
		Hosts: []string{`(?:integrate|ai)\.api\.nvidia\.com`}, Calls: []string{`\bChatNVIDIA\(`, `\bNVIDIAEmbeddings\(`}},
	{ID: "ai21", Name: "AI21 Labs", Kind: "llm", NPM: []string{"ai21"}, Py: []string{"ai21", "langchain_ai21"}, Env: []string{"AI21_API_KEY"},
		Hosts: []string{`api\.ai21\.com`}, Calls: []string{`\bChatAI21\(`}},
	{ID: "volcengine", Name: "Volcengine Ark (ByteDance)", Kind: "llm", Env: []string{"ARK_API_KEY", "VOLCENGINE_API_KEY"},
		Hosts: []string{`ark\.([a-z]+-[a-z]+\d*)\.volces\.com`, `openspeech\.bytedance\.com`}},
	{ID: "inception", Name: "Inception Labs", Kind: "llm", Env: []string{"INCEPTION_API_KEY"}, Hosts: []string{`api\.inceptionlabs\.ai`}},
	// @typesafe-ai/sdk: TypeSafe's own SDK (bench run 9 X15).
	{ID: "typesafe-ai", Name: "TypeSafe AI", Kind: "llm", NPM: []string{"@ai-sdk/typesafe-ai", "@typesafe-ai/sdk"}, Env: []string{"TYPESAFE_AI_API_KEY"}, Hosts: []string{`api\.typesafe\.ai`},
		Calls: []string{`\bcreateTypeSafeAi\(`}},
	// Speech, document parsing and agent memory services: they receive audio,
	// documents or conversations.
	{ID: "soniox", Name: "Soniox", Kind: "llm", Py: []string{"soniox"}, NPM: []string{"@soniox/node"}, Env: []string{"SONIOX_API_KEY"}, Hosts: []string{`(?:api|stt-rt|tts-rt|interactions-rt)(?:\.(?:eu|jp|in))?\.soniox\.com`}},
	{ID: "assemblyai", Name: "AssemblyAI", Kind: "llm", Calls: []string{`\bAssemblyAIAudioTranscriptLoader\(`, `\bAudioTranscriptLoader\(`,
		`\bassemblyai\.(?:STT|TTS)\(`, `\bAssemblyAI(?:STT|TTS)Service\(`}, Go: []string{"github.com/AssemblyAI/assemblyai-go-sdk"}, Py: []string{"assemblyai", "assemblyai_haystack", "llama_index.readers.assemblyai", "livekit.plugins.assemblyai", "pipecat.services.assemblyai"}, NPM: []string{"assemblyai", "@ai-sdk/assemblyai"}, Env: []string{"ASSEMBLYAI_API_KEY"},
		Hosts: []string{`api\.(?:(eu)\.)?assemblyai\.com`, `(eu)\.assemblyai\.com`, `(?:llmgw|tts)\.(us|eu)\.assemblyai\.com`,
			`(?:streaming|agents|sync|dictation|diarization)\.(?:(us|eu)\.)?assemblyai\.com`}},
	{ID: "deepgram", Name: "Deepgram", Kind: "llm", Go: []string{"github.com/deepgram/deepgram-go-sdk"}, Py: []string{"deepgram"}, Pip: []string{"deepgram-sdk"}, NPM: []string{"@deepgram/sdk", "@ai-sdk/deepgram"},
		Env: []string{"DEEPGRAM_API_KEY"}, Hosts: []string{`api\.(?:(eu)\.)?deepgram\.com`}},
	{ID: "speechmatics", Name: "Speechmatics", Kind: "llm", Py: []string{"speechmatics"}, Pip: []string{"speechmatics-batch", "speechmatics-rt"},
		Env: []string{"SPEECHMATICS_API_KEY"}, Hosts: []string{`asr\.api\.speechmatics\.com`}},
	{ID: "unstructured", Name: "Unstructured (hosted API)", Kind: "llm", Calls: []string{`\bpartition_via_api\s*=\s*True\b`}, Py: []string{"unstructured_client", "unstructured_transform_client"}, NPM: []string{"unstructured-client", "unstructured-transform-client"},
		Env: []string{"UNSTRUCTURED_API_KEY"}, Hosts: []string{`api\.unstructured(?:app)?\.io`, `[a-z0-9-]+\.api\.unstructuredapp\.io`, `(?:api\.)?transform\.unstructured\.io`},
		Note: "Hosted document parsing: receives the files you send. The open-source library runs locally."},
	{ID: "zep", Name: "Zep Cloud (agent memory)", Kind: "llm", Go: []string{"github.com/getzep/zep-go"}, Py: []string{"zep_cloud"}, NPM: []string{"@getzep/zep-cloud"}, Env: []string{"ZEP_API_KEY"},
		Hosts: []string{`api\.getzep\.com`}, Note: "Agent memory: stores conversations and facts extracted from them."},
	{ID: "letta", Name: "Letta", Kind: "llm", Py: []string{"letta_client"}, NPM: []string{"@letta-ai/letta-client", "@letta-ai/letta-agent-sdk"},
		Env: []string{"LETTA_API_KEY"}, Hosts: []string{`api\.letta\.com`}, Note: "Letta can be self-hosted. Only Letta Cloud is a subprocessor."},
	// mem0's local Memory() runs on your own LLM and store; only the hosted MemoryClient sends data to Mem0.
	{ID: "mem0", Name: "Mem0 Platform (agent memory)", Kind: "llm", NPM: []string{"mem0ai", "@mem0/vercel-ai-provider"}, Env: []string{"MEM0_API_KEY"},
		Hosts: []string{`api\.mem0\.ai`}, Calls: []string{`\b(?:Async)?MemoryClient\(`, `\bMem0Memory\.from_client\(`}, Note: "Agent memory: stores conversations and facts extracted from them."},
	{ID: "github-models", Name: "GitHub Models", Kind: "llm", Hosts: []string{`models\.github\.ai`, `models\.inference\.ai\.azure\.com`}},
	{ID: "runpod", Name: "RunPod", Kind: "llm", Env: []string{"RUNPOD_API_KEY"}, Hosts: []string{`api\.runpod\.ai`}},
	// Report-50 hand check: vendors the scanner listed only as "Unlisted AI
	// endpoint <host>" or not at all.
	{ID: "fal", Name: "fal.ai", Kind: "llm", Py: []string{"fal_client"}, NPM: []string{"@fal-ai/client", "@fal-ai/serverless-client", "@ai-sdk/fal"},
		Env: []string{"FAL_KEY", "FAL_API_KEY"}, Hosts: []string{`(?:queue\.|rest\.|ws\.)?fal\.run`, `api\.fal\.ai`}},
	{ID: "bfl", Name: "Black Forest Labs (FLUX API)", Kind: "llm", NPM: []string{"@ai-sdk/black-forest-labs"}, Env: []string{"BFL_API_KEY"}, Hosts: []string{`api\.(?:(eu|us)\d?\.)?bfl\.ai`}},
	{ID: "stability", Name: "Stability AI", Kind: "llm", Py: []string{"stability_sdk"}, Env: []string{"STABILITY_API_KEY"}, Hosts: []string{`api\.stability\.ai`}},
	{ID: "baidu-qianfan", Name: "Baidu Qianfan / ERNIE", Kind: "llm", Env: []string{"QIANFAN_API_KEY"}, Hosts: []string{`qianfan\.baidubce\.com`, `aip\.baidubce\.com`}},
	{ID: "hunyuan", Name: "Tencent Hunyuan", Kind: "llm", Env: []string{"HUNYUAN_API_KEY"}, Hosts: []string{`hunyuan\.tencentcloudapi\.com`, `api\.hunyuan\.cloud\.tencent\.com`}},
	{ID: "iflytek", Name: "iFlytek Spark", Kind: "llm", Hosts: []string{`spark-api(?:-open)?\.xf-yun\.com`}},
	{ID: "taichu", Name: "Zidong Taichu (CASIA model API)", Kind: "llm", Env: []string{"TAICHU_API_KEY"}, Hosts: []string{`ai-maas\.wair\.ac\.cn`}},
	{ID: "modelscope", Name: "ModelScope API-Inference (Alibaba)", Kind: "llm", Env: []string{"MODELSCOPE_API_KEY"}, Hosts: []string{`api-inference\.modelscope\.(?:cn|ai)`}},
	{ID: "meta-llama", Name: "Meta Llama API / Meta AI API", Kind: "llm", NPM: []string{"@ai-sdk/meta"}, Env: []string{"LLAMA_API_KEY"}, Hosts: []string{`api\.llama\.com`, `api\.meta\.ai`}},
	{ID: "xiaomi-mimo", Name: "Xiaomi MiMo", Kind: "llm", Env: []string{"XIAOMI_API_KEY", "MIMO_API_KEY"}, Hosts: []string{`(?:api|token-plan-[a-z]+|batch-api-[a-z0-9]+)\.xiaomimimo\.com`}},
	{ID: "stepfun", Name: "StepFun", Kind: "llm", Env: []string{"STEPFUN_API_KEY"}, Hosts: []string{`api\.stepfun\.(?:ai|com)`}},
	{ID: "yi", Name: "01.AI (Yi)", Kind: "llm", Hosts: []string{`api\.lingyiwanwu\.com`, `api\.01\.ai`}},
	{ID: "ibm-watsonx", Name: "IBM watsonx.ai", Kind: "llm", Py: []string{"ibm_watsonx_ai", "langchain_ibm"}, NPM: []string{"@ibm-cloud/watsonx-ai", "@langchain/ibm"}, Go: []string{"github.com/IBM/watsonx-go"},
		Env: []string{"WATSONX_AI_APIKEY", "WATSONX_APIKEY", "WATSONX_API_KEY"}, Hosts: []string{`([a-z]+-[a-z]+)\.ml\.cloud\.ibm\.com`}, Calls: []string{`\bChatWatsonx\(`, `\bWatsonx(?:LLM|Embeddings)\(`}},
	{ID: "google-code-assist", Name: "Google Gemini Code Assist API", Kind: "llm", Hosts: []string{`cloudcode-pa\.googleapis\.com`}},
	{ID: "github-copilot", Name: "GitHub Copilot API", Kind: "llm", Hosts: []string{`api\.(?:individual\.|business\.|enterprise\.)?githubcopilot\.com`}},                                                                                                                                                         // + api.github.com/copilot_internal (pathVendor)
	{ID: "cloudflare-ai", Name: "Cloudflare Workers AI / AI Gateway", Kind: "llm", NPM: []string{"workers-ai-provider"}, Hosts: []string{`gateway\.ai\.cloudflare\.com`}, Calls: []string{`\benv\.AI\.run\(`, `\bbinding:\s*env\.AI\b`, `\.(?:ai\.run|AI\.Run)\(.*?["']@cf/`, `\bmodel_name\s*=\s*["']@cf/`}},    // + api.cloudflare.com/.../ai/ (pathVendor)
	{ID: "snowflake-cortex", Name: "Snowflake Cortex AI", Kind: "llm", Calls: []string{`(?i)\bSELECT\s+(?:SNOWFLAKE\.CORTEX\.\w+|AI_(?:COMPLETE|CLASSIFY|FILTER|AGG|EMBED|EXTRACT|SENTIMENT|SIMILARITY|SUMMARIZE_AGG|TRANSCRIBE|TRANSLATE|PARSE_DOCUMENT|REDACT))\s*\(\s*\S`}, Py: []string{"snowflake.cortex"}}, // <account>.snowflakecomputing.com/api/v2/cortex (pathVendor)
	{ID: "dify", Name: "Dify Cloud API", Kind: "llm", Py: []string{"dify_client"}, NPM: []string{"dify-client"}, Hosts: []string{`api\.dify\.ai`}},
	{ID: "fastgpt", Name: "FastGPT Cloud", Kind: "llm", Hosts: []string{`api\.fastgpt\.in`}},
	{ID: "linkai", Name: "LinkAI", Kind: "llm", Env: []string{"LINKAI_API_KEY"}, Hosts: []string{`api\.link-ai\.(?:tech|chat)`}},
	{ID: "nous-portal", Name: "Nous Portal (Nous Research inference API)", Kind: "llm", Env: []string{"NOUS_API_KEY"}, Hosts: []string{`inference-api\.nousresearch\.com`}},
	{ID: "v0", Name: "Vercel v0 API", Kind: "llm", Env: []string{"V0_API_KEY"}, Hosts: []string{`api\.v0\.dev`}},
	{ID: "byteplus", Name: "BytePlus ModelArk", Kind: "llm", NPM: []string{"@ai-sdk/bytedance"}, Env: []string{"BYTEPLUS_API_KEY"}, Hosts: []string{`ark\.([a-z]+-[a-z]+\d*)\.bytepluses\.com`}},
	{ID: "opencode-zen", Name: "OpenCode Zen (model gateway)", Kind: "llm"}, // opencode.ai/zen/ (pathVendor)
	// Resellers and gateways: they forward prompts to the vendor behind the model.
	{ID: "ai302", Name: "302.AI (gateway)", Kind: "llm", Hosts: []string{`api\.302\.ai`}},
	{ID: "api2d", Name: "API2D (OpenAI reseller)", Kind: "llm", Hosts: []string{`(?:[a-z0-9-]+\.)?api2d\.(?:net|com)`}},
	{ID: "cometapi", Name: "CometAPI (gateway)", Kind: "llm", Env: []string{"COMETAPI_KEY", "COMETAPI_API_KEY"}, Hosts: []string{`api\.cometapi\.com`}},
	{ID: "ppio", Name: "PPIO (gateway)", Kind: "llm", Env: []string{"PPIO_API_KEY"}, Hosts: []string{`api\.ppinfra\.com`}},
	{ID: "gitee-ai", Name: "Gitee AI", Kind: "llm", Hosts: []string{`ai\.gitee\.com`}},
	{ID: "apipie", Name: "APIpie (gateway)", Kind: "llm", Hosts: []string{`apipie\.ai`}},
	{ID: "tetrate", Name: "Tetrate Agent Router Service (gateway)", Kind: "llm", Env: []string{"TETRATE_API_KEY"}, Hosts: []string{`api\.router\.tetrate\.ai`}},
	{ID: "ppq", Name: "PayPerQ (gateway)", Kind: "llm", Env: []string{"PPQ_API_KEY"}, Hosts: []string{`api\.ppq\.ai`}},
	{ID: "venice", Name: "Venice AI", Kind: "llm", NPM: []string{"venice-ai-sdk-provider"}, Env: []string{"VENICE_API_KEY"}, Hosts: []string{`api\.venice\.ai`}},
	{ID: "edenai", Name: "Eden AI (gateway)", Kind: "llm", Env: []string{"EDENAI_API_KEY"}, Hosts: []string{`api\.(?:(eu)\.)?edenai\.run`}},
	{ID: "requesty", Name: "Requesty (gateway)", Kind: "llm", Env: []string{"REQUESTY_API_KEY"}, Hosts: []string{`router\.(?:(eu)\.)?requesty\.ai`}},
	{ID: "aihubmix", Name: "AiHubMix (gateway)", Kind: "llm", Env: []string{"AIHUBMIX_API_KEY"}, Hosts: []string{`(?:api\.)?aihubmix\.com`}},
	{ID: "x6ai", Name: "x6.ai (gateway)", Kind: "llm", Hosts: []string{`api\.x6\.ai`}},
	{ID: "anspire", Name: "Anspire (search API / LLM gateway)", Kind: "llm", Env: []string{"ANSPIRE_API_KEY"}, Hosts: []string{`(?:plugin|open-gateway)\.anspire\.cn`}},
	// Media, speech and document services.
	{ID: "heygen", Name: "HeyGen", Kind: "llm", NPM: []string{"@ai-sdk/heygen", "@heygen/streaming-avatar", "@heygen/liveavatar-web-sdk"}, Env: []string{"HEYGEN_API_KEY"}, Hosts: []string{`(?:api|api2|upload)\.heygen\.com`}},
	{ID: "fishaudio", Name: "Fish Audio", Kind: "llm", NPM: []string{"@ai-sdk/fish-audio"}, Env: []string{"FISH_AUDIO_API_KEY"}, Hosts: []string{`api\.fish\.audio`}},
	{ID: "simli", Name: "Simli", Kind: "llm", Py: []string{"simli"}, Pip: []string{"simli-ai"}, NPM: []string{"simli-client"}, Env: []string{"SIMLI_API_KEY"}, Hosts: []string{`api\.simli\.ai`}},
	{ID: "higgsfield", Name: "Higgsfield", Kind: "llm", Env: []string{"HIGGSFIELD_API_KEY"}, Hosts: []string{`platform\.higgsfield\.ai`}},
	{ID: "kling", Name: "Kling AI", Kind: "llm", NPM: []string{"@ai-sdk/klingai"}, Env: []string{"KLING_API_KEY"}, Hosts: []string{`api(?:-(singapore|beijing))?\.klingai\.com`}},
	{ID: "twelvelabs", Name: "TwelveLabs", Kind: "llm", Py: []string{"twelvelabs"}, NPM: []string{"twelvelabs-js"}, Env: []string{"TWELVELABS_API_KEY"}, Hosts: []string{`api\.twelvelabs\.io`}},
	{ID: "edge-tts", Name: "Microsoft Edge read-aloud TTS (edge-tts)", Kind: "llm", Py: []string{"edge_tts"}, Pip: []string{"edge-tts"}, NPM: []string{"edge-tts-universal", "node-edge-tts"}, Hosts: []string{`speech\.platform\.bing\.com`},
		Note: "Text-to-speech: the text is sent to Microsoft's Edge read-aloud service."},
	{ID: "mineru", Name: "MinerU cloud (PDF parsing)", Kind: "llm", Env: []string{"MINERU_API_KEY"}, Hosts: []string{`mineru\.net`}},
	{ID: "alibaba-docmind", Name: "Alibaba Cloud Document Mind", Kind: "llm", Hosts: []string{`docmind-api\.([a-z]+-[a-z]+)\.aliyuncs\.com`}},
	{ID: "modelbest", Name: "ModelBest (MiniCPM API)", Kind: "llm", Hosts: []string{`api\.modelbest\.cn`}},
	{ID: "doc2x", Name: "Doc2X (PDF parsing)", Kind: "llm", Env: []string{"DOC2X_API_KEY"}, Hosts: []string{`(?:[a-z0-9-]+\.)?doc2x\.noedgeai\.com`}},
	{ID: "mathpix", Name: "Mathpix (PDF and image OCR)", Kind: "llm", Env: []string{"MATHPIX_APP_KEY", "MATHPIX_APPKEY"}, Hosts: []string{`api\.mathpix\.com`}},
	{ID: "textract", Name: "Amazon Textract", Kind: "llm", NPM: []string{"@aws-sdk/client-textract"}, Calls: []string{`\bclient\(\s*(?:service_name\s*=\s*)?["']textract["']`}},
	{ID: "leonardo", Name: "Leonardo.Ai (image generation)", Kind: "llm", Py: []string{"leonardo_ai_sdk"}, Pip: []string{"leonardo-ai-sdk"}, NPM: []string{"@leonardo-ai/sdk"}, Env: []string{"LEONARDO_API_KEY"}, Hosts: []string{`cloud\.leonardo\.ai`}},
	{ID: "vultr-inference", Name: "Vultr Serverless Inference", Kind: "llm", Env: []string{"VULTR_INFERENCE_API_KEY"}, Hosts: []string{`api\.vultrinference\.com`}},
	{ID: "digitalocean-inference", Name: "DigitalOcean Inference", Kind: "llm", Py: []string{"pydo.inference"}, Hosts: []string{`inference\.do-ai\.run`}}, // plain pydo also manages droplets and SSH keys
	// AI services that are not chat LLMs but receive customer content.
	{ID: "llamacloud", Name: "LlamaCloud (LlamaParse / LlamaExtract / LlamaCloud Index)", Kind: "llm", Go: []string{"github.com/run-llama/llama-parse-go"},
		Py:  []string{"llama_cloud", "llama_cloud_services", "llama_parse", "llama_index.indices.managed.llama_cloud"},
		NPM: []string{"llama-cloud-services", "@llamaindex/cloud", "llama-parse", "@llamaindex/llama-cloud"}, Env: []string{"LLAMA_CLOUD_API_KEY"},
		Hosts: []string{`api\.cloud(?:\.(eu))?\.llamaindex\.ai`}, Calls: []string{`\bLlamaParse\(`, `\bLlamaExtract\(`, `\bLlamaCloudIndex[.(]`, `\bllamacloud\.NewClient\(`},
		Note: "Hosted by LlamaIndex, Inc.: receives the documents you parse, extract or index."},
	{ID: "hume", Name: "Hume AI", Kind: "llm", Py: []string{"hume_audio_decisions", "hume_expression_measurement"}, Pip: []string{"hume-audio-decisions", "hume-expression-measurement"}, NPM: []string{"@humeai/audio-decisions", "@humeai/expression-measurement-node"}, Env: []string{"HUME_API_KEY"}, Hosts: []string{`api(?:\.cloud)?\.hume\.ai`}},
	{ID: "cartesia", Name: "Cartesia", Kind: "llm", Py: []string{"cartesia"}, NPM: []string{"@cartesia/cartesia-js", "@ai-sdk/cartesia"},
		Env: []string{"CARTESIA_API_KEY"}, Hosts: []string{`api\.cartesia\.ai`}, Calls: []string{`\b(?:Async)?Cartesia\(`}},
	{ID: "runway", Name: "Runway", Kind: "llm", Py: []string{"runwayml"}, NPM: []string{"@runwayml/sdk"},
		Env: []string{"RUNWAYML_API_SECRET"}, Hosts: []string{`api\.dev\.runwayml\.com`}, Calls: []string{`\b(?:Async)?RunwayML\(`}},
	{ID: "luma", Name: "Luma", Kind: "llm", Py: []string{"luma_agents", "lumaai"}, Pip: []string{"luma-agents"}, NPM: []string{"luma-agents", "lumaai", "@ai-sdk/luma"}, Env: []string{"LUMA_AGENTS_API_KEY", "LUMAAI_API_KEY"}, Hosts: []string{`(?:agents|api)\.lumalabs\.ai`}},
	{ID: "writer", Name: "Writer", Kind: "llm", Py: []string{"writerai"}, Pip: []string{"writer-sdk"}, NPM: []string{"writer-sdk"},
		Env: []string{"WRITER_API_KEY"}, Hosts: []string{`api\.writer\.com`}},
	{ID: "sarvam", Name: "Sarvam AI", Kind: "llm", Py: []string{"sarvamai"}, NPM: []string{"sarvamai"},
		Hosts: []string{`api\.sarvam\.ai`}, Calls: []string{`\b(?:Async)?SarvamAI(?:Client)?\(`}},
	{ID: "retell", Name: "Retell AI", Kind: "llm", Py: []string{"retell"}, Pip: []string{"retell-sdk"}, NPM: []string{"retell-sdk"}, Env: []string{"RETELL_API_KEY"}, Hosts: []string{`api\.retellai\.com`}},
	{ID: "elevenlabs", Name: "ElevenLabs", Kind: "llm", Go: []string{"github.com/elevenlabs/elevenlabs-go"}, Py: []string{"elevenlabs", "llama_index.tools.elevenlabs"}, NPM: []string{"elevenlabs", "@elevenlabs/elevenlabs-js", "@ai-sdk/elevenlabs", "@elevenlabs/client"},
		Env: []string{"ELEVENLABS_API_KEY", "ELEVEN_API_KEY"}, Hosts: []string{`api\.(?:(eu|us)\.residency\.)?elevenlabs\.io`}, Calls: []string{`\b(?:Async)?ElevenLabs\(`}},
	{ID: "speechify", Name: "Speechify", Kind: "llm", Py: []string{"speechify"}, Pip: []string{"speechify-api"}, NPM: []string{"@speechify/api"}, Env: []string{"SPEECHIFY_API_KEY"}, Hosts: []string{`api\.speechify\.ai`}},
	{ID: "resemble", Name: "Resemble AI", Kind: "llm", Py: []string{"resemble"}, NPM: []string{"@resemble/node"}, Env: []string{"RESEMBLE_API_KEY"}, Hosts: []string{`stream\.resemble\.ai`}, Web: []string{`app\.resemble\.ai`}},
	{ID: "murf", Name: "Murf", Kind: "llm", Py: []string{"murf"}, Env: []string{"MURF_API_KEY"}, Hosts: []string{`\bapi\.murf\.ai`}},
	// Web search and page-reading APIs an AI feature calls as tools: they receive
	// model-written queries and page addresses (dry-run 2: Khoj research mode).
	{ID: "serper", Name: "Serper (Google search API)", Kind: "web",
		Env: []string{"SERPER_API_KEY", "SERPER_DEV_API_KEY"}, Hosts: []string{`(?:google|scrape)\.serper\.dev`},
		Calls: []string{`\bGoogleSerper(?:APIWrapper|Run|Results)\(`, `\bnew Serper\(`}},
	{ID: "serpapi", Name: "SerpAPI (Google search API)", Kind: "web", Go: []string{"github.com/serpapi/serpapi-golang"},
		Py: []string{"serpapi", "serpapi_search_tools"}, Pip: []string{"google-search-results"}, NPM: []string{"serpapi", "google-search-results-nodejs"},
		Env: []string{"SERPAPI_API_KEY", "SERP_API_KEY"}, Hosts: []string{`serpapi\.com`},
		Calls: []string{`\bSerpAPIWrapper\(`, `\bSerpApi::Client\.new\b`}},
	// The Custom Search JSON API is www.googleapis.com/customsearch/... (see
	// pathVendor): the shared googleapis.com host alone names no vendor.
	{ID: "google-pse", Name: "Google Programmable Search (Custom Search JSON API)", Kind: "web",
		Go: []string{"google.golang.org/api/customsearch"}, Env: []string{"GOOGLE_CSE_ID"}, Hosts: []string{`customsearch\.googleapis\.com`},
		Calls: []string{`\bGoogleSearch(?:APIWrapper|Run|Results)\(`, `\bgoogle\.customsearch\(`, `\bbuild\(\s*["']customsearch["']`}},
	{ID: "firecrawl", Name: "Firecrawl", Kind: "web",
		Py: []string{"firecrawl", "langchain_firecrawl"}, Pip: []string{"firecrawl-py"}, NPM: []string{"@mendable/firecrawl-js", "firecrawl", "firecrawl-aisdk"}, Go: []string{"github.com/mendableai/firecrawl-go", "github.com/firecrawl/firecrawl/apps/go-sdk"},
		Env: []string{"FIRECRAWL_API_KEY"}, Hosts: []string{`api\.firecrawl\.dev`},
		Calls: []string{`\b(?:Async)?Firecrawl(?:App)?\(`, `\bFireCrawlLoader\(`, `\bFirecrawl::(?:Client|App)\.new\b`, `\bFireCrawlWebReader\(`}},
	{ID: "scrapingbee", Name: "ScrapingBee", Kind: "web",
		Py: []string{"scrapingbee", "langchain_scrapingbee"}, Pip: []string{"scrapingbee"}, NPM: []string{"scrapingbee"},
		Env: []string{"SCRAPINGBEE_API_KEY"}, Web: []string{`app\.scrapingbee\.com`}},
	// Bench run 5 (BUGS.md 3): search, scrape and reader APIs builder apps ship
	// one module each. They receive the end user's query or the pages to read.
	{ID: "tavily", Name: "Tavily (search API)", Kind: "web", Py: []string{"tavily", "langchain_tavily", "llama_index.tools.tavily_research"}, Pip: []string{"tavily-python"},
		NPM: []string{"@tavily/core", "@langchain/tavily", "@tavily/ai-sdk"}, Env: []string{"TAVILY_API_KEY"}, Hosts: []string{`api\.tavily\.com`},
		Calls: []string{`\b(?:Async)?TavilyClient\(`, `\bTavilySearch(?:Results|APIWrapper)?\(`, `\bTavilyExtract\(`}},
	{ID: "exa", Name: "Exa (search API)", Kind: "web", Py: []string{"exa_py", "langchain_exa", "llama_index.tools.exa"}, NPM: []string{"exa-js", "@langchain/exa", "@exalabs/ai-sdk"},
		Env: []string{"EXA_API_KEY"}, Hosts: []string{`(?:api|mcp)\.exa\.ai`}, Calls: []string{`\bExaSearch(?:Results|Retriever)\(`, `\bExaFindSimilarResults\(`}},
	{ID: "brave", Name: "Brave Search API", Kind: "web", Py: []string{"llama_index.tools.brave_search"}, Env: []string{"BRAVE_SEARCH_API_KEY", "BRAVE_API_KEY"},
		Hosts: []string{`api\.search\.brave\.com`}, Calls: []string{`\bBraveSearch(?:Wrapper)?(?:\.from_search_kwargs)?\(`}},
	{ID: "bing", Name: "Bing Search API (Microsoft)", Kind: "web", Env: []string{"BING_SUBSCRIPTION_KEY", "BING_SEARCH_V7_SUBSCRIPTION_KEY", "BING_SEARCH_API_KEY"},
		Hosts: []string{`api\.bing\.microsoft\.com`}, Calls: []string{`\bBingSearch(?:APIWrapper|Results|Run)\(`}},
	{ID: "searchapi", Name: "SearchApi", Kind: "web", Env: []string{"SEARCHAPI_API_KEY"}, Hosts: []string{`(?:www\.)?searchapi\.io`},
		Calls: []string{`\bSearchApiAPIWrapper\(`}},
	{ID: "jina", Name: "Jina AI (Reader / Search / Embeddings)", Kind: "web", Env: []string{"JINA_API_KEY"},
		Hosts: []string{`(?:r|s|api|deepsearch|eu-s|eu-r)\.jina\.ai`, `[rs]\.jinaai\.cn`}, Calls: []string{`\bJinaEmbeddings\(`}},
	{ID: "kagi", Name: "Kagi Search API", Kind: "web", Go: []string{"github.com/kagisearch/kagi-openapi-golang"}, Py: []string{"kagiapi"}, Env: []string{"KAGI_API_KEY"}, Hosts: []string{`kagi\.com`}},
	{ID: "linkup", Name: "Linkup (search API)", Kind: "web", Py: []string{"linkup", "langchain_linkup", "llama_index.tools.linkup_research"}, Pip: []string{"linkup-sdk"}, NPM: []string{"linkup-sdk", "linkup-ai-sdk"},
		Env: []string{"LINKUP_API_KEY"}, Hosts: []string{`api\.linkup\.so`}},
	{ID: "valyu", Name: "Valyu (search API)", Kind: "web", Py: []string{"valyu", "langchain_valyu"}, NPM: []string{"valyu-js", "@valyu/ai-sdk"},
		Env: []string{"VALYU_API_KEY"}, Hosts: []string{`(?:api|mcp)\.valyu\.ai`}},
	{ID: "steel", Name: "Steel", Kind: "web", Py: []string{"steel.Steel", "steel.AsyncSteel"}, Pip: []string{"steel-sdk"}, NPM: []string{"steel-sdk"}, Env: []string{"STEEL_API_KEY"}, Hosts: []string{`api\.steel\.dev`}, Calls: []string{`\bsteel\.(?:Async)?Steel\(`}},
	{ID: "browser-use", Name: "Browser Use Cloud", Kind: "llm", Py: []string{"browser_use_sdk"}, NPM: []string{"browser-use-sdk"}, Env: []string{"BROWSER_USE_API_KEY"}, Hosts: []string{`api(?:\.eu)?\.browser-use\.com`}},
	{ID: "skyvern", Name: "Skyvern", Kind: "web", Py: []string{"skyvern"}, NPM: []string{"@skyvern/client"}, Env: []string{"SKYVERN_API_KEY"}, Hosts: []string{`api\.skyvern\.com`}, Note: "Can be self-hosted: a subprocessor only if you use Skyvern Cloud."},
	{ID: "browserbase", Name: "Browserbase", Kind: "web", NPM: []string{"@browserbasehq/sdk"}, Py: []string{"browserbase"}, Env: []string{"BROWSERBASE_API_KEY"}, Hosts: []string{`api\.browserbase\.com`, `connect\.browserbase\.com`, `api\.stagehand\.browserbase\.com`}},
	// Anchor Browser runs browsers for AI agents on its own servers, so the task
	// and the pages it touches leave the machine. Its SDK reads the key from
	// ANCHORBROWSER_API_KEY, and ANCHOR_API_KEY also works (SDK README).
	{ID: "anchor-browser", Name: "Anchor Browser", Kind: "web", NPM: []string{"anchorbrowser"}, Py: []string{"anchorbrowser"},
		Env: []string{"ANCHORBROWSER_API_KEY", "ANCHOR_API_KEY"}, Hosts: []string{`api\.anchorbrowser\.io`}},
	// Decart's platform takes the prompt and the input media and returns generated
	// video, so the input leaves the machine. Its SDK reads DECART_API_KEY and
	// talks to api.decart.ai; docs.platform.decart.ai is documentation only.
	{ID: "decart", Name: "Decart", Kind: "llm", Py: []string{"decart"}, Pip: []string{"decart"}, NPM: []string{"@decartai/sdk"},
		Env: []string{"DECART_API_KEY"}, Hosts: []string{`api\.decart\.ai`}},
	{ID: "parallel", Name: "Parallel (web search API)", Kind: "web", Pip: []string{"parallel-web"}, Py: []string{"langchain_parallel"}, NPM: []string{"@ai-sdk/parallel", "parallel-web", "@parallel-web/ai-sdk-tools", "@parallel-web/langchain"}, Env: []string{"PARALLEL_API_KEY"}, Hosts: []string{`(?:api|mcp)\.parallel\.ai`}},
	{ID: "you", Name: "You.com Search API", Kind: "web", NPM: []string{"@youdotcom-oss/ai-sdk-plugin"}, Py: []string{"youdotcom", "llama_index.retrievers.you"}, Env: []string{"YDC_API_KEY"}, Hosts: []string{`(?:api\.)?ydc-index\.io`, `(?:chat-)?api\.you\.com`},
		Calls: []string{`\bYouSearch(?:APIWrapper|Tool)\(`}},
	{ID: "serply", Name: "Serply (search API)", Kind: "web", Env: []string{"SERPLY_API_KEY"}, Hosts: []string{`api\.serply\.io`}},
	{ID: "bocha", Name: "Bocha (search API)", Kind: "web", Env: []string{"BOCHA_API_KEY"}, Hosts: []string{`api\.bocha(?:ai\.com|\.cn)`}},
	{ID: "microsoft-web-iq", Name: "Microsoft Web IQ (search API)", Kind: "web", Hosts: []string{`api\.microsoft\.ai`}},
	{ID: "keenable", Name: "Keenable (search API)", Kind: "web", Env: []string{"KEENABLE_API_KEY"}, Hosts: []string{`api\.keenable\.ai`}},
	{ID: "traversaal", Name: "Traversaal Ares (search API)", Kind: "web", Env: []string{"TRAVERSAAL_ARES_API_KEY"}, Hosts: []string{`api-ares\.traversaal\.ai`}},
	{ID: "querit", Name: "Querit (search API)", Kind: "web", Hosts: []string{`api\.querit\.ai`}},
	{ID: "metaso", Name: "Metaso (search API)", Kind: "web", Hosts: []string{`metaso\.cn`}},
	{ID: "groundroute", Name: "GroundRoute (search API)", Kind: "web", Hosts: []string{`api\.groundroute\.ai`}},
	// Bench run 7 (cherry-studio web-search catalog): search and crawl APIs
	// that take the user's query, named like Tavily, not "Unlisted AI endpoint".
	{ID: "tencent-wsa", Name: "Tencent Cloud Web Search API (Yuanbao)", Kind: "web", Hosts: []string{`api\.wsa\.cloud\.tencent\.com`}},
	{ID: "crawl4ai", Name: "Crawl4AI Cloud (crawl API)", Kind: "web", Hosts: []string{`api\.crawl4ai\.com`}},
	{ID: "desearch", Name: "Desearch (search API)", Kind: "web", Hosts: []string{`api\.desearch\.ai`}},
	{ID: "serpkite", Name: "SerpKite (search API)", Kind: "web", Hosts: []string{`api\.serpkite\.com`}},
	{ID: "spider", Name: "Spider (crawl API)", Kind: "web", Calls: []string{`\bSpider(?:Loader|WebReader)\(`}, Go: []string{"github.com/spider-rs/spider-clients/go"}, Py: []string{"spider"}, Pip: []string{"spider-client"}, NPM: []string{"@spider-cloud/spider-client", "@spider-cloud/ai-sdk"},
		Env: []string{"SPIDER_API_KEY"}, Hosts: []string{`api\.spider\.cloud`}},
	{ID: "apify", Name: "Apify", Kind: "web", Py: []string{"apify_client", "llama_index.readers.apify"}, NPM: []string{"apify-client"}, Env: []string{"APIFY_API_TOKEN", "APIFY_TOKEN"},
		Hosts: []string{`(?:api|mcp)\.apify\.com`}, Calls: []string{`\bApifyWrapper\(`, `\bApifyDatasetLoader\(`}},
	{ID: "olostep", Name: "Olostep (scrape API)", Kind: "web", Go: []string{"github.com/olostep-api/olostep-go"}, NPM: []string{"olostep", "@olostep/ai-sdk"}, Py: []string{"olostep", "langchain_olostep"}, Env: []string{"OLOSTEP_API_KEY"}, Hosts: []string{`(?:api|agent)\.olostep\.com`}}, // agent.: khoj's default (#42)
	{ID: "brightdata", Name: "Bright Data", Kind: "web", Py: []string{"brightdata"}, Pip: []string{"brightdata-sdk"}, NPM: []string{"@brightdata/sdk"}, Env: []string{"BRIGHTDATA_API_KEY", "BRIGHTDATA_API_TOKEN"}, Hosts: []string{`(?:ub\.)?api\.brightdata\.com`}},
	{ID: "scrapfly", Name: "Scrapfly (scrape + LLM extraction)", Kind: "web", Py: []string{"scrapfly"}, Pip: []string{"scrapfly-sdk"}, NPM: []string{"scrapfly-sdk"}, Env: []string{"SCRAPFLY_API_KEY", "SCRAPFLY_KEY"}, Hosts: []string{`api\.scrapfly\.io`}, Calls: []string{`\b(?:Async)?ScrapflyClient\(`},
		Note: "Scrapes pages; the extract endpoint can also answer an LLM prompt about the page (extraction_prompt)."},
	{ID: "anysearch", Name: "AnySearch (search API)", Kind: "web", Env: []string{"ANYSEARCH_API_KEY"}, Hosts: []string{`api\.anysearch\.com`}},
	{ID: "context-dev", Name: "Context.dev (search API)", Kind: "web", Env: []string{"CONTEXT_DEV_API_KEY"}, Hosts: []string{`api\.context\.dev`}},
	{ID: "outcrawl", Name: "Outcrawl (search and scrape API)", Kind: "web", Env: []string{"OUTCRAWL_API_KEY"}, Hosts: []string{`api\.outcrawl\.ai`}},
	{ID: "specstream", Name: "SpecStream (search API)", Kind: "web", Env: []string{"SPECSTREAM_API_KEY"}, Hosts: []string{`api\.specstream\.ai`}},
	{ID: "tinyfish", Name: "TinyFish (search and fetch API)", Kind: "web", Env: []string{"TINYFISH_API_KEY"}, Hosts: []string{`api\.(?:search|fetch|agent)\.tinyfish\.ai`}},
	{ID: "azure-docintel", Name: "Azure AI Document Intelligence", Kind: "llm",
		Py: []string{"azure.ai.documentintelligence", "azure.ai.formrecognizer"}, NPM: []string{"@azure-rest/ai-document-intelligence", "@azure/ai-form-recognizer"},
		Calls: []string{`\bDocument(?:Intelligence|Analysis)Client\(`}},
	{ID: "azure-vision", Name: "Azure AI Vision", Kind: "llm",
		Py: []string{"azure.ai.vision"}, Pip: []string{"azure-ai-vision-imageanalysis"}, NPM: []string{"@azure-rest/ai-vision-image-analysis"}, Calls: []string{`\bImageAnalysisClient\(`}},
	{ID: "azure-speech", Name: "Azure AI Speech", Kind: "llm",
		Py: []string{"azure.cognitiveservices.speech"}, Pip: []string{"azure-cognitiveservices-speech"}, NPM: []string{"microsoft-cognitiveservices-speech-sdk"},
		Hosts: []string{`(?:x0tmpl|([a-z0-9]+))\.(?:tts|stt)\.speech\.microsoft\.com`}},
	{ID: "google-vision", Name: "Google Cloud Vision API", Kind: "llm", // bench run 8 X4: roboflow's OCR block
		Py: []string{"google.cloud.vision"}, Pip: []string{"google-cloud-vision"}, NPM: []string{"@google-cloud/vision"}, Go: []string{"cloud.google.com/go/vision"},
		Hosts: []string{`vision\.googleapis\.com`}, Calls: []string{`\bImageAnnotatorClient\(`}},
	{ID: "google-translate", Name: "Google Cloud Translation", Kind: "llm", // v3's own host is in pathVendors: translate.googleapis.com also serves the free web widget
		Py: []string{"google.cloud.translate", "google.cloud.translate_v2", "google.cloud.translate_v3", "google.cloud.translate_v3beta1"}, NPM: []string{"@google-cloud/translate"}, Go: []string{"cloud.google.com/go/translate"},
		Hosts: []string{`translation\.googleapis\.com`}, Calls: []string{`\bTranslationServiceClient\(`}},
	{ID: "deepl", Name: "DeepL", Kind: "llm", Py: []string{"deepl"}, NPM: []string{"deepl-node"}, Env: []string{"DEEPL_AUTH_KEY"}, Hosts: []string{`api(?:-free)?\.deepl\.com`}},
	{ID: "google-documentai", Name: "Google Document AI", Kind: "llm",
		Py: []string{"google.cloud.documentai", "google.cloud.documentai_v1", "google.cloud.documentai_v1beta3"}, NPM: []string{"@google-cloud/documentai"}, Go: []string{"cloud.google.com/go/documentai"},
		Hosts: []string{`(?:(?:x0tmpl|([a-z]+(?:-[a-z]+\d+)?))-)?documentai\.googleapis\.com`, `documentai\.(?:x0tmpl|([a-z0-9-]+))\.rep\.googleapis\.com`}, Calls: []string{`\bDocumentProcessorServiceClient\(`}},
	{ID: "dialogflow", Name: "Google Dialogflow", Kind: "llm",
		Py:  []string{"google.cloud.dialogflow", "google.cloud.dialogflow_v2", "google.cloud.dialogflow_v2beta1", "google.cloud.dialogflowcx", "google.cloud.dialogflowcx_v3", "google.cloud.dialogflowcx_v3beta1"},
		Pip: []string{"google-cloud-dialogflow-cx"}, NPM: []string{"@google-cloud/dialogflow", "@google-cloud/dialogflow-cx", "dialogflow"}, Go: []string{"cloud.google.com/go/dialogflow"},
		Hosts: []string{`(?:(?:x0tmpl|([a-z]+(?:-[a-z]+\d+)?))-)?dialogflow\.googleapis\.com`, `dialogflow\.(?:x0tmpl|([a-z0-9-]+))\.rep\.googleapis\.com`}},
	{ID: "rekognition", Name: "Amazon Rekognition", Kind: "llm", NPM: []string{"@aws-sdk/client-rekognition"}, Go: []string{"github.com/aws/aws-sdk-go-v2/service/rekognition"},
		Hosts: []string{`rekognition\.(?:x0tmpl|([a-z]{2}(?:-[a-z]+)+-\d))\.amazonaws\.com`}, Calls: []string{`\bclient\(\s*(?:service_name\s*=\s*)?["']rekognition["']`}},
	{ID: "roboflow", Name: "Roboflow", Kind: "llm", Py: []string{"roboflow"}, NPM: []string{"@roboflow/inference-sdk", "roboflow"}, // Python's inference_sdk also talks to a server you host: its api_url decides
		Env: []string{"ROBOFLOW_API_KEY"}, Hosts: []string{`(?:api|serverless|detect|outline|classify)\.roboflow\.com`}, Calls: []string{`\bRoboflow\(`}},
	{ID: "google-speech", Name: "Google Cloud Speech-to-Text", Kind: "llm",
		Py: []string{"google.cloud.speech"}, Pip: []string{"google-cloud-speech"}, NPM: []string{"@google-cloud/speech"},
		Hosts: []string{`speech\.googleapis\.com`}, Calls: []string{`\bSpeechClient\(`}},
	{ID: "google-tts", Name: "Google Cloud Text-to-Speech", Kind: "llm",
		Py: []string{"google.cloud.texttospeech", "google.cloud.texttospeech_v1", "google.cloud.texttospeech_v1beta1"}, Pip: []string{"google-cloud-texttospeech"}, NPM: []string{"@google-cloud/text-to-speech"}, Go: []string{"cloud.google.com/go/texttospeech"},
		Hosts: []string{`texttospeech\.googleapis\.com`}},
	{ID: "chutes", Name: "Chutes", Kind: "llm", Env: []string{"CHUTES_API_KEY"}, Hosts: []string{`(?:llm|api)\.chutes\.ai`}},   // bench run 8 X4: NEAR AI's attested partner
	{ID: "tinfoil", Name: "Tinfoil", Kind: "llm", Env: []string{"TINFOIL_API_KEY"}, Hosts: []string{`inference\.tinfoil\.sh`}}, // bench run 8 X4: NEAR AI's attested partner
	// Bench run 9 X15: Cursor's Background Agents API (Sentry posts the issue
	// prompt to it) and E2B sandboxes, where agents run on customer data (Lightdash).
	{ID: "cursor", Name: "Cursor (Background Agents API)", Kind: "llm", Env: []string{"CURSOR_API_KEY"}, Hosts: []string{`api\.cursor\.com`}, Web: []string{`(?:www\.)?cursor\.com`}},
	{ID: "composio", Name: "Composio", Kind: "llm", Py: []string{"composio"}, NPM: []string{"@composio/core"}, Env: []string{"COMPOSIO_API_KEY"}, Hosts: []string{`backend\.composio\.dev`}},
	{ID: "manus", Name: "Manus", Kind: "llm", Env: []string{"MANUS_API_KEY"}, Hosts: []string{`api\.manus\.(?:ai|im)`}},
	{ID: "e2b", Name: "E2B (agent sandboxes)", Kind: "sandbox", Py: []string{"e2b", "e2b_code_interpreter"}, Pip: []string{"e2b", "e2b-code-interpreter"},
		NPM: []string{"e2b", "@e2b/code-interpreter"}, Env: []string{"E2B_API_KEY"}, Hosts: []string{`api\.e2b\.(?:app|dev)`}},
	// Field test 1219: Daytona sandboxes (Traceroot runs its RCA agent's
	// code there) and Maritime micro-VMs (Rowboat hosts managed agents there).
	{ID: "daytona", Name: "Daytona (agent sandboxes)", Kind: "sandbox", Go: []string{"github.com/daytona/clients/sdk-go"}, Py: []string{"daytona", "daytona_sdk"}, Pip: []string{"daytona", "daytona-sdk"},
		NPM: []string{"@daytonaio/sdk", "@daytona/sdk"}, Env: []string{"DAYTONA_API_KEY"}, Hosts: []string{`(?:(?:proxy|analytics)\.)?app\.daytona\.io`}},
	{ID: "maritime", Name: "Maritime (agent hosting)", Kind: "sandbox", Env: []string{"MARITIME_API_KEY"}, Hosts: []string{`api\.maritime\.sh`}},

	{ID: "pinecone", Name: "Pinecone", Kind: "vector-db",
		Py: []string{"pinecone", "langchain_pinecone", "llama_index.vector_stores.pinecone"}, Pip: []string{"pinecone-client"},
		NPM: []string{"@pinecone-database/pinecone", "@langchain/pinecone"}, Go: []string{"github.com/pinecone-io/go-pinecone"},
		Env: []string{"PINECONE_API_KEY"}, Hosts: []string{`[a-z0-9.-]+\.pinecone\.io`}},
	{ID: "weaviate", Name: "Weaviate", Kind: "vector-db",
		Py: []string{"weaviate", "langchain_weaviate"}, Pip: []string{"weaviate-client"}, NPM: []string{"weaviate-client", "weaviate-ts-client", "@weaviate/node"},
		Go: []string{"github.com/weaviate/weaviate-go-client"}, Env: []string{"WEAVIATE_API_KEY"},
		Hosts: []string{`[a-z0-9.-]+\.weaviate\.(?:network|cloud)`},
		Note:  "Can be self-hosted: a subprocessor only if you use Weaviate Cloud."},
	{ID: "qdrant", Name: "Qdrant", Kind: "vector-db",
		Py: []string{"qdrant_client", "langchain_qdrant"}, NPM: []string{"@qdrant/js-client-rest", "@qdrant/qdrant-js", "@langchain/qdrant"},
		Go: []string{"github.com/qdrant/go-client"}, Env: []string{"QDRANT_API_KEY"},
		Hosts: []string{`[a-z0-9.-]+\.cloud\.qdrant\.io`},
		Note:  "Can be self-hosted: a subprocessor only if you use Qdrant Cloud."},
	{ID: "chroma-cloud", Name: "Chroma", Kind: "vector-db",
		Py: []string{"chromadb", "langchain_chroma", "llama_index.vector_stores.chroma"}, Pip: []string{"chromadb-client"},
		NPM: []string{"chromadb", "chromadb-client"}, Go: []string{"github.com/amikos-tech/chroma-go"},
		Env: []string{"CHROMA_API_KEY"}, Hosts: []string{`api\.trychroma\.com`},
		Note: "Can be self-hosted: a subprocessor only if you use Chroma Cloud."},
	{ID: "milvus", Name: "Milvus / Zilliz Cloud", Kind: "vector-db",
		Py: []string{"pymilvus", "langchain_milvus", "llama_index.vector_stores.milvus"}, NPM: []string{"@zilliz/milvus2-sdk-node"},
		Go: []string{"github.com/milvus-io/milvus-sdk-go", "github.com/milvus-io/milvus/client"}, Env: []string{"MILVUS_URI", "MILVUS_TOKEN", "ZILLIZ_URI", "ZILLIZ_TOKEN", "ZILLIZ_CLOUD_URI", "ZILLIZ_CLOUD_API_KEY"},
		Hosts: []string{`[a-z0-9.-]+\.zillizcloud\.com`, `[a-z0-9.-]+\.cloud\.zilliz\.com`, `[a-z0-9.-]+\.zilliz\.com\.cn`},
		Calls: []string{`\bMilvusClient\(`, `\b(?:Milvus|Zilliz)(?:VectorStore)?(?:\.\w+)?\(`},
		Note:  "Can be self-hosted: a subprocessor only if you use Zilliz Cloud."},

	// Bench run 5 (BUGS.md 4). General-purpose databases count only through
	// their vector-store classes and AI modules: a plain Elasticsearch or
	// MongoDB client is not AI data.
	{ID: "elasticsearch", Name: "Elasticsearch (vector store)", Kind: "vector-db",
		Py: []string{"langchain_elasticsearch", "llama_index.vector_stores.elasticsearch"}, NPM: []string{"@langchain/elasticsearch"},
		Calls: []string{`\bElasticsearch(?:Store|VectorStore|EmbeddingStore|Retriever)\(`, `\bElasticVectorSearch\(`},
		Note:  "Can be self-hosted: a subprocessor only if you use Elastic Cloud."},
	{ID: "opensearch", Name: "OpenSearch (vector store)", Kind: "vector-db",
		Py:    []string{"llama_index.vector_stores.opensearch"},
		Calls: []string{`\bOpenSearchVector(?:Search|Store|Client)(?:\.from_\w+)?\(`}, Note: "Can be self-hosted: a subprocessor only if you use a hosted OpenSearch (Amazon OpenSearch Service)."},
	{ID: "upstash", Name: "Upstash Vector", Kind: "vector-db", Go: []string{"github.com/upstash/vector-go"}, Py: []string{"upstash_vector"}, NPM: []string{"@upstash/vector"},
		Env: []string{"UPSTASH_VECTOR_REST_URL", "UPSTASH_VECTOR_REST_TOKEN"}, Calls: []string{`\bUpstashVector(?:Store)?\(`}},
	{ID: "couchbase", Name: "Couchbase (vector store)", Kind: "vector-db", Py: []string{"langchain_couchbase", "llama_index.vector_stores.couchbase"},
		Calls: []string{`\bCouchbase(?:Search)?Vector(?:Store|Search)\(`}, Note: "Can be self-hosted: a subprocessor only if you use Couchbase Capella."},
	{ID: "astra", Name: "DataStax Astra DB", Kind: "vector-db", Py: []string{"astrapy", "langchain_astradb", "llama_index.vector_stores.astra_db"},
		NPM: []string{"@datastax/astra-db-ts"}, Env: []string{"ASTRA_DB_APPLICATION_TOKEN", "ASTRA_DB_API_ENDPOINT"},
		Hosts: []string{`[a-z0-9-]+\.apps\.astra\.datastax\.com`}, Calls: []string{`\bAstraDB(?:VectorStore|Store)?(?:\.\w+)?\(`}},
	{ID: "mongodb-atlas", Name: "MongoDB Atlas Vector Search", Kind: "vector-db", Py: []string{"langchain_mongodb", "llama_index.vector_stores.mongodb"},
		NPM: []string{"@langchain/mongodb"}, Calls: []string{`\bMongoDBAtlasVector(?:Search|Store)\(`}},
	// #56: only the vector-store classes; a plain Supabase client is the app's database.
	{ID: "supabase", Name: "Supabase (vector store)", Kind: "vector-db",
		Py:    []string{"langchain_community.vectorstores.supabase", "llama_index.vector_stores.supabase"},
		Calls: []string{`\bSupabase(?:Vector)?(?:Store|VectorStore)(?:\.\w+)?\(`}, Note: "Can be self-hosted: a subprocessor only if you use Supabase Cloud."},
	{ID: "azure-search", Name: "Azure AI Search", Kind: "vector-db", Py: []string{"azure.search.documents"}, NPM: []string{"@azure/search-documents"},
		Hosts: []string{`[a-z0-9-]+\.search\.windows\.net`}, Calls: []string{`\bAzure(?:AI)?Search(?:VectorStore)?\(`}},
	{ID: "turbopuffer", Name: "turbopuffer", Kind: "vector-db", Go: []string{"github.com/turbopuffer/turbopuffer-go"}, Py: []string{"turbopuffer"}, NPM: []string{"@turbopuffer/turbopuffer"},
		Env: []string{"TURBOPUFFER_API_KEY"}, Hosts: []string{`(?:[a-z0-9-]+\.)?turbopuffer\.com`},
		Calls: []string{`\bTurbopuffer::Client\.new\b`}},

	// pgvector is a Postgres extension: embeddings stay in your own database
	// (bench Q2). Listed under AI-18, never as a subprocessor.
	{ID: "pgvector", Name: "pgvector (Postgres extension)", Kind: "vector-db", Local: true,
		Py: []string{"pgvector", "langchain_postgres", "llama_index.vector_stores.postgres"}, NPM: []string{"pgvector", "@langchain/pgvector"}, Go: []string{"github.com/pgvector/pgvector-go"},
		Calls: []string{`\bPGVector(?:Store)?(?:\.from_\w+)?\(`, `(?i)\bCREATE\s+EXTENSION\s+(?:IF\s+NOT\s+EXISTS\s+)?"?vector\b`},
		Note:  "Runs inside your own Postgres: a subprocessor only through whoever hosts that database."},

	{ID: "langsmith", Name: "LangSmith", Kind: "observability", Calls: []string{`\bLangChainTracer\(`},
		Py: []string{"langsmith"}, NPM: []string{"langsmith"},
		Env:   []string{"LANGCHAIN_API_KEY", "LANGSMITH_API_KEY", "LANGCHAIN_TRACING_V2", "LANGSMITH_TRACING"},
		Hosts: []string{`(?:(eu|apac)\.|aws\.)?(?:api\.)?smith\.langchain\.com`},
		Note:  "Tracing: receives prompts and model outputs when tracing is enabled."},
	{ID: "braintrust", Name: "Braintrust", Kind: "observability", Py: []string{"braintrust"}, NPM: []string{"braintrust", "@braintrust/otel"},
		Env: []string{"BRAINTRUST_API_KEY"}, Hosts: []string{`api(?:-(eu))?\.braintrust\.dev`},
		Note: "Tracing / evals: receives the prompts and outputs logged to it."},
	{ID: "langfuse", Name: "Langfuse", Kind: "observability",
		Py: []string{"langfuse"}, NPM: []string{"langfuse", "langfuse-node", "langfuse-langchain", "langfuse-vercel", "@langfuse/otel", "@langfuse/tracing", "@langfuse/openai", "@langfuse/langchain", "@langfuse/client"},
		Env:   []string{"LANGFUSE_PUBLIC_KEY", "LANGFUSE_SECRET_KEY"},
		Hosts: []string{`(?:gateway\.)?(?:(us|eu|jp|hipaa)\.)?cloud\.langfuse\.com`},
		// OTLP ingestion path (any host: self-hosted or cloud), span processors.
		Calls: []string{`/api/public/otel\b`, `\bLangfuseSpanProcessor\(`, `\bLangfuseExporter\(`},
		Note:  "Tracing: receives prompts and outputs. Can be self-hosted: a subprocessor only on Langfuse Cloud."},
	{ID: "langwatch", Name: "LangWatch", Kind: "observability",
		Py: []string{"langwatch"}, NPM: []string{"langwatch"},
		Env:   []string{"LANGWATCH_API_KEY"},
		Calls: []string{`\blangwatch\.setup\(`},
		Note:  "Tracing: receives prompts and outputs. Can be self-hosted: a subprocessor only on LangWatch Cloud."},
	// Product analytics / error monitoring that also take prompts and outputs:
	// only their AI features count (QA A2, T3), never the plain SDK.
	{ID: "posthog-ai", Name: "PostHog (LLM analytics)", Kind: "observability", Go: []string{"github.com/posthog/posthog-go/otel"},
		Py: []string{"posthog.ai"}, NPM: []string{"@posthog/ai"},
		// posthog_client= is the keyword PostHog's AI wrappers take (OpenAI(...,
		// posthog_client=ph)); a spaced assignment (Notte's posthog_client =
		// _posthog_client(), plain product analytics) is not (field test 1219 #4).
		Calls: []string{`\bposthog_client=\w`, `["']\$ai_(?:generation|trace|span|embedding)["']`, `/i/v0/ai/otel\b`},
		Note:  "LLM analytics: receives the prompts and outputs of traced calls unless privacy mode is on."},
	{ID: "sentry-ai", Name: "Sentry (AI agent monitoring)", Kind: "observability",
		Calls: []string{`\b(?:Sentry\.)?(?:vercelAI|openAI|anthropicAI|googleGenAI|langChain|langGraph)Integration\(`,
			`\b(?:OpenAI|Anthropic|Langchain|LangGraph|LiteLLM|OpenAIAgents|GoogleGenAI|HuggingFaceHub|PydanticAI)Integration\(`, `\bop\s*[:=]\s*["']gen_ai\.`},
		Note: "AI spans: prompts and outputs are recorded by default from the Python SDK 3 and the JavaScript SDK 11 when tracing is on. Older versions need sendDefaultPii / send_default_pii, recordInputs or include_prompts."},
	{ID: "logfire", Name: "Pydantic Logfire", Kind: "observability",
		Calls: []string{`\blogfire\.instrument_(?:openai(?:_agents)?|anthropic|pydantic_ai|google_genai|mcp)\(`},
		Note:  "Tracing: receives prompts and model outputs when AI integrations are instrumented."},
	{ID: "arize-phoenix", Name: "Arize / Phoenix", Kind: "observability", Go: []string{"github.com/Arize-ai/arize-otel-go"}, Py: []string{"phoenix", "arize"}, Pip: []string{"arize-phoenix", "arize-phoenix-otel"},
		NPM: []string{"@arizeai/phoenix-otel", "@arizeai/openinference-vercel"}, Env: []string{"PHOENIX_API_KEY", "ARIZE_API_KEY", "ARIZE_SPACE_ID"},
		Hosts: []string{`app\.phoenix\.arize\.com`, `otlp\.arize\.com`}, Note: "Tracing: receives prompts and outputs. Phoenix can be self-hosted: a subprocessor only on Arize's cloud."},
	{ID: "wandb-weave", Name: "Weights & Biases Weave", Kind: "observability", Py: []string{"weave"}, NPM: []string{"weave"},
		Hosts: []string{`trace\.wandb\.ai`}, Note: "Tracing: receives prompts and outputs."},
	{ID: "opik", Name: "Opik (Comet)", Kind: "observability", Py: []string{"opik"}, NPM: []string{"opik", "opik-openai", "opik-langchain", "opik-vercel"}, Env: []string{"OPIK_API_KEY"},
		Note: "Tracing: receives prompts and outputs. Can be self-hosted: a subprocessor only on Comet's cloud."},
	{ID: "traceloop", Name: "Traceloop", Kind: "observability", Py: []string{"traceloop"}, Pip: []string{"traceloop-sdk"}, NPM: []string{"@traceloop/node-server-sdk"},
		Env: []string{"TRACELOOP_API_KEY"}, Hosts: []string{`api\.traceloop\.com`}, Note: "Tracing: receives prompts and outputs."},
	{ID: "laminar", Name: "Laminar", Kind: "observability", Py: []string{"lmnr"}, NPM: []string{"@lmnr-ai/lmnr"}, Env: []string{"LMNR_PROJECT_API_KEY"},
		Hosts: []string{`api\.lmnr\.ai`}, Note: "Tracing: receives prompts and outputs."},
	{ID: "agentops", Name: "AgentOps", Kind: "observability", Py: []string{"agentops"}, NPM: []string{"agentops"}, Env: []string{"AGENTOPS_API_KEY"},
		Hosts: []string{`api\.agentops\.ai`, `otlp\.agentops\.(?:ai|cloud)`}, Note: "Tracing: receives prompts and outputs."},
	{ID: "lunary", Name: "Lunary", Kind: "observability", Py: []string{"lunary"}, NPM: []string{"lunary"}, Env: []string{"LUNARY_PUBLIC_KEY", "LUNARY_PRIVATE_KEY"},
		Hosts: []string{`api\.lunary\.ai`}, Note: "Tracing: receives prompts and outputs."},
	{ID: "datadog-llmobs", Name: "Datadog LLM Observability", Kind: "observability", Go: []string{"github.com/DataDog/dd-trace-go/v2/llmobs"}, Py: []string{"ddtrace.llmobs"},
		Env: []string{"DD_LLMOBS_ENABLED", "DD_LLMOBS_ML_APP"}, Calls: []string{`\bLLMObs\.enable\(`, `\bllmobs\.enable\(`, `\bllmobs:\s*\{`, `\bWithLLMObsEnabled\(true\)`},
		Note: "Tracing: receives prompts and outputs of LLM spans."},
	{ID: "helicone", Name: "Helicone", Kind: "observability", Py: []string{"llama_index.llms.helicone"},
		Env: []string{"HELICONE_API_KEY"}, Hosts: []string{`[a-z0-9.-]*helicone\.ai`, `(?:oai|anthropic|gateway)\.hconeai\.com`},
		Note: "Proxy/tracing: receives prompts and outputs."},

	{ID: "langchain", Name: "LangChain", Kind: "framework",
		Py:  []string{"langchain", "langchain_core", "langchain_community", "langgraph"},
		NPM: []string{"langchain", "@langchain/core", "@langchain/community", "@langchain/langgraph"},
		Go:  []string{"github.com/tmc/langchaingo"}},
	{ID: "llamaindex", Name: "LlamaIndex", Kind: "framework",
		Py: []string{"llama_index"}, NPM: []string{"llamaindex"}},
	{ID: "litellm", Name: "LiteLLM", Kind: "framework", Py: []string{"litellm", "langchain_litellm"}},
	{ID: "ruby-llm", Name: "RubyLLM", Kind: "framework"},
	{ID: "rig", Name: "Rig (Rust)", Kind: "framework"},          // crate rig-core (crateProviders); clients: rustFindings
	{ID: "rust-genai", Name: "genai (Rust)", Kind: "framework"}, // crate genai // gem ruby_llm (gemProviders); its vendor comes from config keys (rubyFindings)
	{ID: "vercel-ai-sdk", Name: "Vercel AI SDK", Kind: "framework", NPM: []string{"ai"}},
	{ID: "haystack", Name: "Haystack", Kind: "framework", Py: []string{"haystack", "haystack_integrations"}, Pip: []string{"haystack-ai"}},
	{ID: "dspy", Name: "DSPy", Kind: "framework", Py: []string{"dspy"}},
	{ID: "crewai", Name: "CrewAI", Kind: "framework", Py: []string{"crewai"}},
	{ID: "mastra", Name: "Mastra", Kind: "framework", NPM: []string{"@mastra/core", "@mastra/mcp"}},
	// pydantic_ai.models.<vendor> / pydantic_ai.providers.<vendor> name the vendor
	// (pydanticAIMods); "<vendor>:<model>" ids count in a repo that imports it (#40).
	{ID: "pydantic-ai", Name: "Pydantic AI", Kind: "framework", Py: []string{"pydantic_ai"}, Pip: []string{"pydantic-ai-slim"}},
	// laravel/ai is a facade over several vendors: the package names no vendor,
	// config/ai.php picks one. A library, never a subprocessor.
	{ID: "laravel-ai", Name: "Laravel AI SDK", Kind: "framework",
		Note: "Multi-provider: the package names no vendor; config/ai.php picks one, and that file is not read yet."},
	// Python module "agents" is matched only with SDK names in the file (agentsPyRe):
	// a local package can be called agents too. Runner.run / run( is the OpenAI call.
	{ID: "openai-agents", Name: "OpenAI Agents SDK", Kind: "framework", Pip: []string{"openai-agents"}, NPM: []string{"@openai/agents", "@openai/agents-openai"}},

	// Self-hosted inference: models run on your own infrastructure, so these are
	// not subprocessors (AI-06).
	{ID: "ollama", Name: "Ollama (self-hosted)", Kind: "self-hosted",
		Py: []string{"ollama", "langchain_ollama"}, NPM: []string{"ollama", "@langchain/ollama", "ollama-ai-provider", "ollama-ai-provider-v2"},
		Go: []string{"github.com/ollama/ollama/api"}, Env: []string{"OLLAMA_HOST", "OLLAMA_BASE_URL"},
		Calls: []string{`\bChatOllama\(`, `\bOllamaEmbeddings\(`, `\bOllama\(`, `\bollama\.(?:chat|generate|embed|embeddings)\(`, `\bollama/ollama\b`, `(?:localhost|127\.0\.0\.1|ollama):11434\b`}},
	// Ollama's own cloud (#30): ollama.com/api/chat with an OLLAMA_API_KEY, and the
	// Python client's web_search / web_fetch, which always call ollama.com.
	{ID: "ollama-cloud", Name: "Ollama Cloud (ollama.com)", Kind: "llm", Env: []string{"OLLAMA_API_KEY"}, Hosts: []string{`ollama\.com`},
		Calls: []string{`\bollama\.web_(?:search|fetch)\(`}},
	{ID: "vllm", Name: "vLLM (self-hosted)", Kind: "self-hosted", Py: []string{"vllm"}, Calls: []string{`\bvllm/vllm-openai\b`}}, // LLM(model=) counts only when imported from vllm (sdkNames)
	{ID: "tgi", Name: "Text Generation Inference (self-hosted)", Kind: "self-hosted", Calls: []string{`\bhuggingface/text-generation-inference\b`}},
	{ID: "llamacpp", Name: "llama.cpp (self-hosted)", Kind: "self-hosted", Py: []string{"llama_cpp"}, Pip: []string{"llama-cpp-python"}, NPM: []string{"node-llama-cpp"},
		Calls: []string{`\bLlama\(\s*model_path`}},
	{ID: "hf-local", Name: "Hugging Face models run locally", Kind: "self-hosted",
		// langchain_huggingface embeddings / pipelines run locally; its remote
		// classes (ChatHuggingFace, HuggingFaceEndpoint) are Hugging Face calls.
		Py: []string{"transformers", "sentence_transformers", "langchain_huggingface"}, NPM: []string{"@huggingface/transformers", "@xenova/transformers"},
		Calls: []string{`\bSentenceTransformer\(`, `\bAuto\w*\.from_pretrained\(`, `\bpipeline\(\s*["']`}},
	{ID: "local", Name: "Local / self-hosted OpenAI-compatible server", Kind: "self-hosted",
		Note: "An OpenAI-compatible client pointed at localhost or a private host."},
	// Mindee reads documents and returns the fields it found, so the file leaves
	// the machine. The v2 SDK talks to api-v2.mindee.net and v1 to api.mindee.net,
	// which is the default base URL of every official SDK. Both spellings of the
	// key are in their samples.
	{ID: "mindee", Name: "Mindee", Kind: "llm",
		Py: []string{"mindee"}, Pip: []string{"mindee"}, NPM: []string{"mindee"}, Env: []string{"MINDEE_API_KEY", "MINDEE_V2_API_KEY"},
		Hosts: []string{`api\.mindee\.net`, `api-v2\.mindee\.net`}},
}

var byID = map[string]*provider{}

// lookup tables built once from the provider table.
var (
	pyIndex     = map[string]string{} // module prefix -> provider
	pipIndex    = map[string]string{} // normalized pip name -> provider
	npmIndex    = map[string]string{}
	goIndex     = map[string]string{}
	envIndex    = map[string]string{}
	hostRules   []hostRule
	vendorCalls []vendorCall
)

type hostRule struct {
	re  lineRe
	id  string
	web bool
}

type vendorCall struct {
	re   *regexp.Regexp
	id   string
	hint litHint
}

// litHint: literals one of which every match of a rule contains, so a line
// without any of them skips the regex (field test 1219 #13: the per-line rule
// regexes made Corsair's 70k-file scan run for 20 minutes). ok=false: no
// such literals, always run. fold: compare lowercased.
type litHint struct {
	lits []string
	fold bool
	ok   bool
	need need
	low  bool // lits or need read the lowercased line
}

// may reports whether line (lower: foldLine(line)) can match.
func (h litHint) may(line, lower string) bool {
	if !h.ok {
		return true
	}
	return h.any(line, lower) && h.need.in(line, lower)
}

// any reports whether line holds one of the literals.
func (h litHint) any(line, lower string) bool {
	if h.fold {
		line = lower
	}
	for _, l := range h.lits {
		if strings.Contains(line, l) {
			return true
		}
	}
	return false
}

// foldLine lowercases line for a (?i) hint. U+017F (long s) is the one
// special fold onto an ASCII letter that ToLower keeps (it maps the Kelvin
// sign to k), so it becomes s: a (?i) rule's ASCII literal is then in the
// folded line whenever the rule can match.
func foldLine(line string) string {
	if strings.Contains(line, "ſ") {
		line = strings.ReplaceAll(line, "ſ", "s")
	}
	return strings.ToLower(line)
}

func hintOf(pat string) litHint {
	re, err := syntax.Parse(pat, syntax.Perl)
	if err != nil {
		return litHint{}
	}
	h := litHint{}
	h.lits, h.ok = required(re.Simplify(), &h.fold)
	for i := range h.lits {
		if h.fold {
			h.lits[i] = strings.ToLower(h.lits[i])
		}
		for _, r := range h.lits[i] {
			if h.fold && r >= 0x80 { // a non-ASCII (?i) literal: foldLine does not cover its folds
				return litHint{}
			}
		}
	}
	h.need, _ = needOf(re.Simplify())
	h.low = h.fold || h.need.folds()
	return h
}

// required: literals one of which any match of re must contain. In a
// concatenation every part's literals qualify; the part whose shortest
// literal is longest is kept, as the rarest ("enabled" beats "ai").
func required(re *syntax.Regexp, fold *bool) ([]string, bool) {
	switch re.Op {
	case syntax.OpLiteral:
		*fold = *fold || re.Flags&syntax.FoldCase != 0
		return []string{string(re.Rune)}, true
	case syntax.OpCapture, syntax.OpPlus:
		return required(re.Sub[0], fold)
	case syntax.OpRepeat:
		if re.Min >= 1 {
			return required(re.Sub[0], fold)
		}
	case syntax.OpConcat:
		var best []string
		bestFold, bestLen := false, 0
		for _, sub := range re.Sub {
			f := false
			if l, ok := required(sub, &f); ok {
				if n := shortest(l); n > bestLen {
					best, bestFold, bestLen = l, f, n
				}
			}
		}
		*fold = *fold || bestFold
		return best, best != nil
	case syntax.OpAlternate:
		var all []string
		for _, sub := range re.Sub {
			l, ok := required(sub, fold)
			if !ok {
				return nil, false
			}
			all = append(all, l...)
		}
		return all, true
	}
	return nil, false
}

func shortest(l []string) int {
	n := len(l[0])
	for _, s := range l {
		n = min(n, len(s))
	}
	return n
}

// lineRe is a line-level regex with its literal hint: in(line, low) is line,
// or "" when line holds none of the literals, so the rule is not run on a
// line it cannot match (hosted scan perf 12-25: ~75% of CPU was regexes).
// A hinted rule needs a non-empty literal, so it never matches "".
type lineRe struct {
	*regexp.Regexp
	hint litHint
}

func hinted(pat string) lineRe {
	h := hintOf(pat)
	if !h.ok {
		panic("no literal hint: " + pat) // use regexp.MustCompile for such a rule
	}
	return lineRe{regexp.MustCompile(pat), h}
}

// in: low is foldLine(line); a rule without (?i) never reads it.
func (r lineRe) in(line, low string) string {
	if r.hint.low && low == "" {
		low = foldLine(line)
	}
	if r.hint.may(line, low) {
		return line
	}
	return ""
}

// envUpperUnderscore: every env name in the table has an upper-case letter
// or digit right before an underscore, so a line without one holds none.
var envUpperUnderscore bool

func upperUnderscore(s string) bool {
	for i := 1; i < len(s); i++ {
		if c := s[i-1]; s[i] == '_' && (c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return true
		}
	}
	return false
}

// appSignalHints[i] is the hint of appSignals[i].
var appSignalHints []litHint

func pipNorm(s string) string {
	return strings.ToLower(strings.NewReplacer("_", "-", ".", "-").Replace(s))
}

func init() {
	for i := range providers {
		p := &providers[i]
		byID[p.ID] = p
		for _, m := range p.Py {
			pyIndex[m] = p.ID
			pipIndex[pipNorm(m)] = p.ID
		}
		for _, m := range p.Pip {
			pipIndex[pipNorm(m)] = p.ID
		}
		for _, m := range p.NPM {
			npmIndex[m] = p.ID
		}
		for _, m := range p.Go {
			goIndex[m] = p.ID
		}
		for _, e := range p.Env {
			envIndex[e] = p.ID
		}
		for _, h := range p.Hosts {
			hostRules = append(hostRules, hostRule{hinted(`^` + h + `$`), p.ID, false})
		}
		for _, h := range p.Web {
			hostRules = append(hostRules, hostRule{hinted(`^` + h + `$`), p.ID, true})
		}
		for _, c := range p.Calls {
			vendorCalls = append(vendorCalls, vendorCall{regexp.MustCompile(c), p.ID, hintOf(c)})
		}
	}
	for mod, id := range pydanticAIMods { // longer than "pydantic_ai": the vendor wins (longestPrefix)
		pyIndex["pydantic_ai.models."+mod], pyIndex["pydantic_ai.providers."+mod] = id, id
	}
	for mod, id := range liveKitMods {
		if id != "" { // "": one module for several services, the call decides
			pyIndex[liveKitNS+mod], pipIndex[pipNorm(liveKitNS+mod)] = id, id
		}
	}
	for mod, id := range pipecatMods {
		if id != "" {
			pyIndex[pipecatNS+mod] = id
		}
	}
	for pkg, id := range llamaindexTS {
		npmIndex["@llamaindex/"+pkg] = id
	}
	for pkg, id := range mastraVoice {
		npmIndex["@mastra/voice-"+pkg] = id
	}
	envUpperUnderscore = true
	for e := range envIndex {
		envUpperUnderscore = envUpperUnderscore && upperUnderscore(e)
	}
	hostNeedsDot = true
	for _, r := range hostRules {
		for _, l := range r.re.hint.lits {
			hostNeedsDot = hostNeedsDot && strings.ContainsAny(l, ".:")
		}
	}
	for _, a := range appSignals {
		appSignalHints = append(appSignalHints, hintOf(a.re.String()))
	}
	for _, fm := range families {
		familyHints = append(familyHints, hintOf(fm.re.String()))
	}
	for i := range genericCalls {
		genericCalls[i].hint = hintOf(genericCalls[i].re.String())
	}
}

// longestPrefix returns the provider of the longest dotted/slashed prefix of
// name in idx ("llama_index.llms.openai" beats "llama_index").
// goVendor: the vendor of a Go import path. A major version inside the path
// (openai-go/v3/bedrock) is not part of the table's names.
func goVendor(p string) string {
	if id := longestPrefix(goIndex, goMajorRe.ReplaceAllString(p, "$1"), '/'); id != "" {
		return id
	}
	return longestPrefix(goIndex, p, '/')
}

var goMajorRe = regexp.MustCompile(`/v\d+(/|$)`)

func longestPrefix(idx map[string]string, name string, sep byte) string {
	best, id := -1, ""
	for k, v := range idx {
		if (name == k || strings.HasPrefix(name, k) && name[len(k)] == sep) && len(k) > best {
			best, id = len(k), v
		}
	}
	return id
}

// genericCall is an SDK call shape shared by several vendors. cands lists who
// can receive it (nil = any LLM in the file; the model literal decides).
type genericCall struct {
	re       *regexp.Regexp
	purpose  string
	cands    []string
	flag     string
	fileOnly bool // attribute only to a candidate imported / constructed in the same file
	lite     bool // LiteLLM-style call (LiteLLM, CrewAI LLM, DSPy LM): its model id names the vendor
	aiSDK    bool // Vercel AI SDK function: counts only in a file that imports it from "ai"
	sqlBack  bool // SQL inside a string: the flag window starts at the statement's SELECT (up to 10 lines back)
	hint     litHint
}

var vectorDBs = []string{"pinecone", "qdrant", "weaviate", "chroma-cloud", "milvus"}

var openaiCompat = []string{"openai", "azure-openai", "openrouter", "groq", "together", "fireworks", "deepseek", "xai", "perplexity", "huggingface", "mistral", "google-gemini",
	"moonshot", "dashscope", "minimax", "nebius", "siliconflow", "zhipu", "baichuan", "cerebras", "sambanova", "deepinfra", "novita", "hyperbolic",
	"aimlapi", "atlascloud", "avian", "forge", "nvidia", "github-models", "local", "ollama", "vllm", "volcengine", "inception"}

// A shape that claims data is stored at the vendor (flag set) with several
// candidate vendors is attributed only within its own file: a Google Drive
// files.create must not become an OpenAI upload because OpenAI is used elsewhere.
func gc(re, purpose string, cands []string, flag string) genericCall {
	return genericCall{re: regexp.MustCompile(re), purpose: purpose, cands: cands, flag: flag, fileOnly: flag != "" && len(cands) > 1}
}

// lite: LiteLLM-style calls. Only in files that import litellm, crewai or dspy
// (see liteImportRe), so an unrelated LLM( / completion( is never a vendor call.
func lite(re, purpose string) genericCall {
	return genericCall{re: regexp.MustCompile(re), purpose: purpose, lite: true}
}

// Order matters: the first pattern that matches a line wins.
var genericCalls = []genericCall{
	gc(`\.fine_?[tT]uning\.jobs\.create\(`, "fine-tuning", []string{"openai", "azure-openai", "together", "fireworks", "mistral"}, "fine-tune-upload"),
	gc(`\bcreate_model_customization_job\(|\bCreateModelCustomizationJobCommand\b`, "fine-tuning", []string{"bedrock"}, "fine-tune-upload"),
	gc(`\bcreate_model_invocation_job\(|\bCreateModelInvocationJobCommand\b`, "batch inference", []string{"bedrock"}, "batch-upload"),
	gc(`\.messages\.batches\.create\(`, "batch inference", []string{"anthropic"}, "batch-upload"),
	gc(`\.batches\.create\(`, "batch inference", []string{"openai", "azure-openai", "groq", "mistral", "anthropic"}, "batch-upload"),
	gc(`\.files\.create\(|\.files\.upload\(`, "file upload", []string{"openai", "azure-openai", "anthropic", "mistral", "google-gemini"}, "file-upload"),
	gc(`\.(?:beta\.)?vector_stores\.(?:create|retrieve|files|file_batches|search)\b|\.(?:beta\.)?vectorStores\.(?:create|retrieve|files|fileBatches|search)\b|\.beta\.assistants\.create\(|\.beta\.threads\.`, "assistants / provider-side storage", []string{"openai", "azure-openai"}, "provider-side-storage"),
	gc(`\.chat\.completions\.(?:create|parse|stream)\(|\.Chat\.Completions\.New(?:Streaming)?\(|\.CreateChatCompletion(?:Stream)?\(`, "chat / text generation", openaiCompat, ""),
	gc(`\.responses\.(?:create|parse|stream)\(|\.Responses\.New(?:Streaming)?\(`, "chat / text generation", []string{"openai", "azure-openai", "openrouter", "xai"}, ""),
	gc(`\.messages\.(?:create|stream|parse)\(|\.Messages\.New(?:Streaming)?\(`, "chat / text generation", []string{"anthropic", "bedrock", "google-vertex"}, ""),
	gc(`\.embeddings\.create\(|\.Embeddings\.New\(|\.CreateEmbeddings\(`, "embeddings", openaiCompat, ""),
	gc(`\.images\.(?:generate|edit|create_variation)\(|\.Images\.(?:New|Generate)\(`, "image generation", []string{"openai", "azure-openai", "xai", "together"}, ""),
	{re: regexp.MustCompile(`\.images\.create\(`), purpose: "image generation", cands: []string{"together"}, fileOnly: true}, // together-ai (npm)
	gc(`\.audio\.(?:transcriptions|translations)\.create\(|\.audio\.(?:transcribe|translate)\(`, "speech-to-text", []string{"openai", "azure-openai", "groq"}, ""),
	gc(`\.audio\.speech(?:\.create)?\(`, "text-to-speech", []string{"openai", "azure-openai", "together"}, ""),
	// ruby-openai: client.chat(parameters: {...}), client.embeddings(parameters: {...})
	gc(`\.chat\(\s*parameters:|\.chat\(\)\.create(?:_stream)?\(`, "chat / text generation", openaiCompat, ""),
	gc(`\.embeddings\(\s*parameters:|\.embeddings\(\)\.create\(`, "embeddings", openaiCompat, ""),
	// RubyLLM: the vendor comes from the model id, a provider: symbol or the configured keys.
	gc(`\bRubyLLM\.(?:chat|ask)\b\(?`, "chat / text generation", nil, ""),
	gc(`\bRubyLLM\.embed\b\(?`, "embeddings", nil, ""),
	gc(`\bRubyLLM\.paint\b\(?`, "image generation", nil, ""),
	gc(`\bRubyLLM\.transcribe\b\(?`, "speech-to-text", nil, ""),
	gc(`\.moderations\.create\(`, "content moderation", []string{"openai", "mistral"}, ""),
	gc(`\.(?:generate_content|generateContent)(?:_stream|Stream)?\(|\.GenerateContent(?:Stream)?\(`, "chat / text generation", []string{"google-vertex", "google-gemini"}, ""),
	{re: regexp.MustCompile(`\.(?:sendMessage|send_message)(?:Stream|_stream)?\(`), purpose: "chat / text generation", cands: []string{"google-vertex", "google-gemini"}, fileOnly: true},
	gc(`\.(?:embed_content|embedContent)\(|\.EmbedContent\(`, "embeddings", []string{"google-vertex", "google-gemini"}, ""),
	// AWS SDK for Rust: the same operations through the client type, bedrock::Client::converse_stream(&client) (Zed).
	gc(`\binvoke_model(?:_with_(?:response|bidirectional)_stream)?\(|(?:\.|::)converse(?:_stream)?\(|\bInvokeModel(?:WithResponseStream)?Command\b|\bConverse(?:Stream)?Command\b|\.InvokeModel(?:WithResponseStream)?\(|\.Converse(?:Stream)?\(`, "chat / text generation", []string{"bedrock"}, ""),
	gc(`\.chat\.(?:complete|complete_async|stream)\(`, "chat / text generation", []string{"mistral"}, ""),
	gc(`\.rerank\(`, "reranking", []string{"cohere", "voyage", "mixedbread"}, ""),
	gc(`\breplicate\.(?:run|stream|async_run)\(`, "model inference", []string{"replicate"}, ""),
	// Generic method names (this.chatCompletion(...)): the Hugging Face client
	// must be imported or constructed in the same file.
	{re: regexp.MustCompile(`\.(?:text_generation|textGeneration|chat_completion|chatCompletion)\(`), purpose: "chat / text generation", cands: []string{"huggingface"}, fileOnly: true},
	{re: regexp.MustCompile(`\.(?:feature_extraction|featureExtraction)\(`), purpose: "embeddings", cands: []string{"huggingface"}, fileOnly: true},
	{re: regexp.MustCompile(`\b(?:generateText|streamText|generateObject|streamObject)\(`), purpose: "chat / text generation", aiSDK: true},
	gc(`\binit_chat_model\(|\binitChatModel\(|\binit_embeddings\(|\bai\.get_model\(`, "chat / text generation", nil, ""), // vendor from "provider:model" or model_provider=; ai.get_model: the AI SDK for Python
	{re: regexp.MustCompile(`\bembed(?:Many)?\(\s*\{`), purpose: "embeddings", aiSDK: true},
	lite(`(?:\blitellm\.|^|[^.\w])a?embedding\(`, "embeddings"),
	lite(`(?:\blitellm\.|^|[^.\w])a?(?:completion|text_completion|responses)\(|\b(?:dspy\.)?LM\(|\bLLM\(|\b(?:Chat)?LiteLLM(?:ChatGenerator)?\(|\bLitellmModel\(|\bLiteLlm\(|\binstructor\.from_provider\(`, "chat / text generation"),
	// Generic store methods (upsert, query, similarity_search) exist on every
	// vector store: the vendor's client must be imported or built in the same
	// file (bench bug 2: a Qdrant or Chroma upsert is not Pinecone's).
	{re: regexp.MustCompile(`\.upsert\(|\.Upsert\(`), purpose: "vector storage", cands: vectorDBs, fileOnly: true},
	{re: regexp.MustCompile(`\b(?:similarity_search\w*|max_marginal_relevance_search|as_retriever)\(|\.query\(\s*\{?\s*(?:vector|queryVector|query_vector|topK|top_k)\b|\.search\(\s*(?:collection_name|query_vector|["'][\w-]+["']\s*,\s*\{\s*vector)`), purpose: "retrieval", cands: vectorDBs, fileOnly: true},
	// pgvector: a SQL distance search (ORDER BY embedding <=> $1::vector). The
	// window reaches back to the SELECT so a WHERE tenant filter counts.
	{re: regexp.MustCompile(`(?i)(?:embedding\w*|vector)\b[^;\n]*?(?:<=>|<->|<#>|<\+>)|(?:<=>|<->|<#>|<\+>)[^;\n]*?::vector\b`), purpose: "retrieval", cands: []string{"pgvector"}, sqlBack: true},
	gc(`\.create_feedback\(|\.createFeedback\(`, "feedback", []string{"langsmith"}, "feedback-to-vendor"),
	gc(`\blangfuse\.score\(|\.score\(\s*(?:trace_id|traceId|name)`, "feedback", []string{"langfuse"}, "feedback-to-vendor"),
}

// Model families. A model literal is attributed to the first candidate present
// in the same file (gateways first), then in the repo (vendor first), then the
// family default. "open" models have no default: a bare llama id may run locally.
type family struct {
	re    *regexp.Regexp
	name  string
	cands []string // file-level preference
	def   string
}

// seg is one "-part" of a model id after its family stem: a version number or
// a known tier word. Ids are matched whole, so arbitrary text that merely starts
// with a family name ("gpt-4o-hunter2-db-password") is never a model.
const seg = `(?:-(?:v?\d+(?:\.\d+)*(?:x\d+)?[a-z]?|mini|nano|pro|max|plus|turbo|preview|instruct|vision|audio|realtime|search|transcribe|tts|hd|codex|chat|latest|high|low|medium|thinking|reasoning|non|instant|exp|experimental|beta|lite|flash|ultra|image|images|generation|live|native|dialog|embedding|small|large|fast|deep|research|computer|use|customtools|opus|sonnet|haiku|code|light|nightly|r7b|english|multilingual|mamba|\d+k))*`

// unk: one plain lowercase word the seg list does not know, after a versioned
// stem (gpt-6-luna). ponytail: 3-10 letters, once; a tail with digits or
// several words (gpt-4o-hunter2-db-password) is still not a model id.
const unk = `(?:-[a-z]{3,10})?`

// openHosts: vendors that serve other makers' open-weight models. One of them
// in the file wins over the maker elsewhere in the repo.
var openHosts = []string{"together", "fireworks", "openrouter", "groq", "deepinfra", "baseten", "cerebras", "siliconflow", "novita", "nvidia", "huggingface", "bedrock", "ollama", "vllm"}

var families = []family{
	{regexp.MustCompile(`^(?:gpt-\d+(?:\.\d+)?o?` + seg + unk + `|gpt-oss-\d+b|gpt-(?:realtime|audio|live)-\d(?:\.\d)?(?:-mini)?|gpt-image-\d(?:\.\d)?(?:-mini|-flare|-sunburst)?|gpt-realtime-(?:translate|whisper)|chatgpt-4o-latest|o[134](?:-mini|-pro|-preview|-deep-research)(?:-high|-low|-\d{4}-\d{2}-\d{2})?|text-embedding-(?:3-small|3-large|ada-002)|dall-e-[23]|whisper-1|tts-1(?:-hd)?|(?:omni|text)-moderation-(?:latest|stable|\d{4}-\d{2}-\d{2}))$`),
		"openai", []string{"azure-openai", "openrouter", "bedrock", "openai"}, "openai"}, // gpt-oss also runs on Bedrock
	{regexp.MustCompile(`^claude-(?:\d+(?:\.\d+)*|instant|opus|sonnet|haiku|fable)` + seg + unk + `(?:@(?:\d{8}|default))?$`), "anthropic", []string{"bedrock", "google-vertex", "openrouter", "anthropic"}, "anthropic"},
	{regexp.MustCompile(`^(?:gemini-(?:\d+(?:\.\d+)*|pro|flash|ultra|nano|embedding|exp)` + seg + unk + `|text-embedding-00\d|text-multilingual-embedding-00\d|imagen-\d(?:\.\d)?` + seg + `)$`), "google", []string{"google-vertex", "openrouter", "google-gemini"}, "google-gemini"},
	{regexp.MustCompile(`^(?:command-(?:r7b|r|a|light|nightly)` + seg + `|(?:embed|rerank)-(?:english|multilingual|v\d+(?:\.\d+)?)` + seg + `)$`), "cohere", []string{"bedrock", "cohere"}, "cohere"},
	{regexp.MustCompile(`^(?:mistral-(?:large|medium|small|tiny|embed|ocr|saba)|codestral|pixtral|ministral|magistral|open-mi[sx]tral|devstral|voxtral)` + seg + `$`), "mistral", []string{"openrouter", "mistral"}, "mistral"}, // Bedrock ids carry a "mistral." prefix (bedrockModel)
	{regexp.MustCompile(`^deepseek-(?:chat|reasoner|coder|flash|r1|v\d+(?:\.\d+)*)` + seg + `$`), "deepseek", openHosts, "deepseek"},
	{regexp.MustCompile(`^grok-(?:\d+(?:\.\d+)*|beta|vision|code|imagine-(?:image|video))` + seg + unk + `$`), "xai", []string{"openrouter", "xai"}, "xai"},
	{regexp.MustCompile(`^voyage-(?:\d+(?:\.\d+)*|large|code|finance|law|multilingual|multimodal|context|lite)` + seg + `$`), "voyage", []string{"voyage"}, "voyage"},
	{regexp.MustCompile(`^sonar-(?:pro|reasoning|deep-research)` + seg + `$`), "perplexity", []string{"openrouter", "perplexity"}, "perplexity"},
	{regexp.MustCompile(`^glm-\d+(?:\.\d+)*v?` + seg + unk + `$`), "zhipu", openHosts, "zhipu"},
	{regexp.MustCompile(`^kimi-k\d+(?:\.\d+)*` + seg + unk + `$`), "moonshot", openHosts, "moonshot"},
	{regexp.MustCompile(`(?i)^minimax-m\d+(?:\.\d+)*` + seg + unk + `$`), "minimax", openHosts, "minimax"},
	{regexp.MustCompile(`(?i)^mimo-v\d+(?:\.\d+)*` + seg + unk + `$`), "xiaomi-mimo", openHosts, "xiaomi-mimo"},
	{regexp.MustCompile(`^qwen[\d.]*-(?:vl-|coder-|omni-|mt-)?(?:max|plus|flash|turbo)` + seg + `$`), "dashscope", openHosts, "dashscope"},
	{regexp.MustCompile(`(?i)^(?:(?:meta-llama|mistralai|qwen|deepseek-ai)/[\w.-]+|google/gemma[\w.-]*|microsoft/phi[\w.-]*|llama-?[234][\w.-]*-(?:instruct|chat|\d+b)[\w.-]*|mixtral-[\w.-]+|qwen[\w.-]*-(?:instruct|chat|\d+b)[\w.-]*)$`), "open", []string{"groq", "together", "fireworks", "openrouter", "replicate", "huggingface", "bedrock", "ollama", "vllm", "tgi", "llamacpp", "hf-local", "cerebras"}, ""},
	// Mixedbread's weights are open and run anywhere, so a name counts only next to its client.
	{regexp.MustCompile(`^(?:mixedbread-ai/)?(?:deepset-)?mxbai-(?:embed|rerank|wholembed)-(?:[a-z0-9]+-){0,2}v\d+(?:\.\d+)?(?:-listwise)?(?:-large-exp-preview)?$`), "mixedbread", []string{"mixedbread"}, ""},
	// StepFun's weights are open too, and "step-1" can be any step of a form: only next to its client. step-3 and step-5 alone: shortModel.
	{regexp.MustCompile(`^(?:stepaudio-\d(?:\.\d)?-[a-z]{3,8}(?:-(?:preview|stream|max))?|step-(?:\d-(?:\d+k|mini|preview)|\dv-\d+k|\d\.\d-flash(?:-\d{4})?|\do-(?:audio|vision-\d+k|turbo-vision)|\dx-(?:medium|large|edit)|image-edit-\d|router-v\d|audio-r?\d(?:\.\d)?(?:-mini)?|(?:tts|asr)-(?:\d(?:\.\d)?|mini|vivid)))$`), "stepfun", []string{"stepfun"}, ""},
	// Ids only the Together list in shutdown.go knows (stoppingModels, no pattern): other hosts and local code use the same
	// names, so they are read as models only next to a Together client.
	{regexp.MustCompile(`^together_ai/$`), "together", []string{"together"}, ""},
	{regexp.MustCompile(`^groq/$`), "groq", []string{"groq"}, ""},                            // the same for Groq's list
	{regexp.MustCompile(`^cerebras/$`), "cerebras", []string{"cerebras"}, ""},                // and for Cerebras'
	{regexp.MustCompile(`^voyage/rerank-$`), "voyage-rerank", []string{"voyage"}, ""},        // and for Voyage's rerankers: "rerank-2" alone names nobody
	{regexp.MustCompile(`^elevenlabs/$`), "elevenlabs", []string{"elevenlabs"}, ""},          // and for ElevenLabs' list
	{regexp.MustCompile(`^assemblyai/$`), "assemblyai", []string{"assemblyai"}, ""},          // and for AssemblyAI's
	{regexp.MustCompile(`^azure-openai/$`), "azure-openai", []string{"azure-openai"}, ""},    // and for the names only Azure and
	{regexp.MustCompile(`^google-vertex/$`), "google-vertex", []string{"google-vertex"}, ""}, // Vertex AI have: Phi-4, chat-bison
	{regexp.MustCompile(`^mistral/glm-$`), "mistral-glm", []string{"mistral"}, ""},           // and for the GLM models Mistral hosted
}

// bedrockModel: "anthropic.claude-3-haiku-20240307-v1:0" or a cross-region
// inference profile "eu.anthropic.claude-...". Group 1 is the geo prefix.
// Newer ids drop the -vN suffix ("zai.glm-4.7-flash", "openai.gpt-oss-120b-1:0");
// those need a hyphen and a digit, so "openai.types" or "meta.description" is
// never a model (QA F2). Claude and Nova ids dropped it too ("anthropic.claude-opus-4-7").
var bedrockModel = regexp.MustCompile(`^(?:(us|eu|apac|global|us-gov|au|ca|jp)\.)?(?:anthropic\.claude-[\w.:-]*\d[\w.:-]*|amazon\.(?:nova|titan)-[\w.:-]*\d[\w.:-]*|(?:anthropic|amazon|meta|cohere|mistral|ai21|deepseek|qwen|openai|writer|stability|twelvelabs)\.[\w.:-]+-v\d[\w.:-]*|deepseek\.v3\.\d|(?:zai|moonshot|moonshotai|minimax|qwen|deepseek|openai|mistral|meta|google|nvidia)\.[a-z][\w.]*-[\w.:-]*\d[\w.:-]*)$`)

// routePrefix: "<router>/<model>" ids (LiteLLM, OpenRouter, Fireworks). A prefix
// naming a gateway attributes the model to that gateway; a vendor prefix only
// names the family.
var routePrefix = map[string]string{
	"bedrock": "bedrock", "bedrock_converse": "bedrock", "vertex_ai": "google-vertex", "azure": "azure-openai", "azure_ai": "azure-openai",
	"groq": "groq", "together_ai": "together", "fireworks_ai": "fireworks", "openrouter": "openrouter", "replicate": "replicate",
	"togetherai": "together", "fireworks-ai": "fireworks", // Mastra and models.dev
	"huggingface": "huggingface", "mistral": "mistral", "cohere": "cohere", "cohere_chat": "cohere", "gemini": "google-gemini",
	"deepseek": "deepseek", "xai": "xai", "x-ai": "xai", "perplexity": "perplexity", "voyage": "voyage", "accounts": "fireworks",
	"typesafe-ai": "typesafe-ai", // with a jev model only (jevRe)
}

// jevRe: TypeSafe AI's own evaluation models ("typesafe-ai/jev", dub's link
// check): the id names the vendor that gets the data.
// ponytail: counted only behind the "typesafe-ai/" prefix; a bare "jev"
// string is too short to be a model id by itself. A string id goes through
// the AI SDK's default provider (the Vercel AI Gateway unless the app sets
// another) on its way to TypeSafe AI; the call is not put on the gateway's row.
var jevRe = regexp.MustCompile(`^jev(?:-\d+(?:\.\d+)*)?$`)

var vendorPrefixFamily = map[string]string{"openai": "openai", "anthropic": "anthropic", "google": "google"}

// litePrefix: LiteLLM "provider/model" prefixes. In a LiteLLM / CrewAI / DSPy
// call the prefix is the vendor that receives the request (not a gateway).
var litePrefix = map[string]string{
	"openai": "openai", "text-completion-openai": "openai", "anthropic": "anthropic", "gemini": "google-gemini",
	"vertex_ai": "google-vertex", "vertex_ai_beta": "google-vertex", "bedrock": "bedrock", "bedrock_converse": "bedrock",
	"azure": "azure-openai", "azure_ai": "azure-openai", "azure_text": "azure-openai", "groq": "groq", "mistral": "mistral",
	"codestral": "mistral", "cohere": "cohere", "cohere_chat": "cohere", "together_ai": "together", "fireworks_ai": "fireworks",
	"openrouter": "openrouter", "deepseek": "deepseek", "xai": "xai", "perplexity": "perplexity", "huggingface": "huggingface",
	"replicate": "replicate", "voyage": "voyage", "cerebras": "cerebras", "sambanova": "sambanova", "deepinfra": "deepinfra",
	"nvidia_nim": "nvidia", "ai21": "ai21", "ai21_chat": "ai21", "dashscope": "dashscope", "moonshot": "moonshot",
	"nebius": "nebius", "novita": "novita", "hyperbolic": "hyperbolic", "github": "github-models", "ollama": "ollama",
	"ollama_chat": "ollama", "hosted_vllm": "vllm", "vllm": "vllm", "llamafile": "local", "lm_studio": "local",
	// 12-28, names from LlmProviders in LiteLLM's types/utils.py
	"jina_ai": "jina", "zai": "zhipu", "baseten": "baseten", "sagemaker": "sagemaker", "sagemaker_chat": "sagemaker", "volcengine": "volcengine",
	"modelscope": "modelscope", "inception": "inception", "v0": "v0", "watsonx": "ibm-watsonx", "watsonx_text": "ibm-watsonx", "deepgram": "deepgram",
	"elevenlabs": "elevenlabs", "assemblyai": "assemblyai", "github_copilot": "github-copilot", "snowflake": "snowflake-cortex", "meta_llama": "meta-llama",
	"stability": "stability", "cometapi": "cometapi", "aiml": "aimlapi", "oci": "oci-genai", "vercel_ai_gateway": "vercel-ai-gateway", "edenai": "edenai",
	"minimax": "minimax", "cloudflare": "cloudflare-ai", "runwayml": "runway", "black_forest_labs": "bfl", "fal_ai": "fal",
}

// liteVendor: the vendor a LiteLLM-style model id goes to. "anthropic/claude-x"
// -> anthropic; a bare "gpt-4o" / "claude-x" -> the family's vendor. ponytail:
// a bare Gemini id is left unresolved (LiteLLM sends it to Vertex AI, CrewAI's
// native provider to the Gemini API).
func liteVendor(lit string) string {
	if !modelCharset.MatchString(lit) || keyRe.MatchString(lit) {
		return ""
	}
	if pre, rest, ok := strings.Cut(lit, "/"); ok {
		if id := litePrefix[pre]; id != "" && !tokenish.MatchString(rest) && modelWordRe.MatchString(rest) {
			return id
		}
		return ""
	}
	fam, ok := classifyBare(lit)
	if !ok || fam == "google" {
		return ""
	}
	for _, fm := range families {
		if fm.name == fam {
			return fm.def
		}
	}
	return ""
}

// langchain_litellm, llama_index.llms.litellm and Haystack's litellm generator hand the same ids to LiteLLM.
var liteImportRe = hinted(`^\s*(?:from|import)\s+(?:litellm|crewai|dspy|instructor|agents\.extensions\.models\.litellm_\w+|google\.adk\.models\.lite_llm|langchain_litellm|llama_index\.llms\.litellm|haystack_integrations\.components\.generators\.litellm)\b`)

// Line-level patterns.
var (
	pyImportRe = hinted(`^\s*(?:from\s+([\w.]+)\s+import\b|import\s+([\w.]+(?:\s*,\s*[\w.]+)*))`)
	jsImportRe = hinted(`(?:\bfrom\s*|\brequire\(\s*|\bimport\(\s*|^\s*import\s+)["']([^"'\s]+)["']`)
	goImportRe = hinted(`^\s*(?:import\s+)?(?:[\w.]+\s+)?"([\w.-]+\.[\w-]+(?:/[\w.@-]+)+)"\s*(?://.*)?$`)
	goModRe    = regexp.MustCompile(`^\s*(?:require\s+)?([\w.-]+\.[\w-]+(?:/[\w.-]+)+)\s+v\d`)
	// npmDepRe: one "name": "value" pair anywhere on a line. A compact or
	// minified package.json puts several on a line, so every pair counts; the
	// value is captured too because a "file:" or "link:" one is a dependency on a
	// local folder ("file:../jsbrains/smart-chat-model"). A pair written inside a
	// script or a description is text, not a declaration: jsonStringsOutside tells
	// the two apart (#20).
	npmDepRe = regexp.MustCompile(`"(@?[\w.-]+(?:/[\w.-]+)?)"\s*:\s*"([^"]*)"`)
	// aiNameRe: a package name that says it is AI code (smart-chat-model, llm_adapter).
	aiNameRe    = regexp.MustCompile(`(?i)(?:^|[-_./@])(?:llms?|ai|gpt|chat|models?|embeddings?|copilot|agents?)(?:$|[-_.])`)
	reqLineRe   = regexp.MustCompile(`^\s*([A-Za-z][\w.-]*)`)
	pyprojDepRe = regexp.MustCompile(`["']([A-Za-z][\w.-]*)\s*(?:\[[^\]]*\])?\s*(?:[<>=!~;"']|$)|^\s*([A-Za-z][\w.-]*)\s*=`)
	urlRe       = hinted(`(?i)\b(https?|wss?)://([a-z0-9][a-z0-9.-]*\.[a-z]{2,})([^\s"'\x60]*)`)
	urlModelRe  = regexp.MustCompile(`/(?:models|deployments)/([\w.@-]+)`)
	// literalRe takes empty and one-letter strings too, so the quotes after
	// them stay paired ({ name: "a", model: "gpt-5" }); literalsAt drops those.
	literalRe  = regexp.MustCompile("\"([^\"\\\\\\n]{0,160})\"|'([^'\\\\\\n]{0,160})'|`([^`\\\\\\n]{0,160})`")
	cfgValueRe = regexp.MustCompile(`[:=]\s*([\w./:@-]{2,160})\s*(?:#.*)?$`)
	// regionRe: group 1 the key (AI_GATEWAY_BEDROCK_REGION), group 2 the region,
	// also behind a default (z.string().default("us-east-1"), ?? "x", getenv("K", "x")).
	regionRe    = hinted(`(?i)\b((?:\w+_)?(?:region(?:_?name)?|aws_?region|location))["']?\s*[:=]\s*(?:[^"'\n,;]{0,60}?(?:\.default\(|\?\?|\|\||\bor\b)\s*|[\w.$]*(?:getenv|Getenv|get)\(\s*["'][^"']*["']\s*,\s*)?["']([a-z]{2,}(?:-[a-z]+)+-?\d+)["']`)
	zdrRe       = hinted(`(?i)data_collection["']?\s*[:=]\s*["']deny|\bzdr["']?\s*[:=]\s*true|(?:zero_?data_?retention|zeroDataRetention)["']?\s*[:=]\s*(?:true|True|1)\b`)
	filePurpose = regexp.MustCompile(`\bpurpose["']?\s*[:=]\s*["'](fine-tune|batch|assistants|vision|user_data|evals)["']`)
	// traceAttrRe: prompts or outputs put on a trace span (Langfuse / OpenTelemetry
	// GenAI attributes), or AI SDK / Sentry telemetry that records them (QA C4, T3).
	traceAttrRe = hinted(`\blangfuse\.observation\.(?:input|output)\b|\bgen_ai\.(?:prompt|completion|input\.messages|output\.messages|request\.messages|response\.text|system_instructions)\b|\brecord(?:Inputs|Outputs)["']?\s*:\s*true\b|\binclude_prompts\s*=\s*True\b|\bexperimental_telemetry\s*:\s*\{\s*isEnabled\s*:\s*true\b`)
	promptLogRe = hinted(`(?i)\b(?:logger|logging|log|console|slog|logrus|zap|fmt\.(?:print|fprint|sprint)\w*|log\.print\w*)(?:\.\w+)?\s*\((.*)`)
	promptVarRe = regexp.MustCompile(`(?i)(?:^|[^\w.])(prompt|prompts|messages|user_input|user_prompt|system_prompt|input_text|completion|response\.choices|response\.content|resp\.choices)\b`)
	storeRe     = regexp.MustCompile(`(?i)["']?\bstore["']?\s*[:=]\s*(?:[\w.]*\()?(false|true)\b`)
	userRe      = regexp.MustCompile(`(?i)["']?\b(?:user|user_id|userId|safety_identifier|safetyIdentifier|end_user_id)["']?\s*[:=]\s*[^\s,)]`)
	streamRe    = regexp.MustCompile(`(?i)["']?\bstream["']?\s*[:=]\s*true\b|[sS]tream\w*\(`)
	toolsRe     = regexp.MustCompile(`(?i)["']?\b(?:tools|functions|tool_choice|toolChoice|function_call|toolConfig)["']?\s*[:=]\s*(\S{0,9})`)
	fileInputRe = regexp.MustCompile(`(?i)image_url|input_image|input_file|["']type["']\s*:\s*["'](?:image|document|file)["']|inline_?data|\bfile_id\b|mime_?type|base64`)
	tenantRe    = regexp.MustCompile(`(?i)\b(?:tenant|org|organization|workspace|account|customer)_?id\b|\bnamespace["']?\s*[:=]|\b(?:tenant|org)Id\b`)
	noApproval  = regexp.MustCompile(`(?i)require_?approval["']?\s*[:=]\s*["']never["']`)
	// Provider-format API keys. Only the key TYPE is ever reported, never the value.
	keyRe = hinted(`\b(?:sk-(?:proj-|ant-|svcacct-)?[A-Za-z0-9_-]{32,}|gsk_[A-Za-z0-9]{40,}|AIza[0-9A-Za-z_-]{35}|r8_[A-Za-z0-9]{30,}|hf_[A-Za-z0-9]{30,}|pcsk_[A-Za-z0-9_]{40,}|xai-[A-Za-z0-9]{40,})\b`)
	// Consumer (non-API) AI endpoints and unofficial clients: not covered by API terms.
	consumerRe = hinted(`(?i)\b(?:chatgpt\.com/backend-api|chat\.openai\.com|claude\.ai/api|gemini\.google\.com|bard\.google\.com)|^\s*(?:from|import)\s+(?:g4f|revChatGPT|bardapi|gemini_webapi)\b`)
)

// appSignal is an application-level fact (not a vendor): redaction, key
// storage, MCP, kill switches, output sinks... aiOnly limits it to files that
// already reference an AI provider, to keep precision.
type appSignal struct {
	kind     string
	re       *regexp.Regexp
	aiOnly   bool
	codeOnly bool
}

var appSignals = []appSignal{
	{"redaction", regexp.MustCompile(`(?i)\b(?:redact\w*|anonymi[sz]e\w*|scrub\w*|deidentif\w*|pseudonymi[sz]e\w*|(?:mask|strip|remove)_?(?:pii|email|phone|sensitive)\w*)\s*\(|\bpresidio_(?:analyzer|anonymizer)\b|\bscrubadub\b`), true, true},
	{"secret-manager", regexp.MustCompile(`(?i)\bsecretsmanager\b|@aws-sdk/client-secrets-manager|SecretManagerServiceClient|\baccess_secret_version\b|\bget_secret_value\b|GetSecretValueCommand|azure\.keyvault|@azure/keyvault-secrets|\bhvac\.Client\b|\bdoppler\b|\b1password\b`), false, true},
	{"mcp", regexp.MustCompile(`@modelcontextprotocol/(?:sdk|client|server|core)\b|^\s*(?:from\s+mcp(?:\.\w+)*\s+import|import\s+mcp\b)|github\.com/mark3labs/mcp-go|github\.com/modelcontextprotocol/go-sdk|"mcpServers"|\bmcp_servers\b|["']type["']\s*:\s*["']mcp["']|\bMultiServerMCPClient\(|\bMCPServer\w*\(|\bFastMCP\(|\bdefine_mcp\(|langchain_mcp_adapters|\bMCPClient\(|\b(?:experimental_)?createMCPClient\(|["'\x60]https?://[^"'\s\x60]*/mcp/?["'\x60]|["'\x60]https?://[^/"'\s\x60]+/mcp/[^"'\s\x60]*["'\x60]`), false, false}, // the last: an MCP server below /mcp, which scanFile drops as a URL (run 8 X3)
	{"tool-definition", regexp.MustCompile(`^\s*@(?:tool|function_tool|mcp\.tool|server\.tool|app\.tool)\b|\.bind_?[tT]ools\(|\bcreate_react_agent\(|\bcreate_(?:deep_)?agent\(|\bdefine_deep_agent\(|\bAgentExecutor\(|\bFunctionTool(?:\.from_defaults)?\(|\.from_tools\(|\bStructuredTool\b|\btools\s*[:=]\s*\[\s*[^\]\s]|\btools:\s*\{\s*\w+\s*(?:,|\}|:\s*\w+\()|\btool\(\s*\{|\bactiveTools\b|\bfunction_?[dD]eclarations\b|["']type["']\s*:\s*["']function["']`), true, true},
	{"kill-switch", regexp.MustCompile(`(?i)\b(?:(?:enable|disable)_?(?:ai|llm|gpt|openai|anthropic|genai|copilot)(?:_?features?)?|(?:ai|llm|gpt|genai|copilot)[_.-]?(?:features?[_.-]?)?(?:enabled|disabled|kill_?switch)|is_?ai_?enabled|aiEnabled|isAIEnabled|llmEnabled)\b` +
		// QA F6: AI_GATEWAY_ENABLED, DASHBOARD_AGENT_ENABLED, aiGatewayEnabled, and
		// an early return on a missing AI key (if (!env.OPENAI_API_KEY)). Case-sensitive
		// so EMAIL_ENABLED / detailEnabled stay out.
		`|(?-i:\b(?:[A-Z0-9]+_)*(?:AI|LLM|GPT|GENAI|AGENT|COPILOT)(?:_[A-Z0-9]+)*_(?:ENABLED|DISABLED)\b|\b[a-z]*(?:ai|Ai|AI|llm|Llm|agent|Agent)(?:[A-Z][a-z0-9]*)*(?:Enabled|Disabled)\b|\bif\s*\(?\s*(?:!\s*|not\s+)[\w.]*(?:OPENAI|ANTHROPIC|GEMINI|GOOGLE_AI|MISTRAL|COHERE|GROQ|XAI|DEEPSEEK|AI)_API_KEY\b)`), false, false},
	{"unsafe-output-sink", regexp.MustCompile(`dangerouslySetInnerHTML|\.innerHTML\s*=|\bv-html\b|\beval\(|\bnew Function\(|\bmark_safe\(|\btemplate\.HTML\(|\bshell\s*=\s*True\b|(?:^|[^.\w])exec\(`), true, true},
	{"audit-log", regexp.MustCompile(`(?i)\baudit_?\w*\s*[.(]`), true, true},
	{"approval-gate", regexp.MustCompile(`(?i)\b(?:human_in_the_loop|interrupt_before|interrupt_after|needs_?approval|requires?_?approval|approval_required|needsApproval)\b`), false, true},
	{"system-prompt", regexp.MustCompile(`(?i)["']role["']\s*:\s*["']system["']|\brole:\s*["']system["']|\bSystemMessage\(|\bsystem_instruction\b|\bsystemInstruction\b|\bsystem\s*=\s*(?:f?["']|\w)|\bsystem:\s*["'\x60]`), true, true},
	{"routing", regexp.MustCompile(`\bRouter\(\s*model_list|\bfallbacks["']?\s*[:=]|\bfallback_?models?["']?\s*[:=]`), false, false},
	// A per-customer LLM key / connection store: an identifier naming a table,
	// model or field of keys or connections (matched with string literals
	// removed), not one LLM_API_KEY setting and never a word such as "BYOK".
	{"llm-key-store", regexp.MustCompile(`(?i)\b(?:organization|org|tenant|customer|user|workspace|team|project)?_?llm_?(?:api_?keys|connections?)\b|\b(?:ai|model|llm)_?provider_?(?:api_?)?(?:keys|credentials|connections)\b|\b(?:customer|tenant|user|workspace|org|organization|team)_?(?:llm|openai|anthropic)_?(?:api_?)?keys?\b`), false, true},
	{"eval", regexp.MustCompile(`(?i)\b(?:promptfoo|deepeval|ragas|openai\.evals|langsmith\.evaluation|braintrust)\b`), false, false},
}

// promptFieldRe finds a prompt being built from a template; promptInterp pulls
// the interpolated expressions out of it (AI-14).
var (
	promptAssignRe = hinted(`(?i)\b\w*(?:prompt|content|instructions?|system|query|template|message)\w*["']?\s*[:=]\s*(?:f["']|f"""|\x60)`)
	pyInterpRe     = regexp.MustCompile(`\{([A-Za-z_][\w.]{0,60})[^{}]*\}`)
	jsInterpRe     = regexp.MustCompile(`\$\{\s*([A-Za-z_$][\w.$]*)[^}]*\}`)
)

var dataCats = []struct {
	re    *regexp.Regexp
	label string
}{
	{regexp.MustCompile(`(?i)e_?mail`), "email addresses"},
	{regexp.MustCompile(`(?i)phone`), "phone numbers"},
	{regexp.MustCompile(`(?i)patient|diagnos|medical|health|clinical`), "health information"},
	{regexp.MustCompile(`(?i)\bssn\b|passport|national_?id|tax_?id`), "government identifiers"},
	{regexp.MustCompile(`(?i)credit_?card|card_?number|\biban\b|payment`), "payment data"},
	{regexp.MustCompile(`(?i)resume|candidate|applicant`), "HR / candidate data"},
	{regexp.MustCompile(`(?i)transcript|audio|recording|voice`), "audio / transcripts"},
	{regexp.MustCompile(`(?i)image|photo|screenshot|picture`), "images"},
	{regexp.MustCompile(`(?i)document|\bpdf\b|attachment|file_?content|\bdocs?\b`), "documents / files"},
	{regexp.MustCompile(`(?i)chat_?history|conversation|\bhistory\b`), "conversation history"},
	{regexp.MustCompile(`(?i)source_?code|\bdiff\b|snippet|\bcode\b`), "source code"},
	{regexp.MustCompile(`(?i)ticket|support_?request`), "support tickets"},
	{regexp.MustCompile(`(?i)customer|account_?name|company`), "customer business data"},
	{regexp.MustCompile(`(?i)messages|prompt|user_?input|query|question|contents?\b`), "user prompts / messages"},
}

var (
	depArrayRe    = regexp.MustCompile(`^(?:dependencies|requires)\s*=\s*\[`)
	importNamesRe = regexp.MustCompile(`\bimport\s+\(?\s*([\w\s,]+)`)
	// carrierCtorRe: SDK clients that default to their own vendor but take a
	// base URL. Group 1 is the constructor name.
	// OpenAIProvider / AnthropicProvider: Pydantic AI's, only when imported from
	// pydantic_ai (a repo's own OpenAIProvider class is common; #40).
	carrierCtorRe = hinted(`\b(?:new\s+)?(?:Async)?(OpenAI|Anthropic|ChatOpenAI|OpenAIEmbeddings|ChatAnthropic|createOpenAI|createAnthropic|OpenAILike|createOpenAICompatible|OpenAIProvider|AnthropicProvider|OpenAIChatCompletionClient|OpenAIChatCompletion)(?:\(|::Client\.new\b\(?)`)
	// openaiModBaseRe: module-level redirect of the legacy openai client.
	openaiModBaseRe = hinted(`\bopenai\.(?:api_base|base_url)\s*=\s*`)
	modelProviderRe = hinted(`\bmodel_provider\s*=\s*["'](\w+)["']`)
	baseArgRe       = regexp.MustCompile(`(?i)\b(?:base_?url|openai_api_base|api_base|api_base_url|openai_base_url|anthropic_api_url|uri_base)\b["']?\s*(?:=>|[:=])\s*`)
	hostPortRe      = regexp.MustCompile(`(?i)\b(?:https?|wss?)://([a-z0-9][a-z0-9.-]*)(?::(\d+))?`)
	nullishRe       = regexp.MustCompile(`^(?:None|null|undefined|NOT_GIVEN|nil|\[\]|\{\})`)
	// modelWordRe: what follows a router prefix must name a model family.
	modelWordRe = regexp.MustCompile(`(?i)llama|mistral|mixtral|qwen|gemma|phi-?\d|deepseek|claude|gpt|gemini|command|kimi|glm|\byi-|falcon|nemotron|grok|sonar|jamba|titan|nova|olmo|starcoder|wizard|vicuna|hermes|solar|minimax|ernie|baichuan|internlm|bge|\be5-|whisper|flux|sdxl|stable-diffusion|embed|rerank|codestral|pixtral|ministral|magistral|\bo[134]-|dall-e|moonshot|doubao|hunyuan|granite|arctic|nomic|voyage|cohere|\baya\b|reka|sora|veo|imagen|dbrx|mpt-`)
)

// lcPrefix: LangChain init_chat_model "provider:model" prefixes.
var lcPrefix = map[string]string{
	"openai": "openai", "anthropic": "anthropic", "google_genai": "google-gemini", "google_vertexai": "google-vertex",
	"google_anthropic_vertex": "google-vertex", "bedrock": "bedrock", "bedrock_converse": "bedrock", "azure_openai": "azure-openai",
	"groq": "groq", "mistralai": "mistral", "fireworks": "fireworks", "together": "together", "ollama": "ollama",
	"deepseek": "deepseek", "xai": "xai", "perplexity": "perplexity", "cohere": "cohere", "huggingface": "huggingface",
	"openrouter": "openrouter", "nvidia": "nvidia", "baseten": "baseten",
}

// hostPrefix: the hosts of other makers' models that LangChain, Pydantic AI, the AI SDK's provider registry ("togetherai:")
// and Puter put before the maker's id, see hostedVendor.
var hostPrefix = map[string]string{
	"together": "together", "togetherai": "together", "groq": "groq", "fireworks": "fireworks", "openrouter": "openrouter",
	"huggingface": "huggingface", "nvidia": "nvidia", "baseten": "baseten", "deepinfra": "deepinfra",
}

// pydanticAIMods: Pydantic AI's per-vendor model and provider modules
// (pydantic_ai.providers.anthropic -> AnthropicProvider). Its "google" module
// serves both Google APIs; vertexai=True drops the Gemini API call (vertexRedirRe).
var pydanticAIMods = map[string]string{
	"openai": "openai", "anthropic": "anthropic", "groq": "groq", "mistral": "mistral", "cohere": "cohere", "bedrock": "bedrock",
	"deepseek": "deepseek", "openrouter": "openrouter", "together": "together", "fireworks": "fireworks", "grok": "xai", "xai": "xai",
	"azure": "azure-openai", "huggingface": "huggingface", "cerebras": "cerebras", "ollama": "ollama", "moonshotai": "moonshot",
	"google": "google-gemini", "google_gla": "google-gemini", "gemini": "google-gemini", "google_vertex": "google-vertex",
}

// llamaindexTS: LlamaIndex.TS per-vendor packages (@llamaindex/mistral), #58.
// Not @llamaindex/openai (its OpenAI class also serves Azure; the constructor
// rule places it) nor @llamaindex/huggingface (local and hosted classes).
var llamaindexTS = map[string]string{
	"anthropic": "anthropic", "mistral": "mistral", "groq": "groq", "google": "google-gemini", "ollama": "ollama", "deepseek": "deepseek",
	"fireworks": "fireworks", "together": "together", "replicate": "replicate", "perplexity": "perplexity", "deepinfra": "deepinfra",
	"cohere": "cohere", "voyage-ai": "voyage", "jinaai": "jina", "xai": "xai",
}

// pydPrefix: Pydantic AI "provider:model" ids (Agent("anthropic:claude-sonnet-4-5")).
var pydPrefix = map[string]string{
	"openai": "openai", "openai-chat": "openai", "openai-responses": "openai", "anthropic": "anthropic", "google-gla": "google-gemini", "google": "google-gemini", // google: Gemini API unless Vertex env is set (#69)
	"google-vertex": "google-vertex", "groq": "groq", "mistral": "mistral", "cohere": "cohere", "bedrock": "bedrock",
	"deepseek": "deepseek", "grok": "xai", "huggingface": "huggingface", "cerebras": "cerebras", "moonshotai": "moonshot",
	"openrouter": "openrouter", "together": "together", "fireworks": "fireworks",
}

// mastraPrefix: Mastra model-router provider ids (models.dev names), #67.
var mastraPrefix = map[string]string{
	"openai": "openai", "anthropic": "anthropic", "google": "google-gemini", "google-vertex": "google-vertex", "groq": "groq",
	"mistral": "mistral", "xai": "xai", "deepseek": "deepseek", "openrouter": "openrouter", "togetherai": "together",
	"fireworks-ai": "fireworks", "cerebras": "cerebras", "perplexity": "perplexity", "deepinfra": "deepinfra", "cohere": "cohere",
}

// mastraVendor: the vendor of a Mastra "provider/model" id; "" when it is not one.
func mastraVendor(lit string) string {
	pre, rest, ok := strings.Cut(lit, "/")
	if !ok || mastraPrefix[pre] == "" || !modelCharset.MatchString(lit) || tokenish.MatchString(rest) || !modelWordRe.MatchString(rest) {
		return ""
	}
	return mastraPrefix[pre]
}

// pydPrefixRe: the provider put in front of a model from elsewhere, f"openai:{model_str}".
var pydPrefixRe = regexp.MustCompile(`^([a-z-]+):\{\w*(?i:model)\w*\}$`)

// modelSettingRe: the code before a model id that is the default of a setting:
// model: str = "x", MODEL = "x", llm_model: str = Field(default="x"),
// os.getenv("MODEL", "x"), add_argument("--model", default="x"). Not a keyword
// argument (count(text, model="x")) and not an embedding or speech model.
var modelSettingRe = regexp.MustCompile(`(?i)(?:^\s*(?:self\.)?(?:(?:default|llm|chat|ai|main|manager|agent|completion|litellm)_)*model(?:_name|_id)?\s*(?::\s*[^=]+)?=\s*(?:\w+\(\s*(?:default\s*=\s*)?|os\.(?:getenv|environ\.get)\(\s*["']\w+["']\s*,\s*)?|(?:add_argument|option)\(\s*["']--(?:llm-)?model(?:-name)?["'].*\bdefault\s*=\s*)$`)

// kwargLineRe: an argument on a line of its own in a call, model="x", (a setting ends the line or has a type).
var kwargLineRe = regexp.MustCompile(`^\s*\w+\s*=\s*["'][^"']*["']\s*[,)]`)

// pydVendor: the vendor of a Pydantic AI "provider:model" id; "" when it is not one.
func pydVendor(lit string) string {
	pre, rest, ok := strings.Cut(lit, ":")
	if !ok || pydPrefix[pre] == "" {
		return ""
	}
	if strings.Contains(rest, "/") {
		return hostedVendor(lit)
	}
	if _, bare := classifyBare(rest); bare || looksRouted(rest) {
		return pydPrefix[pre]
	}
	return ""
}

// lcSplitRe: a model loader that passes a provider variable to init_chat_model
// / initChatModel (LangGraph's load_chat_model splits "provider/model" ids).
var lcCallRe = regexp.MustCompile(`\binit_chat_model\(|\binit_embeddings\(`)

var lcSplitRe = regexp.MustCompile(`\bmodel_?[pP]rovider\s*[=:]\s*[A-Za-z_]\w*\s*[,)}]`)

// lcVendor: the vendor of a LangChain model id, "provider:model" (or, with a
// load_chat_model helper, "provider/model"); "" when it is not one.
func lcVendor(lit string, slash bool) string {
	pre, rest, ok := strings.Cut(lit, ":")
	if lcPrefix[pre] != "" && strings.Contains(rest, "/") {
		return hostedVendor(lit)
	}
	if !ok && slash {
		pre, rest, ok = strings.Cut(lit, "/")
	}
	if !ok || lcPrefix[pre] == "" || strings.Contains(rest, "/") {
		return ""
	}
	if _, bare := classifyBare(rest); bare || looksRouted(rest) {
		return lcPrefix[pre]
	}
	return ""
}

// vendorPrefixes: "vendor/model" ids as used by gateways (Vercel AI Gateway,
// OpenRouter). They name the model's maker, not who receives the data.
var vendorPrefixes = map[string]bool{
	"openai": true, "anthropic": true, "google": true, "deepseek": true, "xai": true, "x-ai": true, "mistral": true,
	"mistralai": true, "cohere": true, "perplexity": true, "meta": true, "meta-llama": true, "alibaba": true, "qwen": true,
	"amazon": true, "moonshotai": true, "zai": true, "z-ai": true, "inception": true, "morph": true, "vercel": true, "typesafe": true,
}

// gateways receive the data for every model they route.
var gateways = []string{"vercel-ai-gateway", "openrouter"}

// resellers serve other makers' models, closed ones too, under their own terms and end dates. A model in a file that
// sends to one is asked for there, not at a maker the repo calls somewhere else. Cloudflare is not in the list: its
// gateway passes the call on to the maker's own API.
var resellers = []string{"ai302", "aihubmix", "aimlapi", "anspire", "api2d", "apipie", "cometapi", "edenai", "github-copilot", "github-models",
	"opencode-zen", "ppio", "ppq", "requesty", "tetrate", "venice", "x6ai"}

// skConnector: a Semantic Kernel C# connector registration on vendor v
// (AddOpenAIChatCompletion, AddGoogleAIGeminiChatCompletion,
// AddAzureOpenAITextEmbeddingGeneration), #59.
func skConnector(v string) string {
	return `\bAdd` + v + `(?:(?:Gemini)?ChatCompletion|TextEmbeddingGeneration|EmbeddingGeneration|EmbeddingGenerator|TextToImage|AudioToText|TextToAudio)\(`
}

// classProvider maps a class imported from a framework (LlamaIndex,
// LangChain) to its vendor: "Replicate", "ChatOpenAI", "OpenAIEmbedding".
func classProvider(cls string) string {
	switch cls { // sentence-transformers and LlamaIndex's HuggingFaceLLM run in-process: only the weights come from the Hub (report-50, #57)
	case "HuggingFaceEmbeddings", "HuggingFaceEmbedding", "HuggingFaceBgeEmbeddings", "HuggingFaceInstructEmbeddings", "HuggingFaceLLM":
		return "hf-local"
	}
	n := strings.TrimPrefix(cls, "Chat")
	// Haystack components first: OpenAIChatGenerator, OpenAIDocumentEmbedder (#66).
	for _, suf := range []string{"Generator", "TextEmbedder", "DocumentEmbedder", "Embeddings", "Embedding", "MultiModal", "LLM", "Chat"} {
		n = strings.TrimSuffix(n, suf)
	}
	return map[string]string{
		"OpenAI": "openai", "Anthropic": "anthropic", "Replicate": "replicate", "Bedrock": "bedrock", "BedrockConverse": "bedrock",
		"Cohere": "cohere", "Gemini": "google-gemini", "GoogleGenAI": "google-gemini", "GoogleGenerativeAI": "google-gemini",
		"Vertex": "google-vertex", "VertexAI": "google-vertex", "MistralAI": "mistral", "Groq": "groq", "Together": "together",
		"TogetherAI": "together", "Fireworks": "fireworks", "OpenRouter": "openrouter", "AzureOpenAI": "azure-openai",
		"Perplexity": "perplexity", "HuggingFaceInferenceAPI": "huggingface", "HuggingFaceEndpoint": "huggingface",
		"Ollama": "ollama", "DeepSeek": "deepseek", "Voyage": "voyage", "VoyageAI": "voyage", "XAI": "xai", "HuggingFace": "huggingface",
		"NVIDIA": "nvidia", "Cerebras": "cerebras", "GigaChat": "gigachat", "Netmind": "netmind", "Nomic": "nomic", "Tongyi": "dashscope",
		"SambaNovaCloud": "sambanova", "SambaNova": "sambanova", "DeepInfra": "deepinfra", "AI21": "ai21",
		// Haystack integration classes (AmazonBedrockChatGenerator, MistralChatGenerator, OpenAIResponsesChatGenerator)
		"AmazonBedrock": "bedrock", "Mistral": "mistral", "OpenAIResponses": "openai", "AzureOpenAIResponses": "azure-openai",
		"HuggingFaceAPI": "huggingface", "GoogleAIGemini": "google-gemini", "VertexAIGemini": "google-vertex", "AnthropicVertex": "google-vertex",
		// langchainrb (Langchain::LLM::X, Langchain::Vectorsearch::X)
		"AwsBedrock": "bedrock", "Azure": "azure-openai", "GoogleGemini": "google-gemini", "GoogleVertexAI": "google-vertex", "GooglePalm": "google-gemini",
		"Pinecone": "pinecone", "Qdrant": "qdrant", "Weaviate": "weaviate", "Milvus": "milvus", "Pgvector": "pgvector",
	}[n]
}

func importedNames(line string) []string {
	m := importNamesRe.FindStringSubmatch(line)
	if m == nil {
		return nil
	}
	var out []string
	for _, part := range strings.Split(m[1], ",") {
		if f := strings.Fields(part); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}
