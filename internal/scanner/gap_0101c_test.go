package scanner

import (
	"strings"
	"testing"
	"time"
)

// Round 212: an address in C# on its way to the request. Shapes from DigitalWonderlab.AltTextAssistant, ServiceStack, ChatdollKit,
// OpenAI-Unity, AI-Studio, cellm, BotSharp.
func TestCSharpAddress(t *testing.T) {
	const u = `"https://api.openai.com/v1/chat/completions"`
	cs := func(s string) map[string]string { return one("src/A.cs", s) }
	helper := "  async Task<string> PostJson(\n      HttpClient client, string url, object payload)\n  {\n    var r = await client.PostAsync(url, Body(payload));\n    return await r.Content.ReadAsStringAsync();\n  }\n}\n"
	checkCalled(t, []calledCase{
		{"helper", cs("class A {\n  async Task F() {\n    var (r, b) = await PostJson(client, " + u + ", p);\n  }\n" + helper), "openai"},
		{"helper, named argument", cs("class A {\n  async Task F() {\n    await PostJson(payload: p, client: c, url: " + u + ");\n  }\n" + helper), "openai"},
		{"helper, generic", cs("class A {\n  private const string Root = \"https://api.openai.com/v1\";\n  public async Task<R> Chat(Q q)\n  {\n    var path = $\"{Root}/chat/completions\";\n    return await Dispatch<R>(path, \"POST\", q);\n  }\n  private async Task<T> Dispatch<T>(string path, string method, Q q) where T : R\n  {\n    using (var request = UnityWebRequest.Put(path, q.Bytes))\n    {\n    }\n  }\n}\n"), "openai"},
		{"helper of the base class", cs("class A : Speech\n{\n  async Task<Clip> F()\n  {\n    return await DownloadClipAsync(" + u + ", data);\n  }\n}\n"), "openai"},
		{"property", cs("class A {\n  public string BaseUri { get; set; } = \"https://api.openai.com/v1\";\n  void F() {\n    using var m = new HttpRequestMessage(HttpMethod.Post, BaseUri.CombineWith(\"audio/transcriptions\"));\n  }\n}\n"), "openai"},
		{"property with its own name", cs("class A {\n  public string Api { get; init; } = \"https://api.openai.com/v1\";\n  async Task F() {\n    await http.PostAsync($\"{Api}/responses\", b);\n  }\n}\n"), "openai"},
		{"BaseAddress of a settings class", cs("class OpenAiConfiguration {\n  public Uri BaseAddress => new(\"https://api.openai.com/v1\");\n}\n"), "openai"},
		{"base class", cs("public sealed class ProviderOpenAI() : BaseProvider(LLMProviders.OPEN_AI, new Uri(\"https://api.openai.com/v1/\"), LOGGER)\n{\n}\n"), "openai"},
		{"base(...)", cs("class OpenAiClient : RestClient\n{\n  public OpenAiClient(string k)\n    : base(\"https://api.openai.com/v1\", k)\n  {\n  }\n}\n"), "openai"},
		{"Unity, over lines", cs("class A {\n  async Task F() {\n    using var r = new UnityWebRequest(\n        string.IsNullOrEmpty(Url) ? " + u + " : Url,\n        \"POST\");\n  }\n}\n"), "openai"},
		{"Unity Post", cs("class A {\n  async Task F() {\n    using (UnityWebRequest r = UnityWebRequest.Post(" + u + ", form))\n    {\n    }\n  }\n}\n"), "openai"},
		{"parameter default", cs("class A {\n  private readonly string _root;\n  public A(string key, string root = \"https://api.openai.com/v1\")\n  {\n    _root = root.TrimEnd('/');\n  }\n  async Task F()\n  {\n    await client.PostAsync(_root + \"/responses\", b);\n  }\n}\n"), "openai"},
		{"switch", cs("class A {\n  async Task F(string p)\n  {\n    var target = p switch\n    {\n      \"claude\" => \"https://api.anthropic.com/v1/messages\",\n      _ => " + u + ",\n    };\n    await client.PostAsync(target, b);\n  }\n}\n"), "anthropic,openai"},
		{"method", cs("class A {\n  private string Target() => " + u + ";\n  async Task F()\n  {\n    await client.PostAsync(Target(), b);\n  }\n}\n"), "openai"},
		{"method with a body", cs("class A {\n  private string Target(bool b)\n  {\n    return " + u + ";\n  }\n  async Task F()\n  {\n    await client.PostAsync(Target(true), b);\n  }\n}\n"), "openai"},
		{"set in an if", cs("class A {\n  async Task F(string p)\n  {\n    string target = null;\n    if (p == \"openai\")\n    {\n      target = " + u + ";\n    }\n    await client.PostAsync(target, b);\n  }\n}\n"), "openai"},

		{"helper that shows it", cs("class A {\n  void F() {\n    Show(label, " + u + ");\n  }\n  void Show(Label label, string url)\n  {\n    label.Text = url;\n  }\n}\n"), ""},
		{"helper, another argument", cs("class A {\n  async Task F() {\n    await Send(mine, " + u + ");\n  }\n  async Task Send(string url, string note)\n  {\n    await client.PostAsync(url, Body(note));\n  }\n}\n"), ""},
		{"only compared", cs("class A {\n  async Task F(string url) {\n    if (url == " + u + ") return;\n    await client.PostAsync(url, b);\n  }\n}\n"), ""},
		{"property nobody sends to", cs("class A {\n  public string Hint { get; set; } = " + u + ";\n  void F() {\n    label.Text = Hint;\n  }\n}\n"), ""},
		{"same name in another method", cs("class A {\n  void F() {\n    var target = " + u + ";\n    label.Text = target;\n  }\n  async Task G(string target)\n  {\n    await client.PostAsync(target, b);\n  }\n}\n"), ""},
		{"given another value", cs("class A {\n  async Task F() {\n    var target = " + u + ";\n    label.Text = target;\n    target = Mine();\n    await client.PostAsync(target, b);\n  }\n}\n"), ""},
		{"only its length", cs("class A {\n  async Task F() {\n    var target = " + u + ";\n    await client.PostAsync(mine, target.Length);\n  }\n}\n"), ""},
		{"body, not address", cs("class A {\n  async Task F() {\n    var target = " + u + ";\n    await client.PostAsync(mine, new StringContent(target));\n  }\n}\n"), ""},
		{"switch of labels", cs("class A {\n  string Label(string p) => p switch\n  {\n    \"openai\" => " + u + ",\n    _ => \"\",\n  };\n  void F() { box.Text = Label(x); }\n}\n"), ""},
		{"base class of a window", cs("class HelpWindow() : Window(\"Help\", new Uri(\"https://api.openai.com/v1/\"))\n{\n}\n"), ""},
		{"test file", one("tests/A.cs", "class A {\n  async Task F() {\n    await PostJson(client, "+u+", p);\n  }\n"+helper), ""},
	})
}

