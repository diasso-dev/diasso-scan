package scanner

import (
	"slices"
	"strings"
	"testing"
)

const (
	springOld = "package app;\n\nimport org.springframework.ai.openai.OpenAiAudioSpeechModel;\nimport org.springframework.ai.openai.OpenAiAudioSpeechOptions;\nimport org.springframework.ai.openai.audio.speech.SpeechPrompt;\n\n"
	springNew = "package app;\n\nimport org.springframework.ai.audio.tts.TextToSpeechModel;\nimport org.springframework.ai.audio.tts.TextToSpeechPrompt;\nimport org.springframework.ai.openai.OpenAiAudioSpeechOptions;\n\n"
	springEar = "package app;\n\nimport org.springframework.ai.audio.transcription.AudioTranscriptionPrompt;\nimport org.springframework.ai.openai.OpenAiAudioTranscriptionModel;\nimport org.springframework.ai.openai.OpenAiAudioTranscriptionOptions;\n\n"
	springPom = "<project><properties><spring-ai.version>1.0.3</spring-ai.version></properties></project>\n"
)

func springSay(typ, body string) string {
	return "class Say {\n  private final " + typ + " voice;\n  Say(" + typ + " voice) { this.voice = voice; }\n  Object say(String text) {\n    " + body + "\n  }\n}\n"
}

