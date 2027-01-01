package scanner

import (
	"slices"
	"strings"
	"testing"
)

const enumProviderId = `package ai;

public enum ProviderId {
    BURP_AI       ("Burp AI",        ""),
    OPENAI        ("OpenAI",         "https://api.openai.com/v1"),
    CLAUDE        ("Claude",         "https://api.anthropic.com/v1"),
    GEMINI        ("Gemini",
                   "https://generativelanguage.googleapis.com/v1");

    private final String displayName;
    private final String defaultUrl;

    ProviderId(String displayName, String defaultUrl) {
        this.displayName = displayName;
        this.defaultUrl = defaultUrl;
    }

    public String displayName() { return displayName; }
    public String defaultUrl() { return defaultUrl; }
}
`

// enumUser: a provider class that picks its enum constant in id() and sends to the constant's address.
func enumUser(constant string) string {
	return `package ai;

public class Provider implements LlmProvider {
    @Override public ProviderId id() { return ProviderId.` + constant + `; }

    public String analyze(String prompt) {
        HttpReply r = http.postJson(baseUrl() + "/chat/completions", headers, body.toString());
        return r.body();
    }

    private String baseUrl() {
        String configured = cfg().apiUrl();
        String url = !configured.isBlank() ? configured : id().defaultUrl();
        return url.endsWith("/") ? url.substring(0, url.length() - 1) : url;
    }
}
`
}

// Vendor addresses kept in a Java or Kotlin enum and requested in another file (SILENTCHAIN, server round 110).
func TestJVMEnumAddress(t *testing.T) {
	java := func(user string) map[string]string {
		return map[string]string{"src/main/java/ai/ProviderId.java": enumProviderId, "src/main/java/ai/User.java": user}
	}
	kotlin := `package ai

enum class Vendor(val label: String, val baseUrl: String) {
    OPENAI("OpenAI", "https://api.openai.com/v1"),
    GROQ("Groq", "https://api.groq.com/openai/v1"),
}
`
	checkCalled(t, []calledCase{
		{"constant picked by a method", java(enumUser("OPENAI")), "openai"},
		{"constant on two lines", java(enumUser("GEMINI")), "google-gemini"},
		{"constant named at the request", java("class User {\n    void run() {\n        HttpRequest r = HttpRequest.newBuilder(URI.create(ProviderId.CLAUDE.defaultUrl() + \"/messages\")).build();\n    }\n}\n"), "anthropic"},
		{"constant kept in a local", java("class User {\n    void run() {\n        ProviderId p = ProviderId.CLAUDE;\n        String url = p.defaultUrl() + \"/messages\";\n        HttpRequest r = HttpRequest.newBuilder(URI.create(url)).build();\n    }\n}\n"), "anthropic"},
		{"any constant, passed in", java("class User {\n    void run(ProviderId provider) {\n        HttpRequest r = HttpRequest.newBuilder(URI.create(provider.defaultUrl() + \"/chat/completions\")).build();\n    }\n}\n"), "anthropic,google-gemini,openai"},
		{"getter by Lombok", map[string]string{
			"src/main/java/ai/Vendor.java": "@Getter\n@AllArgsConstructor\npublic enum Vendor {\n    OPENAI(\"https://api.openai.com/v1\"),\n    GROQ(\"https://api.groq.com/openai/v1\");\n\n    private final String host;\n}\n",
			"src/main/java/ai/User.java":   "class User {\n    void run() {\n        restTemplate.postForObject(Vendor.GROQ.getHost() + \"/chat/completions\", body, String.class);\n    }\n}\n",
		}, "groq"},
		{"kotlin", map[string]string{
			"app/src/main/kotlin/ai/Vendor.kt": kotlin,
			"app/src/main/kotlin/ai/User.kt":   "class User(private val vendor: Vendor) {\n    fun run() {\n        val request = Request.Builder().url(vendor.baseUrl + \"/chat/completions\").post(body).build()\n    }\n}\n",
		}, "groq,openai"},
		{"kotlin, one constant", map[string]string{
			"app/src/main/kotlin/ai/Vendor.kt": kotlin,
			"app/src/main/kotlin/ai/User.kt":   "class User {\n    fun run() {\n        val request = Request.Builder().url(Vendor.GROQ.baseUrl + \"/chat/completions\").post(body).build()\n    }\n}\n",
		}, "groq"},
	})
	for name, files := range map[string]map[string]string{
		"nobody requests it":      java("class User {\n    void show(ProviderId p) {\n        label.setText(p.defaultUrl());\n    }\n}\n"),
		"another field":           java("class User {\n    void run(ProviderId p) {\n        HttpRequest r = HttpRequest.newBuilder(URI.create(p.displayName())).build();\n    }\n}\n"),
		"another type's getter":   java("class User {\n    void run(Settings p) {\n        HttpRequest r = HttpRequest.newBuilder(URI.create(p.defaultUrl())).build();\n    }\n}\n"),
		"constant without a host": java(enumUser("BURP_AI")),
		"only a test requests it": {
			"src/main/java/ai/ProviderId.java": enumProviderId,
			"src/test/java/ai/UserTest.java":   enumUser("OPENAI"),
		},
		"a web page in the enum": {
			"src/main/java/ai/Links.java": "public enum Links {\n    CHAT(\"https://chatgpt.com/\");\n    private final String url;\n    Links(String url) { this.url = url; }\n    public String url() { return url; }\n}\n",
			"src/main/java/ai/User.java":  "class User {\n    void run() {\n        HttpRequest r = HttpRequest.newBuilder(URI.create(Links.CHAT.url())).build();\n    }\n}\n",
		},
	} {
		inv, _ := scanTree(t, files)
		for _, p := range inv.Providers {
			if p.Tier == TierCalled {
				t.Errorf("%s: %s counts as called", name, p.ID)
			}
		}
	}
}

