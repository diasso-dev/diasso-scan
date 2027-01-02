package scanner

import (
	"strings"
	"testing"
	"time"
)

// LiveKit's openai.TTS() without a model is a voice that ends on January 6, but only up to release 1.9.7. The date
// stands only when a file next to the code, or above it, says which release the app gets.
func TestLiveKitSpeechDefault(t *testing.T) {
	old := now
	now = func() time.Time { return time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = old })
	const imp = "from livekit.plugins import openai\n\n"
	const call = imp + "session = AgentSession(tts=openai.TTS(voice=\"ash\"))\n"
	lock := func(v string) string {
		return "version = 1\n\n[[package]]\nname = \"livekit-agents\"\nversion = \"" + v + "\"\n\n[[package]]\nname = \"livekit-plugins-openai\"\nversion = \"" + v + "\"\nsource = { registry = \"https://pypi.org/simple\" }\n"
	}
	const mini, tts1 = "gpt-4o-mini-tts", "tts-1"
	for _, c := range []struct {
		name, src, file, text string
		more                  map[string]string
		want                  string // the model, "" = no model and no date
	}{
		{"pinned", call, "app/requirements.txt", "livekit-plugins-openai==1.2.3\n", nil, mini},
		{"pinned, underscores and a marker", call, "app/requirements.txt", "livekit_plugins_openai[vertex] == 1.9.7 ; python_version > '3.9' # voice\n", nil, mini},
		{"the first release without it", call, "app/requirements.txt", "livekit-plugins-openai==1.9.8\n", nil, ""},
		{"the old voice", call, "app/requirements.txt", "livekit-plugins-openai==0.10.5\n", nil, tts1},
		{"agents pinned, the plugin as an extra", call, "app/requirements.txt", "livekit-agents[openai,silero]==1.3.2\n", nil, mini},
		{"agents before 1.0 says nothing about the plugin", call, "app/requirements.txt", "livekit-agents==0.12.16\n", nil, ""},
		{"compatible release, patch", call, "pyproject.toml", "[project]\ndependencies = [\n  \"livekit-agents[openai]~=1.3.0\",\n]\n", nil, mini},
		{"compatible release, minor", call, "pyproject.toml", "[project]\ndependencies = [\"livekit-agents[openai]~=1.3\"]\n", nil, ""},
		{"a range", call, "pyproject.toml", "[project]\ndependencies = [\"livekit-plugins-openai>=1.0,<1.5\"]\n", nil, mini},
		{"only a lower end", call, "pyproject.toml", "[project]\ndependencies = [\"livekit-plugins-openai>=1.0\"]\n", nil, ""},
		{"wildcard", call, "app/requirements.txt", "livekit-plugins-openai==1.4.*\n", nil, mini},
		{"poetry, exact", call, "pyproject.toml", "[tool.poetry.dependencies]\nlivekit-plugins-openai = \"1.2.3\"\n", nil, mini},
		{"poetry, tilde in a table", call, "pyproject.toml", "[tool.poetry.dependencies]\nlivekit-agents = {extras = [\"openai\"], version = \"~1.2\"}\n", nil, mini},
		{"poetry, caret", call, "pyproject.toml", "[tool.poetry.dependencies]\nlivekit-plugins-openai = \"^1.2.3\"\n", nil, ""},
		{"a comment", call, "app/requirements.txt", "# livekit-plugins-openai==1.2.3\nlivekit-plugins-openai\n", nil, ""},
		{"another package", call, "app/requirements.txt", "livekit-plugins-openai-extra==1.2.3\nmy-livekit-agents==1.2.3\n", nil, ""},
		{"no file", call, "app/readme.txt", "livekit-plugins-openai==1.2.3\n", nil, ""},
		{"uv.lock", call, "uv.lock", lock("1.3.10"), map[string]string{"app/pyproject.toml": "[project]\nname = \"bot\"\ndependencies = [\"livekit-agents[openai]>=1.0\"]\n"}, mini},
		{"uv.lock, new", call, "uv.lock", lock("1.9.8"), nil, ""},
		{"poetry.lock, CRLF", call, "poetry.lock", strings.ReplaceAll(lock("1.3.10"), "\n", "\r\n"), nil, mini},
		{"Pipfile.lock", call, "Pipfile.lock", "{\"default\": {\"livekit-plugins-openai\": {\"hashes\": [\"sha256:aa\"], \"version\": \"==1.3.10\"}}}", nil, mini},
		{"the lock inside a wide range", call, "uv.lock", lock("1.1.7"), map[string]string{"pyproject.toml": "[project]\ndependencies = [\"livekit-agents>=1.0,<2.0\", \"livekit-plugins-openai>=1.0,<2.0\"]\n"}, mini},
		{"the lock above a wide range", call, "uv.lock", lock("1.1.7"), map[string]string{"app/pyproject.toml": "[project]\ndependencies = [\"livekit-agents[openai]~=1.0\"]\n"}, mini},
		{"the lock and a file don't agree", call, "app/uv.lock", lock("1.9.8"), map[string]string{"app/requirements.txt": "livekit-plugins-openai==1.3.0\n"}, ""},
		{"the nearest file counts", call, "requirements.txt", "livekit-plugins-openai==1.3.0\n", map[string]string{"app/requirements.txt": "livekit-plugins-openai==1.9.8\n"}, ""},
		{"an open range below an old pin that isn't its own", call, "requirements.txt", "livekit-plugins-openai==1.3.0\n", map[string]string{"app/requirements.txt": "livekit-plugins-openai>=1.0\n"}, ""},
		{"another app's pin", call, "other/requirements.txt", "livekit-plugins-openai==1.3.0\n", nil, ""},
		{"a requirements folder", call, "app/requirements/base.txt", "livekit-plugins-openai==1.3.0\n", nil, mini},
		{"a model", imp + "t = openai.TTS(model=MODEL)\n", "uv.lock", lock("1.3.10"), nil, ""},
		{"arguments from elsewhere", imp + "t = openai.TTS(**cfg)\n", "uv.lock", lock("1.3.10"), nil, ""},
		{"another server", imp + "t = openai.TTS(base_url=\"http://localhost:8880/v1\")\n", "uv.lock", lock("1.3.10"), nil, ""},
		{"Azure", imp + "t = openai.TTS.with_azure(voice=\"ash\")\n", "uv.lock", lock("1.3.10"), nil, ""},
		{"another class", imp + "t = openai.STT()\n", "uv.lock", lock("1.3.10"), nil, ""},
	} {
		files := map[string]string{"app/bot.py": c.src, c.file: c.text}
		for k, v := range c.more {
			files[k] = v
		}
		inv, _ := scanTree(t, files)
		var note, dates, models string
		for _, p := range inv.Providers {
			if p.ID == "openai" {
				note, dates, models = p.Note, shutdownText(p.Shutdowns), strings.Join(p.Models, " ")
			}
		}
		if c.want == "" {
			if strings.Contains(note, "LiveKit") || strings.Contains(dates, "2027-01-06") || models != "" {
				t.Errorf("%s: note %q, dates %q, models %q, want none", c.name, note, dates, models)
			}
			continue
		}
		if !strings.Contains(note, "LiveKit's openai.TTS() is called without a model at app/bot.py:3. It uses its default there, "+c.want+", because "+c.file+" ") ||
			!strings.Contains(dates, "2027-01-06") || models != c.want {
			t.Errorf("%s: note %q, dates %q, models %q, want %s", c.name, note, dates, models, c.want)
		}
	}
}
