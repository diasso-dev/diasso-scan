package scanner

import (
	"strings"
	"testing"
)

// C, C++ and Arduino sketches get the line rules, like Java: firmware that
// talks to a model keeps the old name in the chip until somebody flashes it.
func TestCFamily(t *testing.T) {
	setDay(t, "2027-01-02")
	const post = "  http.begin(\"https://api.openai.com/v1/chat/completions\");\n  http.POST(body);\n"
	for name, c := range map[string]struct {
		file, text string
		model      string // with an end date
	}{
		"setter":       {"main/main.c", "#include \"OpenAI.h\"\n#define CHAT_URL \"https://api.openai.com/v1/chat/completions\"\nvoid ask(void) {\n  esp_http_client_config_t config = { .url = \"https://api.openai.com/v1/chat/completions\" };\n  chat->setModel(chat, \"gpt-3.5-turbo\");\n}\n", "gpt-3.5-turbo"},
		"escaped JSON": {"src/main.cpp", "String body = \"{\\\"model\\\": \\\"gpt-4o-mini\\\",\\\"messages\\\": []}\";\nvoid ask() {\n" + post + "}\n", "gpt-4o-mini"},
		"sketch":       {"Robot/Robot.ino", "void ask() {\n  doc[\"model\"] = \"gpt-4o\";\n" + post + "}\n", "gpt-4o"},
		"default":      {"src/chat.cc", "void ask(const char* model) {\n  add(\"model\", (model == NULL)?\"gpt-3.5-turbo\":model);\n" + post + "}\n", "gpt-3.5-turbo"},
		"constant":     {"src/chat.cxx", "const char* MODEL = \"gpt-4o\";\nvoid ask() {\n" + post + "}\n", "gpt-4o"},
		"header":       {"include/chat.hpp", "class Chat {\n  std::string model_ = \"gpt-4o\";\n  void ask() {\n" + post + "  }\n};\n", "gpt-4o"},
		"raw string":   {"src/raw.cpp", "auto body = R\"({\"model\":\"gpt-4o\",\"messages\":[]})\";\nvoid ask() {\n" + post + "}\n", "gpt-4o"},
		"form field":   {"src/stt.cpp", "const char* API_HOST = \"api.openai.com\";\nconst char* part = \"form-data; name=\\\"model\\\"\\r\\n\\r\\nwhisper-1\\r\\n\";\nvoid ask() { client.connect(API_HOST, 443); }\n", "whisper-1"},
		"define":       {"src/ask.c", "#define CHAT \"https://api.openai.com/v1/chat/completions\"\nvoid ask(CURL *c) {\n  curl_easy_setopt(c, CURLOPT_URL, CHAT);\n  add(\"model\", \"gpt-4o\");\n}\n", "gpt-4o"},
		"helper":       {"src/post.cpp", "String https_post_json(const char* url, const char* body) {\n  return url;\n}\nvoid ask() {\n  doc[\"model\"] = \"gpt-4o\";\n  String r = https_post_json(\"https://api.openai.com/v1/chat/completions\", body);\n}\n", "gpt-4o"},
		"list":         {"src/list.cpp", "String urls[] = {\n  \"https://example.org/v1/chat/completions\",\n  \"https://api.openai.com/v1/chat/completions\"};\nvoid ask(int n) {\n  doc[\"model\"] = \"gpt-4o\";\n  http.begin(urls[n]);\n}\n", "gpt-4o"},
		"library":      {"main/demo.c", "#include \"OpenAI.h\"\nvoid ask(char *key) {\n  OpenAI_t *ai = OpenAICreate(key);\n  speech->setModel(speech, \"tts-1\");\n}\n", "tts-1"},
		"library++":    {"Demo/Demo.ino", "#include <OpenAI.h>\nOpenAI openai(api_key);\nvoid setup() {\n  chat.setModel(\"gpt-3.5-turbo\");\n}\n", "gpt-3.5-turbo"},
		"audio":        {"Talk/Talk.ino", "void say(String text) {\n  audio.openai_speech(KEY, \"tts-1\", text, \"nova\", \"mp3\", \"1\");\n}\n", "tts-1"},
	} {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.text})
			wantTiers(t, inv, map[string]string{"openai": TierCalled})
			p := providerOf(inv, "openai")
			if p == nil {
				return
			}
			if len(p.Shutdowns) != 1 || !strings.Contains(strings.Join(p.Models, " "), c.model) {
				t.Errorf("models %v, end dates %v, want one for %s", p.Models, p.Shutdowns, c.model)
			}
		})
	}
}

