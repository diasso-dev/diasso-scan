package scanner

import (
	"slices"
	"strings"
	"testing"
)

// Round 200: Agno puts each vendor behind a class of its own. A file with Agent(model=OpenAIChat(id="gpt-4o-mini"))
// gave "No AI vendor calls found", and OpenRouter and Cerebras were listed as OpenAI.
func TestAgnoModelClasses(t *testing.T) {
	app := func(imports, model string) map[string]string {
		return map[string]string{"app/team.py": "from agno.agent import Agent\n" + imports + "\n\nagent = Agent(\n    model=" + model + ",\n    markdown=True,\n)\nagent.print_response(\"hi\")\n"}
	}
	for _, c := range []struct {
		name, imports, model string
		vendor, tier, id     string // id: listed under the vendor
		not                  string // a vendor that must not count as called
	}{
		{"openai chat", "from agno.models.openai import OpenAIChat", `OpenAIChat(id="gpt-4o-mini")`, "openai", TierCalled, "gpt-4o-mini", ""},
		{"no model named", "from agno.models.openai import OpenAIResponses", `OpenAIResponses()`, "openai", TierCalled, "", ""},
		{"the submodule", "from agno.models.openai.chat import OpenAIChat", `OpenAIChat("gpt-4o-mini")`, "openai", TierCalled, "gpt-4o-mini", ""},
		{"renamed, over several lines", "from agno.models.anthropic import (\n    Claude as Model,\n)", `Model(id="claude-sonnet-4-5")`, "anthropic", TierCalled, "claude-sonnet-4-5", ""},
		{"claude on bedrock", "from agno.models.aws import Claude", `Claude(id="global.anthropic.claude-sonnet-4-5-20250929-v1:0")`, "bedrock", TierCalled, "global.anthropic.claude-sonnet-4-5-20250929-v1:0", "anthropic"},
		{"claude on vertex", "from agno.models.vertexai.claude import Claude", `Claude(id="claude-sonnet-4@20250514")`, "google-vertex", TierCalled, "claude-sonnet-4@20250514", "anthropic"},
		{"claude on azure", "from agno.models.azure import AzureFoundryClaude", `AzureFoundryClaude(id="claude-sonnet-4-5")`, "azure-openai", TierCalled, "", "anthropic"},
		{"gemini", "from agno.models.google import Gemini", `Gemini(id="gemini-3.7-flash")`, "google-gemini", TierCalled, "gemini-3.7-flash", "google-vertex"},
		{"gemini on vertex", "from agno.models.google import Gemini", `Gemini(id="gemini-3.7-flash", vertexai=True, project_id=P)`, "google-vertex", TierCalled, "gemini-3.7-flash", "google-gemini"},
		{"groq", "from agno.models.groq import Groq", `Groq(id="openai/gpt-oss-120b")`, "groq", TierCalled, "openai/gpt-oss-120b", "openai"},
		{"openrouter", "from agno.models.openrouter import OpenRouter", `OpenRouter(id="openai/gpt-4o")`, "openrouter", TierCalled, "openai/gpt-4o", "openai"},
		{"cerebras", "from agno.models.cerebras import Cerebras", `Cerebras(id="gpt-oss-120b")`, "cerebras", TierCalled, "gpt-oss-120b", "openai"},
		{"together", "from agno.models.together import Together", `Together(id="meta-llama/Llama-3.3-70B-Instruct-Turbo")`, "together", TierCalled, "meta-llama/Llama-3.3-70B-Instruct-Turbo", ""},
		{"perplexity", "from agno.models.perplexity import Perplexity", `Perplexity(id="sonar-pro")`, "perplexity", TierCalled, "sonar-pro", ""},
		{"embedder", "from agno.knowledge.embedder.openai import OpenAIEmbedder", `make(OpenAIEmbedder())`, "openai", TierCalled, "", ""},
		{"embedder, before 2.0", "from agno.embedder.cohere import CohereEmbedder", `make(CohereEmbedder())`, "cohere", TierCalled, "", ""},

		// Another address takes it somewhere else.
		{"openai class, groq's address", "from agno.models.openai import OpenAIChat", `OpenAIChat(id="llama-3.3-70b-versatile", base_url="https://api.groq.com/openai/v1")`, "groq", TierCalled, "llama-3.3-70b-versatile", "openai"},
		{"like", "from agno.models.openai.like import OpenAILike", `OpenAILike(id="deepseek-chat", base_url="https://api.deepseek.com")`, "deepseek", TierCalled, "deepseek-chat", "openai"},
		{"like, no address in code", "from agno.models.openai import OpenAILike", `OpenAILike(id=MODEL, base_url=BASE)`, "openai", "", "", "openai"},
		{"address from a setting, like the openai SDK's own client", "from agno.knowledge.embedder.openai import OpenAIEmbedder", `make(OpenAIEmbedder(api_key=cfg.key, base_url=cfg.url))`, "endpoint:(configured)", TierUnlisted, "", "openai"},
		{"litellm", "from agno.models.litellm import LiteLLM", `LiteLLM(id="anthropic/claude-sonnet-4-5")`, "anthropic", TierCalled, "anthropic/claude-sonnet-4-5", ""},
		{"litellm, address from a setting", "from agno.models.litellm import LiteLLM", `LiteLLM(id="openai/gpt-4o", api_base=BASE)`, "openai", TierMentioned, "", "openai"},
		{"on this machine", "from agno.models.openai import OpenAIChat", `OpenAIChat(id="x", base_url="http://localhost:1234/v1")`, "local", TierCalled, "", "openai"},

		// No call.
		{"only imported", "from agno.models.groq import Groq", `pick()`, "groq", "", "", "groq"},
		{"somebody else's class", "from mymodels.groq import Groq", `Groq(id="x")`, "groq", "", "", "groq"},
		{"in a text", "from agno.models.groq import Groq\nHELP = \"\"\"\nGroq(id='x')\n\"\"\"", `pick()`, "groq", "", "", "groq"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, app(c.imports, c.model))
			if got := tierOf(inv, c.vendor); got != c.tier && !(c.tier == "" && got == TierMentioned) {
				t.Errorf("%s tier = %q, want %q", c.vendor, got, c.tier)
			}
			if c.id != "" && !slices.Contains(modelsOf(inv, c.vendor), c.id) {
				t.Errorf("models of %s = %v, want %s", c.vendor, modelsOf(inv, c.vendor), c.id)
			}
			if c.not != "" && tierOf(inv, c.not) == TierCalled {
				t.Errorf("%s counts as called", c.not)
			}
		})
	}
}

