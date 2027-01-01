package scanner

import "strings"

// composerProviders maps a Composer package name to the vendor it belongs to,
// the way gemProviders does for Ruby gems. Only packages that are an AI SDK in
// themselves are listed here.
var composerProviders = map[string]string{
	"openai-php/client": "openai", "openai-php/laravel": "openai",
	"laravel/ai":       "laravel-ai",
	"anthropic-ai/sdk": "anthropic", "mozex/anthropic-php": "anthropic", "mozex/anthropic-laravel": "anthropic",
	"google-gemini-php/client": "google-gemini", "google-gemini-php/laravel": "google-gemini", "gemini-api-php/client": "google-gemini",
	"orhanerday/open-ai": "openai",
}

// composerDep is one package declared in composer.json, with the line it is
// declared on so a finding cites the dependency and not the top of the file.
type composerDep struct {
	line int
	name string
}

// composerDeps reads the top-level "require" object only: "require-dev" holds
// tooling the app does not ship, the way Gemfile support reads only
// DEPENDENCIES. Several packages can share a line, so each declaration keeps
// its own entry and its own line number.
func composerDeps(lines []string) []composerDep {
	var deps []composerDep
	depth, section := 0, ""
	for i, raw := range lines {
		line := strings.TrimRight(raw, "\r") // CRLF checkouts
		for j := 0; j < len(line); j++ {
			switch line[j] {
			case '{':
				depth++
			case '}':
				depth--
				if depth <= 1 {
					section = "" // the object this key opened has closed
				}
			case '"':
				var b strings.Builder
				k := j + 1
				for ; k < len(line); k++ {
					if line[k] == '\\' && k+1 < len(line) {
						k++
						b.WriteByte(line[k])
						continue
					}
					if line[k] == '"' {
						break
					}
					b.WriteByte(line[k])
				}
				m := k + 1
				for m < len(line) && (line[m] == ' ' || line[m] == '\t') {
					m++
				}
				isKey := m < len(line) && line[m] == ':'
				switch {
				case isKey && depth == 1:
					section = b.String()
				case isKey && depth == 2 && section == "require":
					deps = append(deps, composerDep{line: i + 1, name: b.String()})
				}
				j = k
			}
		}
	}
	return deps
}
