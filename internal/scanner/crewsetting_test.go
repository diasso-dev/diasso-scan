package scanner

import (
	"strings"
	"testing"
)

// CrewAI's LLM() takes the same "provider/model" ids as LiteLLM, but a repo
// that uses it often has no LiteLLM of its own. The model is the default of a
// settings class in another file, and the call gets a variable.
func TestCrewAIModelFromSetting(t *testing.T) {
	setDay(t, "2027-01-02")
	const build = "from crewai import LLM\n\ndef build_llm(model, url=None):\n    kwargs = {\"model\": model}\n    if url:\n        return LLM(provider=\"openai\", base_url=url, **kwargs)\n    return LLM(**kwargs)\n"
	const setting = "class Settings(BaseSettings):\n    default_llm_model: str = \"anthropic/claude-sonnet-4-5-20250929\"\n"
	for name, files := range map[string]map[string]string{
		"crewai":         {"app/llm.py": build, "app/settings.py": setting},
		"one argument":   {"app/llm.py": "from crewai import LLM\n\nllm = LLM(model=settings.default_llm_model)\n", "app/settings.py": setting},
		"dspy":           {"app/llm.py": "import dspy\n\nlm = dspy.LM(cfg.model)\n", "app/settings.py": setting},
		"manager":        {"app/llm.py": build, "app/settings.py": "class Settings(BaseSettings):\n    manager_llm_model: str = \"anthropic/claude-sonnet-4-5-20250929\"\n"},
		"OpenAI as well": {"app/llm.py": build, "app/settings.py": setting, "app/voice.py": "from openai import OpenAI\n\nc = OpenAI()\n"},
	} {
		t.Run(name, func(t *testing.T) {
			inv, out := scanTree(t, files)
			if strings.Contains(out, "LiteLLM") || !strings.Contains(out, "(the default of a setting, your LLM library sends to this provider)") {
				t.Errorf("no LiteLLM in this repo, the evidence has to say so:\n%s", out)
			}
			if got := tierOf(inv, "anthropic"); got != TierCalled {
				t.Fatalf("anthropic tier = %q, want %q", got, TierCalled)
			}
			if p := providerOf(inv, "anthropic"); len(p.Shutdowns) != 1 {
				t.Errorf("shutdown notes = %v, want one for Claude Sonnet 4.5", p.Shutdowns)
			}
		})
	}
	for name, files := range map[string]map[string]string{
		"no such library":         {"app/llm.py": "from mylib import LLM\n\nllm = LLM(model=m)\n", "app/settings.py": setting},
		"import without a call":   {"app/llm.py": "from crewai import Agent\n\na = Agent(role=\"r\")\n", "app/settings.py": setting},
		"call in a test":          {"tests/test_llm.py": build, "app/settings.py": setting},
		"setting in a test":       {"app/llm.py": build, "tests/settings.py": setting},
		"the call names a model":  {"app/llm.py": "from crewai import LLM\n\nllm = LLM(model=\"openai/gpt-5.5\")\n", "app/settings.py": setting},
		"the call has an address": {"app/llm.py": "from crewai import LLM\n\nllm = LLM(model=m, base_url=\"https://openrouter.ai/api/v1\")\n", "app/settings.py": setting},
		"a router takes such ids": {"app/llm.py": build, "app/settings.py": setting, "app/other.py": "from openai import OpenAI\n\nc = OpenAI(base_url=\"https://openrouter.ai/api/v1\")\n"},
		"a list of names":         {"app/llm.py": build, "app/settings.py": "MODELS = [\"anthropic/claude-sonnet-4-5-20250929\"]\n"},
		"help text":               {"app/llm.py": build, "app/settings.py": "parser.add_argument(\"--model\", help=\"anthropic/claude-sonnet-4-5-20250929\")\n"},
	} {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, files)
			if got := tierOf(inv, "anthropic"); got == TierCalled {
				t.Errorf("anthropic tier = %q, want no call", got)
			}
		})
	}
}
