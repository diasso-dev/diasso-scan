package scanner

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// OpenAI's /v1/audio/translations ends on the same day as whisper-1, the only model it takes. The table names a
// transcription model for whisper-1, and that is no help here: the guide says "Changing only the model ID in a
// /v1/audio/translations request doesn't migrate it." Read 2027-01-01.
const (
	translationsEnd = "2027-02-26"
	translationsSrc = "https://developers.openai.com/api/docs/guides/speech-to-text"
)

// markTranslations marks the calls in this file that go to that path, by the SDK's method or by the address.
func (s *fileScan) markTranslations() {
	for i := range s.out {
		f := &s.out[i]
		f.toEnglish = f.Kind == "call" && strings.Contains(f.Match, "audio.translat") ||
			f.Kind == "endpoint" && f.Line > 0 && f.Line <= len(s.lines) && strings.Contains(s.lines[f.Line-1], "api.openai.com/v1/audio/translations")
	}
}

// translationsEnded says it once for the product, or else once for the files outside it.
func translationsEnded(p *Provider, fs []Finding) []Shutdown {
	files, at := map[bool]map[string]string{true: {}, false: {}}, ""
	for _, f := range fs {
		if f.Provider != p.ID || !f.toEnglish {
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
	s := Shutdown{Models: []string{"whisper-1"}, Date: translationsEnd, Replacement: "gpt-realtime-translate", Source: translationsSrc, Dev: dev}
	s.Text = "OpenAI ends /v1/audio/translations on " + translationsEnd + ", and your code calls it" + either(dev, "", at) + "."
	if now().UTC().Format(time.DateOnly) > translationsEnd {
		s.Text = "OpenAI said it would end /v1/audio/translations on " + translationsEnd + ", and that date has passed. Your code calls it" + either(dev, "", at) + "."
	}
	s.Text += fmt.Sprintf(" A new model name isn't enough there. OpenAI names gpt-realtime-translate at /v1/realtime/translations, which takes streamed audio. Source: %s (read 2027-01-01).", s.Source)
	if dev {
		s.Text += outsideText(files[true])
	}
	return []Shutdown{s}
}
