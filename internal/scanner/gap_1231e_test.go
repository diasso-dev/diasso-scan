package scanner

import (
	"strings"
	"testing"
)

// PHP SDKs other than openai-php (pressidium-cookie-consent, server rounds 94 and 110).
func TestPHPClients(t *testing.T) {
	php := func(s string) map[string]string { return map[string]string{"src/Ai.php": "<?php\n" + s} }
	checkCalled(t, []calledCase{
		{"anthropic", php("namespace App;\n\nuse Anthropic\\Client;\nuse Anthropic\\Messages\\Model;\n\n$client = new Client(\n    apiKey: getenv('ANTHROPIC_API_KEY') ?: 'my-anthropic-api-key',\n);\n$m = $client->messages->create(maxTokens: 1024, messages: [], model: 'claude-opus-5-5');\n"), "anthropic"},
		{"anthropic under another name", php("use Anthropic\\Client as Claude;\n$c = new Claude(apiKey: $k);\n"), "anthropic"},
		{"anthropic, full name", php("namespace App;\n$c = new \\Anthropic\\Client(apiKey: $k);\n"), "anthropic"},
		{"anthropic, grouped use", php("use Anthropic\\{Client, RequestOptions};\n$c = new Client(apiKey: $k);\n"), "anthropic"},
		{"anthropic to openrouter", php("use Anthropic\\Client;\n$c = new Client(\n    authToken: $k,\n    baseUrl: 'https://openrouter.ai/api',\n);\n"), "openrouter"},
		{"anthropic on bedrock", php("use Anthropic\\Bedrock;\n$c = Bedrock\\Client::fromEnvironment(region: 'us-east-1');\n"), "bedrock"},
		{"anthropic on bedrock, class", php("use Anthropic\\Bedrock\\Client;\n$c = Client::withApiKey($k);\n"), "bedrock"},
		{"anthropic on vertex", php("use Anthropic\\Vertex\\Client as Vertex;\n$c = Vertex::fromEnvironment(region: 'us-east5', projectId: $p);\n"), "google-vertex"},
		{"anthropic-php", php("$client = Anthropic::client('your-api-key');\n$r = $client->messages()->create([]);\n"), "anthropic"},
		{"anthropic-laravel", php("namespace App;\nuse Anthropic\\Laravel\\Facades\\Anthropic;\n$r = Anthropic::messages()->create([]);\n"), "anthropic"},
		{"gemini", php("$client = Gemini::client($key);\n$r = $client->generativeModel(model: 'gemini-2.5-flash')->generateContent('Hello');\n"), "google-gemini"},
		{"gemini factory", php("namespace App;\nuse Gemini;\n$client = Gemini::factory()\n    ->withApiKey($key)\n    ->make();\n"), "google-gemini"},
		{"gemini factory, other address", php("$client = Gemini::factory()\n    ->withApiKey($key)\n    ->withBaseUrl('https://openrouter.ai/api/v1')\n    ->make();\n"), "openrouter"},
		{"gemini-laravel", php("namespace App;\nuse Gemini\\Laravel\\Facades\\Gemini;\n$r = Gemini::generativeModel(model: 'gemini-2.5-flash')->generateContent('Hello');\n"), "google-gemini"},
		{"gemini-api-php", php("use GeminiAPI\\Client;\nuse GeminiAPI\\Resources\\Parts\\TextPart;\n$client = new Client('KEY');\n"), "google-gemini"},
		{"moved into the plugin's namespace", php("namespace Pressidium\\WP\\AI;\nuse Pressidium\\WP\\Dependencies\\GuzzleHttp\\Client as GuzzleClient;\nuse Pressidium\\WP\\Dependencies\\GeminiAPI\\Client;\nfinal class Gemini extends AI {\n    public function init( string $k ): Gemini {\n        $guzzle = new GuzzleClient();\n        $this->client = new Client(\n            $k,\n            $guzzle\n        );\n        return $this;\n    }\n}\n"), "google-gemini"},
		{"orhanerday", php("use Orhanerday\\OpenAi\\OpenAi;\n$open_ai = new OpenAi(getenv('OPENAI_API_KEY'));\n"), "openai"},
		{"orhanerday, other address", php("use Orhanerday\\OpenAi\\OpenAi;\n$open_ai = new OpenAi($k);\n$open_ai->setBaseURL('https://api.groq.com/openai');\n"), "groq"},
		{"orhanerday, address only if set", php("use Orhanerday\\OpenAi\\OpenAi;\n$open_ai = new OpenAi($k);\nif ($base) {\n    $open_ai->setBaseURL($base);\n}\n"), "openai"},
		{"another client's address", php("$a = \\Anthropic::client(\n    apiKey: $k\n);\n$b = OpenAI::factory()\n    ->withApiKey($g)\n    ->withBaseUri('https://api.groq.com/openai/v1')\n    ->make();\n"), "anthropic,groq"},
		{"another variable's address", php("use Orhanerday\\OpenAi\\OpenAi;\n$a = new OpenAi($k);\n$b = new OpenAi($g);\n$b->setBaseURL('https://api.groq.com/openai');\n"), "groq,openai"},
		{"field of the class", php("use Orhanerday\\OpenAi\\OpenAi;\nclass A {\n  function __construct($g) {\n    $this->ai = new OpenAi($g);\n    $this->ai->setBaseURL('https://api.groq.com/openai');\n  }\n}\n"), "groq"},
		{"gemini-api-php, other address", php("use GeminiAPI\\Client;\n$client = (new Client($k))\n    ->withBaseUrl('https://openrouter.ai/api');\n"), "openrouter"},
		{"no key passed, address may be null", php("use Anthropic\\Client;\n$c = new Client(baseUrl: $baseUrl);\n"), "anthropic"},
	})
	for name, src := range map[string]string{
		"another Client":              "use GuzzleHttp\\Client;\n$c = new Client();\n",
		"Client of the app":           "namespace App;\nuse Anthropic\\Messages\\Model;\n$c = new Client();\n",
		"another class of the SDK":    "use Anthropic\\Messages\\Model;\n$c = new Model();\n",
		"own Gemini class":            "namespace App;\nuse App\\Services\\Gemini;\n$c = Gemini::client($k);\n",
		"own Gemini, same namespace":  "namespace App;\n$c = Gemini::client($k);\n",
		"own Anthropic, no namespace": "use App\\Anthropic;\n$c = Anthropic::client($k);\n",
		"facade's test double":        "use Gemini\\Laravel\\Facades\\Gemini;\nGemini::fake([]);\n",
		"in a string":                 "use Anthropic\\Client;\necho 'call new Client() first';\n",
		"in a comment":                "use Anthropic\\Client;\n// $c = new Client(apiKey: $k);\n",
		"longer name":                 "use Anthropic\\Client;\n$c = new ClientFactory();\n",
	} {
		inv, _ := scanTree(t, php(src))
		for _, p := range inv.Providers {
			if p.Tier == TierCalled {
				t.Errorf("%s: %s counts as called", name, p.ID)
			}
		}
	}
}

