package scanner

import (
	"strings"
	"testing"
)

// Round 152: the model stands in a setting's default, and the code only reads
// the setting. Checkmarx's and Microsoft POML's VS Code extensions, Automattic's
// changelog action and WordPress AI asked for models that OpenAI stops, and the
// scan said nothing about it.

// vsExt is a package.json with these settings.
func vsExt(props string) string {
	return "{\n  \"name\": \"ext\",\n  \"contributes\": {\n    \"configuration\": [\n      {\n        \"title\": \"AI\",\n        \"properties\": {\n" + props + "\n        }\n      }\n    ]\n  }\n}\n"
}

func TestVSCodeSettingModel(t *testing.T) {
	const (
		champ = `          "Champion.key": {"type": "string", "default": "", "description": "API key used to connect to OpenAI."},
          "Champion.model": {
            "type": "string",
            "default": "gpt-4o",
            "markdownDescription": "The OpenAI model used by the champion.",
            "enum": ["gpt-4o", "gpt-4.1"]
          }`
		poml = `          "poml.lm.provider": {"type": "string", "enum": ["vscode", "openai", "anthropic"], "default": "openai"},
          "poml.lm.model": {
            "type": "string",
            "default": "gpt-4o",
            "description": "It can be the deployment name for Azure OpenAI."
          },
          "poml.lm.apiUrl": {"type": "string", "default": ""}`
		inParts = "export const constants = {\n  section: \"Champion\",\n  modelKey: \"model\",\n};\n"
		inFull  = "const m = vscode.workspace.getConfiguration().get<string>('poml.lm.model');\n"
		split   = "const s = vscode.workspace.getConfiguration('poml');\nconst m = s.get<string>('lm.model', '');\n"
	)
	for _, c := range []struct {
		name, props, file, code string
		want                    string // tier of openai
	}{
		{"section and key in the constants (Checkmarx)", champ, "src/constants.ts", inParts, TierCalled},
		{"provider setting says openai (POML)", poml, "src/settings.ts", split, TierCalled},
		{"whole key in one string", poml, "src/settings.ts", inFull, TierCalled},

		{"no code reads it", champ, "src/a.ts", "export const a = 1;\n", TierMentioned},
		{"only a test reads it", champ, "src/a.test.ts", inParts, TierMentioned},
		{"the key alone is any word", champ, "src/a.ts", "const x = row[\"model\"];\n", TierMentioned},
		{"the default provider is another one (Mermaid)", strings.Replace(poml, `"default": "openai"`, `"default": "vscode"`, 1), "src/settings.ts", split, TierMentioned},
		{"the provider has no default", strings.Replace(poml, `, "default": "openai"`, "", 1), "src/settings.ts", split, TierMentioned},
		{"nobody says whose model it is", strings.NewReplacer("OpenAI", "language").Replace(champ), "src/constants.ts", inParts, TierMentioned},
		{"any server that speaks OpenAI's API", strings.Replace(champ, "The OpenAI model", "The model of your OpenAI-compatible server", 1), "src/constants.ts", inParts, TierMentioned},
		{"the address setting names another vendor", strings.Replace(poml, `"default": ""}`, `"default": "https://openrouter.ai/api/v1"}`, 1), "src/settings.ts", split, TierMentioned},
		{"no default model", strings.Replace(champ, `"default": "gpt-4o"`, `"default": ""`, 1), "src/constants.ts", inParts, TierMentioned},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, all := scanTree(t, map[string]string{"packages/ext/package.json": vsExt(c.props), "packages/core/" + c.file: c.code})
			if got := tierOf(inv, "openai"); got != c.want {
				t.Fatalf("openai tier = %q, want %q", got, c.want)
			}
			if c.want != TierCalled {
				return
			}
			if !strings.Contains(all, "gpt-4o on the OpenAI API on 2027-01-14") {
				t.Error("no shutdown date")
			}
			routed := 0
			for _, f := range inv.Findings {
				if f.setRoute {
					routed++
				}
				if f.setRoute && !strings.Contains(strings.Split(vsExt(c.props), "\n")[f.Line-1], `"default": "gpt-4o"`) {
					t.Errorf("line %d is not the default", f.Line)
				}
			}
			if routed != 1 { // the default, not the choices in enum
				t.Errorf("%d models count as asked for", routed)
			}
		})
	}
	inv, _ := scanTree(t, map[string]string{"examples/ext/package.json": vsExt(champ), "examples/ext/constants.ts": inParts})
	wantTiers(t, inv, map[string]string{"openai": TierMentioned})
}

