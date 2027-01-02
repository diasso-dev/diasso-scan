package scanner

import (
	"regexp"
	"strings"
)

// OpenAI's o1 and o3 are too short to tell from any other string, and its first models have everyday names (ada, curie).
// They count as the value of something named model or engine: model="o3", "modelId": "o1", .model("o3"), engine="davinci".
var (
	shortNameRe   = regexp.MustCompile(`^(?:o[13]|ada|babbage|curie|davinci)$`)
	shortModelRe  = regexp.MustCompile("(?i)(?:model(?:_?(?:id|name))?|\\bengine)[\"']?\\s*[:=(]\\s*[\"'`]?$")
	joinedRe      = regexp.MustCompile("\\+\\s*[\"'`]?$")
	shortInCallRe = regexp.MustCompile("(?i)\\b(?:model(?:_?(?:id|name))?|engine)[\"']?\\s*[:=(]\\s*[\"'`](o[13]|ada|babbage|curie|davinci)[\"'`]")
)

// StepFun has models named step-3 and step-5, and so does every form with five steps.
var stepRe = regexp.MustCompile(`^step-\d$`)

// shortModel: lit is one of those names and before, the line up to it, ends in a model setting.
func shortModel(lit, before string) (Finding, bool) {
	family := "openai"
	if stepRe.MatchString(lit) {
		family = "stepfun"
	} else if !shortNameRe.MatchString(lit) {
		return Finding{}, false
	}
	return Finding{Kind: "model", Match: lit, Model: lit, family: family}, shortModelRe.MatchString(before)
}

// modelFamily: the family of a bare model id ("gpt-4o" -> "openai"), or "".
func modelFamily(id string) string {
	fam, _ := classifyBare(id)
	return fam
}

// classifyModel recognizes a model id literal. The returned finding has
// Provider set when the id itself names the vendor (bedrock ids, router
// prefixes); otherwise family/cands are set for resolve(). Anything outside a
// strict model-id shape is rejected, so arbitrary source text (query strings,
// tokens, file names) can never reach a report as a "model".
func classifyModel(lit string) (Finding, bool) {
	lit = strings.TrimSpace(lit)
	if !modelCharset.MatchString(lit) || fileExtRe.MatchString(lit) || tokenish.MatchString(lit) || keyRe.MatchString(lit) {
		return Finding{}, false
	}
	model := Finding{Kind: "model", Match: lit, Model: lit}
	if m := bedrockModel.FindStringSubmatch(lit); m != nil {
		model.Provider = "bedrock"
		if m[1] != "" {
			model.Region = m[1] + " (cross-region inference profile)"
		}
		return model, true
	}
	// LangChain init_chat_model ids: "google_genai:gemini-2.5-flash".
	if pre, rest, ok := strings.Cut(lit, ":"); ok && lcPrefix[pre]+pydPrefix[pre] != "" && !strings.Contains(rest, "/") {
		if _, bare := classifyBare(rest); bare || looksRouted(rest) {
			model.Provider = lcPrefix[pre]
			if model.Provider == "" { // Pydantic AI: "google-gla:gemini-2.5-pro", "grok:grok-4"
				model.Provider = pydPrefix[pre]
			}
			return model, true
		}
	}
	if id := hostedVendor(lit); id != "" {
		model.Provider = id
		return model, true
	}
	if pre, rest, ok := strings.Cut(lit, "/"); ok && rest != "" {
		_, bare := classifyBare(rest)
		if vendorPrefixes[pre] && (bare || looksRouted(rest)) {
			model.routed = true
			switch {
			case openWeightsRe.MatchString(rest): // google/gemma-3, google/embeddinggemma: weights anyone can run, not the vendor's API
				model.family = "open"
			case vendorPrefixFamily[pre] != "":
				model.family = vendorPrefixFamily[pre]
			case routePrefix[pre] != "":
				model.Provider = routePrefix[pre]
			default:
				model.family = "open"
			}
			return model, true
		}
		if id := routePrefix[pre]; id != "" && (bare || (pre == "accounts" && strings.HasPrefix(rest, "fireworks/models/")) || (pre != "accounts" && looksRouted(rest)) || (pre == "typesafe-ai" && jevRe.MatchString(rest)) || pre == "openrouter" && makerModel(rest)) {
			model.Provider = id
			return model, true
		}
	}
	if rest, ok := strings.CutPrefix(lit, "models/"); ok && modelFamily(rest) == "google" { // the Gemini API's own long form
		model.family = "google"
		return model, true
	}
	if fam, ok := classifyBare(lit); ok {
		model.family = fam
		if fam == "anthropic" && strings.Contains(lit, "@") { // "claude-x@date" exists only on Vertex AI
			model.Provider = "google-vertex"
		}
		return model, true
	}
	return Finding{}, false
}

