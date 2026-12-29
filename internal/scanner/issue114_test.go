package scanner

import "testing"

// Sarvam's documented Python and JavaScript SDKs and speech-to-text endpoint.
func TestSarvamAI(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"python", map[string]string{
			"requirements.txt": "sarvamai\n",
			"app.py":           "from sarvamai import SarvamAI\nclient = SarvamAI(api_subscription_key='YOUR_API_SUBSCRIPTION_KEY')\nclient.text.translate(input='hello', source_language_code='auto', target_language_code='hi-IN')\n",
		}, TierCalled},
		{"python async", map[string]string{
			"app.py": "from sarvamai import AsyncSarvamAI\nclient = AsyncSarvamAI(api_subscription_key='YOUR_API_SUBSCRIPTION_KEY')\n",
		}, TierCalled},
		{"javascript", map[string]string{
			"package.json": `{"dependencies":{"sarvamai":"*"}}`,
			"app.ts":       "import { SarvamAIClient } from 'sarvamai';\nconst client = new SarvamAIClient({apiSubscriptionKey: 'YOUR_API_SUBSCRIPTION_KEY'});\n",
		}, TierCalled},
		{"http", map[string]string{
			"app.js": "fetch('https://api.sarvam.ai/speech-to-text', {method: 'POST', body: form});\n",
		}, TierCalled},
		{"lookalike host", map[string]string{
			"app.js": "fetch('https://api.sarvam.ai.example.com/speech-to-text', {method: 'POST', body: form});\n",
		}, ""},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			inv, _ := scanTree(t, tt.files)
			wantTiers(t, inv, map[string]string{"sarvam": tt.want})
		})
	}
}