// What a C or C++ file holds that is no call: a tokenizer's name check, a
// comment, a test, a certificate header.
func TestCFamilyNoCall(t *testing.T) {
	setDay(t, "2027-01-02")
	for file, text := range map[string]string{
		"src/vocab.cpp":       "if (\n    tokenizer_pre == \"gpt-4o\" ||\n    tokenizer_pre == \"llama4\") {\n  type = 1;\n}\n",
		"src/cert.h":          "// certificate for https://api.openai.com\nconst char* root_ca = \"-----BEGIN CERTIFICATE-----\\n\";\n",
		"src/old.c":           "/* http.begin(\"https://api.openai.com/v1/chat/completions\");\n   model = \"gpt-4o\" */\nint x;\n",
		"tests/test-chat.cpp": "http.begin(\"https://api.openai.com/v1/chat/completions\"); m.model = \"gpt-4o\";\n",
		"src/client_test.cc":  "http.begin(\"https://api.openai.com/v1/chat/completions\"); m.model = \"gpt-4o\";\n",
		"src/test_client.cpp": "http.begin(\"https://api.openai.com/v1/chat/completions\"); m.model = \"gpt-4o\";\n",
		"src/check.c":         "if (strcmp(model, \"gpt-4o\") == 0 || strstr(model, \"gpt-4-turbo\")) { n = 1; }\n",
		"src/decl.cpp":        "const char* SITE = \"https://api.openai.com/v1/chat/completions\";\nvoid show() { label.setText(SITE); }\nString post_json(const char* SITE, int n) {\n",
		"src/other.cpp":       "class OpenAI {};\nOpenAI openai(key);\n",
	} {
		inv, _ := scanTree(t, map[string]string{file: text})
		for _, p := range inv.Providers {
			if p.Tier == TierCalled || len(p.Shutdowns) > 0 {
				t.Errorf("%s: %s is %s, end dates %v", file, p.ID, p.Tier, p.Shutdowns)
			}
		}
	}
}

// A server set after the client is made: another vendor, or one that only the settings know. Then OpenAI is no call, and
// the model is still listed.
func TestCFamilyOtherServer(t *testing.T) {
	for url, want := range map[string]string{"settings->url": "", "\"https://api.groq.com/openai/v1/\"": "groq"} {
		inv, _ := scanTree(t, map[string]string{"main/demo.c": "#include \"OpenAI.h\"\nvoid ask(char *key) {\n  ai = OpenAICreate(key);\n  OpenAIChangeBaseURL(ai, " + url + ");\n  chat->setModel(chat, \"gpt-3.5-turbo\");\n}\n"})
		if want != "" && tierOf(inv, want) != TierCalled || tierOf(inv, "openai") == TierCalled {
			t.Errorf("%s: %s %q, openai %q", url, want, tierOf(inv, want), tierOf(inv, "openai"))
		}
		if p := providerOf(inv, "openai"); want == "" && (p == nil || len(p.Models) != 1) {
			t.Errorf("%s: the model is not listed: %+v", url, p)
		}
	}
}

// A template in the address makes the text that is read longer than the line.
func TestTemplatedAddress(t *testing.T) {
	for _, file := range []string{"src/a.c", "src/a.go", "src/a.cs", "src/a.java", "src/a.php"} {
		for _, line := range []string{"snprintf(url, n, \"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s\", m, k);", "f(\"https://{a}.{b}.openai.azure.com/x\", \"https://{c}.{d}.{e}.openai.azure.com/y\", \"https://api.openai.com/v1/chat/completions\")", "\"https://${a}.${b}.x.com\"; u = \"https://${c}.openai.azure.com\""} {
			scanTree(t, map[string]string{file: line + "\n"})
		}
	}
}

// The address is in the header, the request in the file that includes it.
func TestCFamilyHeader(t *testing.T) {
	const send = "void Chat::ask() {\n  client.connect(_domain, 443);\n}\n"
	for src, want := range map[string]string{"#include \"chat.h\"\n" + send: TierCalled, send: TierMentioned} {
		for _, url := range []string{"api.openai.com", "https://api.openai.com/v1/chat/completions"} {
			inv, _ := scanTree(t, map[string]string{"include/chat.h": "class Chat {\n  const char* _domain = \"" + url + "\";\n};\n", "src/chat.cpp": src})
			if got := tierOf(inv, "openai"); got != want {
				t.Errorf("%s: openai %q, want %q for\n%s", url, got, want, src)
			}
		}
	}
}
