package scanner

import (
	"strings"
	"testing"
)

// A class or file named for the vendor, with that vendor's own model in it and
// an address anybody may leave out: unset, the client calls the vendor
// (happyvertical/sdk packages/ai/src/shared/providers/anthropic.ts, whose
// default Claude model is off since October 2025; round 217).
func TestVendorNamedClassWithBareBaseURL(t *testing.T) {
	setDay(t, "2027-01-01")
	happy := `export class AnthropicProvider implements AIInterface {
  private client: any;
  constructor(options: AnthropicOptions) {
    this.options = normalize({ defaultModel: 'claude-3-5-sonnet-20241022', ...options });
  }
  private async ensureClient() {
    const { Anthropic } = await import('@anthropic-ai/sdk');
    this.client = new Anthropic({
      apiKey: this.options.apiKey,
      baseURL: this.options.baseUrl,
    });
  }
  async chat(messages: any) {
    return this.client.messages.create({ model: this.options.defaultModel, max_tokens: 9, messages });
  }
}
`
	py := `from openai import OpenAI

class OpenAIProvider:
    def __init__(self, api_key, base_url=None, model="gpt-4o"):
        self.model = model
        self.client = OpenAI(api_key=api_key, base_url=base_url)

    def chat(self, messages):
        return self.client.chat.completions.create(model=self.model, messages=messages)
`
	noClass := `import Anthropic from "@anthropic-ai/sdk";
const DEFAULT_MODEL = "claude-3-5-sonnet-20241022";
export async function run(o: any, messages: any) {
  const client = new Anthropic({ apiKey: o.apiKey, baseURL: o.baseUrl });
  return client.messages.create({ model: o.model ?? DEFAULT_MODEL, max_tokens: 9, messages });
}
`
	for name, c := range map[string]struct {
		file, src, id string
		called        bool
	}{
		"typescript class":      {"src/llm.ts", happy, "anthropic", true},
		"python class":          {"app/llm.py", py, "openai", true},
		"file name":             {"src/providers/anthropic.ts", noClass, "anthropic", true},
		"no name":               {"src/llm.ts", noClass, "anthropic", false},
		"no model":              {"app/llm.py", strings.Replace(py, `"gpt-4o"`, "None", 1), "openai", false},
		"another maker's model": {"app/llm.py", strings.Replace(py, `"gpt-4o"`, `"deepseek-chat"`, 1), "openai", false},
		"two makers' models":    {"app/llm.py", py + "\nFAST = \"deepseek-chat\"\n", "openai", false},
		"compatible class":      {"app/llm.py", strings.Replace(py, "OpenAIProvider", "OpenAICompatibleProvider", 1), "openai", false},
		"class of another name": {"app/openai.py", strings.Replace(py, "OpenAIProvider", "GroqProvider", 1), "openai", false},
		// trae-agent's openai_client.py only looks for a name in the model it is given.
		"model only in a check":  {"app/llm.py", strings.Replace(py, `"gpt-4o"`, `None`, 1) + "\n    def hot(self):\n        return \"o4-mini\" not in self.model\n", "openai", false},
		"model only compared":    {"src/llm.ts", strings.Replace(happy, `defaultModel: 'claude-3-5-sonnet-20241022', `, "", 1) + "const old = (m: string) => m === 'claude-3-opus-20240229' || m.startsWith('claude-3-haiku-20240307');\n", "anthropic", false},
		"model only in a remark": {"app/llm.py", strings.Replace(py, `"gpt-4o"`, `None`, 1) + "# \"gpt-4o\"\n", "openai", false},
	} {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			p := providerOf(inv, c.id)
			if got := p != nil && p.Tier == TierCalled; got != c.called {
				t.Fatalf("called = %v, want %v (%+v)", got, c.called, p)
			}
			if c.called && len(p.Shutdowns) != 1 {
				t.Errorf("shutdown notes = %v, want one", p.Shutdowns)
			}
		})
	}
}
