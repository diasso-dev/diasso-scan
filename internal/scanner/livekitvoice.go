package scanner

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// LiveKit's openai.TTS() without a model: tts-1 up to livekit-plugins-openai 0.11.3, gpt-4o-mini-tts from 0.12.0 to
// 1.9.7, and gpt-realtime-2.1-mini from 1.9.8 on OpenAI's own address. Read 2027-01-01 in all 204 releases on PyPI.
// The first two end on January 6, so the release decides. It's read from the files that pin it, next to the code or
// above it. Nothing pinned = an install today gets a newer one, and the scan says nothing.
// ponytail: a pin in setup.py, a Dockerfile or a notebook isn't read, a model set later (update_options) isn't seen,
// and the test releases of 2.0.0 count as new.

var (
	liveKitMini   = release{0, 12}   // the first with gpt-4o-mini-tts
	liveKitNew    = release{1, 9, 8} // the first with a voice that stays
	liveKitAgents = release{1, 0, 1} // from 1.0 on each plugin asks for livekit-agents of its own release or newer, so a pin on that holds the plugin back too

	liveKitPinRe = regexp.MustCompile(`(?im)(?:^|["'\s])livekit[-_.](agents|plugins[-_.]openai)(?:\s*\[[^\]\n]*\])?` +
		`(?:\s*=\s*(?:\{[^}\n]*?\bversion\s*=\s*)?["']([^"'\n]*)["']|\s*([=<>~!(][^"'\n;\\]*)?(?:["'\s;\\]|$))`)
	liveKitLockRe = regexp.MustCompile(`(?m)^name = "livekit-plugins-openai"\r?\nversion = "([^"\n]+)"|"livekit-plugins-openai": \{[^{}]*?"version": "==([^"\n]+)"`)
	pinCommentRe  = regexp.MustCompile(`(?m)(?:^|\s)#.*$`)
	pinClauseRe   = regexp.MustCompile(`^(===?|~=|<=|<|\^|~|)\s*v?(\d+(?:\.\d+)*)(\.\*)?`)
	pyLockFiles   = []string{"uv.lock", "poetry.lock", "pdm.lock", "Pipfile.lock"}
	maxPyLock     = int64(16 << 20)
)

// liveKitSpeech notes an openai.TTS() without a model. settleLiveKit adds which one it gets.
func (l *lineScan) liveKitSpeech(c sdkUse) {
	if pipecatTTSRe.MatchString(callArgs(quotedBlank(strings.TrimPrefix(c.args, "(")))) {
		return
	}
	f := l.f("model", "openai", "")
	f.ownModel, f.liveKit = true, true
	l.add(f)
}

// settleLiveKit gives each of them its model, and drops the ones whose release no file settles.
func settleLiveKit(root string, fs []Finding) []Finding {
	out := fs[:0]
	for _, f := range fs {
		if f.liveKit {
			file, below := liveKitPin(root, path.Dir(f.File))
			if below == nil || slices.Compare(below, liveKitNew) > 0 {
				continue
			}
			f.Match = "gpt-4o-mini-tts"
			if slices.Compare(below, liveKitMini) <= 0 {
				f.Match = "tts-1"
			}
			f.libNote = "LiveKit's openai.TTS() is called without a model at " + f.File + ":" + strconv.Itoa(f.Line) + ". It uses its default there, " + f.Match +
				", because " + file + " keeps livekit-plugins-openai below 1.9.8. From 1.9.8 on the default is gpt-realtime-2.1-mini, so with LiveKit an update is enough. Listen to it first: that model may change the words, and it has other voices."
		}
		out = append(out, f)
	}
	return out
}

// liveKitOldRe: the names that openai.TTS() refuses on OpenAI's own address from 1.9.8 on (_validate_model in its tts.py,
// read 2027-01-02).
var liveKitOldRe = regexp.MustCompile(`["'](tts-1|tts-1-hd|gpt-4o-mini-tts(?:-2025-03-20|-2025-12-15)?)["']`)

// liveKitOldVoice: the first of those names written in the call, or "".
// ponytail: a name that comes from a constant isn't followed, and one set later (update_options) isn't seen.
func liveKitOldVoice(args string) string {
	args = strings.TrimPrefix(args, "(")
	if m := liveKitOldRe.FindStringSubmatch(args[:len(callArgs(quotedBlank(args)))]); m != nil {
		return m[1]
	}
	return ""
}

// liveKitNamed adds to the date of such a voice what LiveKit needs: the update and the new name together. Everybody
// else needs new code, and the note says so before this.
func liveKitNamed(ss []Shutdown, fs []Finding) {
	for i, s := range ss {
		for _, f := range fs {
			if f.Provider != "openai" || f.liveVoice == "" || f.Dev != s.Dev || !contains(s.Models, f.liveVoice) {
				continue
			}
			text, source, _ := strings.Cut(s.Text, " Source: ")
			ss[i].Text = text + " With LiveKit's openai.TTS(), at " + mdCode(f.File+":"+strconv.Itoa(f.Line)) + ", you don't need new code: update to livekit-plugins-openai 1.9.8 or newer and change the name, both together." +
				" That release raises an error for the old name, and an older one can't use the new name. Listen to it first: the new model may change the words, and it has other voices. Source: " + source
			break
		}
	}
}