// Each model stays with the class it is handed to, also when one file has several vendors.
func TestAgnoSeveralVendorsInOneFile(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"app/models.py": `from agno.models.cerebras import Cerebras
from agno.models.fireworks import Fireworks
from agno.models.groq import Groq
from agno.models.openai import OpenAIChat
from openai import OpenAI

other = OpenAI(base_url="https://openrouter.ai/api/v1")
MODELS = [
    OpenAIChat(id="gpt-4o-mini"),
    Groq(id="openai/gpt-oss-120b"),
    Cerebras(
        id="gpt-oss-120b",
    ),
    Fireworks(id="accounts/fireworks/models/glm-5p3"),
]
`})
	for id, want := range map[string]string{"openai": "gpt-4o-mini", "groq": "openai/gpt-oss-120b", "cerebras": "gpt-oss-120b", "fireworks": "accounts/fireworks/models/glm-5p3"} {
		if got := modelsOf(inv, id); tierOf(inv, id) != TierCalled || !slices.Equal(got, []string{want}) {
			t.Errorf("%s: tier %q, models %v, want %s", id, tierOf(inv, id), got, want)
		}
	}
}

// Agno's own default at Fireworks is off. The name is not in the user's code, so the note says where it comes from.
func TestAgnoFireworksDefault(t *testing.T) {
	setDay(t, "2027-01-01")
	const imp = "from agno.agent import Agent\nfrom agno.models.fireworks import Fireworks\n"
	scan := func(src string) Provider {
		inv, _ := scanTree(t, map[string]string{"app/x.py": imp + src})
		for _, p := range inv.Providers {
			if p.ID == "fireworks" {
				return p
			}
		}
		return Provider{}
	}
	p := scan("agent = Agent(model=Fireworks())\n")
	if p.Tier != TierCalled || len(p.Shutdowns) != 1 || !strings.Contains(p.Shutdowns[0].Text, "stopped serving accounts/fireworks/models/gpt-oss-120b") {
		t.Errorf("default: tier %q, shutdowns %v", p.Tier, p.Shutdowns)
	}
	if want := "Agno's Fireworks() is called without a model at app/x.py:3. It uses its default there, accounts/fireworks/models/gpt-oss-120b since Agno 2.6.2."; !strings.Contains(p.Note, want) {
		t.Errorf("note = %q, want %q", p.Note, want)
	}
	for name, src := range map[string]string{
		"a model that stays": "Fireworks(id=\"accounts/fireworks/models/glm-5p3\")\n",
		"from a variable":    "Fireworks(id=MODEL)\n",
		"positional":         "Fireworks(MODEL)\n",
		"all arguments":      "Fireworks(**conf)\n",
		"another address":    "Fireworks(base_url=\"https://api.groq.com/openai/v1\")\n",
	} {
		if p := scan(src); len(p.Shutdowns) > 0 || p.Note != "" {
			t.Errorf("%s: shutdowns %v, note %q", name, p.Shutdowns, p.Note)
		}
	}
}

// Agno also takes "provider:model" as a string (agno/models/utils.py, its own names for the vendors).
func TestAgnoModelStrings(t *testing.T) {
	for _, c := range []struct{ src, vendor, model string }{
		{"from agno.agent import Agent\na = Agent(model=\"openai:gpt-4o-mini\")\n", "openai", "gpt-4o-mini"},
		{"from agno.agent import Agent\na = Agent(name=\"x\", reasoning_model=\"aws-bedrock:amazon.nova-pro-v1:0\")\n", "bedrock", "amazon.nova-pro-v1:0"},
		{"from agno.team import Team\na = Team(members=[], model='groq:openai/gpt-oss-120b')\n", "groq", "openai/gpt-oss-120b"},
	} {
		inv, _ := scanTree(t, map[string]string{"app/x.py": c.src})
		if tierOf(inv, c.vendor) != TierCalled || !slices.Contains(modelsOf(inv, c.vendor), c.model) {
			t.Errorf("%s: %s tier %q, models %v", c.src, c.vendor, tierOf(inv, c.vendor), modelsOf(inv, c.vendor))
		}
	}
	inv, _ := scanTree(t, map[string]string{"app/x.py": "from mine import Agent\na = Agent(model=\"openai:gpt-4o-mini\")\n"})
	if tierOf(inv, "openai") == TierCalled {
		t.Error("somebody else's Agent counts as a call")
	}
}

// Every vendor the two tables name must be one of ours.
func TestAgnoTablesNameKnownVendors(t *testing.T) {
	for _, m := range []map[string]string{agnoClass, agnoKey} {
		for k, id := range m {
			if id != agnoLike && id != agnoLite && byID[id] == nil {
				t.Errorf("%s: no vendor %q", k, id)
			}
		}
	}
}