// The shapes are from eugenp/tutorials, eazybytes/spring-ai, danvega/spring-ai-workshop, ThomasVitale/llm-apps-java-spring-ai,
// bytechefhq/bytechef and mateaix/matecloud, read 2027-01-01.
func TestSpringVoiceDefaults(t *testing.T) {
	setDay(t, "2027-01-01")
	const java = "src/main/java/app/Say.java"
	oldCall := springOld + springSay("OpenAiAudioSpeechModel", "return voice.call(new SpeechPrompt(text));")
	newCall := springNew + springSay("TextToSpeechModel", "return voice.call(new TextToSpeechPrompt(text));")
	bare := "import org.springframework.ai.openai.OpenAiAudioSpeechModel;\n" + springSay("OpenAiAudioSpeechModel", `return voice.call("hi");`)
	ear := springEar + springSay("OpenAiAudioTranscriptionModel", "return voice.call(new AudioTranscriptionPrompt(file));")
	with := func(src, name, body string) map[string]string { return map[string]string{java: src, name: body} }
	one := func(src string) map[string]string { return map[string]string{java: src} }
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"old classes", one(oldCall), []string{"tts-1"}},
		{"new classes", one(newCall), []string{"gpt-4o-mini-tts"}},
		{"listening", one(ear), []string{"whisper-1"}},
		{"no class tells, the pom does", with(bare, "pom.xml", springPom), []string{"tts-1"}},
		{"no class tells, the version catalog does", with(bare, "gradle/libs.versions.toml", "[versions]\nspring-ai = \"1.1.2\"\n"), []string{"gpt-4o-mini-tts"}},
		{"no class tells, build.gradle does", with(bare, "build.gradle", "ext { set('springAiVersion', \"1.0.1\") }\n"), []string{"tts-1"}},
		{"no class tells, the BOM does", with(bare, "pom.xml", "<dependency>\n<artifactId>spring-ai-bom</artifactId>\n<version>2.0.0</version>\n</dependency>\n"), []string{"gpt-4o-mini-tts"}},
		{"1.1.0-M4 has the old classes and the new default", with(oldCall, "pom.xml", strings.Replace(springPom, "1.0.3", "1.1.0-M4", 1)), []string{"gpt-4o-mini-tts"}},
		{"options without a model", one(springOld + springSay("OpenAiAudioSpeechModel", "return voice.call(new SpeechPrompt(text, OpenAiAudioSpeechOptions.builder()\n      .speed(1.0)\n      .build()));")), []string{"tts-1"}},
		{"only the chat has a model", one(springOld + springSay("OpenAiAudioSpeechModel", "chat.call(OpenAiChatOptions.builder().temperature(0.2).model(name).build());\n    return voice.call(new SpeechPrompt(text));")), []string{"tts-1"}},
		{"streamed", one(springOld + springSay("OpenAiAudioSpeechModel", "return voice\n      .stream(new SpeechPrompt(text));")), []string{"tts-1"}},
		{"other settings in the properties", with(oldCall, "src/main/resources/application.properties", "spring.ai.openai.audio.speech.options.voice=alloy\nspring.ai.openai.chat.options.model=gpt-6\n"), []string{"tts-1"}},
		{"OpenAI's own address in the properties", with(oldCall, "src/main/resources/application.properties", "spring.ai.openai.base-url=https://api.openai.com\n"), []string{"tts-1"}},
		{"an address for the chat only", with(oldCall, "src/main/resources/application.properties", "spring.ai.openai.chat.base-url=http://localhost:12434/engines/v1\n"), []string{"tts-1"}},
		{"another vendor for the chat only", with(ear, "src/main/resources/application.properties", "spring.ai.openai.chat.base-url=https://api.groq.com/openai\n"), []string{"whisper-1"}},
		{"Kotlin", map[string]string{"src/main/kotlin/Say.kt": "import org.springframework.ai.audio.tts.TextToSpeechPrompt\nimport org.springframework.ai.openai.OpenAiAudioSpeechModel\n\nclass Say(private val voice: OpenAiAudioSpeechModel) {\n  fun say(t: String) = voice.call(TextToSpeechPrompt(t))\n}\n"}, []string{"gpt-4o-mini-tts"}},
		{"the model as a constant", one(springOld + springSay("OpenAiAudioSpeechModel", "return voice.call(new SpeechPrompt(text, OpenAiAudioSpeechOptions.builder().model(OpenAiAudioApi.TtsModel.TTS_1_HD.value).build()));")), []string{"tts-1-hd"}},

		{"no class and no version", one(bare), nil},
		{"never called", one(springOld + "class Say { OpenAiAudioSpeechModel voice; }\n"), nil},
		{"the model in the call, from a setting", one(springOld + springSay("OpenAiAudioSpeechModel", "return voice.call(new SpeechPrompt(text, OpenAiAudioSpeechOptions.builder().model(name).build()));")), nil},
		{"a setter", one(springOld + springSay("OpenAiAudioSpeechModel", "var o = new OpenAiAudioSpeechOptions();\n    o.setModel(name);\n    return voice.call(new SpeechPrompt(text, o));")), nil},
		{"the model in another file", with(oldCall, "src/main/java/app/Config.java", springOld+"class Config { Object o() { return OpenAiAudioSpeechOptions.builder().model(name).build(); } }\n"), nil},
		{"the model in the properties", with(oldCall, "src/main/resources/application.properties", "spring.ai.openai.audio.speech.options.model=${TTS}\n"), nil},
		{"the model in the yml", with(newCall, "src/main/resources/application.yml", "spring:\n  ai:\n    openai:\n      audio:\n        speech:\n          model: ${TTS}\n"), nil},
		{"the model in compose", with(oldCall, "docker-compose.yml", "services:\n  app:\n    environment:\n      SPRING_AI_OPENAI_AUDIO_SPEECH_OPTIONS_MODEL: ${TTS}\n"), nil},
		{"an address from the environment", with(oldCall, "src/main/resources/application.properties", "spring.ai.openai.base-url=${LLM_URL}\n"), nil},
		{"another vendor's address", with(ear, "src/main/resources/application.properties", "spring.ai.openai.base-url=https://api.groq.com/openai\n"), nil},
		{"an address for speech only", with(oldCall, "src/main/resources/application.yml", "spring:\n  ai:\n    openai:\n      audio:\n        speech:\n          base-url: http://localhost:8880\n"), nil},
		{"your own server", with(oldCall, "src/main/resources/application.properties", "spring.ai.openai.base-url=http://localhost:8880\n"), nil},
		{"built with an address", with(oldCall, "src/main/java/app/Config.java", springOld+"class Config { Object o() { return new OpenAiAudioSpeechModel(OpenAiAudioApi.builder().baseUrl(url).apiKey(key).build()); } }\n"), nil},
		{"a class of the same name from elsewhere", one("import app.voice.OpenAiAudioSpeechModel;\n" + springSay("OpenAiAudioSpeechModel", "return voice.call(text);")), nil},
		{"in a comment", one(springOld + "// OpenAiAudioSpeechModel voice; voice.call(text);\nclass Say {}\n"), nil},
	} {
		inv, _ := scanTree(t, c.files)
		got := slices.DeleteFunc(slices.Clone(modelsOf(inv, "openai")), func(m string) bool { return !strings.Contains(m, "tts") && m != "whisper-1" })
		if !slices.Equal(got, c.want) && len(got)+len(c.want) > 0 {
			t.Errorf("%s: models %v, want %v", c.name, got, c.want)
		}
		if len(c.want) > 0 && tierOf(inv, "openai") != TierCalled {
			t.Errorf("%s: OpenAI is %q, want called", c.name, tierOf(inv, "openai"))
		}
	}
}

