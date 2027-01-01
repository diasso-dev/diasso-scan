package scanner

import (
	"slices"
	"testing"
)

// Round 164: three of the projects in our January 8 post had no note about the
// model that stops on January 14, because the scan did not see where the
// default is sent.

type sentCase struct {
	name   string
	files  map[string]string
	vendor string
	tier   string
	model  string // must be listed under the vendor
}

func checkSent(t *testing.T, cases []sentCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			if got := tierOf(inv, c.vendor); got != c.tier {
				t.Fatalf("%s tier = %q, want %q", c.vendor, got, c.tier)
			}
			if c.model == "" {
				return
			}
			if !slices.Contains(modelsOf(inv, c.vendor), c.model) {
				t.Errorf("models of %s = %v, want %s", c.vendor, modelsOf(inv, c.vendor), c.model)
			}
			for _, p := range inv.Providers {
				if p.ID == c.vendor && !slices.ContainsFunc(p.Shutdowns, func(s Shutdown) bool { return slices.Contains(s.Models, c.model) }) {
					t.Errorf("no shutdown date for %s: %v", c.model, p.Shutdowns)
				}
			}
		})
	}
}

// microsoft/graphrag: the default model and the default provider are two
// constants, and the call puts them together for LiteLLM.
func TestDefaultModelAndProviderConstants(t *testing.T) {
	const (
		call = "import litellm\n\ndef base(model_config):\n    base_args = {\n        \"model\": f\"{model_config.model_provider}/{model_config.model}\",\n        \"api_base\": model_config.api_base,\n    }\n\n    def run(**kwargs):\n        new_args = {**base_args, **kwargs}\n        return litellm.completion(**new_args)\n    return run\n"
		pair = "DEFAULT_COMPLETION_MODEL_ID = \"default_completion_model\"\nDEFAULT_COMPLETION_MODEL = \"gpt-4.1\"\nDEFAULT_EMBEDDING_MODEL = \"text-embedding-3-large\"\nDEFAULT_MODEL_PROVIDER = \"openai\"\n"
	)
	with := func(defaults string) map[string]string {
		return map[string]string{"app/config/defaults.py": defaults, "app/llm/completion.py": call}
	}
	checkSent(t, []sentCase{
		{"graphrag", with(pair), "openai", TierCalled, "gpt-4.1"},
		{"no LiteLLM in the repo", map[string]string{"app/config/defaults.py": pair, "app/llm/completion.py": "import os\n"}, "openai", TierMentioned, ""},
		{"LiteLLM only for its types", map[string]string{"app/config/defaults.py": pair, "app/llm/completion.py": "from litellm import ModelResponse\n"}, "openai", TierMentioned, ""},
		{"another provider is the default", with("DEFAULT_COMPLETION_MODEL = \"gpt-4.1\"\nDEFAULT_MODEL_PROVIDER = \"azure\"\n"), "openai", TierMentioned, ""},
		{"two providers", with("DEFAULT_CHAT_MODEL = \"gpt-4.1\"\nDEFAULT_CHAT_PROVIDER = \"azure\"\nDEFAULT_EMBEDDING_PROVIDER = \"openai\"\n"), "openai", TierMentioned, ""},
		{"another address next to it", with(pair + "DEFAULT_API_BASE = \"https://llm.example-gateway.com/v1\"\n"), "openai", "", ""},
		{"no provider named", with("GRAPH_MODEL = \"gpt-4.1\"\n"), "openai", TierMentioned, ""},
	})
}

// neo4j-contrib/neo4j-apoc-procedures: the enum constant holds a handler made
// with the address, and the procedures pass the path and the model.
func TestEnumWithAddressInHandler(t *testing.T) {
	const (
		handler = "package apoc.ml;\n\nabstract class RequestHandler {\n    private final String defaultUrl;\n\n    public RequestHandler(String defaultUrl) {\n        this.defaultUrl = defaultUrl;\n    }\n\n    enum Type {\n        AZURE(new Azure(null)),\n        MIXEDBREAD(new OpenAi(MIXEDBREAD_BASE_URL)),\n        OPENAI(new OpenAi(\"https://api.openai.com/v1\"));\n\n        private final RequestHandler handler;\n        Type(RequestHandler handler) {\n            this.handler = handler;\n        }\n\n        public RequestHandler get() {\n            return handler;\n        }\n    }\n\n    static class OpenAi extends RequestHandler {\n        public OpenAi(String defaultUrl) {\n            super(defaultUrl);\n        }\n    }\n}\n"
		head    = "package apoc.ml;\n\npublic class Procedures {\n    public static final String GPT_DEFAULT_CHAT_MODEL = \"gpt-4.1\";\n\n    static Stream<Object> executeRequest(String key, String path, String model, Object inputs) {\n        String name = config.getString(TYPE, RequestHandler.Type.OPENAI.name());\n        var url = RequestHandler.Type.valueOf(name).get().getFullUrl(path);\n        return JsonUtil.loadJson(url, headers, payload);\n    }\n\n"
		chat    = "    public Stream<Object> chat(List<Object> messages, String key) {\n        return executeRequest(key, \"chat/completions\", GPT_DEFAULT_CHAT_MODEL, messages);\n    }\n}\n"
	)
	with := func(body string) map[string]string {
		return map[string]string{"src/main/java/apoc/ml/RequestHandler.java": handler, "src/main/java/apoc/ml/Procedures.java": body}
	}
	checkSent(t, []sentCase{
		{"apoc", with(head + chat), "openai", TierCalled, "gpt-4.1"},
		{"model in the call", with(head + "    public Stream<Object> chat(List<Object> m, String key) {\n        return executeRequest(key, \"chat/completions\", \"gpt-4.1\", m);\n    }\n}\n"), "openai", TierCalled, "gpt-4.1"},
		{"nothing is asked for", with(head + "}\n"), "openai", TierMentioned, ""},
		{"only printed", with(head + "    void show() {\n        log.info(\"chat/completions\", GPT_DEFAULT_CHAT_MODEL);\n    }\n}\n"), "openai", TierMentioned, ""},
		{"a file that does not name the constant", with("package apoc.ml;\n\npublic class Other {\n    void chat() {\n        executeRequest(key, \"chat/completions\", \"gpt-4.1\", m);\n    }\n}\n"), "openai", TierMentioned, ""},
		{"another vendor's model", with(head + "    void chat() {\n        executeRequest(key, \"chat/completions\", \"mistral-large-latest\", m);\n    }\n}\n"), "openai", TierMentioned, ""},
	})
}

