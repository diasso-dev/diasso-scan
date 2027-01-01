package scanner

import (
	"regexp"
	"slices"
	"strings"
)

var (
	envAssignRe  = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_.]*)\s*[=:]\s*(.*)$`)
	secretNameRe = regexp.MustCompile(`(?i)key|secret|token|pass|pw|psk|pin|bearer|cred|auth|salt|private|signature`)
	modelNameRe  = regexp.MustCompile(`(?i)model|deployment`)
	cloudRe      = regexp.MustCompile(`^(?:(?:us|eu|ap|sa|ca|me|af|il|mx)(?:-gov)?|europe|asia|australia|northamerica|southamerica)-(?:north|south|east|west|central|northeast|northwest|southeast|southwest)-?\d{1,2}$`)
)

// envValues returns the values assigned in an env file, for the output scrub.
// tmpl: a committed template (.env.example). Its values are defaults (model
// ids, bucket names, "langfuse"); only secret-shaped ones are scrubbed, or a
// default would erase the same text from every call site and host.
func envValues(data []byte, into map[string]bool, tmpl bool) {
	for _, line := range strings.Split(string(data), "\n") {
		m := envAssignRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		v := strings.TrimSpace(m[2])
		if len(v) > 0 && (v[0] == '"' || v[0] == '\'') {
			if j := strings.IndexByte(v[1:], v[0]); j >= 0 {
				v = v[1 : j+1]
			}
		} else if j := strings.Index(v, " #"); j >= 0 {
			v = strings.TrimSpace(v[:j])
		}
		if len(v) >= 4 && (!tmpl || secretShaped(v)) && !publicValue(m[1], v) {
			into[v] = true
		}
	}
}

// publicValue: a model id, a vendor's name or a cloud region, in a setting
// whose name doesn't sound like a secret. LLM_MODEL=gpt-4o-mini in a
// developer's own .env hid the same model, and its shutdown date, in the code.
// A model id counts only when the setting is named for a model and the id is
// on a vendor's public list (catalogModels, stoppingModels). A pattern is not
// enough: meta-llama/acme-merger is a company's own model.
// ponytail: Bedrock ids are on neither list, so those stay hidden.
func publicValue(name, v string) bool {
	if secretNameRe.MatchString(name) {
		return false
	}
	low := strings.ToLower(v)
	if byID[low] != nil || litePrefix[low] != "" || cloudRe.MatchString(v) {
		return true
	}
	if pre, rest, ok := strings.Cut(v, "/"); ok && litePrefix[pre] != "" { // openai/gpt-4o-mini
		v = rest
	}
	return modelNameRe.MatchString(name) && (catalogModels[v] != "" || stoppingModels[v] != "")
}

// secretShaped: a value that could be a real credential: a provider key
// format, a long token, or 12+ characters mixing letters and digits that is
// not a model id or a path / URL.
func secretShaped(v string) bool {
	if keyRe.MatchString(v) || tokenish.MatchString(v) {
		return true
	}
	_, model := classifyModel(v)
	return len(v) >= 12 && !model && !strings.Contains(v, "/") && strings.ContainsAny(v, "0123456789") &&
		strings.IndexFunc(v, func(r rune) bool { return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' }) >= 0
}

// scrub drops any finding whose text is a value from a .env* file: env values
// can be secrets and must never reach a report. Table-bound kinds (module,
// package, env name, host, constructor) are not free text and are kept.
func scrub(all []Finding, secrets map[string]bool) []Finding {
	if len(secrets) == 0 {
		return all
	}
	exact := make(map[string]bool, len(secrets))
	var long []string
	for v := range secrets {
		if v = strings.ToLower(v); !exact[v] {
			exact[v] = true
			if len(v) >= 8 {
				long = append(long, v)
			}
		}
	}
	seen := map[string]bool{} // findings repeat the same few texts
	hit := func(s string) bool {
		if s == "" {
			return false
		}
		s = strings.ToLower(s) // hosts are lowercased before they reach a finding
		h, ok := seen[s]
		if !ok {
			h = exact[s] || slices.ContainsFunc(long, func(v string) bool { return strings.Contains(s, v) })
			seen[s] = h
		}
		return h
	}
	out := all[:0]
	for _, f := range all {
		switch f.Kind {
		case "import", "dependency", "env", "endpoint", "host", "vendor-call":
		default:
			if hit(f.Match) {
				continue
			}
			if hit(f.Model) {
				f.Model = ""
			}
			if hit(f.Region) {
				f.Region = ""
			}
		}
		out = append(out, f)
	}
	return out
}
