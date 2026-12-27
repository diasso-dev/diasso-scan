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

// Building a configuration object sends nothing, so a file that only sets
// request options is not a subprocessor. The SDK's own namespaces for those
// objects are types, config and errors.
func TestVendorConfigObjectIsNotACall(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"app/new_sdk.py":        "from google import genai\n\ncfg = genai.types.GenerateContentConfig(temperature=0.2)\n",
		"app/old_sdk.py":        "import google.generativeai as genai\n\ncfg = genai.types.GenerationConfig(temperature=0.2)\n",
		"app/imported_types.py": "from google.genai import types\n\ncfg = types.GenerateContentConfig(temperature=0.2)\n",
	})
	wantTiers(t, inv, map[string]string{"google-gemini": TierMentioned})
	if p := providerOf(inv, "google-gemini"); p != nil && p.Subprocessor {
		t.Fatalf("google-gemini = %+v, want not a subprocessor", p)
	}

	// A client and a request still count.
	inv, _ = scanTree(t, map[string]string{
		"app/call.py": "from google import genai\n\nc = genai.Client(api_key=\"fake-key\")\n" +
			"r = c.models.generate_content(model=\"gemini-2.0-flash\", contents=\"hi\")\n",
	})
	wantTiers(t, inv, map[string]string{"google-gemini": TierCalled})
}

// Building a data class from another vendor's SDK sends nothing either: a
// filter or a schema property is not a request. The namespaces that hold them
// are models, classes and schema, reached through the bound name, the first
// step of the chain, or a module imported from one of them.
func TestDataClassIsNotACall(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"app/models_name.py":    "from qdrant_client import models\n\nf = models.FieldCondition(key=\"city\", match=models.MatchValue(value=\"London\"))\n",
		"app/aliased_module.py": "import qdrant_client.models as qm\n\nf = qm.FieldCondition(key=\"city\")\n",
		"app/imported_class.py": "from qdrant_client.models import FieldCondition\n\nf = FieldCondition(key=\"city\")\n",
		"app/classes_chain.py":  "import weaviate.classes.config as wvc\n\np = wvc.Property(name=\"title\", data_type=wvc.DataType.TEXT)\n",
		"app/classes_import.py": "from weaviate.classes.config import Property, DataType\n\np = Property(name=\"title\", data_type=DataType.TEXT)\n",
	})
	wantTiers(t, inv, map[string]string{"qdrant": TierMentioned, "weaviate": TierMentioned})
	for _, id := range []string{"qdrant", "weaviate"} {
		if p := providerOf(inv, id); p != nil && p.Subprocessor {
			t.Fatalf("%s = %+v, want not a subprocessor", id, p)
		}
	}

	// A client and a request still count, even in a file that also builds a
	// data class.
	inv, _ = scanTree(t, map[string]string{
		"app/qdrant_call.py": "from qdrant_client import QdrantClient, models\n\n" +
			"c = QdrantClient(url=\"http://localhost:6333\")\n" +
			"f = models.FieldCondition(key=\"city\")\n" +
			"r = c.query_points(collection_name=\"docs\", query=[0.1])\n",
		"app/weaviate_call.py": "import weaviate\n\nc = weaviate.Client(\"http://localhost:8080\")\n" +
			"col = c.collections.get(\"Doc\")\nr = col.query.near_text(query=\"hello\", limit=3)\n",
	})
	wantTiers(t, inv, map[string]string{"qdrant": TierCalled, "weaviate": TierCalled})
}

// The blind-review regressions: a data class imported from below a types
// namespace is still a data class, and a request under a data-class name is
// still a request.
func TestDataNamespaceBoundaries(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"app/anthropic_types_beta.py": "from anthropic.types.beta import BetaMessage\n\nm = BetaMessage(id=\"x\", content=[])\n",
		"app/openai_types_chat.py":    "from openai.types.chat import ChatCompletion\n\nc = ChatCompletion(id=\"x\")\n",
		"app/openai_types_deep.py":    "from openai.types.chat.chat_completion import ChatCompletion\n\nc = ChatCompletion(id=\"x\")\n",
		"app/google_types_common.py":  "from google.genai.types.common import HttpOptions\n\no = HttpOptions()\n",
	})
	wantTiers(t, inv, map[string]string{"anthropic": TierMentioned, "openai": TierMentioned, "google-gemini": TierMentioned})

	// A request under a data-class name is a call, not configuration.
	inv, _ = scanTree(t, map[string]string{
		"app/replicate_list.py":  "import replicate\n\nr = replicate.models.list()\n",
		"app/weaviate_schema.py": "import weaviate\n\nc = weaviate.schema.get()\n",
	})
	wantTiers(t, inv, map[string]string{"replicate": TierCalled, "weaviate": TierCalled})
}

// The two sets share three names today. A name added to one and not the other
// is silent drift: the call detector would drop it while an import of it still
// bound a client, or the reverse.
func TestDataSegmentsCoverConfigSegments(t *testing.T) {
	for seg := range configSegments {
		if !dataSegments[seg] {
			t.Errorf("dataSegments is missing %q, which configSegments has", seg)
		}
	}
}

// A vendor module that holds both data classes and request functions: the
// constructor is configuration, the request is a call. The class can sit one
// namespace deeper than the bound name, which is how Weaviate's classes
// namespace is laid out.
func TestDataModuleRequestFunctionsStillCount(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"app/replicate_from_models.py": "from replicate import models\n\nr = models.list()\n",
		"app/weaviate_from_schema.py":  "from weaviate import schema\n\ns = schema.get()\n",
		"app/qdrant_client_models.py":  "from qdrant_client import QdrantClient\n\nc = QdrantClient(url=\"http://localhost:6333\")\nr = c.models.list()\n",
	})
	wantTiers(t, inv, map[string]string{"replicate": TierCalled, "weaviate": TierCalled, "qdrant": TierCalled})
}

// The same namespaces, with the class one or two levels below the bound name.
func TestNestedDataClassesAreNotCalls(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"app/weaviate_config.py":  "from weaviate import classes\n\np = classes.config.Property(name=\"title\")\n",
		"app/weaviate_batch.py":   "from weaviate import classes\n\nb = classes.batch.BatchObject(properties={})\n",
		"app/weaviate_tenants.py": "from weaviate import classes\n\nt = classes.tenants.Tenant(name=\"x\")\n",
		"app/weaviate_schema.py":  "from weaviate import schema\n\nc = schema.config.Config()\n",
		"app/qdrant_filters.py":   "from qdrant_client import models\n\nf = models.filters.FieldCondition(key=\"x\")\n",
	})
	wantTiers(t, inv, map[string]string{"weaviate": TierMentioned, "qdrant": TierMentioned})
	for _, id := range []string{"weaviate", "qdrant"} {
		if p := providerOf(inv, id); p != nil && p.Subprocessor {
			t.Fatalf("%s = %+v, want not a subprocessor", id, p)
		}
	}
}
