package scanner

import "testing"

const enumAiProvider = `package ai;

public enum AiProvider {
    OPEN_AI("https://api.openai.com/v1", "https://openai.com/policies/privacy-policy/"),
    MISTRAL_AI("https://api.mistral.ai/v1", "https://mistral.ai/terms/"),
    ANTHROPIC("https://api.anthropic.com/v1", "https://www.anthropic.com/legal/privacy"),
    HUGGING_FACE("https://router.huggingface.co/v1", "https://huggingface.co/privacy");

    private final String apiUrl;
    private final String privacyUrl;

    AiProvider(String apiUrl, String privacyUrl) {
        this.apiUrl = apiUrl;
        this.privacyUrl = privacyUrl;
    }

    public String getApiUrl() { return apiUrl; }
    public String getPrivacyUrl() { return privacyUrl; }
}
`

const lc4jImports = "package ai;\n\nimport dev.langchain4j.model.anthropic.AnthropicChatModel;\nimport dev.langchain4j.model.mistralai.MistralAiChatModel;\nimport dev.langchain4j.model.openai.OpenAiChatModel;\n\n"

// lc4jBuild: a method that builds one LangChain4j model with its address from the caller.
func lc4jBuild(class, key string) string {
	return "    ChatModel build" + class + "(String apiKey, String baseUrl) {\n        return " + class + ".builder()\n            .apiKey(" + key + ")\n            .modelName(name)\n            .baseUrl(baseUrl)\n            .build();\n    }\n"
}

// A LangChain4j model with its address from a setting (JabRef, server round 115). A class that speaks one maker's
// own API keeps that maker when a real key goes along. OpenAI's and Anthropic's API is what other vendors copy
// (ruoyi-ai calls MiniMax with AnthropicChatModel), so those two stay "set by configuration".
func TestLangChain4jBaseURLFromSetting(t *testing.T) {
	file := func(body string) map[string]string {
		return map[string]string{"src/main/java/ai/Factory.java": lc4jImports + "class Factory {\n" + body + "}\n"}
	}
	checkCalled(t, []calledCase{
		{"Mistral with a key", file(lc4jBuild("MistralAiChatModel", "apiKey")), "mistral"},
		{"Qwen with a key from a getter", file(lc4jBuild("QwenChatModel", "platform.getApiKey()")), "dashscope"},
		{"Zhipu, address first", file("    Object m = ZhipuAiEmbeddingModel.builder()\n        .baseUrl(vo.getApiHost())\n        .apiKey(vo.getApiKey())\n        .build();\n"), "zhipu"},
	})
	for name, body := range map[string]string{
		"Mistral with a made-up key": lc4jBuild("MistralAiChatModel", `"unused"`),
		"Mistral without a key":      "    Object m = MistralAiChatModel.builder().baseUrl(url).build();\n",
		"OpenAI":                     lc4jBuild("OpenAiChatModel", "apiKey"),
		"Anthropic":                  lc4jBuild("AnthropicChatModel", "apiKey"),
	} {
		inv, _ := scanTree(t, file(body))
		for _, p := range inv.Providers {
			if p.Tier == TierCalled {
				t.Errorf("%s: %s counts as called", name, p.ID)
			}
		}
	}
}

// The default addresses are in an enum, and the factory picks the model class by its constants.
func TestJVMEnumAddressToClient(t *testing.T) {
	factory := func(arms, body string) string {
		return lc4jImports + "class Factory {\n    ChatModel create(AiProvider provider, String apiKey, String baseUrl) {\n        return switch (provider) {\n" + arms + "        };\n    }\n" + body + "}\n"
	}
	all := lc4jBuild("OpenAiChatModel", "apiKey") + lc4jBuild("MistralAiChatModel", "apiKey") + lc4jBuild("AnthropicChatModel", "apiKey")
	arms := "            case OPEN_AI,\n                 HUGGING_FACE -> buildOpenAiChatModel(apiKey, baseUrl);\n            case MISTRAL_AI -> buildMistralAiChatModel(apiKey, baseUrl);\n            case ANTHROPIC -> buildAnthropicChatModel(apiKey, baseUrl);\n"
	settings := "package ai;\n\nclass Settings {\n    String url(AiProvider p) {\n        return custom ? saved : p.getApiUrl();\n    }\n}\n"
	files := func(factory, settings string) map[string]string {
		return map[string]string{"src/main/java/ai/AiProvider.java": enumAiProvider, "src/main/java/ai/Factory.java": factory, "src/main/java/ai/Settings.java": settings}
	}
	checkCalled(t, []calledCase{
		{"every constant with its client", files(factory(arms, all), settings), "anthropic,huggingface,mistral,openai"},
		{"only the constants the factory names", files(factory("            case OPEN_AI -> buildOpenAiChatModel(apiKey, baseUrl);\n", lc4jBuild("OpenAiChatModel", "apiKey")), settings), "openai"},
		{"no Anthropic client", files(factory(arms, lc4jBuild("OpenAiChatModel", "apiKey")), settings), "huggingface,mistral,openai"},
		{"a constant that throws", files(factory("            case OPEN_AI -> buildOpenAiChatModel(apiKey, baseUrl);\n            case MISTRAL_AI, HUGGING_FACE -> throw new IllegalStateException();\n", lc4jBuild("OpenAiChatModel", "apiKey")), settings), "openai"},
	})
	for name, f := range map[string]map[string]string{
		"nobody reads the address":                    files(factory(arms, lc4jBuild("OpenAiChatModel", "apiKey")), "package ai;\n\nclass Settings {\n    String url(AiProvider p) {\n        return p.getPrivacyUrl();\n    }\n}\n"),
		"the client's address is written in the code": files(factory(arms, "    Object m = OpenAiChatModel.builder().baseUrl(\"http://localhost:1234/v1\").build();\n"), settings),
	} {
		inv, _ := scanTree(t, f)
		for _, p := range inv.Providers {
			if p.Tier == TierCalled && p.Kind != "self-hosted" {
				t.Errorf("%s: %s counts as called", name, p.ID)
			}
		}
	}
}
