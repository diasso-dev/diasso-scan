package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// OpenAI turned o1 off on 2026-10-23 and o3 on 2026-12-11. Both names are two letters, so they count only as a model's value.
func TestShortModelNames(t *testing.T) {
	for id, want := range map[string]string{"o1": "2026-10-23", "o3": "2026-12-11", "openai/o3": "2026-12-11", "text-davinci-003": "2024-01-04", "ada": "2024-01-04"} {
		if got := EndDate(id); !strings.Contains(got, want) {
			t.Errorf("%s: %s", id, got)
		}
	}
	py := "from openai import OpenAI\nclient = OpenAI()\n"
	ts := "import OpenAI from \"openai\";\nconst client = new OpenAI();\n"
	for _, c := range []struct{ name, src, want string }{
		{"a.py", py + "client.responses.create(model=\"o3\", input=\"hi\")\n", "o3"},
		{"b.py", py + "MODEL_NAME = 'o1'\nclient.responses.create(model=MODEL_NAME, input=\"hi\")\n", "o1"},
		{"c.ts", ts + "await client.chat.completions.create({\n  model: \"o1\",\n  messages: [],\n});\n", "o1"},
		{"d.ts", ts + "await client.chat.completions.create({ \"model\": 'o3', messages });\n", "o3"},
		{"g.py", "import openai\nopenai.Completion.create(engine=\"davinci\", prompt=\"x\")\n", "davinci"},
		{"h.py", "import openai\nopenai.Completion.create(model=\"text-davinci-003\", prompt=\"ada\")\n", "text-davinci-003"},
		{"i.py", py + "name = \"ada\"\nsearch_engine = \"curie\"\nclient.responses.create(model=m, input=\"hi\")\n", ""},
		{"e.py", py + "if model == \"o3\":\n    pass\nsize = \"o1\"\nclient.responses.create(model=m, input=\"o3\")\n", ""},
		{"f.py", py + "remodel_floor = {\"room\": \"o1\"}\nclient.responses.create(model=m, input=\"hi\")\n", ""},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, c.name), []byte(c.src), 0o600); err != nil {
			t.Fatal(err)
		}
		inv, err := Scan(dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		got, dated := "", 0
		for _, p := range inv.Providers {
			if p.ID == "openai" {
				got, dated = strings.Join(p.Models, ","), len(p.Shutdowns)
			}
		}
		if got != c.want || c.want != "" && dated != 1 {
			t.Errorf("%s: models %q, %d dates, want %q", c.name, got, dated, c.want)
		}
	}
}
