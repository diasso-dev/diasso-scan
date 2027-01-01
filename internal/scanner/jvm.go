package scanner

import (
	"regexp"
	"strings"
)

// Java / Kotlin dependency files (QA-1219 M5): Maven pom.xml, Gradle
// build.gradle(.kts) and version catalogs. Java code itself is not analysed;
// a declared AI SDK is a "dependency" finding (Mentioned), like a Gemfile.
// ponytail: artifact names only (no group, version or scope checks).
var jvmArtifactRe = regexp.MustCompile(`\b(spring-ai-[\w.-]+|langchain4j-[\w.-]+|openai-java[\w-]*|anthropic-java[\w-]*|azure-ai-openai|google-genai|cohere-java|google-cloud-vertexai|bedrockruntime)\b`)

// jvmImportRe / jvmSDKs: the AI SDKs known by a Java or Kotlin import, by
// package: the vendor and the artifact that declares it.
var (
	jvmImportRe = hinted(`^\s*import\s+(?:static\s+)?(com\.google\.genai|com\.cohere\.api)\.`)
	jvmSDKs     = map[string]struct{ id, artifact string }{"com.google.genai": {"google-gemini", "google-genai"}, "com.cohere.api": {"cohere", "cohere-java"}}
)

// jvmProvider maps an artifact name or a Spring / LangChain4j property path to
// a provider. Order matters: azure-openai before openai, vertex before gemini.
func jvmProvider(s string) string {
	s = strings.ToLower(s)
	has := func(subs ...string) bool {
		for _, x := range subs {
			if strings.Contains(s, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has("azure") && has("openai", "open-ai"):
		return "azure-openai"
	case has("vertex"):
		return "google-vertex"
	case has("gemini", "genai", "google-ai"):
		return "google-gemini"
	case has("bedrock"):
		return "bedrock"
	case has("anthropic"):
		return "anthropic"
	case has("mistral"):
		return "mistral"
	case has("openai", "open-ai"):
		return "openai"
	case has("ollama"):
		return "ollama"
	case has("cohere"):
		return "cohere"
	case has("pinecone"):
		return "pinecone"
	case has("qdrant"):
		return "qdrant"
	case has("weaviate"):
		return "weaviate"
	case has("milvus"):
		return "milvus"
	}
	return ""
}

// jvmNames keeps line numbers aligned and returns, per line, the AI SDK
// artifact it declares ("" for none). XML and // /* */ comments do not count.
func jvmNames(raw []string) []string {
	out := make([]string, len(raw))
	xml := false // inside <!-- -->
	for i, l := range stripBlockComments(raw) {
		var b strings.Builder
		for l != "" {
			if xml {
				_, after, ok := strings.Cut(l, "-->")
				if !ok {
					break
				}
				l, xml = after, false
				continue
			}
			before, after, ok := strings.Cut(l, "<!--")
			b.WriteString(before)
			l, xml = after, ok
		}
		if m := jvmArtifactRe.FindStringSubmatch(stripComment(b.String(), false)); m != nil && jvmProvider(m[1]) != "" {
			out[i] = m[1]
		}
	}
	return out
}

type springKey struct {
	line    int
	id, key string
	base    string // a base-url key: the vendor its literal host belongs to
	voice   string // what it says about a voice model (springVoice); id is the half
}

var (
	cfgKeyRe    = regexp.MustCompile(`^(\s*)([\w.-]+)\s*[:=]`)
	springKeyRe = regexp.MustCompile(`^(?:spring\.ai|langchain4j)\.([\w.-]+)\.(?:api-?key|access-key)$`)
)

// springKeys returns the Spring AI / LangChain4j credential properties (line
// index, provider, key path) in .properties files and in YAML nested by indent.
func springKeys(raw []string) (out []springKey) {
	type key struct {
		indent int
		name   string
	}
	var stack []key
	for i, l := range raw {
		m := cfgKeyRe.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		for len(stack) > 0 && stack[len(stack)-1].indent >= len(m[1]) {
			stack = stack[:len(stack)-1]
		}
		stack = append(stack, key{len(m[1]), m[2]})
		var p []string
		for _, k := range stack {
			p = append(p, k.name)
		}
		full := strings.ToLower(strings.Join(p, "."))
		if k := springKeyRe.FindStringSubmatch(full); k != nil {
			if id := jvmProvider(k[1]); id != "" {
				out = append(out, springKey{line: i, id: id, key: full})
			}
		}
		if k := springKeyAudio.FindStringSubmatch(full); k != nil && (k[2] == "" || k[1] != "") {
			v := springKey{line: i, id: k[1], voice: "spring-set"}
			if k[2] == "" {
				v.voice = "spring-addr"
				if h := hostPortRe.FindStringSubmatch(argValue(l[len(m[0]):])); h != nil {
					if t := hostTarget(strings.ToLower(h[1]), h[2]); t == "openai" {
						v.voice = ""
					} else if k[1] == "" && byID[t] != nil && byID[t].Kind == "llm" {
						v.voice = "spring-moved" // the base rule below names the vendor, placeDefaults moves the call
					}
				}
			}
			if v.voice != "" {
				out = append(out, v)
			}
		}
		if k := springBaseRe.FindStringSubmatch(full); k != nil {
			if h := hostPortRe.FindStringSubmatch(argValue(l[len(m[0]):])); h != nil {
				out = append(out, springKey{line: i, id: k[1], key: full, base: hostTarget(strings.ToLower(h[1]), h[2])})
			}
		}
	}
	return out
}

// springAuto: Spring Boot builds a vendor's client by itself from a starter
// dependency plus the vendor's api-key property. That pair, both in product
// code, is a client call; either one alone stays Mentioned.
func springAuto(all []Finding) []Finding {
	starter := map[string]string{}
	for _, f := range all {
		if f.Kind == "dependency" && !f.Dev && (strings.HasPrefix(f.Match, "spring-ai-") || strings.HasPrefix(f.Match, "langchain4j-")) &&
			(strings.Contains(f.Match, "starter") || strings.Contains(f.Match, "spring-boot")) {
			starter[f.Provider] = f.Match
		}
	}
	for i, f := range all {
		if f.Kind == "config-key" && !f.Dev && !f.tmpl && starter[f.Provider] != "" {
			all[i].Kind, all[i].Match = "vendor-call", f.Match+" with "+starter[f.Provider]+" (Spring auto-configured client)"
			all[i].defEP = "spring-" + f.Provider
		}
	}
	return all
}