// hostedVendor: the host in "together:meta-llama/Llama-3.3-70B-Instruct-Turbo", its name and a colon before the maker's own
// id with its slash; "" when it is not one. Only for hosts of other makers' models: "anthropic:a/b" is nobody's model id.
func hostedVendor(lit string) string {
	pre, rest, ok := strings.Cut(lit, ":")
	id := hostPrefix[pre]
	if !ok || id == "" || !strings.Contains(rest, "/") || !looksRouted(rest) && !endedAt(id, hostedID(id, lit)) {
		return ""
	}
	return id
}

// makerModel: "openai/gpt-5", what follows "openrouter/" in a model id.
func makerModel(s string) bool {
	pre, rest, ok := strings.Cut(s, "/")
	_, bare := classifyBare(rest)
	return ok && vendorPrefixes[pre] && (bare || looksRouted(rest))
}

// looksRouted: what follows a router prefix must look like a model id: no
// underscore, at least one digit and one '-' or '.', and a known model family
// word, so "openrouter/Passw0rd-xyz" or "openai/v1.0" is never a model.
func looksRouted(s string) bool {
	return routedRest.MatchString(s) && strings.ContainsAny(s, "0123456789") && strings.ContainsAny(s, "-.") && modelWordRe.MatchString(s)
}

var (
	modelCharset = regexp.MustCompile(`^[\w./:@-]{3,100}$`)
	fileExtRe    = regexp.MustCompile(`(?i)\.(?:json|jsonl|md|mdx|txt|lock|ya?ml|toml|py|ts|tsx|js|jsx|mjs|go|sh|png|jpe?g|svg|csv|html?)$`)
	tokenish     = regexp.MustCompile(`[A-Za-z0-9]{30,}`)
	routedRest   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.:-]*(?:/[A-Za-z0-9][A-Za-z0-9.:-]*)*$`)
)

// openWeightsRe: open-weights families published under a vendor's name on
// Hugging Face (bench bug 8). ponytail: a list of names, extend as needed.
var openWeightsRe = regexp.MustCompile(`(?i)^(?:\w*gemma|(?:flan-|m|by|umt)?t5|bert|electra|vit|siglip|owlv(?:it|2)|pegasus|gpt-oss|whisper-(?:tiny|base|small|medium|large)|clip-vit)\b`)

var loadCallRe = regexp.MustCompile(`\b(?:from_pretrained|from_single_file|SentenceTransformer|CrossEncoder|HuggingFaceEmbeddings?|HuggingFaceBgeEmbeddings|FlagModel|pipeline|snapshot_download|hf_hub_download)\([^()]*$`)

// loadsWeights: the literal at column at of line i sits in a call that loads the model on this machine, so no host gets it.
// ponytail: the call opens at most three lines up.
func loadsWeights(lines []string, i, at int) bool {
	return loadCallRe.MatchString(strings.Join(lines[max(0, i-3):i], "\n") + "\n" + lines[i][:min(at, len(lines[i]))])
}

// keptModelRe: the models Anthropic lists as Covered Models. Their prompts and answers are kept for about 30 days on every
// platform unless the company is approved for zero data retention on them (support.claude.com, article 15425695, read 2026-12-29).
// ponytail: a list of names; a new Covered Model needs a new entry here and in site/scan/scan.js.
var keptModelRe = regexp.MustCompile(`(?i)\bclaude-(?:opus-5[.-]6|fable-5|mythos-5)(?:\D|$)`)

func keptModel(id string) bool { return keptModelRe.MatchString(id) }

func classifyBare(s string) (string, bool) {
	if strings.HasSuffix(s, "/") { // a prefix, like the placeholders in families
		return "", false
	}
	low := foldLine(s)
	for i, fm := range families {
		if familyHints[i].may(s, low) && fm.re.MatchString(s) {
			return fm.name, true
		}
	}
	if fam := catalogModels[s]; fam != "" {
		return fam, true
	}
	if fam := stoppingModels[s]; fam != "" {
		return fam, true
	}
	return "", false
}
