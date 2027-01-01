package scanner

import "testing"

// Scanner gaps found 12-26 by hand-checking 12 popular AI repos outside the
// pinned 104 (mem0, crush, k8sgpt, koog, continue, lobe-chat). One case each.
func TestGap1226(t *testing.T) {
	type tc struct {
		files map[string]string
		want  map[string]string // provider -> tier ("" = no row)
	}
	for name, c := range map[string]tc{
		// mem0 mem0/llms/openai.py: black splits a base_url "or" chain over
		// lines; the default host is on the last one.
		"py base_url or-chain": {map[string]string{"llms/openai.py": `import os
from openai import OpenAI


class OpenAILLM:
    def __init__(self, config):
        if os.environ.get("OPENROUTER_API_KEY"):
            self.client = OpenAI(
                api_key=os.environ.get("OPENROUTER_API_KEY"),
                base_url=config.openrouter_base_url
                or os.getenv("OPENROUTER_API_BASE")
                or "https://openrouter.ai/api/v1",
            )
`}, map[string]string{"openrouter": TierCalled}},
		// mem0-ts llms/mistral.ts: a lazy import written over several lines.
		"js multi-line lazy import": {map[string]string{"src/llms/mistral.ts": `import type { Mistral } from "@mistralai/mistralai";
import { loadPeer } from "../utils/load_peer";

export class MistralLLM {
  private client!: Mistral;

  private async ensureClient(): Promise<void> {
    const sdk = await loadPeer(
      "@mistralai/mistralai",
      "Mistral LLM",
      () => import("@mistralai/mistralai"),
    );
    this.client = new sdk.Mistral({ apiKey: this.apiKey });
  }

  async generate(messages: any[]) {
    await this.ensureClient();
    return this.client.chat.complete({ model: "mistral-small-latest", messages });
  }
}
`}, map[string]string{"mistral": TierCalled}},
		// charmbracelet/crush internal/agent/coordinator.go: Charm's fantasy
		// provider packages.
		"go fantasy providers": {map[string]string{"internal/agent/coordinator.go": `package agent

import (
	"charm.land/fantasy"
	"charm.land/fantasy/providers/anthropic"
	"charm.land/fantasy/providers/bedrock"
	"charm.land/fantasy/providers/google"
	"charm.land/fantasy/providers/openaicompat"
)

func build(kind string, opts []anthropic.Option) (fantasy.Provider, error) {
	switch kind {
	case "bedrock":
		return bedrock.New()
	case "google":
		return google.New()
	case "compat":
		return openaicompat.New()
	}
	return anthropic.New(opts...)
}
`}, map[string]string{"anthropic": TierCalled, "bedrock": TierCalled, "google-gemini": TierCalled, "openai": ""}},
		// k8sgpt pkg/ai/watsonxai.go and huggingface.go: Go SDKs.
		"go watsonx + huggingface": {map[string]string{
			"pkg/ai/watsonxai.go":   "package ai\n\nimport (\n\twx \"github.com/IBM/watsonx-go/pkg/models\"\n)\n\nfunc (c *WatsonxAIClient) Configure() error {\n\tclient, err := wx.NewClient(wx.WithWatsonxAPIKey(c.key))\n\tc.client = client\n\treturn err\n}\n",
			"pkg/ai/huggingface.go": "package ai\n\nimport (\n\t\"github.com/hupe1980/go-huggingface\"\n)\n\nfunc (c *HuggingfaceClient) Configure(token string) error {\n\tc.client = huggingface.NewInferenceClient(token)\n\treturn nil\n}\n",
		}, map[string]string{"ibm-watsonx": TierCalled, "huggingface": TierCalled}},
		// k8sgpt pkg/ai/ocigenai.go: OCI Generative AI.
		"go oci genai": {map[string]string{"pkg/ai/ocigenai.go": "package ai\n\nimport (\n\t\"github.com/oracle/oci-go-sdk/v65/common\"\n\t\"github.com/oracle/oci-go-sdk/v65/generativeaiinference\"\n)\n\nfunc (c *OCIGenAIClient) Configure() error {\n\tprovider := common.DefaultConfigProvider()\n\tclient, err := generativeaiinference.NewGenerativeAiInferenceClientWithConfigurationProvider(provider)\n\tc.client = &client\n\treturn err\n}\n"}, map[string]string{"oci-genai": TierCalled}},
		// k8sgpt amazonsagemaker.go (Go SDK v1) and continue SageMaker.ts
		// (a templated runtime host): SageMaker endpoints, not unlisted.
		"sagemaker": {map[string]string{
			"pkg/ai/amazonsagemaker.go":  "package ai\n\nimport (\n\t\"github.com/aws/aws-sdk-go/aws/session\"\n\t\"github.com/aws/aws-sdk-go/service/sagemakerruntime\"\n)\n\nfunc (c *SageMakerAIClient) Configure() {\n\tsess := session.Must(session.NewSession())\n\tc.client = sagemakerruntime.New(sess)\n}\n",
			"core/llm/llms/SageMaker.ts": "import { SageMakerRuntimeClient, InvokeEndpointCommand } from \"@aws-sdk/client-sagemaker-runtime\";\n\nexport class SageMaker {\n  constructor(options: any) {\n    this.apiBase = `https://runtime.sagemaker.${options.region}.amazonaws.com`;\n    this.client = new SageMakerRuntimeClient({ region: options.region });\n  }\n}\n",
		}, map[string]string{"sagemaker": TierCalled, "endpoint:runtime.sagemaker.*.amazonaws.com": ""}},
		// JetBrains/koog BedrockLLMClient.kt: the AWS SDK for Kotlin builds a
		// client with a trailing lambda.
		"kotlin bedrock client": {map[string]string{"src/jvmMain/kotlin/ai/BedrockLLMClient.kt": `package ai

import aws.sdk.kotlin.services.bedrockruntime.BedrockRuntimeClient

class BedrockLLMClient(settings: Settings) {
    private val bedrockClient = BedrockRuntimeClient {
        region = settings.region
    }

    suspend fun execute(req: ConverseRequest) = bedrockClient.converse(req)
}
`}, map[string]string{"bedrock": TierCalled}},
		// continue core/llm/llms/Mistral.ts: Codestral is Mistral's.
		"codestral host": {map[string]string{"core/llm/llms/Mistral.ts": "import OpenAI from \"./OpenAI.js\";\n\nclass Mistral extends OpenAI {\n  constructor(options: any) {\n    super(options);\n    this.apiBase = options.apiBase ?? \"https://codestral.mistral.ai/v1/\";\n  }\n}\n"},
			map[string]string{"mistral": TierCalled, "endpoint:codestral.mistral.ai": ""}},
		// continue core/llm/llms/Cloudflare.ts: prettier puts a long ternary
		// assignment over three lines.
		"js multi-line ternary url": {map[string]string{"core/llm/llms/Cloudflare.ts": "export class Cloudflare {\n  async *streamChat(messages: any[]) {\n    const url = this.aiGatewaySlug\n      ? `https://gateway.ai.cloudflare.com/v1/${this.accountId}/${this.aiGatewaySlug}/workers-ai/v1/chat/completions`\n      : `https://api.cloudflare.com/client/v4/accounts/${this.accountId}/ai/v1/chat/completions`;\n    const resp = await this.fetch(new URL(url), {\n      method: \"POST\",\n      body: JSON.stringify({ messages, model: this.model }),\n    });\n    return resp;\n  }\n}\n"},
			map[string]string{"cloudflare-ai": TierCalled}},
		// continue core/llm/fetchModels.ts: the public model library page is
		// not the Ollama Cloud API.
		"ollama library page": {map[string]string{"core/llm/fetchModels.ts": "export async function fetchOllamaLibrary() {\n  const response = await fetch(\"https://ollama.com/library\");\n  return parseLibraryHtml(await response.text());\n}\n"},
			map[string]string{"ollama-cloud": TierMentioned}},
		// lobe-chat agentCredentials/check.ts: a Google OAuth userinfo probe
		// is a login check, not an AI endpoint.
		"oauth userinfo": {map[string]string{"src/agentCredentials/check.ts": "/** An auth.json holding only an API key: listing models is free. */\nconst OPENAI_API_KEY_CHECK_URL = 'https://api.openai.com/v1/models';\n/** Antigravity probe: Google OAuth2 userinfo is read-only. */\nconst ANTIGRAVITY_CREDENTIAL_CHECK_URL = 'https://www.googleapis.com/oauth2/v3/userinfo';\n"},
			map[string]string{"endpoint:www.googleapis.com": ""}},
		// lobe-chat model-bank cards: modelsUrl is a link to the vendor's model
		// list page, shown to a person.
		"modelsUrl link": {map[string]string{"packages/model-bank/src/modelProviders/openrouter.ts": "const OpenRouter = {\n  id: 'openrouter',\n  modelsUrl: 'https://openrouter.ai/models',\n  name: 'OpenRouter',\n};\n\nexport default OpenRouter;\n"},
			map[string]string{"openrouter": TierMentioned}},
	} {
		inv, _ := scanTree(t, c.files)
		for id, want := range c.want {
			if got := tierOf(inv, id); got != want {
				t.Errorf("%s: %s tier = %q, want %q", name, id, got, want)
			}
		}
	}
}

// The multi-line lazy-load join must not take any awaited call: an inline
// type import('openai/...') inside a request body bound "stream" to OpenAI
// (qwen-code managed-side-query-model.ts, pinned rescan 12-26).
func TestGap1226LazyJoinOnlyLoaders(t *testing.T) {
	lines := []string{
		"const stream = await client.responses.create(",
		"  { input: input as unknown as import('openai/resources/responses/responses.js').ResponseInput },",
		");",
		"const sdk = await loadPeer(",
		"  \"@mistralai/mistralai\",",
		"  () => import(\"@mistralai/mistralai\"),",
		");",
	}
	got := sdkNames("js", joinJSImports(lines))
	if got["stream"] != "" || got["sdk"] != "mistral" {
		t.Errorf("sdkNames = %v, want sdk=mistral and no stream", got)
	}
}