// moodle/moodle: the address is the default of a form field, and the plugin
// sends to what the field holds.
func TestPHPFormFieldAddress(t *testing.T) {
	const (
		form = "<?php\nnamespace aiprovider_openai\\form;\n\nclass action_form {\n    protected function definition(): void {\n        $mform = $this->_form;\n        $mform->setType('endpoint', PARAM_URL);\n        $mform->setDefault('endpoint', $actionconfig['endpoint'] ?? 'https://api.openai.com/v1/chat/completions');\n        $defaultmodel = ($actionname === 'generate_image') ? 'gpt-image-1.5' : 'gpt-4o';\n    }\n}\n"
		send = "<?php\nnamespace aiprovider_openai;\n\nabstract class abstract_processor {\n    protected function get_endpoint(): UriInterface {\n        return new Uri($this->provider->actionconfig['settings']['endpoint']);\n    }\n\n    protected function query_ai_api(): array {\n        $client = \\core\\di::get(http_client::class);\n        return $client->send($request, [\n            'base_uri' => $this->get_endpoint(),\n        ]);\n    }\n}\n"
	)
	const at, by = "ai/provider/openai/classes/form/action_form.php", "ai/provider/openai/classes/abstract_processor.php"
	checkSent(t, []sentCase{
		{"moodle", map[string]string{at: form, by: send}, "openai", TierCalled, "gpt-4o"},
		{"nobody reads the field", map[string]string{at: form}, "openai", TierMentioned, ""},
		{"read by another plugin", map[string]string{at: form, "ai/provider/other/classes/abstract_processor.php": send}, "openai", TierMentioned, ""},
		{"read, not sent", map[string]string{at: form, by: "<?php\nclass summary {\n    function show() {\n        return $this->config['endpoint'];\n    }\n}\n"}, "openai", TierMentioned, ""},
		{"only taken out of the settings", map[string]string{at: form, by: "<?php\nclass p {\n    function q() {\n        unset($settings['endpoint']);\n        return $client->send($request, ['base_uri' => $this->own()]);\n    }\n}\n"}, "openai", TierMentioned, ""},
		{"another field is sent", map[string]string{at: form, by: "<?php\nclass p {\n    function q() {\n        $old = $c['endpoint'];\n        return $client->send($request, ['base_uri' => $c['proxy']]);\n    }\n}\n"}, "openai", TierMentioned, ""},
	})
}

// GraphRAG's notebooks ask Azure for the same model: OpenAI's date is not true there.
func TestModelNextToAzureProvider(t *testing.T) {
	const call = "from openai import OpenAI\n\nclient = OpenAI()\nclient.chat.completions.create(model=\"gpt-4.1\", messages=m)\n"
	conf := func(provider string) map[string]string {
		return map[string]string{"app/llm.py": call, "app/conf.py": "import os\nfrom app.llm import ModelConfig\n\nmodel_config = ModelConfig(\n    model_provider=\"" + provider + "\",\n    model=os.getenv(\"GRAPHRAG_MODEL\", \"gpt-4o\"),\n    azure_deployment_name=os.getenv(\"GRAPHRAG_MODEL\", \"gpt-4o\"),\n)\n"}
	}
	for provider, want := range map[string]string{"azure": "azure-openai", "openai": "openai"} {
		inv, _ := scanTree(t, conf(provider))
		for _, id := range []string{"azure-openai", "openai"} {
			if got := slices.Contains(modelsOf(inv, id), "gpt-4o"); got != (id == want) {
				t.Errorf("%s: gpt-4o under %s = %v", provider, id, got)
			}
		}
	}
}