func TestSpringVoiceVendorAndNote(t *testing.T) {
	setDay(t, "2027-01-01")
	const java = "src/main/java/app/Say.java"
	src := springOld + springSay("OpenAiAudioSpeechModel", "return voice.call(new SpeechPrompt(text));")
	inv, _ := scanTree(t, map[string]string{java: src})
	p := providerOf(inv, "openai")
	if p == nil {
		t.Fatal("no OpenAI")
	}
	if want := "Spring AI's OpenAiAudioSpeechModel is called without a model at " + java + ":11. It uses its default there, tts-1 in every release from 1.0.0-M5 to 1.1.0-M3, unless your settings outside this repo name one."; !strings.Contains(p.Note, want) {
		t.Errorf("note %q\nlacks %q", p.Note, want)
	}
	if len(p.Shutdowns) != 1 || p.Shutdowns[0].Date != "2027-01-06" {
		t.Errorf("end dates %v", p.Shutdowns)
	}
	// The vendor counts without a known model, and not when the address is somebody else's.
	bare := "import org.springframework.ai.openai.OpenAiAudioSpeechModel;\n" + springSay("OpenAiAudioSpeechModel", `return voice.call("hi");`)
	inv, _ = scanTree(t, map[string]string{java: bare})
	if tierOf(inv, "openai") != TierCalled {
		t.Errorf("openai is %q, want called", tierOf(inv, "openai"))
	}
	inv, _ = scanTree(t, map[string]string{java: bare, "src/main/resources/application.properties": "spring.ai.openai.base-url=${LLM_URL}\n"})
	if tierOf(inv, "openai") == TierCalled {
		t.Error("openai is called, its address comes from the environment")
	}
	inv, _ = scanTree(t, map[string]string{java: bare, "src/main/resources/application.properties": "spring.ai.openai.base-url=https://api.groq.com/openai\n"})
	if tierOf(inv, "openai") == TierCalled || tierOf(inv, "groq") != TierCalled {
		t.Errorf("Groq's address: groq %q, openai %q", tierOf(inv, "groq"), tierOf(inv, "openai"))
	}
}

// The call says speech. What the report knew before, from a model name, stays next to it, also when a default of ours
// would answer first (eazybytes/spring-ai draws, speaks and listens).
func TestSpringVoicePurpose(t *testing.T) {
	files := map[string]string{"src/main/java/app/Say.java": springOld + springSay("OpenAiAudioSpeechModel", "return voice.call(new SpeechPrompt(text));"),
		"src/main/java/app/Draw.java": "import org.springframework.ai.openai.OpenAiImageOptions;\nclass Draw { Object o = OpenAiImageOptions.builder().model(\"gpt-image-1\").build(); }\n"}
	want := []string{"image generation", "text-to-speech"}
	for range 2 {
		inv, _ := scanTree(t, files)
		if p := providerOf(inv, "openai"); p == nil || !slices.Equal(p.Purposes, want) {
			t.Errorf("purposes %v, want %v", p, want)
		}
		files["src/main/java/app/Audio.java"] = springEar + springSay("OpenAiAudioTranscriptionModel", "return voice.call(new AudioTranscriptionPrompt(file));")
		want = []string{"image generation", "speech-to-text", "text-to-speech"}
	}
}
