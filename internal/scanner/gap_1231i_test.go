package scanner

import "testing"

// Round 133: Go code gets an address back with an error next to it
// (u, err := url.Parse(base)) and sends u.String(). None of these steps was
// followed, so flexprice's Gemini call was only "mentioned", and in its file
// gemini_pricing.go it was not there at all.
func TestGoParsedAddress(t *testing.T) {
	const (
		gem  = `"https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent"`
		dg   = `"https://api.deepgram.com/v1/listen"`
		head = "package x\n\nimport (\n\t\"fmt\"\n\t\"net/http\"\n\t\"net/url\"\n)\n\n"
		// flexprice internal/ee/service/gemini_pricing.go, shortened
		build = "func genURL(model, key string) (string, error) {\n\tbase := fmt.Sprintf(" + gem + ", url.PathEscape(model))\n\tu, err := url.Parse(base)\n\tif err != nil {\n\t\treturn \"\", err\n\t}\n\tq := u.Query()\n\tq.Set(\"key\", key)\n\tu.RawQuery = q.Encode()\n\treturn u.String(), nil\n}\n"
		send  = "func (s *svc) Ask(ctx context.Context) error {\n\tapiURL, err := genURL(s.model, s.key)\n\tif err != nil {\n\t\treturn err\n\t}\n\tresp, err := s.client.Send(ctx, &httpclient.Request{\n\t\tMethod: http.MethodPost,\n\t\tURL:    apiURL,\n\t\tBody:   body,\n\t})\n\treturn err\n}\n\n"
	)
	gemini := map[string]string{"google-gemini": TierCalled}
	deepgram := map[string]string{"deepgram": TierCalled}
	for _, c := range []struct {
		name, file, src string
		want            map[string]string
	}{
		{"flexprice", "service/gemini_client.go", head + send + build, gemini},
		{"flexprice, in a file named for prices", "service/gemini_pricing.go", head + send + build, gemini},
		{"parsed in place", "a/stt.go", head + "func f() {\n\tu, err := url.Parse(" + dg + ")\n\tif err != nil {\n\t\treturn\n\t}\n\treq, err := http.NewRequest(\"POST\", u.String(), body)\n}\n", deepgram},
		{"parsed, error dropped", "a/stt.go", head + "func f() {\n\tu, _ := url.Parse(" + dg + ")\n\treq, err := http.NewRequest(\"POST\", u.String(), body)\n}\n", deepgram},
		{"parsed from a constant", "a/stt.go", head + "const listenAddr = " + dg + "\n\nfunc f() {\n\tu, err := url.Parse(listenAddr)\n\treq, err := http.NewRequest(\"POST\", u.String(), body)\n}\n", deepgram},
		{"function that returns it with nil", "a/stt.go", head + "func listen() (string, error) {\n\treturn " + dg + ", nil\n}\n\nfunc f() {\n\ttarget, err := listen()\n\treq, err := http.NewRequest(\"POST\", target, body)\n}\n", deepgram},
		// opencode-ai/opencode internal/llm/provider/provider.go
		{"address option with a name in it", "llm/provider.go", head + "func f() {\n\topts = append(opts,\n\t\tWithOpenAIBaseURL(\"https://api.groq.com/openai/v1\"),\n\t)\n}\n", map[string]string{"groq": TierCalled}},
		// songquanpeng/one-api relay/adaptor/replicate and vertexai: called through an interface
		{"method that gives the request its address", "relay/adaptor.go", head + "func (a *Adaptor) GetRequestURL(m *Meta) (string, error) {\n\tif m == nil {\n\t\treturn \"\", errNo\n\t}\n\treturn fmt.Sprintf(\"https://api.replicate.com/v1/models/%s/predictions\", m.Name), nil\n}\n", map[string]string{"replicate": TierCalled}},
		{"the same over more lines", "relay/adaptor.go", head + "func (a *Adaptor) GetRequestURL(m *Meta) (string, error) {\n\treturn fmt.Sprintf(\n\t\t\"https://%s-aiplatform.googleapis.com/v1/projects/%s/locations/%s/publishers/google/models/%s:%s\",\n\t\tm.Region,\n\t\tm.Project,\n\t), nil\n}\n", map[string]string{"google-vertex": TierCalled}},
		// weaviate modules/text2vec-huggingface/clients/huggingface.go
		{"constant put in front of a path", "clients/hf.go", head + "const (\n\tDefaultOrigin = \"https://router.huggingface.co/hf-inference/models\"\n\tDefaultPath   = \"pipeline\"\n)\n\nfunc (v *vec) getURL(c Config) string {\n\treturn fmt.Sprintf(\"%s/%s/%s\", DefaultOrigin, c.Model, DefaultPath)\n}\n\nfunc (v *vec) do() {\n\treturn v.vectorize(ctx, v.getURL(c), in)\n}\n\nfunc (v *vec) vectorize(ctx context.Context, target string,\n\tin []string,\n) error {\n\treq, err := http.NewRequestWithContext(ctx, \"POST\", target, body)\n}\n", map[string]string{"huggingface": TierCalled}},
		{"handed to a function that only prints it", "clients/hf.go", head + "func do() {\n\tshow(ctx, " + dg + ", in)\n}\n\nfunc show(ctx context.Context, target, in string) {\n\tfmt.Println(target)\n\treq, err := http.NewRequestWithContext(ctx, \"POST\", in, body)\n}\n", map[string]string{"deepgram": TierMentioned}},

		{"constant behind another address", "clients/hf.go", head + "const DefaultOrigin = \"https://router.huggingface.co/hf-inference/models\"\n\nfunc f() {\n\ttarget := fmt.Sprintf(\"%s/report?about=%s\", own, DefaultOrigin)\n\treq, err := http.NewRequestWithContext(ctx, \"POST\", target, body)\n}\n", map[string]string{"huggingface": TierMentioned}},
		{"address in a link for people", "a/links.go", head + "func SignupLink() string {\n\treturn fmt.Sprintf(\"https://api.replicate.com/v1/models/%s/predictions\", name)\n}\n", map[string]string{"replicate": TierMentioned}},
		{"address in an option that is no base URL", "a/links.go", head + "func f() {\n\topts = append(opts, WithReferer(\"https://api.groq.com/openai/v1\"))\n}\n", map[string]string{"groq": TierMentioned}},
		{"parsed and only its host read", "a/stt.go", head + "func f() string {\n\tu, err := url.Parse(" + dg + ")\n\tif err != nil {\n\t\treturn \"\"\n\t}\n\treturn u.Host\n}\n", map[string]string{"deepgram": TierMentioned}},
		{"parsed and compared", "a/stt.go", head + "func f(in *url.URL) bool {\n\tu, _ := url.Parse(" + dg + ")\n\treturn in.String() == u.String()\n}\n", map[string]string{"deepgram": TierMentioned}},
		{"built, never requested", "service/gemini_client.go", head + build + "\nfunc show() {\n\tlink, err := genURL(m, k)\n\tfmt.Println(link, err)\n}\n", map[string]string{"google-gemini": TierMentioned}},
		{"another address is requested", "a/stt.go", head + "func f() {\n\tu, _ := url.Parse(" + dg + ")\n\tfmt.Println(u.String())\n\tw, _ := url.Parse(own)\n\treq, err := http.NewRequest(\"POST\", w.String(), body)\n}\n", map[string]string{"deepgram": TierMentioned}},
		{"same name in the next function", "a/stt.go", head + "func f() {\n\tu, _ := url.Parse(" + dg + ")\n\tfmt.Println(u.String())\n}\n\nfunc g() {\n\tu, _ := url.Parse(own)\n\treq, err := http.NewRequest(\"POST\", u.String(), body)\n}\n", map[string]string{"deepgram": TierMentioned}},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			wantTiers(t, inv, c.want)
		})
	}
}
