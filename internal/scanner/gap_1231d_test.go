package scanner

import (
	"strings"
	"testing"
)

// Google dates some models only in its changelog (server rounds 94 and 109).
func TestGeminiChangelogDates(t *testing.T) {
	setDay(t, "2027-01-01")
	const log = "Source: https://ai.google.dev/gemini-api/docs/changelog (read"
	for model, want := range map[string]string{
		"gemini-2.5-pro-exp-03-25":            "Google stopped serving gemini-2.5-pro-exp-03-25 on the Gemini API on 2025-06-26. " + log,
		"gemini-2.0-flash-exp":                "Google said it would stop serving gemini-2.0-flash-exp on the Gemini API on 2025-12-09, and that date has passed. " + log, // only announced
		"gemini-2.0-flash-thinking-exp":       "Google said it would stop serving gemini-2.0-flash-thinking-exp on the Gemini API on 2025-12-02, and that date has passed. " + log,
		"gemini-2.5-flash-preview-04-17":      "", // the changelog calls it deprecated, never shut down
		"gemini-2.0-flash-lite-preview":       "Google stopped serving gemini-2.0-flash-lite-preview on the Gemini API on 2025-12-09. Source: https://ai.google.dev/gemini-api/docs/deprecations",
		"gemini-3.5-flash":                    "From 2026-10-08, Google answers calls to gemini-3.5-flash on the Gemini API with gemini-3.6-flash. " + log,
		"gemini-3.7-flash":                    "From 2026-10-08, Google answers calls to gemini-3.7-flash on the Gemini API with gemini-3.8-flash. " + log,
		"gemini-3.5-flash-lite":               "",
		"gemini-2.5-flash-lite-preview-06-17": "Google said it would stop serving gemini-2.5-flash-lite-preview-06-17 on the Gemini API on 2025-11-18",
	} {
		inv, _ := scanTree(t, map[string]string{"app/x.py": "from google import genai\nc = genai.Client()\nr = c.models.generate_content(model=\"" + model + "\", contents=m)\n"})
		var got []string
		for _, p := range inv.Providers {
			for _, s := range p.Shutdowns {
				got = append(got, s.Text)
			}
		}
		if all := strings.Join(got, "\n"); want == "" && all != "" || !strings.Contains(all, want) {
			t.Errorf("%s: got %q, want %q", model, all, want)
		}
	}
}

// fetch under another name, so a caller can pass its own (agentes-chat, server round 105).
func TestRenamedFetch(t *testing.T) {
	const url = "https://api.elevenlabs.io/v1/speech-to-text"
	for name, src := range map[string]string{
		"option or fetch":  "export async function a(options) {\n  const http = options.fetch ?? fetch;\n  const res = await http(\"" + url + "\", { method: \"POST\", body });\n}\n",
		"address in name":  "export async function a(o) {\n  const http = o.fetch || globalThis.fetch;\n  const base = \"https://api.elevenlabs.io/v1\";\n  const res = await http(`${base}/speech-to-text`, { method: \"POST\", body });\n}\n",
		"with a type":      "const http: typeof fetch = deps.fetch ?? fetch\nexport const a = (b) => http(\"" + url + "\", { method: \"POST\", body: b });\n",
		"bound":            "const send = fetch.bind(globalThis);\nexport const a = (b) => send(\"" + url + "\", { method: \"POST\", body: b });\n",
		"parameter":        "export async function a(body, http = fetch) {\n  return http(\"" + url + "\", { method: \"POST\", body });\n}\n",
		"typed parameter":  "export async function a(body: Blob, http: typeof fetch = fetch) {\n  return http(\"" + url + "\", { method: \"POST\", body });\n}\n",
		"option, renamed":  "export async function a({ body, fetch: http = fetch }) {\n  return http(\"" + url + "\", { method: \"POST\", body });\n}\n",
		"field of a class": "class A {\n  constructor(o) { this.http = o.fetch ?? fetch; }\n  go(b) { return this.http(\"" + url + "\", { method: \"POST\", body: b }); }\n}\n",
	} {
		inv, _ := scanTree(t, map[string]string{"src/speech.ts": src})
		if got := tierOf(inv, "elevenlabs"); got != TierCalled {
			t.Errorf("%s: elevenlabs tier = %q, want called", name, got)
		}
	}
	for name, src := range map[string]string{
		"not fetch":          "const link = options.link ?? makeLink;\nexport const a = link(\"" + url + "\");\n",
		"result of a fetch":  "const page = cached ?? fetch(\"/x\");\nexport const a = page(\"" + url + "\");\n",
		"method of the same": "const http = o.fetch ?? fetch;\nexport const a = docs.http(\"" + url + "\");\n",
		"never called":       "const http = o.fetch ?? fetch;\nexport const a = show(\"" + url + "\");\n",
	} {
		inv, _ := scanTree(t, map[string]string{"src/speech.ts": src})
		if got := tierOf(inv, "elevenlabs"); got == TierCalled {
			t.Errorf("%s: elevenlabs counts as called", name)
		}
	}
}
