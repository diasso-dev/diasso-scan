package scanner

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func scanOneFile(t *testing.T, file, src string) *Inventory {
	t.Helper()
	inv, _ := scanTree(t, map[string]string{file: src})
	return inv
}

// Round 236: GitHub Models is retired. Its action is the most common way in, and version 3 of it asks Copilot instead.
func TestGitHubModelsInWorkflows(t *testing.T) {
	const wf = ".github/workflows/a.yml"
	step := func(uses, with string) string {
		return "on: issues\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v6\n      - name: ask\n        uses: " + uses + "\n        with:\n          prompt: |\n            Is this a bug?\n            provider: copilot\n" + with + "      - run: echo done\n"
	}
	run := func(cmd string) string {
		return "on: issues\njobs:\n  a:\n    steps:\n      - run: " + cmd + "\n"
	}
	for _, c := range []struct{ name, src, want, model string }{
		{"v1", step("actions/ai-inference@v1", ""), "github-models", ""},
		{"home assistant", step("actions/ai-inference@v2.1.1", "          model: openai/gpt-4o-mini\n"), "github-models", "openai/gpt-4o-mini"},
		{"quoted", step("'actions/ai-inference@v2'", "          model: \"openai/gpt-4o\"\n"), "github-models", "openai/gpt-4o"},
		{"sha with its version", step("actions/ai-inference@a7805884c80886efc241e94a5351df715968a0ad # v2.1.1", ""), "github-models", ""},
		{"own address of GitHub Models", step("actions/ai-inference@v1", "          endpoint: https://models.github.ai/orgs/acme/inference\n"), "github-models", ""},
		{"gh models run", run(`gh models run openai/gpt-4o-mini "hi"`), "github-models", "openai/gpt-4o-mini"},
		{"gh models run behind a pipe", run("|\n          cat pr.json | gh models run xai/grok-3-mini \\\n            \"sum up\" > s.md"), "github-models", "xai/grok-3-mini"},
		{"gh models eval", run("gh models eval my.prompt.yml --json"), "github-models", ""},
		{"step that starts with uses", "jobs:\n  a:\n    steps:\n    - uses: actions/ai-inference@v2\n      with:\n        model: openai/gpt-4o\n    - uses: actions/ai-inference@v3\n      with:\n        provider: copilot\n", "github-models github-copilot", "openai/gpt-4o"},

		{"model from a variable", step("actions/ai-inference@v2", "          model: ${{ vars.MODEL }}\n"), "github-models", ""},
		{"v2 with copilot", step("actions/ai-inference@v2", "          provider: copilot\n          model: claude-sonnet-4.5\n"), "github-copilot", "claude-sonnet-4.5"},
		{"v3", step("actions/ai-inference@v3", "          model: ''\n"), "github-copilot", ""},
		{"v3 by sha", step("actions/ai-inference@2c43c91ae16266ca159d311430343c67a5ffa222 # v3", ""), "github-copilot", ""},
		{"main", step("actions/ai-inference@main", ""), "github-copilot", ""},

		{"sha alone", step("actions/ai-inference@0123456789012345678901234567890123456789", ""), "", ""},
		{"provider from an input", step("actions/ai-inference@v2", "          provider: ${{ inputs.provider }}\n"), "", ""},
		{"address from a variable", step("actions/ai-inference@v2", "          endpoint: ${{ vars.ENDPOINT }}\n"), "", ""},
		{"another action", step("acme/ai-inference@v1", ""), "", ""},
		{"comment", "jobs:\n  a:\n    steps:\n      # - uses: actions/ai-inference@v1\n      # gh models run openai/gpt-4o\n      - run: echo hi\n", "", ""},
		{"only talked about", run(`echo "install it, then gh models run works"`), "", ""},
		{"gh models list", run("gh models list"), "", ""},
	} {
		inv := scanOneFile(t, wf, c.src)
		for _, id := range []string{"github-models", "github-copilot"} {
			want := ""
			if slices.Contains(strings.Fields(c.want), id) {
				want = TierMentioned // a workflow isn't the product
			}
			if got := tierOf(inv, id); got != want {
				t.Errorf("%s: %s = %q, want %q", c.name, id, got, want)
			}
		}
		if c.model != "" {
			id := strings.Fields(c.want)[0]
			if got := modelsOf(inv, id); !slices.Equal(got, []string{c.model}) {
				t.Errorf("%s: models of %s = %v, want %s", c.name, id, got, c.model)
			}
			for _, p := range inv.Providers {
				if p.ID != id && slices.Contains(p.Models, c.model) {
					t.Errorf("%s: %s is also under %s", c.name, c.model, p.ID)
				}
			}
		}
	}
	if got := modelsOf(scanOneFile(t, wf, step("actions/ai-inference@v2", "          model: ${{ vars.MODEL }}\n")), "github-models"); len(got) != 0 {
		t.Errorf("an expression is listed as a model: %v", got)
	}
	// The same step in a file that is no workflow and no action says nothing.
	wantTiers(t, scanOneFile(t, "config/a.yml", "text: |\n  gh models run openai/gpt-4o\n"), map[string]string{"github-models": ""})
}

