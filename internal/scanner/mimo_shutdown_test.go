package scanner

import (
	"slices"
	"strings"
	"testing"
)

// Xiaomi's own list of MiMo models that stopped. After the day, its page says, the old name gets an error.
func TestMiMoShutdowns(t *testing.T) {
	const (
		day   = "2027-01-02"
		pro   = "Xiaomi stopped serving mimo-v2.5-pro on the Xiaomi MiMo API on 2026-10-21. Xiaomi names mimo-v2.6-pro as the replacement."
		flash = "Xiaomi stopped serving mimo-v2-flash on the Xiaomi MiMo API on 2026-06-30. Source: https://mimo.mi.com/docs/en-US/updates/deprecate (read 2027-01-02)."
	)
	openai := func(url, model string) string {
		return "from openai import OpenAI\nclient = OpenAI(base_url=\"" + url + "\", api_key=k)\nr = client.chat.completions.create(model=\"" + model + "\", messages=m)\n"
	}
	for _, c := range []struct{ name, file, src, want string }{ // want "": no shutdown reported
		{"api", "app/x.py", openai("https://api.xiaomimimo.com/v1", "mimo-v2.5-pro"), pro},
		{"token plan", "app/x.py", openai("https://token-plan-ams.xiaomimimo.com/v1", "mimo-v2.5-pro"), pro},
		{"batch", "app/x.py", openai("https://batch-api-sgp.xiaomimimo.com/v1", "mimo-v2.5-pro"), pro},
		{"flash follows its own way", "app/x.py", openai("https://api.xiaomimimo.com/v1", "mimo-v2.5"), "on 2026-10-21. Xiaomi names mimo-v2.6-flash"},
		{"the replacement stopped too", "app/x.py", openai("https://api.xiaomimimo.com/v1", "mimo-v2-flash"), flash},
		{"voice", "app/x.py", openai("https://api.xiaomimimo.com/v1", "mimo-v2-tts"), "on 2026-06-30. Xiaomi names mimo-v2.5-tts"},
		{"fetch", "app/x.ts", "const r = await fetch(\"https://api.xiaomimimo.com/v1/chat/completions\", { method: \"POST\", headers, body: JSON.stringify({ model: \"mimo-v2.5-pro\", messages }) });\n", pro},

		{"current model", "app/x.py", openai("https://api.xiaomimimo.com/v1", "mimo-v2.6-pro"), ""},
		{"voice that stays", "app/x.py", openai("https://api.xiaomimimo.com/v1", "mimo-v2.5-tts"), ""},
		{"openrouter", "app/x.py", openai("https://openrouter.ai/api/v1", "xiaomi/mimo-v2.5-pro"), ""},
		{"own server", "app/x.py", openai("http://localhost:8080/v1", "mimo-v2-flash"), ""},
		{"only a name", "app/x.py", "NAMES = [\"mimo-v2.5-pro\", \"mimo-v2-flash\"]\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			setDay(t, day)
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			var got []string
			for _, p := range inv.Providers {
				for _, s := range p.Shutdowns {
					got = append(got, s.Text)
				}
			}
			if all := strings.Join(got, "\n"); c.want == "" && all != "" || !strings.Contains(all, c.want) {
				t.Errorf("got %q, want %q: %+v", all, c.want, inv.Providers)
			}
		})
	}
}

// The batch address was no known host, so the OpenAI client in front of it counted as a call to OpenAI.
func TestMiMoBatchHost(t *testing.T) {
	for name, url := range map[string]string{"region": `"https://batch-api-sgp.xiaomimimo.com/v1"`, "region in a name": `f"https://batch-api-{region}.xiaomimimo.com/v1"`} {
		inv, _ := scanTree(t, map[string]string{"app/x.py": "from openai import OpenAI\nclient = OpenAI(base_url=" + url + ", api_key=k)\njob = client.batches.create(input_file_id=f, endpoint=e, completion_window=\"24h\")\n"})
		if tierOf(inv, "xiaomi-mimo") != TierCalled || slices.ContainsFunc(inv.Providers, func(p Provider) bool { return p.ID == "openai" }) {
			t.Errorf("%s: %+v", name, inv.Providers)
		}
	}
}
