package scanner

import (
	"slices"
	"strings"
	"testing"
)

// A developer's own .env next to the code: LLM_MODEL=gpt-4o-mini there must not
// hide the same model in the code (OWASP crAPI, commit 4f7d4cb), nor a vendor's
// name or a region. None of them is a secret.
func TestDotenvKeepsPublicNames(t *testing.T) {
	openai := "from langchain_openai import ChatOpenAI\nDEFAULT_MODELS = {\n    \"openai\": \"gpt-4o-mini\",\n}\ndef build(p):\n    return ChatOpenAI(model=DEFAULT_MODELS[p])\n"
	bedrock := "import boto3\nc = boto3.client(\"bedrock-runtime\", region_name=\"eu-central-1\")\nc.converse(modelId=\"anthropic.claude-3-haiku-20240307-v1:0\", messages=[])\n"
	for _, c := range []struct{ name, file, env, code, vendor, model, region string }{
		{"model", ".env", "export CHATBOT_LLM_MODEL=gpt-4o-mini\n", openai, "openai", "gpt-4o-mini", ""},
		{"quoted model with a comment", ".env", "LLM_MODEL=\"gpt-4o-mini\" # cheap\n", openai, "openai", "gpt-4o-mini", ""},
		{"model in .env.local", ".env.local", "LLM_MODEL=gpt-4o-mini\n", openai, "openai", "gpt-4o-mini", ""},
		{"maker in front", ".env", "LLM_MODEL=openai/gpt-4o-mini\n", openai, "openai", "gpt-4o-mini", ""},
		{"vendor's name", ".env", "LLM_PROVIDER=anthropic\n", bedrock, "bedrock", "anthropic.claude-3-haiku-20240307-v1:0", "eu-central-1"},
		{"region", ".env", "AWS_REGION=eu-central-1\n", bedrock, "bedrock", "anthropic.claude-3-haiku-20240307-v1:0", "eu-central-1"},
		{"region in a template", ".env.example", "AWS_REGION=eu-central-1\n", bedrock, "bedrock", "anthropic.claude-3-haiku-20240307-v1:0", "eu-central-1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.env, "app.py": c.code})
			if !contains(modelsOf(inv, c.vendor), c.model) {
				t.Errorf("models = %v, want %s", modelsOf(inv, c.vendor), c.model)
			}
			for _, p := range inv.Providers {
				if p.ID == c.vendor && c.region != "" && !slices.Contains(p.Regions, c.region) {
					t.Errorf("regions = %v, want %s", p.Regions, c.region)
				}
			}
		})
	}
}

// What could be a secret stays out of the report, also when it looks like a
// model but its setting is called a key or a password.
func TestDotenvStillHidesSecrets(t *testing.T) {
	for _, c := range []struct{ name, env, value string }{
		{"password shaped like a model", "ADMIN_PASSWORD=gpt-4o-mini\n", "gpt-4o-mini"},
		{"key shaped like a model", "INTERNAL_API_KEY=gpt-4o-mini\n", "gpt-4o-mini"},
		{"same value as a model and a secret", "LLM_MODEL=gpt-4o-mini\nDB_PASS=gpt-4o-mini\n", "gpt-4o-mini"},
		{"model under a name that says nothing", "PLAIN=gpt-4o-mini\n", "gpt-4o-mini"},
		{"fine-tuned model of the company", "LLM_MODEL=ft:gpt-4o-mini:acme-secret::abc123\n", "acme-secret"},
		{"company's own open model", "LLM_MODEL=meta-llama/acme-merger-codename\n", "acme-merger"},
		{"company's own model on Fireworks", "LLM_MODEL=accounts/fireworks/models/acme-merger\n", "acme-merger"},
		{"company's name in a deployment", "AZURE_DEPLOYMENT=gpt-4o-acmecorp\n", "acmecorp"},
		{"company's name inside an open model", "AZURE_DEPLOYMENT=llama-3-acme-layoffs-70b-instruct\n", "acme-layoffs"},
		{"company's name behind a maker", "LLM_MODEL=openai/gpt-4o-acmecorp\n", "acmecorp"},
		{"password of a model server", "MODEL_SERVER_PW=gpt-4o-mini\n", "gpt-4o-mini"},
		{"unknown value in a model setting", "LLM_MODEL=hunter2-hunter2\n", "hunter2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, full, _ := strings.Cut(strings.SplitN(c.env, "\n", 2)[0], "=")
			_, out := scanTree(t, map[string]string{".env": c.env,
				"app.py": "from openai import OpenAI\nc = OpenAI()\nc.chat.completions.create(model=\"" + full + "\", messages=[])\n"})
			if strings.Contains(out, c.value) {
				t.Errorf("%s reached the report", c.value)
			}
		})
	}
}