func TestPHPClientDates(t *testing.T) {
	setDay(t, "2027-01-02")
	inv, _ := scanTree(t, map[string]string{"includes/Gemini.php": "<?php\nuse GeminiAPI\\Client;\nclass Gemini {\n  function init($k) { $this->client = new Client($k); }\n  function get_default_model() {\n    return 'models/gemini-2.0-flash';\n  }\n}\n"})
	for _, p := range inv.Providers {
		if p.ID == "google-gemini" && len(p.Shutdowns) == 1 && strings.Contains(p.Shutdowns[0].Text, "gemini-2.0-flash") {
			return
		}
	}
	t.Errorf("no end date for gemini-2.0-flash: %+v", inv.Providers)
}

// A provider as a JSON file: the address, and the name of the setting that holds its key (libre-webui, server round 110).
func TestJSONProviderFile(t *testing.T) {
	const url = "https://api.openai.com/v1/audio/speech"
	for name, src := range map[string]string{
		"endpoint and auth": "{\n  \"id\": \"openai-tts\",\n  \"endpoint\": \"" + url + "\",\n  \"auth\": {\n    \"header\": \"Authorization\",\n    \"prefix\": \"Bearer \",\n    \"key_env\": \"OPENAI_API_KEY\"\n  },\n  \"model_map\": [\"tts-1\"]\n}\n",
		"key first":         "{\n  \"apiKeyEnv\": \"OPENAI_API_KEY\",\n  \"baseUrl\": \"https://api.openai.com/v1\"\n}\n",
		"litellm style":     "{\n  \"openai\": {\n    \"base_url\": \"https://api.openai.com/v1\",\n    \"api_key_env\": \"OPENAI_API_KEY\"\n  }\n}\n",
	} {
		inv, _ := scanTree(t, map[string]string{"plugins/openai-tts.json": src})
		if got := tierOf(inv, "openai"); got != TierCalled {
			t.Errorf("%s: openai tier = %q, want called", name, got)
		}
	}
	for name, src := range map[string]string{
		"no key":             "{\n  \"endpoint\": \"" + url + "\",\n  \"title\": \"Speech\"\n}\n",
		"key of another one": "{\n  \"a\": {\n    \"base_url\": \"https://api.openai.com/v1\"\n  },\n  \"b\": {\n    \"base_url\": \"http://localhost:1\",\n    \"key_env\": \"B_KEY\"\n  }\n}\n",
		"catalog env list":   "{\n  \"api\": \"https://api.openai.com/v1\",\n  \"env\": [\"OPENAI_API_KEY\"]\n}\n",
		"docs address":       "{\n  \"docs\": \"https://api.openai.com/v1\",\n  \"key_env\": \"OPENAI_API_KEY\"\n}\n",
		"key value, no name": "{\n  \"endpoint\": \"" + url + "\",\n  \"key_env\": \"\"\n}\n",
	} {
		inv, _ := scanTree(t, map[string]string{"data/openai-tts.json": src})
		if got := tierOf(inv, "openai"); got == TierCalled {
			t.Errorf("%s: openai counts as called", name)
		}
	}
}