func TestGitHubModelsRetired(t *testing.T) {
	const said = "GitHub retired GitHub Models on 2026-07-30: its inference API is no longer available to any customer. Source: https://docs.github.com/en/github-models (read 2027-01-01)."
	py := "import os\nfrom openai import OpenAI\nclient = OpenAI(base_url=\"https://models.github.ai/inference\", api_key=os.environ[\"GITHUB_TOKEN\"])\nclient.chat.completions.create(model=\"openai/gpt-4o-mini\", messages=m)\n"
	notes := func(inv *Inventory) (out []Shutdown) {
		for _, p := range inv.Providers {
			if p.ID == "github-models" {
				out = append(out, p.Shutdowns...)
			} else if len(p.Shutdowns) > 0 {
				t.Errorf("%s has a date: %+v", p.ID, p.Shutdowns)
			}
		}
		return out
	}
	inv := scanOneFile(t, "app/x.py", py)
	if n := notes(inv); len(n) != 1 || n[0].Text != said || n[0].Dev || n[0].Date != "2026-07-30" || n[0].Models == nil {
		t.Errorf("product: %+v", n)
	}
	var w bytes.Buffer
	if err := WriteChanges(&w, &Inventory{RulesVersion: RulesVersion}, inv, Diff(&Inventory{RulesVersion: RulesVersion}, inv)); err != nil || !strings.Contains(w.String(), said) {
		t.Errorf("a pull request that adds it should say so: %v\n%s", err, w.String())
	}
	action := "jobs:\n  a:\n    steps:\n      - uses: actions/ai-inference@v2\n        with:\n          model: openai/gpt-4o\n"
	n := notes(scanOneFile(t, ".github/workflows/a.yml", action))
	if len(n) != 1 || !n[0].Dev || !strings.HasPrefix(n[0].Text, said) || !strings.Contains(n[0].Text, "outside your product code, in `.github/workflows/a.yml`") || !strings.Contains(n[0].Text, "actions/ai-inference has used GitHub Copilot since version 3") {
		t.Errorf("workflow: %+v", n)
	}
	if n := notes(scanOneFile(t, ".github/workflows/a.yml", "jobs:\n  a:\n    steps:\n      - run: gh models run openai/gpt-4o hi\n")); len(n) != 1 || strings.Contains(n[0].Text, "ai-inference") {
		t.Errorf("gh models: %+v", n)
	}
	// A name or a link is no call.
	if n := notes(scanOneFile(t, "app/x.py", "HELP = \"see https://github.com/marketplace/models\"\n")); len(n) != 0 {
		t.Errorf("link: %+v", n)
	}
	if n := notes(scanOneFile(t, ".github/workflows/a.yml", strings.Replace(action, "@v2", "@v3", 1))); len(n) != 0 {
		t.Errorf("v3: %+v", n)
	}
}
