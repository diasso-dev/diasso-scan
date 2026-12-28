package scanner

import (
	"bytes"
	"strings"
	"testing"
)

// The usage samples of the two SDKs' READMEs (#87).
const (
	javaGenai = `package app;

import com.google.genai.Client;
import com.google.genai.types.GenerateContentResponse;

public class GenerateContentWithTextInput {
  public static void main(String[] args) {
    Client client = new Client();

    GenerateContentResponse response =
        client.models.generateContent("gemini-3.8-flash", "What is your name?", null);
  }
}
`
	javaCohere = `import com.cohere.api.Cohere;
import com.cohere.api.requests.ChatRequest;
import com.cohere.api.types.NonStreamedChatResponse;

public class ChatPost {
    public static void main(String[] args) {
        Cohere cohere = Cohere.builder().token("<<apiKey>>").clientName("snippet").build();

        NonStreamedChatResponse response = cohere.chat(
                ChatRequest.builder()
                        .message("What year was he born?").build());
    }
}
`
)

// Java and Kotlin clients of Google and Cohere, known by their import (#87).
func TestJVMClients(t *testing.T) {
	java := func(imports, body string) map[string]string {
		return map[string]string{"src/main/java/app/A.java": "package app;\n\n" + imports + "\n\nclass A {\n" + body + "\n}\n"}
	}
	kotlin := func(imports, body string) map[string]string {
		return map[string]string{"src/main/kotlin/app/A.kt": "package app\n\n" + imports + "\n\n" + body + "\n"}
	}
	const genai, cohere = "import com.google.genai.Client;", "import com.cohere.api.Cohere;"
	checkCalled(t, []calledCase{
		{"google", map[string]string{"src/main/java/app/A.java": javaGenai}, "google-gemini"},
		{"google builder", java(genai, "  Client client =\n      Client.builder()\n          .apiKey(k)\n          .httpOptions(HttpOptions.builder().apiVersion(\"v1alpha\").build())\n          .build();"), "google-gemini"},
		{"google on-demand import", java("import com.google.genai.*;", "  private final Client client = new Client();"), "google-gemini"},
		{"google vertex", java(genai, "  Client client = Client.builder()\n    .project(p)\n    .httpOptions(HttpOptions.builder().apiVersion(\"v1\").build())\n    .enterprise(true)\n    .build();"), "google-vertex"},
		{"google vertex, older name", java(genai, "  Client client = Client.builder().vertexAI(true).build();"), "google-vertex"},
		{"google vertex on another client", java(genai, "  Client a = Client.builder().apiKey(k).build();\n  Object b = other.vertexAI(true);"), "google-gemini"},
		{"google base url", java(genai, "  HttpOptions options = HttpOptions.builder()\n    .baseUrl(\"https://openrouter.ai/api\")\n    .build();\n  Client client = Client.builder().apiKey(k).httpOptions(options).build();"), "openrouter"},
		{"google in kotlin", kotlin("import com.google.genai.Client", "val client = Client()\nval other = gateway.baseUrl(config.url)"), "google-gemini"},
		{"google builder in kotlin", kotlin("import com.google.genai.Client", "val client = Client.builder().apiKey(k).build()\nval other = gateway.baseUrl(\"https://openrouter.ai/api\")"), "google-gemini"},
		{"cohere", map[string]string{"src/main/java/app/A.java": javaCohere}, "cohere"},
		{"cohere async", java("import com.cohere.api.AsyncCohere;", "  AsyncCohere cohere = AsyncCohere.builder().token(k).build();"), "cohere"},
		{"cohere base url", java(cohere, "  Cohere cohere = Cohere.builder()\n    .token(k)\n    .url(\"https://openrouter.ai/api\")\n    .build();"), "openrouter"},
		{"cohere environment", java(cohere, "  Cohere cohere = Cohere.builder().environment(Environment.custom(\"https://openrouter.ai/api\")).build();"), "openrouter"},
		{"cohere in kotlin", kotlin("import com.cohere.api.Cohere", "val cohere = Cohere.builder().token(k).build()"), "cohere"},

		{"another Client beside google's types", java("import app.http.Client;\nimport com.google.genai.types.Content;", "  Client a = new Client();\n  Client b = Client.builder().build();"), ""},
		{"a nested Client", java(genai, "  Object a = new Http.Client();\n  Object b = new HttpClient();"), ""},
		{"an app's own Cohere", java("import app.llm.Cohere;", "  Cohere c = Cohere.builder().build();"), ""},
		{"a client in a string", java(genai, "  String help = \"call new Client() first\";"), ""},
		{"an import alone", java(genai+"\n"+cohere, "  Client client;"), ""},
	})
}

// An import and a declared artifact name the vendor without a call; the call
// that sends the prompt is evidence, and the AI-BOM has one library for both.
func TestJVMImports(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"src/main/java/app/Types.java": "package app;\nimport com.google.genai.types.Content;\nimport static com.google.genai.types.Part.fromText;\n",
		"src/main/kotlin/app/Types.kt": "package app\nimport com.cohere.api.types.Message\n",
		"src/main/java/app/Other.java": "package app;\nimport com.google.common.collect.ImmutableList;\nimport app.com.cohere.api.Thing;\n",
	})
	wantTiers(t, inv, map[string]string{"google-gemini": TierMentioned, "cohere": TierMentioned})
	if len(inv.Findings) != 2 {
		t.Errorf("want one import per file and vendor: %+v", inv.Findings)
	}

	inv, _ = scanTree(t, map[string]string{"build.gradle": "dependencies {\n  implementation 'com.cohere:cohere-java:+'\n}\n"})
	wantTiers(t, inv, map[string]string{"cohere": TierMentioned})

	inv, _ = scanTree(t, map[string]string{
		"pom.xml":                         "<dependency><groupId>com.google.genai</groupId><artifactId>google-genai</artifactId></dependency>\n",
		"build.gradle":                    "dependencies {\n  implementation 'com.cohere:cohere-java:+'\n}\n",
		"src/main/java/app/Gemini.java":   javaGenai,
		"src/main/java/app/ChatPost.java": javaCohere,
	})
	calls := map[string]bool{}
	for _, f := range inv.Findings {
		if f.Kind == "call" {
			calls[f.Provider+" "+f.Match] = true
		}
	}
	if !calls["google-gemini generateContent"] || !calls["cohere cohere.chat"] {
		t.Errorf("calls: %v", calls)
	}
	var bom bytes.Buffer
	if err := WriteCycloneDX(&bom, inv); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(bom.String(), `"type": "library"`); n != 2 {
		t.Errorf("%d libraries, want 2:\n%s", n, bom.String())
	}
}