func TestActionInputModel(t *testing.T) {
	const action = `name: Changelog
description: Writes a changelog entry.
inputs:
  openai_api_key:
    description: OpenAI API key.
    required: true
  model:
    description: The model to use.
    required: false
    default: gpt-4.1
outputs:
  entry:
    description: The entry.
runs:
  using: node24
  main: dist/index.js
`
	for _, c := range []struct{ name, file, src, want string }{
		{"key and model (Automattic)", "changelog/action.yml", action, TierCalled},
		{"dashes, quotes, .yaml", "action.yaml", strings.NewReplacer("openai_api_key", "OPENAI-API-KEY", "  model:", "  openai-model:", "gpt-4.1", `"gpt-4.1" # cheap`).Replace(action), TierCalled},
		{"the key is another vendor's", "action.yml", strings.Replace(action, "openai_api_key", "openrouter_api_key", 1), TierMentioned},
		{"the address goes elsewhere", "action.yml", strings.Replace(action, "outputs:", "  base_url:\n    default: https://openrouter.ai/api/v1\noutputs:", 1), TierMentioned},
		{"the key is an output", "action.yml", strings.Replace(strings.Replace(action, "  openai_api_key:\n    description: OpenAI API key.\n    required: true\n", "", 1), "  entry:", "  openai_api_key:", 1), TierMentioned},
		{"not an action", "config.yml", action, TierMentioned},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, all := scanTree(t, map[string]string{c.file: c.src})
			wantTiers(t, inv, map[string]string{"openai": c.want})
			if got := strings.Contains(all, "OpenAI stops serving gpt-4.1"); got != (c.want == TierCalled) {
				t.Errorf("shutdown date shown: %v", got)
			}
		})
	}
}

func TestWordPressModelPreference(t *testing.T) {
	const (
		long  = "<?php\nfunction speech(): array {\n\treturn array(\n\t\tarray(\n\t\t\t'openai',\n\t\t\t'gpt-4o-mini-tts',\n\t\t),\n\t\tarray(\n\t\t\t'google',\n\t\t\t'gemini-2.5-flash',\n\t\t),\n\t);\n}\n"
		uses  = "function ask( $b ) {\n\treturn $b->using_model_preference( ...speech() );\n}\n"
		short = "<?php\n$r = wp_ai_client_prompt( $text )->using_model_preference( [ 'anthropic', 'claude-sonnet-4-5' ] )->generate_text();\n"
	)
	for _, c := range []struct {
		name, src string
		want      map[string]string
	}{
		{"pairs over several lines (WordPress AI)", long + uses, map[string]string{"openai": TierCalled, "google-gemini": TierCalled}},
		{"in the call", short, map[string]string{"anthropic": TierCalled}},
		{"no WordPress AI client in the file", long, map[string]string{"openai": TierMentioned, "google-gemini": TierMentioned}},
		{"vendor and model don't belong together", strings.Replace(short, "'anthropic'", "'openai'", 1), map[string]string{"anthropic": TierMentioned, "openai": ""}},
		{"a list of names", strings.Replace(short, "'anthropic', ", "'anthropic', 'x', ", 1), map[string]string{"anthropic": TierMentioned}},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{"includes/helpers.php": c.src})
			wantTiers(t, inv, c.want)
		})
	}
}

// jugasit/ansible/ai: Molecule runs a role in a container. Its scenario asked
// for gpt-4o to see the call fail, and we gave the January 14 note.
func TestMoleculeIsATest(t *testing.T) {
	play := "- hosts: all\n  tasks:\n    - uri:\n        url: https://api.openai.com/v1/chat/completions\n        body:\n          model: gpt-4o\n"
	inv, _ := scanTree(t, map[string]string{"molecule/default/molecule.yml": "driver:\n  name: podman\n", "molecule/default/converge.yml": play, "roles/x/molecule/ci/molecule.yaml": "---\n", "roles/x/molecule/ci/verify.yml": play})
	wantTiers(t, inv, map[string]string{"openai": ""})
	// chemistry code has such folders too
	inv, _ = scanTree(t, map[string]string{"src/molecule/tasks/ask.yml": play})
	if tierOf(inv, "openai") == "" {
		t.Error("a folder called molecule without a scenario was skipped")
	}
}
