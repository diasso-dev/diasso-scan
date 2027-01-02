package scanner

import (
	"strings"
	"testing"
)

// A model called from scripts/ or notebooks/ stops on the same day as one in the product (server round 81).
func TestShutdownOutsideProduct(t *testing.T) {
	setDay(t, "2027-01-01")
	py := func(model string) string {
		return "from openai import OpenAI\nc = OpenAI()\nr = c.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	const note = "That call is outside your product code, in "
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string // one per note, in any order; a part of it
		none  string
		tier  string
	}{
		{"scripts only", map[string]string{"scripts/a.py": py("gpt-4o")}, []string{"OpenAI stops serving gpt-4o on the OpenAI API on 2027-01-14."}, "", TierMentioned},
		{"names the file", map[string]string{"notebooks/a.py": py("gpt-4o")}, []string{note + "`notebooks/a.py`."}, "", TierMentioned},
		{"product on a live model, script on an old one", map[string]string{"app/x.py": py("gpt-6-luna"), "scripts/a.py": py("gpt-4o")}, []string{note + "`scripts/a.py`."}, "", TierCalled},
		{"same model in both: one note, about the product", map[string]string{"app/x.py": py("gpt-4o"), "scripts/a.py": py("gpt-4o")}, []string{"OpenAI stops serving gpt-4o "}, note, TierCalled},
		{"product only names it, script calls it", map[string]string{"app/x.py": "NAMES = [\"gpt-4o\"]\n", "scripts/a.py": py("gpt-4o")}, []string{note + "`scripts/a.py`."}, "", ""},
		{"script only names it", map[string]string{"scripts/a.py": "NAMES = [\"gpt-4o\"]\n"}, nil, "", ""},
		{"named in one script, called in another", map[string]string{"scripts/a.py": "NAMES = [\"gpt-4o\"]\n", "scripts/b.py": py("gpt-6-luna")}, nil, "", ""},
		{"five files: three named", map[string]string{"scripts/a.py": py("gpt-4o"), "scripts/b.py": py("gpt-4o-mini"), "scripts/c.py": py("gpt-4.1"), "scripts/d.py": py("gpt-4.1-mini"), "scripts/e.py": py("gpt-4o-2024-08-06")}, []string{" and 2 more."}, "", TierMentioned},
		{"live model", map[string]string{"scripts/a.py": py("gpt-6-luna")}, nil, "", TierMentioned},
		{"azure sets its own dates", map[string]string{"scripts/a.py": "from openai import AzureOpenAI\nc = AzureOpenAI(azure_endpoint=\"https://x.openai.azure.com\")\nr = c.chat.completions.create(model=\"gpt-4o\", messages=m)\n"}, []string{"on the Azure OpenAI and Foundry API on 2027-04-14."}, "on the OpenAI API", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			var got []string
			for _, p := range inv.Providers {
				for _, s := range p.Shutdowns {
					got = append(got, s.Text)
				}
			}
			all := strings.Join(got, "\n")
			if len(got) != len(c.want) {
				t.Fatalf("got %d notes, want %d:\n%s", len(got), len(c.want), all)
			}
			for _, w := range c.want {
				if !strings.Contains(all, w) {
					t.Errorf("no %q in:\n%s", w, all)
				}
			}
			if c.none != "" && strings.Contains(all, c.none) {
				t.Errorf("%q in:\n%s", c.none, all)
			}
			if p := providerOf(inv, "openai"); c.tier != "" && (p == nil || p.Tier != c.tier) {
				t.Errorf("tier %+v, want %s", p, c.tier)
			}
			var page, qs strings.Builder
			if err := WritePage(&page, inv); err != nil {
				t.Fatal(err)
			}
			if err := WriteQuestionnaire(&qs, inv); err != nil {
				t.Fatal(err)
			}
			for _, s := range got {
				if !strings.Contains(page.String(), s) {
					t.Errorf("not on the page: %s", s)
				}
			}
			if strings.Contains(qs.String(), note) {
				t.Error("the answers about the product name a call outside it")
			}
		})
	}
}
