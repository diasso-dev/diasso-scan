package scanner

import "testing"

// The Google Gen AI SDK is imported as "from google import genai", one level
// down from the namespace the line names. The namespace alone matched no
// vendor, so a file that built a client and sent a request was reported as
// mentioning a model id only.
func TestPythonNamespaceImport(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"app/genai_new.py": "from google import genai\n\nclient = genai.Client(api_key=\"fake-key\")\n" +
			"resp = client.models.generate_content(model=\"gemini-2.0-flash\", contents=\"hi\")\n",
		"app/genai_alias.py": "from google import genai as g\n\nc = g.Client(api_key=\"fake-key\")\n" +
			"r = c.models.generate_content(model=\"gemini-2.0-flash\", contents=\"hi\")\n",
	})
	wantTiers(t, inv, map[string]string{"google-gemini": TierCalled})
	if p := providerOf(inv, "google-gemini"); p == nil || !p.Subprocessor {
		t.Fatalf("google-gemini = %+v, want a subprocessor", p)
	}

	// The same shape one namespace down: "from google.cloud import aiplatform"
	// is the Vertex SDK, not the Gemini API.
	inv, _ = scanTree(t, map[string]string{
		"app/vertex.py": "from google.cloud import aiplatform\n\naiplatform.init(project=\"p\", location=\"us-central1\")\n" +
			"model = aiplatform.Model(\"projects/p/locations/us-central1/models/1\")\n",
	})
	wantTiers(t, inv, map[string]string{"google-vertex": TierCalled, "google-gemini": ""})

	// A namespace with no vendor module under it stays a mention at most: the
	// pair is looked up, not the namespace.
	inv, _ = scanTree(t, map[string]string{
		"app/storage.py": "from google.cloud import storage\nfrom google import protobuf\n\nb = storage.Client()\n",
	})
	for _, p := range inv.Providers {
		if p.ID == "google-gemini" || p.ID == "google-vertex" {
			t.Errorf("%s from a non-AI google import: %+v", p.ID, p)
		}
	}
}
