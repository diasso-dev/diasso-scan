package scanner

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// Round 181, The-Swarm-Corporation/AutoHedge and Open-MAI-Dx-Orchestrator: the
// swarms package hands an Agent's model name to LiteLLM. We only had the vendor
// as "mentioned", so nobody saw that gpt-4o-mini stops on January 14.
func TestSwarmsAgentCallsItsModelsVendor(t *testing.T) {
	py := func(src string) map[string]string { return map[string]string{"app/workers.py": src} }
	const imp = "from swarms import Agent\n\n"
	agent := func(args string) string {
		return "a = Agent(\n    agent_name=\"Risk\",\n" + args + "    max_loops=1,\n)\n"
	}
	long := "    system_prompt=\"\"\"\n" + strings.Repeat("    - Say what you see :) and (why\n    # Heading, it's one\n", 40) + "    \"\"\",\n"

	checkSent(t, []sentCase{
		{"AutoHedge", py(imp + agent("    model_name=\"gpt-4o-mini\",\n")), "openai", TierCalled, "gpt-4o-mini"},
		{"a prompt of 80 lines before the model", py(imp + agent(long+"    model_name=\"gpt-4o-mini\",\n")), "openai", TierCalled, "gpt-4o-mini"},
		{"one line", py(imp + "print(Agent(model_name='gpt-4o-mini').run('hi'))\n"), "openai", TierCalled, "gpt-4o-mini"},
		{"import over several lines, renamed", py("from swarms.structs.agent import (\n    Agent as Worker,\n)\n\nw = Worker(model_name=\"gpt-4o-mini\")\n"), "openai", TierCalled, "gpt-4o-mini"},
		{"the module", py("import swarms\n\nw = swarms.Agent(model_name=\"gpt-4o-mini\")\n"), "openai", TierCalled, "gpt-4o-mini"},
		{"provider in front", py(imp + agent("    model_name=\"groq/llama-3.3-70b-versatile\",\n")), "groq", TierCalled, "groq/llama-3.3-70b-versatile"},
		{"the default of a setting", py(imp + "class Panel:\n    def __init__(\n        self,\n        model_name: str = \"gpt-4o-mini\",\n    ):\n        self.model_name = model_name\n        self.a = Agent(\n            agent_name=\"x\",\n            model_name=self.model_name,\n        )\n"), "openai", TierCalled, "gpt-4o-mini"},
		{"own address", py(imp + agent("    model_name=\"openai/gpt-4o-mini\",\n    llm_base_url=\"https://openrouter.ai/api/v1\",\n")), "openrouter", TierCalled, ""},

		// Another client sends it, or we don't know where it goes.
		{"llm= is another client", py(imp + agent("    model_name=\"gpt-4o-mini\",\n    llm=local_model,\n")), "openai", TierMentioned, ""},
		{"an address from a variable", py(imp + agent("    model_name=\"openai/gpt-4o-mini\",\n    llm_base_url=BASE,\n")), "openai", TierMentioned, ""},
		{"somebody else's Agent", py("from myagents import Agent\n\n" + agent("    model_name=\"gpt-4o-mini\",\n")), "openai", TierMentioned, ""},
		{"swarms without its Agent", py("from swarms import Conversation\nfrom mine import Agent\n\n" + agent("    model_name=\"gpt-4o-mini\",\n")), "openai", TierMentioned, ""},
	})

	// Text and comments make no agent, and the agent's name is no model.
	for name, src := range map[string]string{
		"in a prompt":   imp + "HELP = \"\"\"Write this:\nx = Agent(model_name=\"gpt-4o-mini\")\n\"\"\"\n",
		"commented out": imp + "# x = Agent(\n#     model_name=\"gpt-4o-mini\",\n# )\n",
		"agent's name":  imp + "x = Agent(agent_name=\"gpt-4o-mini\", tools=[f(model_name=\"gpt-4o-mini\")])\n",
	} {
		inv, _ := scanTree(t, py(src))
		if got := tierOf(inv, "openai"); got == TierCalled {
			t.Errorf("%s: openai counts as called", name)
		}
	}

	// The call stands on the line of the Agent, and both vendors are there.
	inv, _ := scanTree(t, py(imp+agent("    model_name=\"gpt-4o-mini\",\n")+"b = Agent(model_name=\"anthropic/claude-sonnet-4-5\")\n"))
	if tierOf(inv, "anthropic") != TierCalled || tierOf(inv, "openai") != TierCalled {
		t.Errorf("two agents: anthropic %q, openai %q", tierOf(inv, "anthropic"), tierOf(inv, "openai"))
	}
	if !slices.ContainsFunc(inv.Findings, func(f Finding) bool { return f.Kind == "call" && f.Provider == "openai" && f.Line == 3 }) {
		t.Error("no OpenAI call on line 3")
	}
}

// A file of calls that never close must not take long.
func TestSwarmsUnclosedCallsAreCheap(t *testing.T) {
	src := "from swarms import Agent\n" + strings.Repeat("Agent(a='\n", 50000)
	start := time.Now()
	scanTree(t, map[string]string{"app/x.py": src})
	if d := time.Since(start); d > 20*time.Second {
		t.Errorf("took %s", d)
	}
}
