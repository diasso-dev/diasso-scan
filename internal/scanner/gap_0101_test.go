package scanner

import (
	"slices"
	"testing"
)

// The-Swarm-Corporation/TickrAgent, CryptoAgent and NewsAgent: OpenAIChat of
// swarm_models is LangChain's ChatOpenAI under another name, and older swarms
// releases have it themselves. OpenAI was only "mentioned", without its date.
func TestSwarmModelsClients(t *testing.T) {
	py := func(src string) map[string]string { return map[string]string{"app/main.py": src} }
	const (
		imp  = "import os\nfrom swarm_models import OpenAIChat\n\n"
		ours = "model = OpenAIChat(\n    openai_api_key=os.getenv(\"OPENAI_API_KEY\"),\n    model_name=\"gpt-4o-mini\",\n    temperature=0.1,\n)\n"
		groq = "model = OpenAIChat(\n    openai_api_base=\"https://api.groq.com/openai/v1\",\n    openai_api_key=os.getenv(\"GROQ_API_KEY\"),\n    model_name=\"llama-3.1-70b-versatile\",\n)\n"
	)
	checkSent(t, []sentCase{
		{"TickrAgent", py(imp + ours), "openai", TierCalled, "gpt-4o-mini"},
		{"with a base class next to it", py("import os\nfrom swarm_models import OpenAIChat, BaseLLM\n\n" + ours), "openai", TierCalled, "gpt-4o-mini"},
		{"over several lines, renamed", py("import os\nfrom swarm_models import (\n    BaseLLM,\n    OpenAIChat as Chat,\n)\n\nmodel = Chat(model_name=\"gpt-4o-mini\")\n"), "openai", TierCalled, "gpt-4o-mini"},
		{"from swarms, before 5.7", py("import os\nfrom swarms import Agent, OpenAIChat, MixtureOfAgents\n\n" + ours), "openai", TierCalled, "gpt-4o-mini"},
		{"from swarms.models", py("import os\nfrom swarms.models import OpenAIChat\n\n" + ours), "openai", TierCalled, "gpt-4o-mini"},
		{"handed to an agent", py("import os\nfrom swarms import Agent\nfrom swarm_models import OpenAIChat\n\n" + ours + "a = Agent(agent_name=\"x\", llm=model)\n"), "openai", TierCalled, "gpt-4o-mini"},
		{"OpenAIFunctionCaller", py("from swarm_models.openai_function_caller import OpenAIFunctionCaller\n\nm = OpenAIFunctionCaller(\n    system_prompt=\"x\",\n    model_name=\"gpt-4o-2024-08-06\",\n)\n"), "openai", TierCalled, "gpt-4o-2024-08-06"},
		{"Groq's address", py(imp + groq), "groq", TierCalled, ""},
		{"Groq's address is not OpenAI", py(imp + groq), "openai", "", ""},

		{"somebody else's OpenAIChat", py("import os\nfrom mine.llms import OpenAIChat\n\n" + ours), "openai", TierMentioned, ""},
		{"imported, never built", py(imp + "def f(llm: OpenAIChat): ...\n"), "openai", "", ""},
		{"a local server", py(imp + "model = OpenAIChat(openai_api_base=\"http://localhost:8000/v1\", openai_api_key=\"x\", model_name=\"qwen\")\n"), "openai", "", ""},
	})
}

