package scanner

import (
	"slices"
	"strings"
	"testing"
)

// ElevenLabs picks the model when a music or sound effects call names none, and the one it picks has an end date.
// The shapes are from public code found 2027-01-01.
func TestElevenLabsDefaultModel(t *testing.T) {
	setDay(t, "2027-01-01")
	const py = "from elevenlabs import ElevenLabs\nclient = ElevenLabs()\n"
	const js = "import { ElevenLabsClient } from '@elevenlabs/elevenlabs-js'\nconst client = new ElevenLabsClient()\n"
	const music, sound = "music_v1", "eleven_text_to_sound_v2"
	for _, c := range []struct{ name, file, src, want string }{
		{"Python SDK, sound", "a.py", py + "a = client.text_to_sound_effects.convert(\n    text=text,\n    loop=loop,\n)\n", sound},
		{"Python SDK, music next to a voice call with a model", "a.py", py + "v = client.text_to_speech.convert(text=t, model_id=\"eleven_v3\")\na = client.music.compose(\n    prompt=\"calm (soft), warm\",\n    music_length_ms=1000,\n)\n", music},
		{"Python SDK, detailed", "a.py", py + "a = client.music.compose_detailed(composition_plan=plan)\n", music},
		{"Python SDK, arguments in a dict", "a.py", py + "def f(p, d):\n    kwargs: dict = {\n        \"text\": p,\n    }\n    if d:\n        kwargs[\"duration_seconds\"] = d\n    return client.text_to_sound_effects.convert(**kwargs)\n", sound},
		{"TypeScript SDK, sound", "a.ts", js + "const a = await client.textToSoundEffects.convert({\n  text: 'a door',\n})\n", sound},
		{"TypeScript SDK, music, short form", "a.ts", js + "export const f = (prompt: string) => client.music.stream({ prompt, musicLengthMs: 1000 })\n", music},
		{"fetch", "a.ts", "const r = await fetch(\"https://api.elevenlabs.io/v1/sound-generation\", {\n  method: \"POST\",\n  headers: { \"xi-api-key\": process.env.ELEVENLABS_API_KEY },\n  body: JSON.stringify({\n    text: brief.prompt,\n    ...(d ? { duration_seconds: d } : {}),\n  }),\n})\n", sound},
		{"fetch, a query behind the address", "a.mjs", "const r = await fetch( `https://api.elevenlabs.io/v1/music?output_format=${F}`, {\n  method: 'POST', headers: { ...auth },\n  body: JSON.stringify( { prompt: p } ),\n} )\n", music},
		{"requests, address and body in names", "a.py", "import requests\ndef f(prompt):\n    url = \"https://api.elevenlabs.io/v1/music\"\n    payload = {\n        \"prompt\": prompt,\n    }\n    return requests.post(url, headers=h, json=payload, timeout=9)\n", music},
		{"urllib", "a.py", "import json, urllib.request\nfor n, text in S.items():\n    body = json.dumps({\"text\": text}).encode()\n    req = urllib.request.Request(\"https://api.elevenlabs.io/v1/sound-generation\", data=body,\n        headers={\"xi-api-key\": key})\n", sound},
		{"address at the top, used in a function", "a.py", "import requests\nAPI_URL = \"https://api.elevenlabs.io/v1/sound-generation\"\n\ndef f(t):\n    return requests.post(API_URL, json={\"text\": t})\n", sound},
		{"base in a name", "a.py", "import requests\nBASE = \"https://api.elevenlabs.io/v1\"\n\ndef f(t):\n    return requests.post(f\"{BASE}/sound-generation\", json={\"text\": t})\n", sound},

		{"address object turned into text", "a.ts", "async function f(input) {\n  const url = new URL(\"https://api.elevenlabs.io/v1/sound-generation\")\n  url.searchParams.set(\"output_format\", o)\n  const body: Record<string, unknown> = { text: input.text }\n  if (input.loop) body[\"loop\"] = input.loop\n  return fetch(url.toString(), { method: \"POST\", body: JSON.stringify(body) })\n}\n", sound},
		{"address name with a query behind it", "a.mjs", "const API = \"https://api.elevenlabs.io/v1/sound-generation\"\nasync function f(prompt) {\n  return fetch(`${API}?output_format=mp3`, { method: \"POST\", body: JSON.stringify({ text: prompt }) })\n}\n", sound},
		{"short body in a name", "a.js", "async function f(body) {\n  const text = body.text || body.prompt\n  if (!text) throw new Error(\"no\")\n\n  const payload = { text }\n  if (body.d) {\n    payload.duration_seconds = Math.min(body.d, 30)\n  }\n  const r = await fetch(\n    \"https://api.elevenlabs.io/v1/sound-generation\",\n    {\n      method: \"POST\",\n      headers: { \"Content-Type\": \"application/json\" },\n      body: JSON.stringify(payload),\n    }\n  )\n}\n", sound},
		{"base in a name, version behind it", "a.py", "import requests\nBASE = \"https://api.elevenlabs.io\"\n\ndef f(t):\n    return requests.post(f\"{BASE}/v1/sound-generation\", json={\"text\": t})\n", sound},

		{"body turned into text on its own line", "a.py", "import json, urllib.request\nURL = \"https://api.elevenlabs.io/v1/sound-generation\"\n\ndef f(t, d):\n    payload = {\n        \"text\": t,\n    }\n    if d:\n        payload[\"duration_seconds\"] = d\n    data = json.dumps(payload).encode(\"utf-8\")\n    req = urllib.request.Request(URL, data=data, headers=h, method=\"POST\")\n", sound},
		{"helper that gets the path", "a.py", "import requests\nBASE = \"https://api.elevenlabs.io\"\n\ndef call(path, body):\n    return requests.post(BASE + path, json=body)\n\ndef f(t):\n    body = {\"text\": t, \"loop\": True}\n    return call(\"/v1/sound-generation?output_format=mp3\", body)\n", sound},

		{"model given", "a.py", py + "a = client.music.compose(prompt=p, model_id=model)\n", ""},
		{"model given in TypeScript", "a.ts", js + "const a = await client.music.compose({ prompt: p, modelId })\n", ""},
		{"model in the body", "a.ts", "const r = await fetch('https://api.elevenlabs.io/v1/music', { method: 'POST', body: JSON.stringify({ prompt: p, model_id: m }) })\n", ""},
		{"model added later", "a.py", "import requests\ndef f(p, m):\n    url = \"https://api.elevenlabs.io/v1/music\"\n    payload = {\"prompt\": p}\n    if m:\n        payload[\"model_id\"] = m\n    return requests.post(url, json=payload)\n", ""},
		{"more added from outside", "a.py", "import requests\ndef f(p, extra):\n    url = \"https://api.elevenlabs.io/v1/music\"\n    payload = {\"prompt\": p}\n    payload.update(extra)\n    return requests.post(url, json=payload)\n", ""},
		{"options spread in", "a.ts", js + "const a = await client.music.compose({ prompt: p, ...options })\n", ""},
		{"keyword arguments from outside", "a.py", py + "def f(t, **kw):\n    return client.text_to_sound_effects.convert(text=t, **kw)\n", ""},
		{"body from outside", "a.py", "import requests\ndef f(body):\n    return requests.post(\"https://api.elevenlabs.io/v1/music\", json=body)\n", ""},
		{"body of the same name in another function", "a.py", "import requests\ndef g(p):\n    body = {\"prompt\": p}\n    return body\n\ndef f(body):\n    return requests.post(\"https://api.elevenlabs.io/v1/music\", json=body)\n", ""},
		{"other music address", "a.py", "import requests\nr = requests.post(\"https://api.elevenlabs.io/v1/music/upload\", json={\"prompt\": p})\n", ""},
		{"body turned into text, model added", "a.py", "import json, urllib.request\nURL = \"https://api.elevenlabs.io/v1/sound-generation\"\n\ndef f(t, m):\n    payload = {\"text\": t}\n    payload[\"model_id\"] = m\n    data = json.dumps(payload).encode()\n    req = urllib.request.Request(URL, data=data, headers=h)\n", ""},
		{"a server with the same route", "a.py", "import httpx\nUP = \"https://api.elevenlabs.io\"\n\n" + "@app.post(\"/v1/sound-generation\", response_class=Response)\ndef f(text):\n    return {\"text\": text}\n", ""},
		{"voice only", "a.py", py + "v = client.text_to_speech.convert(text=t)\n", ""},
		{"in a comment", "a.py", py + "# client.music.compose(prompt=p)\n", ""},
		{"somebody else's music module", "a.py", "from synth import music\nplan = client.music.compose(prompt=p)\n", ""},
	} {
		inv, _ := scanTree(t, map[string]string{"app/" + c.file: c.src})
		got := slices.DeleteFunc(slices.Clone(modelsOf(inv, "elevenlabs")), func(m string) bool { return m != music && m != sound })
		if c.want == "" {
			if len(got) != 0 {
				t.Errorf("%s: models %v, want neither", c.name, got)
			}
			continue
		}
		if !slices.Equal(got, []string{c.want}) || tierOf(inv, "elevenlabs") != TierCalled {
			t.Errorf("%s: tier %q, models %v, want %s", c.name, tierOf(inv, "elevenlabs"), got, c.want)
		}
	}
}

func TestElevenLabsDefaultModelNote(t *testing.T) {
	setDay(t, "2027-01-01")
	inv, _ := scanTree(t, map[string]string{"app/x.py": "from elevenlabs import ElevenLabs\nc = ElevenLabs()\na = c.music.compose(prompt=p)\nb = c.music.compose(prompt=q)\nd = c.text_to_sound_effects.convert(text=p)\n"})
	p := inv.Providers[0]
	for _, want := range []string{
		"ElevenLabs' music API is called without a model at app/x.py:3. It uses its default there, music_v1 on January 1, 2027. ElevenLabs says to set model_id yourself.",
		"ElevenLabs' sound effects API is called without a model at app/x.py:5. It uses its default there, eleven_text_to_sound_v2 on January 1, 2027.",
	} {
		if strings.Count(p.Note, want) != 1 {
			t.Errorf("note %q, want once %q", p.Note, want)
		}
	}
	if len(p.Shutdowns) != 2 || !strings.Contains(p.Shutdowns[0].Text+p.Shutdowns[1].Text, "music_v1 on the ElevenLabs API on 2027-01-31") {
		t.Errorf("shutdowns %v", p.Shutdowns)
	}
}
