package scanner

import (
	"strings"
	"testing"
)

// Mixedbread's own lifecycle page: seven models went on January 1, 2027. Most of the weights are open, so a name without a call to
// its API says nothing.
func TestMixedbreadShutdowns(t *testing.T) {
	const (
		day    = "2027-01-02"
		rerank = "on the Mixedbread API on 2027-01-01, and that date has passed. Mixedbread names mxbai-rerank-large-v2 as the replacement."
		embed  = "on the Mixedbread API on 2027-01-01, and that date has passed. Mixedbread names mxbai-embed-large-v1 as the replacement. The embeddings of the two models don't fit together, so embed your documents again."
		list   = "Mixedbread answers calls to mixedbread-ai/mxbai-rerank-v2-listwise-large-exp-preview on the Mixedbread API with mxbai-rerank-v3.1-listwise."
		v3     = "From 2026-09-28, Mixedbread answers calls to mixedbread-ai/mxbai-rerank-v3-listwise on the Mixedbread API with mxbai-rerank-v3.1-listwise. Its page says to use mxbai-rerank-v4 instead."
	)
	py := func(call string) string {
		return "from mixedbread import Mixedbread\n\nmxbai = Mixedbread(api_key=k)\n" + call + "\n"
	}
	for _, c := range []struct{ name, file, src, want string }{ // want "": called, no shutdown reported
		{"rerank", "app/x.py", py(`r = mxbai.rerank(model="mixedbread-ai/mxbai-rerank-large-v1", query=q, input=docs, top_k=3)`), "Mixedbread said it would stop serving mixedbread-ai/mxbai-rerank-large-v1 " + rerank},
		{"without the prefix", "app/x.py", py(`r = mxbai.rerank(model="mxbai-rerank-base-v2", query=q, input=docs)`), "Mixedbread said it would stop serving mxbai-rerank-base-v2 " + rerank},
		{"embed", "app/x.py", py(`r = mxbai.embed(model="mixedbread-ai/mxbai-embed-2d-large-v1", input=docs)`), embed},
		{"german", "app/x.py", py(`r = mxbai.embed(model="mixedbread-ai/deepset-mxbai-embed-de-large-v1", input=docs)`), embed},
		{"still answered", "app/x.py", py(`r = mxbai.rerank(model="mixedbread-ai/mxbai-rerank-v2-listwise-large-exp-preview", query=q, input=docs)`), list},
		{"answered by one, another suggested", "app/x.py", py(`r = mxbai.rerank(model="mixedbread-ai/mxbai-rerank-v3-listwise", query=q, input=docs)`), v3},
		{"old node client", "src/x.ts", "import { MixedbreadAIClient } from \"@mixedbread-ai/sdk\";\nconst client = new MixedbreadAIClient({ apiKey });\nexport const r = (q: string, d: string[]) => client.reranking({\n\tmodel: \"mixedbread-ai/mxbai-rerank-large-v1\",\n\tquery: q,\n\tinput: d,\n});\n", rerank},
		{"old python client", "app/x.py", "from mixedbread_ai.client import AsyncMixedbreadAI\n\nc = AsyncMixedbreadAI(api_key=k)\n\nasync def f(q, d, model: str = \"mixedbread-ai/mxbai-rerank-large-v1\"):\n    return await c.reranking(query=q, input=d, model=model)\n", rerank},
		{"llama-index", "app/x.py", "from llama_index.postprocessor.mixedbreadai_rerank import MixedbreadAIRerank\n\nr = MixedbreadAIRerank(api_key=k, top_n=2, model=\"mixedbread-ai/mxbai-rerank-base-v1\")\n", rerank},
		{"address", "app/x.py", "import requests\nr = requests.post(\"https://api.mixedbread.ai/v1/reranking\", headers=h, json={\"model\": \"mixedbread-ai/mxbai-rerank-xsmall-v1\", \"query\": q, \"input\": d})\n", rerank},

		{"current reranker", "app/x.py", py(`r = mxbai.rerank(model="mixedbread-ai/mxbai-rerank-large-v2", query=q, input=docs)`), ""},
		{"legacy, no day", "app/x.py", py(`r = mxbai.embed(model="mixedbread-ai/mxbai-embed-large-v1", input=docs)`), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			setDay(t, day)
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			var got []string
			for _, p := range inv.Providers {
				if p.ID != "mixedbread" {
					t.Errorf("names %s too", p.ID)
				}
				for _, s := range p.Shutdowns {
					got = append(got, s.Text)
				}
			}
			all := strings.Join(got, "\n")
			if tierOf(inv, "mixedbread") != TierCalled || c.want == "" && all != "" || !strings.Contains(all, c.want) {
				t.Errorf("got %q, want %q: %+v", all, c.want, inv.Providers)
			}
		})
	}
}

// The same names on your own machine, or at another host, aren't Mixedbread's API.
func TestMixedbreadWeights(t *testing.T) {
	setDay(t, "2027-01-02")
	for name, src := range map[string]string{
		"cross encoder": "from sentence_transformers import CrossEncoder\nm = CrossEncoder(\"mixedbread-ai/mxbai-rerank-large-v1\")\nm.rank(q, docs)\n",
		"own package":   "from mxbai_rerank import MxbaiRerankV2\nm = MxbaiRerankV2(\"mixedbread-ai/mxbai-rerank-base-v2\")\nm.rank(q, docs)\n",
		"only a name":   "NAMES = [\"mixedbread-ai/mxbai-rerank-base-v2\", \"mxbai-embed-2d-large-v1\"]\n",
		"ollama":        "import ollama\nollama.embeddings(model=\"mxbai-embed-large\", prompt=p)\n",
	} {
		inv, _ := scanTree(t, map[string]string{"app/x.py": src})
		for _, p := range inv.Providers {
			if p.ID == "mixedbread" || len(p.Shutdowns) > 0 {
				t.Errorf("%s: %+v", name, p)
			}
		}
	}
}
