package scanner

import (
	"strings"
	"testing"
	"time"
)

// Bedrock, Azure and Vertex AI have their own days. A call there gets the cloud's day and never the maker's.
func TestCloudEndDates(t *testing.T) {
	old := now
	defer func() { now = old }()
	now = func() time.Time { return time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC) }
	azure := func(m string) string {
		return "from openai import AzureOpenAI\nc = AzureOpenAI(azure_endpoint=\"https://x.openai.azure.com\")\nr = c.chat.completions.create(model=\"" + m + "\", messages=m)\n"
	}
	bedrock := func(m string) string {
		return "import boto3\nc = boto3.client(\"bedrock-runtime\")\nr = c.converse(modelId=\"" + m + "\", messages=m)\n"
	}
	vertex := func(m string) string {
		return "from google import genai\nc = genai.Client(vertexai=True, project=\"p\", location=\"us-central1\")\nr = c.models.generate_content(model=\"" + m + "\", contents=m)\n"
	}
	claude := func(m string) string {
		return "from anthropic import AnthropicVertex\nc = AnthropicVertex(region=\"global\", project_id=\"p\")\nr = c.messages.create(model=\"" + m + "\", max_tokens=9, messages=m)\n"
	}
	for _, c := range []struct {
		name, id, code string
		want           []string // parts of the one note; none = no note
	}{
		{"bedrock", "bedrock", bedrock("anthropic.claude-opus-4-1-20250805-v1:0"), []string{"Amazon stops serving anthropic.claude-opus-4-1-20250805-v1:0 on the Amazon Bedrock API on 2027-01-08.", "model-lifecycle-legacy"}},
		{"bedrock profile", "bedrock", bedrock("us.anthropic.claude-opus-4-5-20251101-v1:0"), []string{"us.anthropic.claude-opus-4-5-20251101-v1:0 on the Amazon Bedrock API on 2027-05-23."}},
		{"bedrock GovCloud", "bedrock", bedrock("us-gov.anthropic.claude-sonnet-4-5-20250929-v1:0"), []string{"2027-04-08", "GovCloud has until 2027-04-27"}},
		{"bedrock, other days in other regions", "bedrock", bedrock("anthropic.claude-3-haiku-20240307-v1:0"), []string{"2026-09-10", "until 2026-11-27 in ca-central-1"}},
		{"bedrock without a version", "bedrock", bedrock("zai.glm-4.7"), []string{"2027-03-30"}},
		{"bedrock, id without a hyphen", "bedrock", bedrock("deepseek.v3.1"), []string{"2027-03-30"}},
		{"bedrock, TwelveLabs", "bedrock", bedrock("twelvelabs.pegasus-1-2-v1:0"), []string{"2027-03-22"}},
		{"bedrock, no day", "bedrock", bedrock("anthropic.claude-opus-4-7"), nil},
		{"azure", "azure-openai", azure("gpt-4o"), []string{"Microsoft stops serving gpt-4o on the Azure OpenAI and Foundry API on 2027-04-14.", "deployment", "2024-05-13 already stops on 2027-01-14"}},
		{"azure, dated name", "azure-openai", azure("gpt-4o-2024-05-13"), []string{"2027-01-14"}},
		{"azure, past", "azure-openai", azure("o3-mini"), []string{"said it would stop", "2026-11-19"}},
		{"azure, a deployment's own name", "azure-openai", azure("my-chat"), nil},
		{"azure, years away", "azure-openai", azure("gpt-6-luna"), nil},
		{"vertex", "google-vertex", vertex("gemini-3.6-flash"), []string{"Google stops serving gemini-3.6-flash on the Vertex AI API on 2027-01-28.", "gemini-4-hydrogen"}},
		{"vertex, still listed after its day", "google-vertex", vertex("gemini-2.5-pro"), []string{"Google said it would stop serving gemini-2.5-pro on the Vertex AI API on 2026-10-20, and that date has passed."}},
		{"vertex, retired", "google-vertex", vertex("gemini-2.0-flash"), []string{"Google stopped serving", "2026-06-01", "models/model-versions"}},
		{"azure, the same model elsewhere in Foundry", "azure-openai", azure("Phi-4"), []string{"2027-01-17", "Microsoft names microsoft--phi-4 on Foundry Managed Compute as the replacement."}},
		{"vertex, a replacement on the page for partner models", "google-vertex", claude("claude-sonnet-4-5@20250929"), []string{"2026-12-08", "Google names Claude Sonnet 4.6 as the replacement."}},
		{"vertex, Claude with its day", "google-vertex", claude("claude-opus-4-5@20251101"), []string{"2027-01-22", "deprecations/partner-models"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{"app/a.py": c.code})
			p := providerOf(inv, c.id)
			if p == nil {
				t.Fatalf("no %s in %+v", c.id, inv.Providers)
			}
			if c.want == nil {
				if len(p.Shutdowns) != 0 {
					t.Fatalf("a note: %+v", p.Shutdowns)
				}
				return
			}
			if len(p.Shutdowns) != 1 {
				t.Fatalf("%d notes, models %q: %+v", len(p.Shutdowns), p.Models, p.Shutdowns)
			}
			for _, w := range c.want {
				if !strings.Contains(p.Shutdowns[0].Text, w) {
					t.Errorf("no %q in %s", w, p.Shutdowns[0].Text)
				}
			}
		})
	}
	for _, id := range []string{"gpt-image-2.6-flare", "gpt-image-2.5-sunburst", "gpt-realtime-translate"} { // OpenAI's, not only Azure's
		if f := modelFamily(id); f != "openai" {
			t.Errorf("%s: family %q", id, f)
		}
	}
	// A comma that the sentence needs doesn't belong in the field.
	if s := shutdowns("azure-openai", []string{"tts-hd"}); len(s) != 1 || s[0].Replacement != "its own voices, like MAI-Voice-2.1" || !strings.Contains(s[0].Text, "MAI-Voice-2.1, as the replacement") {
		t.Errorf("tts-hd: %+v", s)
	}
	if s := shutdowns("azure-openai", []string{"Cohere-command-a-plus-05-2026"}); len(s) != 1 || s[0].Date != "2026-10-16" {
		t.Errorf("Command A+: %+v", s)
	}
	// The maker's own rows keep their own page, also when a cloud lists the same id first.
	if s := shutdowns("anthropic", []string{"claude-opus-4-5"}); len(s) != 1 || !strings.Contains(s[0].Source, "platform.claude.com") {
		t.Errorf("anthropic: %+v", s)
	}
	for id, want := range map[string][]string{
		"gpt-4o":           {"OpenAI stops serving gpt-4o on the OpenAI API on 2027-01-14", "Azure OpenAI and Foundry API on 2027-04-14"},
		"gemini-3.6-flash": {"Vertex AI API on 2027-01-28", "Only a cloud gives a day"},
		"bedrock/us.anthropic.claude-opus-4-1-20250805-v1:0": {"2027-01-08"},
	} {
		got := EndDate(id)
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q in %s", id, w, got)
			}
		}
	}
	if got := EndDate("gpt-4o"); strings.Contains(got, "Only a cloud") {
		t.Errorf("OpenAI has a day: %s", got)
	}
	if got := EndDate("gpt-6-luna"); !strings.Contains(got, "Microsoft Azure") || strings.Contains(got, "not in here") {
		t.Errorf("the clouds are read now: %s", got)
	}
}