// liveKitPin: the file that decides which release the code in dir gets, and the first release it leaves out. nil if
// there is none, or if two files in one folder don't agree on the voice.
func liveKitPin(root, dir string) (string, release) {
	open := false // a file names the package and allows both voices: then only a lock file further up can tell
	for ; ; dir = path.Dir(dir) {
		var file string
		var below release
		for _, name := range pinFiles(filepath.Join(root, dir)) {
			lock := contains(pyLockFiles, path.Base(name))
			if open && !lock {
				continue
			}
			ends, named := liveKitEnds(filepath.Join(root, dir, name), lock)
			for _, end := range ends {
				if below != nil && liveKitVoice(end) != liveKitVoice(below) {
					return "", nil
				}
				file, below = path.Join(dir, name), end
			}
			open = open || named && !lock && len(ends) == 0
		}
		if below != nil || dir == "." || dir == "/" {
			return file, below
		}
	}
}

// liveKitVoice: which of the three defaults a release below end has.
func liveKitVoice(end release) int {
	return max(0, slices.Compare(end, liveKitMini)) + max(0, slices.Compare(end, liveKitNew))
}

// pinFiles: the files in a folder that can pin a Python package, lock files first.
func pinFiles(dir string) []string {
	out := slices.Clone(pyLockFiles)
	for _, sub := range []string{"", "requirements"} {
		es, _ := os.ReadDir(filepath.Join(dir, sub))
		for _, e := range es {
			name := path.Join(sub, e.Name())
			if low := strings.ToLower(e.Name()); pipRequirements(name, low) || sub == "" && (low == "pyproject.toml" || low == "pipfile" || low == "setup.cfg" || low == "constraints.txt") {
				out = append(out, name)
			}
		}
	}
	return out
}

// liveKitEnds reads one file: the first release each entry leaves out, and if the file names the package at all.
func liveKitEnds(p string, lock bool) (ends []release, named bool) {
	if lock {
		for _, m := range liveKitLockRe.FindAllStringSubmatch(string(readUpTo(p, maxPyLock)), -1) {
			if end, _ := pinnedBelow(m[1]+m[2], true); end != nil {
				ends = append(ends, end)
			}
		}
		return ends, len(ends) > 0
	}
	var below release // both packages hold at once, so the lower end counts
	for _, m := range liveKitPinRe.FindAllStringSubmatch(pinCommentRe.ReplaceAllString(string(readManifest(p)), ""), -1) {
		named = true
		end, exact := pinnedBelow(m[2]+m[3], m[2] != "")
		if end == nil || !exact && slices.Compare(end, liveKitNew) > 0 || // <2.0 allows both voices
			strings.EqualFold(m[1], "agents") && slices.Compare(end, liveKitAgents) < 0 {
			continue
		}
		if below == nil || slices.Compare(end, below) < 0 {
			below = end
		}
	}
	if below != nil {
		ends = append(ends, below)
	}
	return ends, named
}

// release is a version by its numbers.
type release []int

func toRelease(s string) release {
	var r release
	for _, p := range strings.Split(s, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		r = append(r, n)
	}
	return r
}

// pinnedBelow: the first release a version range leaves out at its upper end, nil if it has none. exact: it is one
// release. bare: a version without a sign is that release (Poetry).
func pinnedBelow(spec string, bare bool) (low release, exact bool) {
	if strings.Contains(spec, "||") {
		return nil, false
	}
	for _, part := range strings.Split(strings.Trim(strings.TrimSpace(spec), "()"), ",") {
		m := pinClauseRe.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil || m[1] == "" && !bare {
			continue
		}
		v := toRelease(m[2])
		if v == nil {
			continue
		}
		keep := 0 // how many numbers stay as they are, 0 = all
		switch {
		case m[3] != "":
			keep = len(v)
		case m[1] == "~=":
			keep = max(1, len(v)-1)
		case m[1] == "~":
			keep = min(2, len(v))
		case m[1] == "^":
			keep = 1 + max(0, slices.IndexFunc(v, func(n int) bool { return n > 0 }))
		}
		end := slices.Clone(v)
		if keep > 0 {
			end = end[:keep]
			end[keep-1]++
		} else if m[1] != "<" {
			end = append(end, 1) // right behind it
		}
		exact = exact || keep == 0 && !strings.HasPrefix(m[1], "<")
		if low == nil || slices.Compare(end, low) < 0 {
			low = end
		}
	}
	return low, exact
}
