package scanner

import (
	"strconv"
	"strings"
	"time"
)

// AssemblyAI's Voice Agent API is "fully retired" on this day (changelog, October 28, 2026), and the entry names no
// API that answers in its place. Its speech models are different: an old name gets the replacement. Read 2027-01-01.
const (
	voiceAgentEnd = "2027-02-01"
	voiceAgentSrc = "https://www.assemblyai.com/changelog"
)

// assemblyText: the page calls its days tentative, so the text does too.
func assemblyText(what string, r shutdownRow, passed bool) string {
	s := "AssemblyAI plans to retire " + what + " on " + r.date + ". It calls the day tentative. From then on " + r.replacement + " answers the old name."
	if passed {
		s = "AssemblyAI planned to retire " + what + " on " + r.date + ", and that day has passed. After it, " + r.replacement + " answers the old name."
	}
	switch {
	case strings.Contains(r.models, "universal-3-5-pro"):
		s += " That is for live audio. For recordings the day is 2027-03-01, and assemblyai-stt-3-7 answers."
	case strings.Contains(r.models, "universal-streaming"):
		s += " For a voice agent AssemblyAI recommends assemblyai-stt-3-7-realtime-agent, so set that one yourself."
	}
	return s
}

// voiceAgentEnded says it once for the product, or else once for the files outside it.
func voiceAgentEnded(p *Provider, fs []Finding) []Shutdown {
	files, at := map[bool]map[string]string{true: {}, false: {}}, ""
	for _, f := range fs {
		if f.Provider != p.ID || f.Kind != "endpoint" || !strings.Contains(f.Match, "agents.") {
			continue
		}
		files[f.Dev][f.File] = f.File
		if !f.Dev && at == "" {
			at = " at " + f.File + ":" + strconv.Itoa(f.Line)
		}
	}
	dev := !p.Subprocessor || len(files[false]) == 0
	if len(files[dev]) == 0 {
		return nil
	}
	s := Shutdown{Models: []string{}, Date: voiceAgentEnd, Source: voiceAgentSrc, Dev: dev}
	s.Text = "AssemblyAI retires its Voice Agent API on " + voiceAgentEnd + ", and your code calls it" + either(dev, "", at) + "."
	if now().UTC().Format(time.DateOnly) > voiceAgentEnd {
		s.Text = "AssemblyAI said it would retire its Voice Agent API on " + voiceAgentEnd + ", and that date has passed. Your code calls it" + either(dev, "", at) + "."
	}
	s.Text += " It names its LiveKit and Pipecat examples as the way to go on. Source: " + voiceAgentSrc + " (read 2027-01-01)."
	if dev {
		s.Text += outsideText(files[true])
	}
	return []Shutdown{s}
}