// An unlisted address in a table of AI vendors is one of them, however far the next vendor's entry is. Before,
// a new neighbour made an old line "added" (onellm's Anyscale, server round 105).
func TestVendorTableNeighbours(t *testing.T) {
	entry := func(name, url string, extra int) string {
		return "        \"" + name + "\": {\n            \"api_key\": None,\n            \"api_base\": \"" + url + "\",\n" + strings.Repeat("            \"option\": 1,\n", extra) + "        },\n"
	}
	table := func(entries ...string) map[string]string {
		return map[string]string{"app/config.py": "import openai\n\nDEFAULT_CONFIG = {\n    \"providers\": {\n" + strings.Join(entries, "") + "    },\n}\n"}
	}
	openai, groq := entry("openai", "https://api.openai.com/v1", 14), entry("groq", "https://api.groq.com/openai/v1", 14)
	unlisted := func(files map[string]string) (out []string) {
		inv, _ := scanTree(t, files)
		for _, p := range inv.Providers {
			if h, ok := strings.CutPrefix(p.ID, "endpoint:"); ok {
				out = append(out, h)
			}
		}
		return out
	}
	any := entry("acme", "https://api.endpoints.acme-models.com/v1", 14)
	if got := unlisted(table(openai, groq, any)); !slices.Equal(got, []string{"api.endpoints.acme-models.com"}) {
		t.Errorf("far from the next vendor: %v", got)
	}
	// Most of the table is something else: no AI table.
	if got := unlisted(table(openai, entry("crm", "https://api.crm-one.com/v1", 14), entry("mail", "https://api.mail-two.com/v1", 14), entry("pay", "https://api.pay-three.com/v1", 14))); len(got) > 0 {
		t.Errorf("a table of integrations: %v", got)
	}
	// Another table in the same file.
	if got := unlisted(map[string]string{"app/config.py": table(openai, groq)["app/config.py"] + "\nOTHER = {\n    \"services\": {\n" + entry("crm", "https://api.crm-one.com/v1", 14) + "    },\n}\n"}); len(got) > 0 {
		t.Errorf("another table: %v", got)
	}
}