// The two lines of GAPS.tsv: the model next to such a call gets its vendor and its last day.
func TestCSharpAddressModel(t *testing.T) {
	setDay(t, "2027-01-01")
	inv, _ := scanTree(t, one("src/A.cs", "class A {\n  async Task F() {\n    var model = _configuration[\"OpenAIModel\"] ?? \"gpt-4o\";\n    var payload = new { model, max_tokens = 300 };\n    await PostJson(client, \"https://api.openai.com/v1/chat/completions\", payload);\n  }\n  async Task PostJson(HttpClient client, string url, object payload)\n  {\n    await client.PostAsync(url, Body(payload));\n  }\n}\n"))
	for _, p := range inv.Providers {
		if p.ID == "openai" && contains(p.Models, "gpt-4o") && len(p.Shutdowns) > 0 {
			return
		}
	}
	t.Errorf("no gpt-4o with a last day: %+v", inv.Providers)
}

// Unity keeps the product's code in a folder called Scripts (ChatdollKit: no vendor at all before round 212).
func TestUnityScriptsFolder(t *testing.T) {
	const src = "class A {\n  async Task F() {\n    await client.PostAsync(\"https://api.openai.com/v1/responses\", b);\n  }\n}\n"
	checkCalled(t, []calledCase{
		{"Scripts", one("Scripts/LLM/A.cs", src), "openai"},
		{"Assets/Scripts", one("Assets/Scripts/A.cs", src), "openai"},
		{"scripts of the repo", one("scripts/a.cs", src), ""},
		{"Examples", one("Assets/Examples/Scripts/A.cs", src), ""},
		{"Python", one("Scripts/a.py", "import openai\nopenai.OpenAI().responses.create(model=m)\n"), ""},
	})
}

// A name used thousands of times must not be followed thousands of times over.
func TestCSharpAddressBigFile(t *testing.T) {
	var b strings.Builder
	b.WriteString("class A {\n  public string Api { get; set; } = \"https://api.openai.com/v1\";\n")
	for range 1500 {
		b.WriteString("  void F(string a, string b)\n  {\n    var c = Api;\n    Api = c;\n    F(c, Api);\n  }\n")
	}
	b.WriteString("}\n")
	start := time.Now()
	scanTree(t, one("src/A.cs", b.String()))
	if d := time.Since(start); d > time.Minute { // 0.4 s normally, 23 s with -race in a slow container
		t.Errorf("took %v", d)
	}
}
