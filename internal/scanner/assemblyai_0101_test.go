package scanner

import (
	"strings"
	"testing"
	"time"
)

// AssemblyAI's own end dates, its Voice Agent API, and the addresses and plugins that gave no vendor at all before.
func TestAssemblyAIEndDates(t *testing.T) {
	old := now
	now = func() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = old })
	const py = "import assemblyai as aai\n"
	const js = "import { AssemblyAI } from \"assemblyai\"\nconst client = new AssemblyAI({ apiKey: process.env.ASSEMBLYAI_API_KEY })\n"
	for _, c := range []struct{ name, file, src, want string }{
		{"recordings", "app/a.py", py + "cfg = aai.TranscriptionConfig(speech_models=[\"universal-3-pro\", \"universal-2\"])\nt = aai.Transcriber(config=cfg).transcribe(url)\n",
			"AssemblyAI plans to retire universal-3-pro on the AssemblyAI API on 2027-02-01. It calls the day tentative. From then on assemblyai-stt-3-7 answers the old name."},
		{"two days", "app/a.py", py + "cfg = aai.TranscriptionConfig(speech_models=[\"universal-3-5-pro\"])\nt = aai.Transcriber(config=cfg).transcribe(url)\n",
			"For recordings the day is 2027-03-01, and assemblyai-stt-3-7 answers."},
		{"node, live", "src/a.ts", js + "const t = client.streaming.transcriber({ sampleRate: 16000, speechModel: \"universal-streaming-multilingual\" })\n",
			"For a voice agent AssemblyAI recommends assemblyai-stt-3-7-realtime-agent"},
		{"whisper-rt", "src/a.ts", js + "const t = client.streaming.transcriber({ sampleRate: 16000, speechModel: \"whisper-rt\" })\n", "whisper-rt on the AssemblyAI API on 2027-03-31"},
		{"websocket", "src/a.js", "const ws = new WebSocket(`wss://streaming.assemblyai.com/v3/ws?sample_rate=16000&token=${token}`)\n", ""},
		{"websocket, EU", "src/a.js", "const ws = new WebSocket(`wss://streaming.eu.assemblyai.com/v3/ws?token=${token}`)\n", ""},
		{"livekit", "app/a.py", "from livekit.plugins import assemblyai, silero\n\nsession = AgentSession(stt=assemblyai.STT(model=\"universal-streaming-english\"))\n", "universal-streaming-english on the AssemblyAI API on 2027-02-01"},
		{"pipecat", "app/a.py", "from pipecat.services.assemblyai.stt import AssemblyAISTTService\n\nstt = AssemblyAISTTService(api_key=k, model=\"universal-streaming-english\")\n", "universal-streaming-english on the AssemblyAI API on 2027-02-01"},
		{"voice agent api", "src/a.js", "const ws = new WebSocket(\"wss://agents.assemblyai.com/v1/ws?token=\" + token)\n", "AssemblyAI retires its Voice Agent API on 2027-02-01, and your code calls it at src/a.js:1."},
		{"current model", "app/a.py", py + "cfg = aai.TranscriptionConfig(speech_models=[\"assemblyai-stt-3-7\"])\nt = aai.Transcriber(config=cfg).transcribe(url)\n", ""},
	} {
		inv, _ := scanTree(t, map[string]string{c.file: c.src})
		if got := tierOf(inv, "assemblyai"); got != TierCalled {
			t.Errorf("%s: tier %q, want called", c.name, got)
			continue
		}
		var got string
		for _, p := range inv.Providers {
			if p.ID == "assemblyai" {
				got = shutdownText(p.Shutdowns)
			}
		}
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}

	now = func() time.Time { return time.Date(2027, 2, 2, 12, 0, 0, 0, time.UTC) }
	inv, _ := scanTree(t, map[string]string{"src/a.js": "const ws = new WebSocket(\"wss://agents.assemblyai.com/v1/ws?token=\" + token)\n"})
	for _, p := range inv.Providers {
		if p.ID == "assemblyai" && !strings.Contains(shutdownText(p.Shutdowns), "that date has passed") {
			t.Errorf("after the day: %q", shutdownText(p.Shutdowns))
		}
	}

	// The names alone are nobody's model, and a docs link is no call.
	inv, _ = scanTree(t, map[string]string{"app/x.py": "TABLE = \"whisper-rt\"\nDOCS = \"https://www.assemblyai.com/docs/streaming\"\n"})
	if got := tierOf(inv, "assemblyai"); got == TierCalled {
		t.Error("a docs link counts as a call")
	}
}

// A prefix that code puts in front of a model name is no model (just-every/ensemble has "assemblyai/" in a table).
func TestBarePrefixIsNoModel(t *testing.T) {
	for _, s := range []string{"assemblyai/", "elevenlabs/", "groq/", "cerebras/", "together_ai/"} {
		if fam, ok := classifyBare(s); ok {
			t.Errorf("%s is a model of %s", s, fam)
		}
	}
}