// moodle/moodle 5.3, Anthropic provider: the address and the default model are
// class constants in two files, and the settings can replace both.
func TestMoodleAnthropicDefaults(t *testing.T) {
	const dir = "ai/provider/anthropic/classes/"
	inv, _ := scanTree(t, map[string]string{
		dir + "abstract_processor.php": "<?php\nnamespace aiprovider_anthropic;\n\nabstract class abstract_processor extends process_base {\n    public const ANTHROPIC_API_ENDPOINT = 'https://api.anthropic.com/v1/messages';\n\n    protected function get_endpoint(): UriInterface {\n        $endpoint = $this->provider->actionconfig['settings']['endpoint']\n            ?? self::ANTHROPIC_API_ENDPOINT;\n        return new Uri($endpoint);\n    }\n\n    protected function get_model(): string {\n        return $this->provider->actionconfig['settings']['model']\n            ?? helper::get_default_model();\n    }\n\n    protected function query_ai_api(): array {\n        return $client->send($request, ['base_uri' => $this->get_endpoint()]);\n    }\n}\n",
		dir + "helper.php":             "<?php\nnamespace aiprovider_anthropic;\n\nclass helper {\n    public const DEFAULT_MODEL = 'claude-sonnet-4-5-20250929';\n\n    public static function get_default_model(): string {\n        return self::DEFAULT_MODEL;\n    }\n}\n",
	})
	if got := tierOf(inv, "anthropic"); got != TierCalled {
		t.Fatalf("anthropic tier = %q", got)
	}
	for _, p := range inv.Providers {
		if p.ID == "anthropic" && !slices.ContainsFunc(p.Shutdowns, func(s Shutdown) bool { return slices.Contains(s.Models, "claude-sonnet-4-5-20250929") }) {
			t.Errorf("no end date for the default model: %v", p.Shutdowns)
		}
	}
}

// swarms-examples: two clients in one file, each keeps its own vendor.
func TestClientsOfOneFileKeepTheirVendor(t *testing.T) {
	const (
		groqChat = "llm = OpenAIChat(\n    openai_api_base=\"https://api.groq.com/openai/v1\",\n    openai_api_key=os.getenv(\"GROQ_API_KEY\"),\n    model_name=\"llama-3.1-70b-versatile\",\n)\n"
		pplx     = "class Perplexity:\n    def __init__(self, api_key):\n        self.client = OpenAI(\n            api_key=api_key,\n            base_url=\"https://api.perplexity.ai\",\n        )\n\n    def run(self, messages):\n        return self.client.chat.completions.create(\n            model=\"llama-3-sonar-large-32k-online\",\n            messages=messages,\n        )\n\n"
	)
	for _, c := range []struct{ name, src, vendor, match string }{
		{"an agent next to OpenAIChat on Groq (rob_swarm_1.py)", "import os\nfrom swarms import Agent\nfrom swarm_models import OpenAIChat\n\n" + groqChat + "a = Agent(agent_name=\"Director\", model_name=\"gpt-4o-mini\")\n", "openai", "Agent (swarms)"},
		{"LiteLLM next to a client on Groq", "import os\nimport litellm\nfrom openai import OpenAI\n\nc = OpenAI(base_url=\"https://api.groq.com/openai/v1\", api_key=os.environ[\"GROQ_API_KEY\"])\nr = litellm.completion(model=\"gpt-4o-mini\", messages=m)\n", "openai", "litellm.completion"},
		{"Perplexity next to OpenAIChat (search_agents.py)", "import os\nfrom swarm_models import OpenAIChat\nfrom openai import OpenAI\n\n" + pplx + "llm = OpenAIChat(openai_api_key=os.getenv(\"OPENAI_API_KEY\"), model_name=\"gpt-4o-mini\")\n", "perplexity", "chat.completions.create"},
	} {
		inv, _ := scanTree(t, map[string]string{"app/main.py": c.src})
		found := false
		for _, f := range inv.Findings {
			if f.Kind == "call" && f.Match == c.match {
				if found = true; f.Provider != c.vendor {
					t.Errorf("%s: %s is %q, want %q", c.name, f.Match, f.Provider, c.vendor)
				}
			}
		}
		if !found {
			t.Errorf("%s: no call %s", c.name, c.match)
		}
		if got := tierOf(inv, "openai"); got != TierCalled {
			t.Errorf("%s: openai tier = %q", c.name, got)
		}
	}
}
