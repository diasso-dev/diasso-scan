package scanner

import "testing"

// Gaps found 12-26 while writing to two scanned repos (dubinc/dub,
// crewAIInc/crewAI). One case each, plus the shapes that must not count.
func TestGap1226b(t *testing.T) {
	// dub apps/web/lib/api/links/malicious-link-check.ts.
	dub := `import { waitUntil } from "@vercel/functions";
import { experimental_evaluate as evaluate } from "ai";

export async function maliciousLinkCheck(url: string, domain: string) {
  try {
    const result = await evaluate({
      model: "typesafe-ai/jev",
      state: { url, domain },
      questions: {
        isMalicious: {
          type: "boolean",
          instructions: "Is this destination abusive to publish as a public short link?",
        },
      },
      providerOptions: {
        gateway: {
          zeroDataRetention: true,
        },
      },
    });
    return result.answers.isMalicious.probability > 0.5;
  } catch (e) {
    return false;
  }
}
`
	type tc struct {
		files map[string]string
		want  map[string]string // provider -> tier ("" = no row)
	}
	for name, c := range map[string]tc{
		"ai sdk evaluate, aliased": {map[string]string{"lib/api/links/malicious-link-check.ts": dub},
			map[string]string{"typesafe-ai": TierCalled}},
		"ai sdk evaluate, plain name": {map[string]string{"lib/check.ts": "import {\n  generateText,\n  experimental_evaluate,\n} from \"ai\";\n\nexport const check = (url: string) =>\n  experimental_evaluate({ model: \"typesafe-ai/jev\", state: { url }, questions: {} });\n"},
			map[string]string{"typesafe-ai": TierCalled}},
		// browserbase/stagehand shape: Playwright's page.evaluate in a file
		// that imports the AI SDK (and even the evaluate function itself).
		"page.evaluate is not the ai sdk": {map[string]string{"lib/agent.ts": "import { experimental_evaluate as evaluate, tool } from \"ai\";\nimport type { Page } from \"playwright\";\n\nexport const defaultModel = \"typesafe-ai/jev\";\nexport async function title(page: Page) {\n  return page.evaluate(() => document.title);\n}\nexport async function pick(page: Page) {\n  return await page.evaluate((model) => window.pick(model), \"typesafe-ai/jev\");\n}\n"},
			map[string]string{"typesafe-ai": TierMentioned}},
		"evaluate from another package": {map[string]string{"lib/calc.ts": "import { generateText } from \"ai\";\nimport { evaluate } from \"mathjs\";\n\nexport const run = (expr: string) => evaluate({ model: \"typesafe-ai/jev\", expr });\n"},
			map[string]string{"typesafe-ai": TierMentioned}},
		// crewAI serper_dev_tool.py: the base URL is the default of an env
		// read through a helper, api_url("SERPER_BASE_URL", "https://...").
		"py env-named base url default": {map[string]string{"tools/serper_dev_tool.py": `import os

from pydantic import Field
import requests

from crewai_tools.utilities.api_url import api_url


class SerperDevTool(BaseTool):
    base_url: str = Field(
        default_factory=lambda: api_url("SERPER_BASE_URL", "https://google.serper.dev")
    )

    def _make_api_request(self, search_query: str) -> dict:
        headers = {"X-API-KEY": os.environ["SERPER_API_KEY"]}
        response = requests.post(
            f"{self.base_url}/search", headers=headers, json={"q": search_query}, timeout=10
        )
        return response.json()
`}, map[string]string{"serper": TierCalled}},
		// crewAI serper_scrape_website_tool.py and brave_local_pois_tool.py:
		// black puts the key and the default on their own lines.
		"py env-named base url default, split lines": {map[string]string{
			"tools/serper_scrape_website_tool.py": "import requests\n\nfrom crewai_tools.utilities.api_url import api_url\n\n\ndef scrape(url, headers):\n    endpoint = api_url(\n        \"SERPER_SCRAPE_BASE_URL\", \"https://scrape.serper.dev\", \"/\"\n    )\n    return requests.post(endpoint, headers=headers, json={\"url\": url}, timeout=30)\n",
			"tools/brave_local_pois_tool.py":      "from pydantic import Field\n\nfrom crewai_tools.utilities.api_url import api_url\n\n\nclass BraveLocalPOIsTool(BraveSearchToolBase):\n    search_url: str = Field(\n        default_factory=lambda: api_url(\n            \"BRAVE_BASE_URL\",\n            \"https://api.search.brave.com\",\n            \"/res/v1/local/descriptions\",\n        )\n    )\n",
		}, map[string]string{"serper": TierCalled, "brave": TierCalled}},
		// jan autoqa/main.py: a test report server behind an ENDPOINT name is
		// not an AI endpoint.
		"py env-named default on another host": {map[string]string{"autoqa/main.py": "import os\nimport argparse\nfrom openai import OpenAI\n\nparser = argparse.ArgumentParser()\nparser.add_argument('--rp-endpoint', default=os.getenv('RP_ENDPOINT', 'https://reportportal.menlo.ai'))\nclient = OpenAI()\n"},
			map[string]string{"endpoint:reportportal.menlo.ai": "", "openai": TierCalled}},
		// A key that names a web page, or no setting at all, is still a mention.
		"py url after another string is not a setting": {map[string]string{"tools/links.py": "LINKS = [\n    link(\"SERPER_DOCS_URL\", \"https://google.serper.dev\"),\n    link(\"Serper\", \"https://scrape.serper.dev\"),\n]\n"},
			map[string]string{"serper": TierMentioned}},
	} {
		inv, _ := scanTree(t, c.files)
		for id, want := range c.want {
			if got := tierOf(inv, id); got != want {
				t.Errorf("%s: %s tier = %q, want %q", name, id, got, want)
			}
		}
	}
	// The evidence is the call (line 6) and its model id (line 7).
	inv, _ := scanTree(t, map[string]string{"lib/api/links/malicious-link-check.ts": dub})
	var call Finding
	for _, f := range inv.Findings {
		if f.Kind == "call" && f.Provider == "typesafe-ai" {
			call = f
		}
	}
	if call.Line != 6 || call.Match != "evaluate" || call.Model != "typesafe-ai/jev" {
		t.Errorf("dub call = line %d match %q model %q, want line 6, evaluate, typesafe-ai/jev", call.Line, call.Match, call.Model)
	}
}

