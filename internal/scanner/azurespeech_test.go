package scanner

import "testing"

func TestAzureSpeech(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"python", map[string]string{
			"requirements.txt": "azure-cognitiveservices-speech\n",
			"speak.py": `import os

import azure.cognitiveservices.speech as speechsdk

speech_config = speechsdk.SpeechConfig(
    subscription=os.environ["SPEECH_KEY"], endpoint=os.environ["SPEECH_ENDPOINT"]
)
speech_config.speech_synthesis_voice_name = "en-us-Ava:DragonHDLatestNeural"

speech_synthesizer = speechsdk.SpeechSynthesizer(speech_config=speech_config)
result = speech_synthesizer.speak_text_async("Hello from the front desk").get()
print(result.reason)
`,
		}, TierCalled},
		{"node", map[string]string{
			"package.json": `{"dependencies":{"microsoft-cognitiveservices-speech-sdk":"^1.53.0"}}`,
			"speak.js": `import * as sdk from "microsoft-cognitiveservices-speech-sdk";
const speechConfig = sdk.SpeechConfig.fromSubscription(process.env.SPEECH_KEY, process.env.SPEECH_REGION);
const synthesizer = new sdk.SpeechSynthesizer(speechConfig);
synthesizer.speakTextAsync("hi", (r) => { synthesizer.close(); });
`,
		}, TierCalled},
		{"other Azure service", map[string]string{
			"requirements.txt": "azure-cognitiveservices-vision-face\n",
			"a.py": `from azure.cognitiveservices.vision.face import FaceClient
c = FaceClient(ep, cred)
`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"azure-speech": tc.want})
		})
	}
}
