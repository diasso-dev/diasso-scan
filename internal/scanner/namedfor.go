package scanner

import (
	"path"
	"regexp"
	"strings"
)

var (
	classLineRe = regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:abstract\s+)?class\s+([A-Za-z_]\w*)`)
	// makerNameRe: a class or file that wraps one vendor (AnthropicProvider,
	// openai_client). OpenAICompatibleProvider and AzureOpenAI are not one.
	makerNameRe = regexp.MustCompile(`(?i)^_*(?:async|base)?_*(openai|anthropic|claude)(?:[-_.]?(?:ai|llm|chat|completions?|messages?|responses?|embeddings?|embedder|voice|vision|native|provider|client|adapter|service|model|driver|backend|engine|api|wrapper|handler|generator))*$`)
	quotedIDRe  = regexp.MustCompile("[\"'`]([A-Za-z][\\w.:/@-]{1,80})[\"'`]")
	// comparedRe: the code around a quoted id (the id written as \x00) only looks for it in a model it is given.
	comparedRe = regexp.MustCompile("(?:[=!]==?|\\b(?:includes|startsWith|startswith|has)\\(|\\bin)\\s*[\\[({]?\\s*\x00|\x00\\s*(?:[=!]==?|(?:not\\s+)?in\\b)")
)

// ownDefault: the client on line i takes its address from a bare option
// (baseURL: this.options.baseUrl), but the class around it, or without a class
// the file, is named for the SDK's vendor, and every model in the file is that
// vendor's, at least one of them more than a name to compare with. Left out,
// the option means the vendor's own address, so the client is read like one
// with an optional setting.
// ponytail: a name and model match; an app that always fills the option in
// with a proxy still reads as the vendor, with the override flag.
func ownDefault(name, rel string, lines []string, i int) bool {
	maker := "openai"
	if strings.Contains(name, "Anthropic") {
		maker = "anthropic"
	}
	wrap := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	for j := i; j >= 0; j-- {
		if m := classLineRe.FindStringSubmatch(lines[j]); m != nil {
			wrap = m[1]
			break
		}
	}
	m := makerNameRe.FindStringSubmatch(wrap)
	if m == nil || strings.EqualFold(m[1], "openai") != (maker == "openai") {
		return false
	}
	own := false
	for _, l := range lines {
		for _, q := range quotedIDRe.FindAllStringSubmatchIndex(l, -1) {
			id, ok := classifyModel(l[q[2]:q[3]])
			if !ok {
				continue
			}
			if id.Provider != "" || id.family != maker || id.routed {
				return false // another vendor's model: the class serves several
			}
			own = own || !comparedRe.MatchString(l[:q[0]]+"\x00"+l[q[1]:])
		}
	}
	return own
}