// A vendor call quoted in a string (help text, an error message, a usage
// example) is text, not a call; a comment after the call changes nothing.
func TestGap1226bCallInString(t *testing.T) {
	for name, c := range map[string]struct {
		file, body string
		called     bool
	}{
		"py help text":     {"cli/help.py", "HELP = \"Example: llm = ChatOpenAI(model='gpt-4o') or client = OpenAI()\"\nprint(HELP)\n", false},
		"py error text":    {"llm/errors.py", "import openai\n\ndef fail():\n    raise ValueError(\"call client.chat.completions.create(model=...) on an OpenAI() client first\")\n", false},
		"ts usage text":    {"src/usage.ts", "const usage = \"const client = new OpenAI(); await client.chat.completions.create({ model })\";\nconsole.log(usage);\n", false},
		"py real call":     {"llm/client.py", "import os\nfrom openai import OpenAI\n\nlog(\"it's starting\"); client = OpenAI(api_key=os.environ[\"OPENAI_API_KEY\"])  # the user's key\n", true},
		"py f-string code": {"obs/tracing.py", "from openai import OpenAI\n\nprint(f\"models: {OpenAI(api_key=key).models.list()} loaded\")\n", true},
		"ts call in args":  {"src/client.ts", "import OpenAI from \"openai\";\n\nexport const client = wrap(\"openai\", new OpenAI({ apiKey: process.env.OPENAI_API_KEY }));\n", true},
	} {
		inv, _ := scanTree(t, map[string]string{c.file: c.body})
		if got := tierOf(inv, "openai") == TierCalled; got != c.called {
			t.Errorf("%s: openai called = %v, want %v", name, got, c.called)
		}
	}
}

// langchain_aws also ships SageMaker's client: importing only that one is
// not Bedrock.
func TestGap1226bLangchainAWSSageMaker(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"app/llm.py": "from langchain_aws import SagemakerEndpoint\nfrom langchain_aws.llms.sagemaker_endpoint import LLMContentHandler\n\n" +
		"llm = SagemakerEndpoint(endpoint_name=\"my-endpoint\", region_name=\"us-east-1\", content_handler=LLMContentHandler())\nprint(llm.invoke(\"hi\"))\n"})
	wantTiers(t, inv, map[string]string{"sagemaker": TierCalled, "bedrock": ""})
	inv, _ = scanTree(t, map[string]string{"app/llm.py": "from langchain_aws import ChatBedrockConverse, SagemakerEndpoint\n\n" +
		"chat = ChatBedrockConverse(model=\"anthropic.claude-3-5-sonnet-20240620-v1:0\")\nllm = SagemakerEndpoint(endpoint_name=\"my-endpoint\")\n"})
	wantTiers(t, inv, map[string]string{"sagemaker": TierCalled, "bedrock": TierCalled})
}
