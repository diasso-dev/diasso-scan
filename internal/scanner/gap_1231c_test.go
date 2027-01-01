package scanner

import "testing"

// The model is the default of a setting, the call only passes a variable
// (server rounds 88 and 104: BowerBot, rdkit-mcp-server).
func TestModelFromSetting(t *testing.T) {
	setDay(t, "2027-01-01")
	const call = "import litellm\n\nasync def ask(cfg, m):\n    kwargs = {\"model\": cfg.model, \"messages\": m}\n    return await litellm.acompletion(**kwargs)\n"
	for name, setting := range map[string]string{
		"settings class":  "class LLMSettings(BaseModel):\n    model: str = \"gpt-4o\"\n",
		"field":           "class S(BaseSettings):\n    llm_model: str = Field(default=\"gpt-4o\", description=\"x\")\n",
		"constant":        "DEFAULT_MODEL = \"gpt-4o\"\n",
		"environment":     "MODEL_NAME = os.getenv(\"MODEL_NAME\", \"gpt-4o\")\n",
		"command line":    "parser.add_argument(\"--model\", \"-m\", type=str, default=\"gpt-4o\", help=\"model\")\n",
		"optional string": "class S:\n    model: str | None = 'gpt-4o'\n",
	} {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{"app/agent.py": call, "app/config.py": setting})
			wantTiers(t, inv, map[string]string{"openai": TierCalled})
			if p := providerOf(inv, "openai"); p != nil && len(p.Shutdowns) != 1 {
				t.Errorf("shutdown notes = %v, want one for gpt-4o", p.Shutdowns)
			}
		})
	}
	const setting = "class LLMSettings(BaseModel):\n    model: str = \"gpt-4o\"\n"
	for name, files := range map[string]map[string]string{
		"no LiteLLM call":        {"app/agent.py": "import litellm\n\nn = litellm.token_counter(model=m, text=t)\n", "app/config.py": setting},
		"the call names a model": {"app/agent.py": "import litellm\n\nlitellm.completion(model=\"anthropic/claude-sonnet-4-5\", messages=m)\n", "app/config.py": setting},
		"the call has an address": {"app/agent.py": "import litellm\n\nlitellm.completion(model=m, messages=x, api_base=cfg.url)\n",
			"app/config.py": setting},
		"another client has it":    {"app/agent.py": call, "app/other.py": "from openai import OpenAI\n\nc = OpenAI(base_url=\"https://openrouter.ai/api/v1\")\n", "app/config.py": setting},
		"call in a test":           {"tests/test_agent.py": call, "app/config.py": setting},
		"setting in a test":        {"app/agent.py": call, "tests/config.py": setting},
		"a price table":            {"app/agent.py": call, "app/config.py": "PRICES = {\"gpt-4o\": 2.5}\n"},
		"a list of names":          {"app/agent.py": call, "app/config.py": "MODELS = [\"gpt-4o\", \"gpt-4.1\"]\n"},
		"argument of a function":   {"app/agent.py": call, "app/config.py": "n = count(text, model=\"gpt-4o\")\n"},
		"argument on its own line": {"app/agent.py": call, "app/config.py": "n = count(\n    text,\n    model=\"gpt-4o\",\n)\nk = count(text,\n    model=\"gpt-4o\")\n"},
		"help text":                {"app/agent.py": call, "app/config.py": "parser.add_argument(\"--model\", help=\"gpt-4o\")\n"},
	} {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, files)
			if got := tierOf(inv, "openai"); got == TierCalled {
				t.Errorf("openai tier = %q, want no call", got)
			}
		})
	}
}

// Pydantic AI: the code puts the provider in front of a model it gets from
// somewhere else.
func TestPydanticModelPrefix(t *testing.T) {
	setDay(t, "2027-01-01")
	const agent = "from pydantic_ai import Agent\n\ndef create(model=None):\n    model_str = model or \"gpt-4o\"\n    if not model_str.startswith(\"openai:\"):\n        model_str = f\"openai:{model_str}\"\n    return Agent(model_str)\n"
	inv, _ := scanTree(t, map[string]string{"app/agent.py": agent})
	wantTiers(t, inv, map[string]string{"openai": TierCalled})
	if p := providerOf(inv, "openai"); p != nil && len(p.Shutdowns) != 1 {
		t.Errorf("shutdown notes = %v, want one for gpt-4o", p.Shutdowns)
	}
	for name, body := range map[string]string{
		"no Pydantic AI": "import x\n\nk = f\"openai:{model}\"\n",
		"not a model":    "from pydantic_ai import Agent\n\nk = f\"openai:{user_id}\"\n",
		"in a sentence":  "from pydantic_ai import Agent\n\nlog(f\"openai:{model} failed\")\n",
	} {
		inv, _ := scanTree(t, map[string]string{"app/a.py": body})
		if got := tierOf(inv, "openai"); got == TierCalled {
			t.Errorf("%s: openai tier = %q, want no call", name, got)
		}
	}
}
