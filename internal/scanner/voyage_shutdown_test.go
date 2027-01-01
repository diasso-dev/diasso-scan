package scanner

import (
	"strings"
	"testing"
)

// Round 151: Voyage AI's own list with last days, for the embedding models and the rerankers.
func TestVoyageShutdowns(t *testing.T) {
	const (
		rerank = "Voyage AI stops serving rerank-2.5 on the Voyage API on 2027-09-01. Voyage AI names rerank-3 as the replacement."
		large  = "Voyage AI stops serving voyage-3-large on the Voyage API on 2027-12-01. Voyage AI names voyage-4-large as the replacement."
	)
	sdk := "import voyageai\nvo = voyageai.Client()\n"
	embed := func(model string) string {
		return "r = vo.embed(t, model=\"" + model + "\", input_type=\"document\")\n"
	}
	openai := func(url, model string) string {
		return "from openai import OpenAI\nclient = OpenAI(base_url=\"" + url + "\", api_key=k)\nr = client.embeddings.create(model=\"" + model + "\", input=t)\n"
	}
	for _, c := range []struct{ name, day, file, src, want string }{ // want "": no shutdown reported
		{"sdk", "2027-01-01", "app/x.py", sdk + embed("voyage-3-large"), large + " Source: https://docs.voyageai.com/docs/choose-a-model (read 2026-12-31)."},
		{"code 3 goes later", "2027-01-01", "app/x.py", sdk + embed("voyage-code-3"), "Voyage AI stops serving voyage-code-3 on the Voyage API on 2028-02-13. Voyage AI names voyage-code-4 as the replacement."},
		{"context", "2027-01-01", "app/x.py", sdk + "r = vo.contextualized_embed(inputs=t, model=\"voyage-context-3\", input_type=\"document\")\n", "voyage-context-3 on the Voyage API on 2027-12-30. Voyage AI names voyage-context-4"},
		{"multimodal", "2027-01-01", "app/x.py", sdk + "r = vo.multimodal_embed(inputs=t, model=\"voyage-multimodal-3\")\n", "voyage-multimodal-3 on the Voyage API on 2027-12-01. Voyage AI names voyage-multimodal-3.5"},
		{"rerank", "2027-01-01", "app/x.py", sdk + "r = vo.rerank(q, d, model=\"rerank-2.5\", top_k=3)\n", rerank},
		{"rerank, the replacement goes the same day", "2027-01-01", "app/x.py", sdk + "r = vo.rerank(q, d, model=\"rerank-2-lite\")\n", "Voyage AI stops serving rerank-2-lite on the Voyage API on 2027-09-01. Source:"},
		{"langchain", "2027-01-01", "app/x.py", "from langchain_voyageai import VoyageAIEmbeddings\ne = VoyageAIEmbeddings(model=\"voyage-3-large\")\ne.embed_query(q)\n", large},
		{"rest", "2027-01-01", "app/x.ts", "const r = await fetch(\"https://api.voyageai.com/v1/rerank\", { method: \"POST\", headers, body: JSON.stringify({ model: \"rerank-2.5\", query, documents }) });\n", rerank},
		{"litellm", "2027-01-01", "app/x.py", "import litellm\nr = litellm.embedding(model=\"voyage/voyage-3-large\", input=t)\n", "Voyage AI stops serving voyage/voyage-3-large on the Voyage API on 2027-12-01."},
		{"date passed, page not read again", "2027-12-02", "app/x.py", sdk + embed("voyage-3-large"), "Voyage AI said it would stop serving voyage-3-large on the Voyage API on 2027-12-01, and that date has passed."},

		{"current model", "2027-01-01", "app/x.py", sdk + embed("voyage-4-large"), ""},
		{"current reranker", "2027-01-01", "app/x.py", sdk + "r = vo.rerank(q, d, model=\"rerank-3\")\n", ""},
		{"older, no date on the list", "2027-01-01", "app/x.py", sdk + embed("voyage-3"), ""},
		{"near miss", "2027-01-01", "app/x.py", sdk + embed("voyage-3-large-v2"), ""},
		{"openrouter", "2027-01-01", "app/x.py", openai("https://openrouter.ai/api/v1", "voyageai/voyage-3-large"), ""},
		{"own server", "2027-01-01", "app/x.py", openai("http://localhost:8080/v1", "rerank-2.5"), ""},
		{"only a name", "2027-01-01", "app/x.py", "NAMES = [\"rerank-2\", \"rerank-2.5\", \"voyage-3-large\"]\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			setDay(t, c.day)
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			var got []string
			for _, p := range inv.Providers {
				for _, s := range p.Shutdowns {
					got = append(got, s.Text)
				}
			}
			if all := strings.Join(got, "\n"); c.want == "" && all != "" || !strings.Contains(all, c.want) {
				t.Errorf("got %q, want %q: %+v", all, c.want, inv.Providers)
			}
		})
	}
}

// "rerank-2" on its own is no vendor: it needs a Voyage client in the same file.
func TestVoyageRerankNameAlone(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{"app/x.py": "MODEL = \"rerank-2\"\nNAMES = [\"rerank-2.5\", \"rerank-2.5-lite\"]\n"})
	for _, p := range inv.Providers {
		if p.ID == "voyage" {
			t.Errorf("got %+v", p)
		}
	}
}
