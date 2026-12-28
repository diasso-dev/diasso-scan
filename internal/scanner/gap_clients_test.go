package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

// Clients of libraries whose code does not name the vendor (clients.go).
func TestLibraryClients(t *testing.T) {
	cases := map[string]struct{ file, src, want, not string }{
		"c# chat client":      {"A.cs", "using OpenAI.Chat;\nChatClient chat = new(model: \"gpt-4o\", apiKey: k);\nchat.CompleteChat(t);\n", "openai", "azure-openai"},
		"c# endpoint":         {"A.cs", "using OpenAI;\nusing OpenAI.Chat;\nvar c = new ChatClient(\"m\", new ApiKeyCredential(k), new OpenAIClientOptions { Endpoint = new Uri(\"https://api.groq.com/openai/v1\") });\n", "groq", "openai"},
		"c# options object":   {"A.cs", "using OpenAI;\nusing OpenAI.Chat;\nvar options = new OpenAIClientOptions\n{\n    Endpoint = new Uri(\"https://api.groq.com/openai/v1\")\n};\nvar c = new OpenAIClient(new ApiKeyCredential(k), options);\n", "groq", "openai"},
		"c# azure":            {"A.cs", "using Azure.AI.OpenAI;\nusing OpenAI.Chat;\nvar c = new AzureOpenAIClient(new Uri(e), cred);\nChatClient chat = c.GetChatClient(\"gpt-4o\");\n", "azure-openai", "openai"},
		"c# app's own class":  {"A.cs", "using MyApp.Chat;\nvar c = new ChatClient(hub);\n", "", "openai"},
		"php client":          {"a.php", "<?php\n$c = OpenAI::client($k);\n$c->chat()->create([]);\n", "openai", "groq"},
		"php laravel facade":  {"a.php", "<?php\nuse OpenAI\\Laravel\\Facades\\OpenAI;\n$r = OpenAI::chat()->create([]);\n", "openai", "groq"},
		"php factory":         {"a.php", "<?php\n$c = OpenAI::factory()\n    ->withApiKey($k)\n    ->withBaseUri('api.groq.com/openai/v1')\n    ->make();\n", "groq", "openai"},
		"strands default":     {"a.py", "from strands import Agent\nagent = Agent(system_prompt=\"x\")\nagent(t)\n", "bedrock", "openai"},
		"strands on openai":   {"a.py", "from strands import Agent\nfrom strands.models.openai import OpenAIModel\nm = OpenAIModel(model_id=\"gpt-4o\")\nagent = Agent(model=m)\nagent(t)\n", "openai", "bedrock"},
		"another Agent class": {"a.py", "from myapp import Agent\nagent = Agent(system_prompt=\"x\")\n", "", "bedrock"},
		"adk":                 {"a.py", "from google.adk.agents import Agent\nroot_agent = Agent(name=\"a\", model=\"gemini-2.5-flash\")\n", "google-gemini", "google-vertex"},
		"weaviate local":      {"a.mjs", "import weaviate from '@weaviate/node';\nconst c = await weaviate.connectToLocal();\nawait c.close();\n", "", "weaviate"},
		"weaviate cloud":      {"a.py", "import weaviate\nc = weaviate.connect_to_weaviate_cloud(cluster_url=u, auth_credentials=k)\n", "weaviate", "openai"},
		"mem0 default":        {"a.py", "from mem0 import Memory\nm = Memory()\nm.add(t, user_id=\"u\")\n", "openai", "bedrock"},
		"mem0 config":         {"a.py", "from mem0 import Memory\ncfg = {\"llm\": {\"provider\": \"aws_bedrock\"}, \"vector_store\": {\"provider\": \"qdrant\"}}\nm = Memory.from_config(cfg)\n", "bedrock", "openai"},

		"c# anthropic":                 {"A.cs", "using System;\nusing Anthropic;\nusing Anthropic.Models.Messages;\n\nAnthropicClient client = new(); // reads ANTHROPIC_API_KEY\nvar other = new Gateway { BaseUrl = config.Url };\nvar message = await client.Messages.Create(parameters);\n", "anthropic", "openai"},
		"c# anthropic property":        {"A.cs", "using Anthropic;\npublic AnthropicClient Client { get; } = new();\n", "anthropic", "openai"},
		"c# anthropic initializer":     {"A.cs", "using Anthropic;\nvar client = new AnthropicClient\n{\n    AuthToken = k,\n    BaseUrl = \"https://openrouter.ai/api\"\n};\n", "openrouter", "anthropic"},
		"c# anthropic options object":  {"A.cs", "using Anthropic;\nusing Anthropic.Core;\nvar options = new ClientOptions\n{\n    BaseUrl = \"https://openrouter.ai/api\"\n};\nvar client = new AnthropicClient(options);\n", "openrouter", "anthropic"},
		"c# anthropic own setting":     {"A.cs", "using Anthropic;\nvar client = new AnthropicClient { BaseUrl = config[\"ANTHROPIC_BASE_URL\"] };\n", "anthropic", "openai"},
		"c# anthropic app's own class": {"A.cs", "using MyApp;\nvar client = new AnthropicClient();\n", "", "anthropic"},
		"c# google":                    {"A.cs", "using System.Threading.Tasks;\nusing Google.GenAI;\nusing Google.GenAI.Types;\npublic class Ask {\n  public static async Task main() {\n    var client = new Client();\n    var response = await client.Models.GenerateContentAsync(model: \"gemini-3.8-flash\", contents: \"why is the sky blue?\");\n  }\n}\n", "google-gemini", "google-vertex"},
		"c# google target-typed":       {"A.cs", "using Google.GenAI;\nprivate readonly Client _client = new(apiKey: k);\n", "google-gemini", "google-vertex"},
		"c# google vertex":             {"A.cs", "using Google.GenAI;\nvar client = new Client(\n    project: project, location: location, enterprise: true\n);\n", "google-vertex", "google-gemini"},
		"c# google base url":           {"A.cs", "using Google.GenAI;\nusing Google.GenAI.Types;\nvar options = new HttpOptions { BaseUrl = \"https://openrouter.ai/api\" };\nvar client = new Client(apiKey: k, httpOptions: options);\n", "openrouter", "google-gemini"},
		"c# another Client":            {"A.cs", "using MyApp;\nusing Google.GenAI.Types;\nvar client = new Client();\n", "", "google-gemini"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, c.file), []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			inv, err := Scan(dir, nil)
			if err != nil {
				t.Fatal(err)
			}
			tier := map[string]string{}
			for _, p := range inv.Providers {
				tier[p.ID] = p.Tier
			}
			if c.want != "" && tier[c.want] != TierCalled || tier[c.not] == TierCalled {
				t.Errorf("want %q called and %s not: %v", c.want, c.not, tier)
			}
		})
	}
}
