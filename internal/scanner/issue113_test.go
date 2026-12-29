package scanner

import "testing"

// Issue #113: Google Cloud Speech-to-Text via its Python SDK (Google's
// quickstart sample) must produce a called-in-code row.
func TestIssue113GoogleSpeech(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"requirements.txt": "google-cloud-speech\n",
		"transcribe.py": "from google.cloud import speech\n\n" +
			"client = speech.SpeechClient()\n" +
			"audio = speech.RecognitionAudio(uri='gs://cloud-samples-data/speech/brooklyn_bridge.raw')\n" +
			"response = client.recognize(config=config, audio=audio)\n",
	})
	wantTiers(t, inv, map[string]string{"google-speech": TierCalled})
}
