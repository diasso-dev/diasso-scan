package scanner

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"
)

// Bugs found on 26 real apps and in the vendors' own docs samples (v0.5.20
// field test, 2026-12-28). want lists every vendor called in code, sorted: a missing
// row and a false row both fail.
type calledCase struct {
	name  string
	files map[string]string
	want  string
}

func checkCalled(t *testing.T, cases []calledCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			var got []string
			for _, p := range inv.Providers {
				if p.Tier == TierCalled {
					got = append(got, p.ID)
				}
			}
			sort.Strings(got)
			if g := strings.Join(got, ","); g != c.want {
				t.Errorf("called %q, want %q", g, c.want)
			}
		})
	}
}

func one(name, src string) map[string]string { return map[string]string{name: src} }

func TestRequestChains(t *testing.T) {
	const url = "https://api.openai.com/v1/chat/completions"
	php := func(s string) map[string]string { return one("app/a.php", "<?php\nfunction ask($q) {\n"+s+"\n}\n") }
	checkCalled(t, []calledCase{
		{"rust", one("src/main.rs", "async fn f(client: &reqwest::Client) {\n    let r = client\n        .post(\""+url+"\")\n        .send()\n        .await?;\n}\n"), "openai"},
		{"rust, field and URL on lines of their own", one("src/main.rs", "async fn f(&self) {\n    let r = self\n        .client\n        // the search\n        .post(\n            \"https://google.serper.dev/search\",\n        )\n        .send();\n}\n"), "serper"},
		{"rust, new client", one("src/main.rs", "async fn f() {\n    let r = reqwest::Client::new()\n        .post(\""+url+"\")\n        .send();\n}\n"), "openai"},
		{"js", one("a.ts", "const r = await axios\n  .post(\""+url+"\", b)\n  .then((r) => r.data);\n"), "openai"},
		{"js, client made in place", one("a.ts", "const r = await axios.create({\n  timeout: 5,\n}).post(\""+url+"\", b);\n"), "openai"},
		{"js, constant", one("a.ts", "const TARGET = \""+url+"\";\nconst r = await axios\n  .post(TARGET, b);\n"), "openai"},
		{"kotlin", one("a.kt", "suspend fun ask(q: String) = client\n    .post(\""+url+"\") {\n        setBody(q)\n    }\n"), "openai"},
		{"okhttp", one("a.kt", "val r = Request.Builder()\n    .addHeader(\"a\", \"b\")\n    .url(\""+url+"\")\n    .build()\n"), "openai"},
		{"go resty", one("a.go", "package a\nfunc f() {\n\tc.R().\n\t\tSetBody(map[string]any{\n\t\t\t\"model\": \"m\",\n\t\t}).\n\t\tPost(\""+url+"\")\n}\n"), "openai"},
		{"ruby faraday", one("a.rb", "def ask(q)\n  Faraday\n    .new\n    .post(\""+url+"\", q)\nend\n"), "openai"},
		{"ruby http.rb", one("a.rb", "def ask(q) = HTTP.auth(\"Bearer #{k}\").post(\""+url+"\", json: q)\n"), "openai"},
		{"ruby Net::HTTP", one("a.rb", "def ask(q)\n  Net::HTTP.post(URI(\""+url+"\"), q)\nend\n"), "openai"},
		{"ruby URI.parse", one("a.rb", "def ask(q)\n  target = Net::HTTP.post_form(URI.parse(\""+url+"\"), q)\nend\n"), "openai"},
		{"php curl_init", php("$ch = curl_init('" + url + "');"), "openai"},
		{"php CURLOPT_URL", php("curl_setopt($ch, CURLOPT_URL, '" + url + "');"), "openai"},
		{"wordpress", php("return wp_remote_post('" + url + "', $a);"), "openai"},
		{"laravel", php("return Http::post('" + url + "', $a);"), "openai"},
		{"laravel chain", php("return Http::withToken(config('services.openai.key'))\n    ->timeout(60)\n    ->post('" + url + "', $a);"), "openai"},
		{"laravel base url", php("return Http::withToken($k)->baseUrl('https://api.openai.com/v1')->post('/chat/completions', $a);"), "openai"},
		{"guzzle", php("return $this->client->post('" + url + "', $a);"), "openai"},

		// Nothing is sent.
		{"commented-out chain", one("src/main.rs", "fn f() {\n    let r = client\n        // .post(\""+url+"\")\n        .get(local);\n}\n"), ""},
		{"php comments", php("// $ch = curl_init('" + url + "');\n/* Http::post('" + url + "') */"), ""},
		{"docs", map[string]string{"docs/api.md": "curl_init('" + url + "')\n", "README.md": "client\n  .post(\"" + url + "\")\n"}, ""},
		{"test file", map[string]string{"tests/a.php": "<?php Http::post('" + url + "');", "src/client_test.rs": "client\n.post(\"" + url + "\")"}, ""},
		{"localhost", php("Http::withToken($k)\n    ->post('http://localhost:8080/v1/chat/completions', $a);"), ""},
		{"label", one("a.tsx", "export const F = () => <Field label=\"Default: "+url+"\" hint={t\n  .label(\""+url+"\")} />;\n"), ""},
		{"lookups", one("a.py", "row = session.query(Link).get(\""+url+"\")\nx = cache\\\n    .get(\""+url+"\")\ny = allowed.get(\""+url+"\")\n"), ""},
		{"other curl option", php("curl_setopt($ch, CURLOPT_REFERER, '" + url + "');"), ""},
		{"faked in php", php("Http::fake(['" + url + "' => Http::response([])]);"), ""},
		{"builder of something else", one("a.kt", "val l = Link.Builder()\n    .url(\""+url+"\")\n    .build()\n"), ""},
	})
}

// boto3 names the service in an argument that black puts on its own line.
func TestWrappedBoto3Client(t *testing.T) {
	const use = "client.converse(modelId=MODEL, messages=[])\n"
	checkCalled(t, []calledCase{
		{"service on its own line", one("a.py", "import boto3\nclient = boto3.client(\n    \"bedrock-runtime\",\n    region_name=\"us-east-1\",\n)\n"+use), "bedrock"},
		{"service_name on its own line", one("a.py", "import boto3\nclient = boto3.client(\n    # the runtime API\n    service_name=\"bedrock-runtime\",\n    region_name=\"us-east-1\",\n)\n"+use), "bedrock"},
		{"service_name last", one("a.py", "import boto3\nclient = boto3.client(region_name=\"us-east-1\", service_name=\"bedrock-runtime\")\n"+use), "bedrock"},
		{"session", one("a.py", "import boto3\nclient = boto3.Session(\n    profile_name=\"p\",\n).client(\n    \"bedrock-runtime\",\n)\n"+use), "bedrock"},
		{"aioboto3", one("a.py", "import aioboto3\nasync def f():\n    async with aioboto3.Session().client(\n        service_name=\"bedrock-runtime\",\n        config=Config(read_timeout=5),\n    ) as client:\n        await "+use), "bedrock"},
		{"aiobotocore", one("a.py", "from aiobotocore.session import get_session\nasync def f():\n    async with get_session().create_client(\n        \"bedrock-runtime\",\n    ) as client:\n        await "+use), "bedrock"},
		{"sagemaker", one("a.py", "import boto3\nclient = boto3.client(\n    \"sagemaker-runtime\",\n)\nclient.invoke_endpoint(EndpointName=\"e\", Body=b)\n"), "sagemaker"},
		{"one line", one("a.py", "import boto3\nclient = boto3.client(\"bedrock-runtime\")\n"+use), "bedrock"},

		{"another service", one("a.py", "import boto3\nclient = boto3.client(\n    \"s3\",\n    endpoint_url=u,\n)\nclient.put_object(Bucket=\"bedrock-runtime\")\n"), ""},
		{"commented out", one("a.py", "import boto3\nclient = boto3.client(\n    # \"bedrock-runtime\",\n    \"s3\",\n)\n"), ""},
		{"docstring", one("a.py", "def f():\n    \"\"\"Example:\n\n    client = boto3.client(\n        \"bedrock-runtime\",\n    )\n    \"\"\"\n"), ""},
		{"help text", one("a.py", "print('run boto3.client(', \"bedrock-runtime\")\n"), ""},
		{"test file", one("tests/test_a.py", "client = boto3.client(\n    \"bedrock-runtime\",\n)\n"), ""},
	})
}

// The OpenAI SDK's own provider for another cloud: that cloud gets the data.
func TestOpenAIProviderArgument(t *testing.T) {
	py := func(p, args string) map[string]string {
		return one("a.py", "from openai import OpenAI\nfrom openai.providers import "+p+"\nclient = OpenAI(\n    provider="+p+"("+args+"),\n)\nclient.responses.create(model=\"m\", input=q)\n")
	}
	js := func(p, args string) map[string]string {
		return one("a.ts", "import OpenAI from \"openai\";\nimport { "+p+" } from \"openai/providers/"+p+"\";\nconst client = new OpenAI({ provider: "+p+"("+args+") });\nawait client.responses.create({ model: \"m\", input: q });\n")
	}
	rb := func(p, args string) map[string]string {
		return one("a.rb", "require \"openai\"\nclient = OpenAI::Client.new(provider: OpenAI::Providers."+p+"("+args+"))\nclient.responses.create(model: \"m\", input: q)\n")
	}
	checkCalled(t, []calledCase{
		{"python vertex", py("vertex", `project="p", location="us-east5"`), "google-vertex"},
		{"js vertex", js("vertex", `{ project: "p", location: "us-east5" }`), "google-vertex"},
		{"ruby vertex", rb("vertex", `project: "p", location: "us-east5"`), "google-vertex"},
		{"python bedrock", py("bedrock", `region="us-east-1"`), "bedrock"},
		{"js bedrock", js("bedrock", `{ region: "us-east-1" }`), "bedrock"},
		{"ruby bedrock", rb("bedrock", `region: "us-east-1"`), "bedrock"},
		{"ruby azure", rb("azure", `endpoint: e`), "azure-openai"},
		{"commented out", one("a.py", "from openai import OpenAI\nclient = OpenAI(\n    # provider=vertex(project=\"p\"),\n)\nclient.responses.create(model=\"gpt-5\", input=q)\n"), "openai"},
	})
}

// A folder of the repo that is named like a vendor's SDK is the repo's own code.
func TestLocalPackageNamedLikeVendor(t *testing.T) {
	const use = "from groq import Groq\nclient = Groq()\nclient.chat.completions.create(model=\"m\", messages=[])\n"
	const own = "class Groq:\n    pass\n"
	checkCalled(t, []calledCase{
		{"own package", map[string]string{"groq/__init__.py": own, "main.py": use}, ""},
		{"own package, used in it", map[string]string{"groq/__init__.py": "from .client import Groq\n", "groq/client.py": own, "groq/run.py": use}, ""},
		{"own package in a source root", map[string]string{"backend/groq/__init__.py": own, "backend/api/main.py": use, "requirements.txt": "fastapi\n"}, ""},
		{"own package, module import", map[string]string{"groq/__init__.py": own, "main.py": "import groq\nclient = groq.Groq()\nclient.chat.completions.create(model=\"m\", messages=[])\n"}, ""},
		{"own openai package", map[string]string{"openai/__init__.py": "class OpenAI:\n    pass\n", "main.py": "from openai import OpenAI\nclient = OpenAI()\nclient.chat.completions.create(model=\"m\", messages=[])\n"}, ""},
		{"own package that calls the vendor", map[string]string{"groq/__init__.py": "import httpx\ndef ask(b):\n    return httpx.post(\"https://api.groq.com/openai/v1/chat/completions\", json=b)\n", "main.py": "from groq import ask\nask(b)\n"}, "groq"},

		{"SDK", map[string]string{"main.py": use}, "groq"},
		{"SDK declared next to an own package", map[string]string{"groq/__init__.py": own, "main.py": use, "requirements.txt": "groq==0.9\n"}, "groq"},
		{"SDK declared in setup.py", map[string]string{"groq/__init__.py": own, "main.py": use, "setup.py": "from setuptools import setup\nsetup(name=\"x\", install_requires=[\"groq>=0.9\"])\n"}, "groq"},
		{"folder without __init__.py", map[string]string{"groq/helper.py": "x = 1\n", "main.py": use}, "groq"},
		{"subpackage of the app", map[string]string{"app/__init__.py": "", "app/groq/__init__.py": "", "app/groq/client.py": use, "app/main.py": use}, "groq"},
	})
}

// Values the OpenAI and Anthropic SDKs export for an argument are no request
// of their own: an Azure-only or Bedrock-only app uses them too.
func TestSDKValueHelpers(t *testing.T) {
	azure := func(imports, args string) map[string]string {
		return one("a.py", imports+"client = AzureOpenAI(azure_endpoint=E, api_version=\"2024-06-01\")\nclient.chat.completions.create(model=\"prod\", messages=[], "+args+")\n")
	}
	azureJS := func(imports, args string) map[string]string {
		return one("a.ts", imports+"const client = new AzureOpenAI({ endpoint: E, apiVersion: \"2024-10-21\" });\nawait client.chat.completions.create({ model: \"prod\", messages: [], "+args+" });\n")
	}
	const ns = "import openai\nfrom openai import AzureOpenAI\n"
	checkCalled(t, []calledCase{
		{"openai.Timeout", azure(ns, "timeout=openai.Timeout(30)"), "azure-openai"},
		{"openai.NotGiven", azure(ns, "tools=openai.NotGiven()"), "azure-openai"},
		{"openai.Omit", azure(ns, "extra_headers={\"X\": openai.Omit()}"), "azure-openai"},
		{"openai.DefaultHttpxClient", one("a.py", ns+"client = AzureOpenAI(\n    azure_endpoint=E,\n    http_client=openai.DefaultHttpxClient(proxy=p),\n)\n"), "azure-openai"},
		{"imported names", azure("from openai import AzureOpenAI, NotGiven, Timeout\n", "tools=NotGiven(), timeout=Timeout(30)"), "azure-openai"},
		{"imported under another name", azure("from openai import AzureOpenAI, NotGiven as NG\n", "tools=NG()"), "azure-openai"},
		{"event handler", one("a.py", "from openai import AzureOpenAI, AssistantEventHandler\nclient = AzureOpenAI(azure_endpoint=E)\nclass H(AssistantEventHandler):\n    pass\n"), "azure-openai"},
		{"zodResponseFormat", azureJS("import { AzureOpenAI } from \"openai\";\nimport { zodResponseFormat } from \"openai/helpers/zod\";\n", "response_format: zodResponseFormat(S, \"s\")"), "azure-openai"},
		{"toFile", azureJS("import { AzureOpenAI, toFile } from \"openai\";\n", "file: await toFile(b, \"a.mp3\")"), "azure-openai"},
		{"anthropic on bedrock", one("a.py", "import anthropic\nfrom anthropic import AnthropicBedrock\nclient = AnthropicBedrock()\nclient.messages.create(model=\"us.anthropic.claude-sonnet-4-6\", system=anthropic.NotGiven(), messages=[])\n"), "bedrock"},

		{"openai client with helpers", one("a.py", "import openai\nclient = openai.OpenAI(timeout=openai.Timeout(30))\nclient.chat.completions.create(model=\"gpt-5\", tools=openai.NotGiven(), messages=[])\n"), "openai"},
		{"both clients", one("a.py", ns+"a = AzureOpenAI(azure_endpoint=E)\nb = openai.OpenAI(timeout=openai.Timeout(30))\n"), "azure-openai,openai"},
	})
}

// go-openai and openai-go pointed at another vendor: OpenAI is not a row.
func TestGoBaseURLForms(t *testing.T) {
	// goOpenAI: a function that builds a go-openai client around body.
	goOpenAI := func(body string) string {
		return "\nfunc NewClient(token, region, baseURL string) *openai.Client {\n\tcfg := openai.DefaultConfig(token)\n" + body + "\treturn openai.NewClientWithConfig(cfg)\n}\n"
	}
	const head = "package ai\n\nimport \"github.com/sashabaranov/go-openai\"\n\nconst groqBaseURL = \"https://api.groq.com/openai/v1\"\n"
	const plain = "package ai\n\nimport \"github.com/sashabaranov/go-openai\"\n"
	const official = "package ai\n\nimport (\n\t\"github.com/openai/openai-go/v2\"\n\t\"github.com/openai/openai-go/v2/option\"\n)\n\nfunc f(region string) {\n"
	checkCalled(t, []calledCase{
		{"Sprintf", one("m.go", plain+goOpenAI("\tcfg.BaseURL = fmt.Sprintf(\"https://bedrock-mantle.%s.api.aws/v1\", region)\n")), "bedrock"},
		{"if / else", one("m.go", head+goOpenAI("\tif baseURL != \"\" {\n\t\tcfg.BaseURL = baseURL\n\t} else {\n\t\tcfg.BaseURL = groqBaseURL\n\t}\n")), "groq"},
		{"default in a variable", one("m.go", plain+goOpenAI("\turl := \"https://api.groq.com/openai/v1\"\n\tif baseURL != \"\" {\n\t\turl = baseURL\n\t}\n\tcfg.BaseURL = url\n")), "groq"},
		{"option with Sprintf", one("m.go", official+"\tc := openai.NewClient(option.WithBaseURL(fmt.Sprintf(\"https://bedrock-mantle.%s.api.aws/v1\", region)))\n\tc.Chat.Completions.New(ctx, p)\n}\n"), "bedrock"},
		{"plain literal", one("m.go", plain+goOpenAI("\tcfg.BaseURL = \"https://api.groq.com/openai/v1\"\n")), "groq"},

		{"no address", one("m.go", plain+goOpenAI("")), "openai"},
		{"optional override", one("m.go", plain+goOpenAI("\tif baseURL != \"\" {\n\t\tcfg.BaseURL = baseURL\n\t}\n")), "openai"},
		{"one branch only", one("m.go", plain+goOpenAI("\tif region == \"groq\" {\n\t\tcfg.BaseURL = \"https://api.groq.com/openai/v1\"\n\t} else {\n\t\tlog.Print(region)\n\t}\n")), "groq,openai"},
		{"two functions", one("m.go", plain+goOpenAI("")+strings.Replace(goOpenAI("\tcfg.BaseURL = \"https://api.groq.com/openai/v1\"\n"), "NewClient(", "NewGroq(", 1)), "groq,openai"},
		{"commented out", one("m.go", plain+goOpenAI("\t// cfg.BaseURL = \"https://api.groq.com/openai/v1\"\n")), "openai"},
		{"localhost", one("m.go", plain+goOpenAI("\tcfg.BaseURL = fmt.Sprintf(\"http://localhost:%s/v1\", region)\n")), "local"},
	})
}

// OPENAI_BASE_URL in an env template moves the clients of its own package, not
// the product's (karakeep's tools/compare-models).
func TestBaseURLSettingStaysInItsPackage(t *testing.T) {
	const client = "import OpenAI from \"openai\";\nconst client = new OpenAI({ apiKey: config.apiKey, baseURL: config.baseURL });\nawait client.chat.completions.create({ model: \"gpt-5\", messages: [] });\n"
	const plain = "import OpenAI from \"openai\";\nconst client = new OpenAI();\nawait client.chat.completions.create({ model: process.env.M, messages: [] });\n"
	const env = "OPENAI_BASE_URL=https://openrouter.ai/api/v1\n"
	const pkg = "{\"name\":\"x\",\"dependencies\":{\"openai\":\"^4\"}}\n"
	checkCalled(t, []calledCase{
		{"another package", map[string]string{"app/package.json": pkg, "app/client.ts": plain, "tools/compare/package.json": pkg, "tools/compare/.env.example": env}, "openai"},
		{"another package, address from config", map[string]string{"app/package.json": pkg, "app/client.ts": client, "tools/compare/package.json": pkg, "tools/compare/.env.example": env}, ""},
		{"another python tool", map[string]string{"package.json": pkg, "app/client.ts": plain, "tools/compare/requirements.txt": "httpx\n", "tools/compare/.env.example": env}, "openai"},
		{"closest setting wins", map[string]string{"package.json": pkg, ".env.example": "OPENAI_BASE_URL=https://api.groq.com/openai/v1\n", "app/client.ts": plain, "tools/compare/package.json": pkg, "tools/compare/.env.example": env}, "groq"},

		{"same package", map[string]string{"app/package.json": pkg, "app/src/client.ts": plain, "app/.env.example": env}, "openrouter"},
		{"monorepo root", map[string]string{"package.json": pkg, "apps/web/package.json": pkg, "apps/web/client.ts": plain, ".env.example": env}, "openrouter"},
		{"deploy folder", map[string]string{"package.json": pkg, "src/client.ts": plain, "deploy/docker-compose.yml": "services:\n  app:\n    environment:\n      OPENAI_BASE_URL: https://openrouter.ai/api/v1\n"}, "openrouter"},
	})
}

// <name>.cognitiveservices.azure.com is the host of every Azure AI service.
func TestAzureSharedHost(t *testing.T) {
	const host = "https://acme.cognitiveservices.azure.com"
	const docintel = "from azure.ai.documentintelligence import DocumentIntelligenceClient\n"
	checkCalled(t, []calledCase{
		{"document intelligence", one("a.py", docintel+"client = DocumentIntelligenceClient(\n    endpoint=f\"https://{name}.cognitiveservices.azure.com/\",\n    credential=cred,\n)\n"), "azure-docintel"},
		{"document intelligence, constant", one("a.py", docintel+"ENDPOINT = \""+host+"/\"\nclient = DocumentIntelligenceClient(endpoint=ENDPOINT, credential=cred)\n"), "azure-docintel"},
		{"document intelligence, js", one("a.ts", "import DocumentIntelligence from \"@azure-rest/ai-document-intelligence\";\nconst endpoint = \""+host+"\";\nconst client = DocumentIntelligence(endpoint, cred);\n"), "azure-docintel"},
		{"document intelligence, http", one("a.py", "requests.post(\""+host+"/formrecognizer/documentModels/prebuilt-read:analyze\", data=b)\n"), "azure-docintel"},
		{"speech", one("a.py", "import azure.cognitiveservices.speech as speechsdk\ncfg = speechsdk.SpeechConfig(subscription=k, endpoint=\""+host+"\")\n"), "azure-speech"},
		{"vision, http", one("a.py", "requests.post(\""+host+"/vision/v3.2/read/analyze\", data=b)\n"), "azure-vision"},
		{"speech, http", one("a.py", "requests.post(\""+host+"/speechtotext/transcriptions:transcribe\", data=b)\n"), ""},
		{"no sign of which", one("deploy.yaml", "endpoint: "+host+"/\n"), ""},

		{"openai path", one("a.py", "requests.post(\""+host+"/openai/deployments/d/chat/completions?api-version=2024-10-21\", json=b)\n"), "azure-openai"},
		{"openai client", one("a.py", "from openai import AzureOpenAI\nclient = AzureOpenAI(azure_endpoint=\""+host+"/\", api_version=\"2024-06-01\")\n"), "azure-openai"},
		{"openai setting", one("deploy.yaml", "AZURE_OPENAI_ENDPOINT: "+host+"/\n"), "azure-openai"},
		{"both clients", one("a.py", docintel+"from openai import AzureOpenAI\na = AzureOpenAI(azure_endpoint=\""+host+"/\")\nb = DocumentIntelligenceClient(\n    endpoint=\""+host+"/\",\n)\n"), "azure-docintel,azure-openai"},
	})
}

// The URL comes out of a function of the same file (big-AGI's Bedrock calls).
func TestReturnedURL(t *testing.T) {
	const url = "https://api.openai.com/v1/chat/completions"
	const rt = "`https://bedrock-runtime.${region}.amazonaws.com/model/${id}/converse`"
	checkCalled(t, []calledCase{
		{"js", one("a.ts", "export function runtimeUrl(region: string, id: string) {\n  return "+rt+";\n}\nconst r = await fetch(runtimeUrl(region, id), { method: \"POST\", body });\n"), "bedrock"},
		{"js, through a variable", one("a.ts", "function target(region: string, id: string) {\n  if (id) {\n    return "+rt+";\n  }\n}\nconst u = target(region, id);\nconst r = await fetch(u, { method: \"POST\", body });\n"), "bedrock"},
		{"js arrow", one("a.ts", "const chat = (v: string) => `https://api.openai.com/${v}/chat/completions`;\nawait axios.post(chat(\"v1\"), body);\n"), "openai"},
		{"js, one line", one("a.ts", "export function chat(b?: string) { return `"+url+"`; }\nawait fetch(chat(), { method: \"POST\", body });\n"), "openai"},
		{"js method", one("a.ts", "class A {\n  private target(): string {\n    return \""+url+"\";\n  }\n  async ask() {\n    return fetch(this.target(), { method: \"POST\", body });\n  }\n}\n"), "openai"},
		{"python", one("a.py", "def runtime(region, model):\n    return f\"https://bedrock-runtime.{region}.amazonaws.com/model/{model}/converse\"\n\ndef ask(q):\n    return httpx.post(runtime(r, m), json=q)\n"), "bedrock"},
		{"python method", one("a.py", "class A:\n    def target(self):\n        return \""+url+"\"\n    def ask(self, q):\n        return requests.post(self.target(), json=q)\n"), "openai"},

		{"never called", one("a.ts", "export function target() {\n  return \""+url+"\";\n}\n"), ""},
		{"shown, not requested", one("a.tsx", "function target() {\n  return \""+url+"\";\n}\nconst t = target();\nexport const F = () => <a href={t} title={target()}>API</a>;\n"), ""},
		{"same variable name in another function", one("a.ts", "function target() {\n  return \""+url+"\";\n}\nfunction a() { show(target()); }\nfunction b(u: string) { return fetch(u); }\n"), ""},
		{"compared", one("a.py", "def target():\n    return \""+url+"\"\n\nif base == target():\n    print(base)\n"), ""},
		{"call only in a comment", one("a.ts", "function target() {\n  return \""+url+"\";\n}\n// await fetch(target());\n"), ""},
		{"localhost", one("a.ts", "function target() {\n  return \"http://localhost:8080/v1/chat/completions\";\n}\nawait fetch(target(), { method: \"POST\", body });\n"), ""},
	})
}

// Default addresses kept in a table, a ternary, brackets or unwrap_or.
func TestDefaultAddressShapes(t *testing.T) {
	const table = "ENDPOINTS = {\n    \"global\": {\"openai\": \"https://api.minimax.io/v1\"},\n    \"cn\": {\n        \"openai\": \"https://api.minimaxi.com/v1\",\n    },\n}\n"
	checkCalled(t, []calledCase{
		{"table behind a getter", one("a.py", table+"def get_base_url(p):\n    return ENDPOINTS[os.getenv(\"REGION\", \"cn\")][p]\n"), "minimax"},
		{"table in a request", one("a.ts", "const HOSTS: Record<string, string> = {\n  search: \"https://google.serper.dev\",\n};\nawait fetch(`${HOSTS[kind]}/search`, { method: \"POST\", body });\n"), "serper"},
		{"ternary", one("a.ts", "const HOST_A = \"https://api.moonshot.ai\";\nexport async function ask(key: string, host: string) {\n  const def = key.startsWith(\"x\") ? OTHER : HOST_A;\n  const base = host || def;\n  return fetch(base + \"/v1/chat/completions\", { method: \"POST\", body });\n}\n"), "moonshot"},
		{"host without a scheme", one("a.ts", "export async function speak(access: A) {\n  let host = (access.apiHost || \"api.elevenlabs.io\").trim();\n  return fetch(`https://${host}/v1/text-to-speech/x`, { method: \"POST\", body });\n}\n"), "elevenlabs"},
		{"unwrap_or", one("src/a.rs", "pub fn create(cfg: &Config) -> E {\n    Engine::create(\n        cfg.api_endpoint\n            .as_deref()\n            .unwrap_or(\"https://api.voyageai.com/v1\"),\n    )\n}\n"), "voyage"},
		{"unwrap_or in a request", one("src/a.rs", "async fn f(target: Option<&str>) {\n    client.post(target.unwrap_or(\"https://google.serper.dev/search\")).send().await;\n}\n"), "serper"},

		{"table shown in a menu", one("a.tsx", "const HOSTS = {\n  search: \"https://google.serper.dev\",\n};\nexport const F = () => <Label text={HOSTS[kind]} />;\n"), ""},
		{"table used to compare", one("a.py", table+"if url == ENDPOINTS[region][p]:\n    print(url)\n"), ""},
		{"docs links in a table", one("a.ts", "const P = {\n  a: {\n    docsUrl: \"https://google.serper.dev/docs\",\n  },\n};\nawait fetch(P[kind], { method: \"POST\" });\n"), ""},
		{"ternary for a label", one("a.tsx", "const HOST_A = \"https://api.moonshot.ai\";\nconst text = custom ? \"custom\" : HOST_A;\nexport const F = () => <p>{text}</p>;\n"), ""},
		{"bracketed host in a label", one("a.tsx", "const shown = (cfg.name || \"api.elevenlabs.io\").trim();\nexport const F = () => <p>{shown}</p>;\n"), ""},
		{"unwrap_or for a message", one("src/a.rs", "fn f(label: Option<&str>) {\n    println!(\"{}\", label.unwrap_or(\"https://api.voyageai.com/v1\"));\n}\n"), ""},
		{"localhost table", one("a.ts", "const HOSTS = {\n  a: \"http://localhost:8080\",\n};\nawait fetch(HOSTS[kind], { method: \"POST\", body });\n"), ""},
	})
}

func TestRubyLLMBase(t *testing.T) {
	conf := func(base string) map[string]string {
		return one("a.rb", "require \"ruby_llm\"\nRubyLLM.configure do |config|\n  config.openai_api_key = ENV[\"K\"]\n"+base+"end\nRubyLLM.chat.ask(q)\n")
	}
	checkCalled(t, []calledCase{
		{"local server", conf("  config.openai_api_base = \"http://localhost:8080/v1\"\n"), "local"},
		{"another vendor", conf("  config.openai_api_base = \"https://api.groq.com/openai/v1\"\n"), "groq"},
		{"none", conf(""), "openai"},
		{"commented out", conf("  # config.openai_api_base = \"http://localhost:8080/v1\"\n"), "openai"},
		{"from the environment", conf("  config.openai_api_base = ENV[\"OPENAI_API_BASE\"]\n"), "openai"},
		{"in development only", conf("  config.openai_api_base = \"http://localhost:8080/v1\" if Rails.env.development?\n"), "openai"},
		{"another provider's base", conf("  config.ollama_api_base = \"http://localhost:11434/v1\"\n"), "ollama,openai"},
	})
}

func TestLaravelOpenAIBaseURL(t *testing.T) {
	const env = "OPENAI_API_KEY=\nOPENAI_BASE_URL=https://api.groq.com/openai/v1\n"
	const facade = "<?php\nuse OpenAI\\Laravel\\Facades\\OpenAI;\n$r = OpenAI::responses()->create(['model' => config('m')]);\n"
	checkCalled(t, []calledCase{
		{"facade", map[string]string{"app/Bot.php": facade, ".env.example": env}, "groq"},
		{"facade, no setting", map[string]string{"app/Bot.php": facade}, "openai"},
		{"facade, setting commented out", map[string]string{"app/Bot.php": facade, ".env.example": "# OPENAI_BASE_URL=https://api.groq.com/openai/v1\n"}, "openai"},
		{"plain client", map[string]string{"app/Bot.php": "<?php\n$c = OpenAI::client($key);\n$c->responses()->create([]);\n", ".env.example": env}, "openai"},
	})
}

func TestGoModelNameIsNoCall(t *testing.T) {
	checkCalled(t, []calledCase{
		{"azure", one("m.go", "package m\n\nimport (\n\t\"github.com/openai/openai-go/v2\"\n\t\"github.com/openai/openai-go/v2/azure\"\n)\n\nfunc f() {\n\tc := openai.NewClient(azure.WithEndpoint(e, v), azure.WithAPIKey(k))\n\tc.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{Model: openai.ChatModel(\"my-deployment\")})\n}\n"), "azure-openai"},
		{"bedrock", one("m.go", "package m\n\nimport (\n\t\"github.com/openai/openai-go/v4\"\n\t\"github.com/openai/openai-go/v4/bedrock\"\n)\n\nfunc f() {\n\tc, _ := bedrock.NewClient(ctx, bedrock.Config{AWSRegion: \"us-west-2\"})\n\tc.Responses.New(ctx, responses.ResponseNewParams{Model: openai.ChatModel(\"openai.gpt-5.4\")})\n}\n"), "bedrock"},
		{"openai", one("m.go", "package m\n\nimport \"github.com/openai/openai-go/v2\"\n\nfunc f() {\n\tc := openai.NewClient()\n\tc.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{Model: openai.ChatModel(\"gpt-5\")})\n}\n"), "openai"},
	})
}

// A file near the 512 KB limit that repeats one line. Rules that read the
// whole file again on every line took 37, 10 and 93 seconds here; now all three
// take half a second, or 9 with the race detector. The limit leaves room for a
// slow CI machine.
func TestRepeatedLinesAreFast(t *testing.T) {
	start := time.Now()
	for _, files := range []map[string]string{
		one("a.go", "package x\nimport \"github.com/openai/openai-go\"\n"+strings.Repeat("c := openai.NewClient(opts...)\n", 16000)),
		one("a.ts", "import { openai } from \"@ai-sdk/openai\";\n"+strings.Repeat("openai(\"gpt-4o\");\n", 26000)),
		one("a.py", "from openai import OpenAI\n"+strings.Repeat("c = OpenAI(api_key=k)\n", 22000)),
	} {
		scanTree(t, files)
	}
	if d := time.Since(start); d > 45*time.Second {
		t.Errorf("took %v, want under 45s", d.Round(time.Second))
	}
}

func TestScanContextCancel(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package x\nimport \"github.com/openai/openai-go\"\n"+strings.Repeat("c := openai.NewClient(opts...)\n", 16000))
	ctx, cancel := context.WithCancel(context.Background())
	if inv, err := ScanContext(ctx, root, nil, nil); err != nil || len(inv.Providers) == 0 {
		t.Fatalf("live context: %v, %v", inv, err)
	}
	cancel()
	// The loop over a file's lines stops by itself, not only the walk.
	if out, _ := scanFile(ctx, "a.go", "go", []string{"package x", "import \"github.com/openai/openai-go\"", "c := openai.NewClient()"}); len(out) != 0 {
		t.Errorf("scanFile went on after the cancel: %v", out)
	}
	if inv, err := ScanContext(ctx, root, nil, nil); inv != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v, %v", inv, err)
	}
}

// A LiteLLM proxy config is where the proxy sends each request; the repo around it often has no litellm import.
func TestLiteLLMProxyConfig(t *testing.T) {
	cfg := func(params string) map[string]string {
		return one("deploy/litellm.yaml", "model_list:\n  - model_name: chat\n    litellm_params:\n"+params+"litellm_settings:\n  drop_params: true\n")
	}
	const bedrock = "      model: bedrock/anthropic.claude-sonnet-4-5-20250929-v1:0\n"
	checkCalled(t, []calledCase{
		{"bedrock", cfg(bedrock + "      aws_region_name: eu-west-1\n"), "bedrock"},
		{"model is not the first key", cfg("      api_key: os.environ/GROQ_API_KEY\n      # fast one\n      model: \"groq/llama-3.3-70b-versatile\"\n"), "groq"},
		{"bare id goes to its maker", cfg("      model: gpt-4o\n      api_key: os.environ/K\n"), "openai"},
		{"two entries", cfg(bedrock + "  - model_name: b\n    litellm_params:\n      model: anthropic/claude-haiku-4-5\n"), "anthropic,bedrock"},
		{"openai/ with an own server is not OpenAI", cfg("      model: openai/gpt-4o\n      api_base: http://vllm.internal:8000/v1\n"), ""},
		{"own server on another entry", cfg("      model: openai/gpt-4o\n  - model_name: b\n    litellm_params:\n      model: openai/my-model\n      api_base: http://vllm.internal:8000/v1\n"), "openai"},
		{"commented out", cfg("#      model: anthropic/claude-haiku-4-5\n      api_key: x\n"), ""},
		{"an id outside litellm_params", one("models.yaml", "models:\n  - model: anthropic/claude-haiku-4-5\n"), ""},
		{"wildcards", cfg("      model: \"anthropic/*\"\n  - model_name: b\n    litellm_params:\n      model: openai/*\n"), "anthropic,openai"},
		{"openai wildcard with an own server", cfg("      model: openai/*\n      api_base: os.environ/VLLM\n"), ""},
		{"comment after the key", one("litellm.yaml", "model_list:\n  - model_name: a\n    litellm_params: # see the docs\n"+bedrock), "bedrock"},
		{"id we have no family for", cfg("      model: jina_ai/jina-embeddings-v3\n"), "jina"},
		{"GitHub Models", cfg("      model: github/gpt-4o\n"), "github-models"},
		{"wildcard in examples", one("examples/litellm.yaml", "model_list:\n  - model_name: a\n    litellm_params:\n      model: anthropic/*\n"), ""},
		{"docs folder", one("examples/litellm.yaml", "model_list:\n  - model_name: a\n    litellm_params:\n"+bedrock), ""},
	})
}

// A Dockerfile's ENV lines are settings like a compose file's. Nothing else in it is read.
func TestDockerfileEnv(t *testing.T) {
	const app = "from openai import OpenAI\nc = OpenAI()\nc.chat.completions.create(model=\"gpt-4o\", messages=[])\n"
	with := func(name, src string) map[string]string { return map[string]string{"app.py": app, name: src} }
	checkCalled(t, []calledCase{
		{"base URL", with("Dockerfile", "FROM python:3.12\nENV OPENAI_BASE_URL=https://openrouter.ai/api/v1\n"), "openrouter"},
		{"quoted, several on a line", with("Dockerfile", "ENV A=1 OPENAI_BASE_URL=\"https://openrouter.ai/api/v1\" B=2\n"), "openrouter"},
		{"continued", with("api/Dockerfile.prod", "env A=1 \\\n    # router\n    OPENAI_BASE_URL=https://openrouter.ai/api/v1\nRUN x\n"), "openrouter"},
		{"old form", with("app.Dockerfile", "ENV OPENAI_BASE_URL https://openrouter.ai/api/v1\n"), "openrouter"},
		{"commented out", with("Dockerfile", "# ENV OPENAI_BASE_URL=https://openrouter.ai/api/v1\n"), "openai"},
		{"dev image", with("Dockerfile.dev", "ENV OPENAI_BASE_URL=https://openrouter.ai/api/v1\n"), "openai"},
		{"downloads and commands", one("Dockerfile", "FROM ollama/ollama\nADD https://api.groq.com/openai/v1/models /m\nRUN curl https://api.openai.com/v1/models && OPENAI_BASE_URL=https://openrouter.ai/api/v1 make\n"), ""},
		{"key only", one("Dockerfile", "ENV ANTHROPIC_API_KEY=\n"), ""},
	})
}

// A key pasted where a model name goes must not reach a report: a name that
// does not look like a model is shown as its vendor prefix only.
func TestProxyConfigNeverPrintsUnknownName(t *testing.T) {
	secret := strings.Repeat("8Amd", 3) + strings.Repeat("9hGV", 3) // made up
	inv, all := scanTree(t, map[string]string{
		"litellm.yaml": "model_list:\n  - model_name: a\n    litellm_params:\n      model: anthropic/" + secret + "\n      api_key: " + secret + "x\n",
		"Dockerfile":   "ENV DB_PASSWORD " + secret + "\nENV OPENAI_BASE_URL=https://u:" + secret + "@openrouter.ai/api/v1 KEY=" + secret + "\n",
	})
	if strings.Contains(all, secret) {
		t.Error("the secret is in a report")
	}
	if len(inv.Providers) == 0 || !strings.Contains(all, "anthropic/...") {
		t.Error("Anthropic row lost")
	}
}

// One LiteLLM setting copies every request to a tracing vendor. On 488 public
// proxy configs (2026-12-28) that was the vendor we missed most.
func TestLiteLLMCallbacks(t *testing.T) {
	cfg := func(s string) map[string]string {
		return one("litellm_config.yaml", "model_list:\n  - model_name: a\n    litellm_params:\n      model: ollama/llama3\n      api_base: http://ollama:11434\nlitellm_settings:\n"+s)
	}
	py := func(s string) map[string]string {
		return one("app/llm.py", "import litellm\n"+s+"\nr = litellm.completion(model=\"groq/llama-3.3-70b-versatile\", messages=m)\n")
	}
	checkCalled(t, []calledCase{
		{"inline list", cfg("  success_callback: [\"langfuse\"]\n"), "langfuse,ollama"},
		{"block list", cfg("  callbacks:\n    - prometheus\n    - langsmith # traces\n    - 'braintrust'\n  drop_params: true\n"), "braintrust,langsmith,ollama"},
		{"block list at the key's own indent", cfg("  failure_callback:\n  - langfuse_otel\n  - s3\n"), "langfuse,ollama"},
		{"one name", cfg("  callbacks: opik\n"), "ollama,opik"},
		{"nothing hosted", cfg("  callbacks: [\"prometheus\", \"otel\", \"s3\"]\n  success_callback: []\n"), "ollama"},
		{"commented out", cfg("  # success_callback: [\"langfuse\"]\n"), "ollama"},
		{"own handler with a vendor in its name", cfg("  callbacks: my_langfuse.handler\n"), "ollama"},
		{"a callbacks key in another tool's file", one("jenkins.yaml", "callbacks: [\"langfuse\"]\n"), ""},
		{"python", py("litellm.success_callback = [\"langfuse\", \"lunary\"]"), "groq,langfuse,lunary"},
		{"python, several lines", py("litellm.callbacks = [\n    \"langsmith\",\n]"), "groq,langsmith"},
		{"python, append", py("litellm.success_callback.append(\"helicone\")"), "groq,helicone"},
		{"python, own function", py("litellm.success_callback = [track_cost]"), "groq"},
		{"params on one line", one("litellm.yaml", "model_list:\n  - {model_name: a, litellm_params: {model: vertex_ai/gemini-2.5-pro, vertex_project: p}}\n  - model_name: b\n    litellm_params: {model: \"anthropic/claude-haiku-4-5\"}\n  - litellm_params: {model: openai/gpt-4o, api_base: \"http://x\"}\n"), "anthropic,google-vertex"},
	})
}

// Gaps from our own prompt-copy test (2026-12-28): tracing switched off,
// a proxy named only by the base URL, and Sentry's new defaults.
// What an init can't prove stays "mentioned". Shapes from 59 public repos on
// the new SDKs (2026-12-28).
func TestSentryDefaultTiers(t *testing.T) {
	for _, c := range []struct{ name, args, want string }{
		{"rate with a fallback above 0", "traces_sample_rate=float(os.getenv(\"RATE\", \"0.2\")),", TierCalled},
		{"rate with a fallback of 0", "traces_sample_rate=float(os.getenv(\"RATE\", \"0.0\")),", ""},
		{"rate from a setting", "traces_sample_rate=settings.SENTRY_TRACES_SAMPLE_RATE,", TierMentioned},
		{"rate variable with a number in its name", "traces_sample_rate=cfg.rate2,", TierMentioned},
		{"sampler", "traces_sampler=pick,", TierMentioned},
		{"options from elsewhere", "traces_sample_rate=1.0,\n    **privacy,", TierMentioned},
		{"transactions pass a filter", "traces_sample_rate=1.0,\n    before_send_transaction=scrub,", TierMentioned},
		{"error filter only", "traces_sample_rate=1.0,\n    before_send=scrub,", TierCalled},
		{"integrations switched off", "traces_sample_rate=1.0,\n    disabled_integrations=[OpenAIIntegration],", TierMentioned},
		{"data collection set, prompts not mentioned", "traces_sample_rate=1.0,\n    data_collection={\n        \"user_info\": False,  # gen_ai stays\n        \"http_bodies\": [],\n    },", TierCalled},
		{"prompts switched off", "traces_sample_rate=1.0,\n    data_collection={\"user_info\": False, \"gen_ai\": {\"inputs\": False, \"outputs\": False}},", ""},
		{"data collection from elsewhere", "traces_sample_rate=1.0,\n    data_collection=SENTRY_DATA,", ""},
		{"data collection with a spread", "traces_sample_rate=1.0,\n    data_collection={**BASE, \"user_info\": False},", ""},
		{"no automatic integrations", "traces_sample_rate=1.0,\n    auto_enabling_integrations=False,", ""},
		{"no default integrations", "traces_sample_rate=1.0,\n    default_integrations=False,", ""},
		{"an option SDK 3 refuses", "traces_sample_rate=1.0,\n    send_default_pii=False,", ""},
	} {
		inv, _ := scanTree(t, map[string]string{"requirements.txt": "openai\nsentry-sdk==3.1.0\n",
			"app/llm.py":  "from openai import OpenAI\nr = OpenAI().chat.completions.create(model=\"gpt-4o\", messages=m)\n",
			"app/main.py": "import os, sentry_sdk\nsentry_sdk.init(\n    dsn=DSN,\n    " + c.args + "\n)\n"})
		if got := tierOf(inv, "sentry-ai"); got != c.want {
			t.Errorf("%s: tier %q, want %q", c.name, got, c.want)
		}
	}
	for _, opt := range []string{"...privacyOptions", "registerEsmLoaderHooks: { exclude: [/openai/] }", "integrations: (all) => all.filter(keep)", "integrations: function (all) { return all; }"} {
		inv, _ := scanTree(t, map[string]string{"package.json": "{\"dependencies\": {\"openai\": \"^6.0.0\", \"@sentry/nextjs\": \"^11.2.0\"}}\n",
			"src/llm.ts":              "import OpenAI from \"openai\";\nconst c = new OpenAI();\nawait c.chat.completions.create({ model: \"gpt-4o\", messages });\n",
			"sentry.server.config.ts": "import * as Sentry from \"@sentry/nextjs\";\nSentry.init({\n  dsn,\n  " + opt + ",\n  tracesSampleRate: 1,\n});\n"})
		if got := tierOf(inv, "sentry-ai"); got != TierMentioned {
			t.Errorf("js %s: tier %q", opt, got)
		}
	}
}

func TestQuietPromptCopies(t *testing.T) {
	const pyCall = "from openai import OpenAI\nclient = OpenAI()\nr = client.chat.completions.create(model=\"gpt-4o\", messages=m)\n"
	const jsCall = "import OpenAI from \"openai\";\nconst client = new OpenAI();\nconst r = await client.chat.completions.create({ model: \"gpt-4o\", messages });\n"
	with := func(call string, kv ...string) map[string]string {
		m := map[string]string{"app/llm.py": call}
		if call == jsCall {
			m = map[string]string{"src/llm.ts": call}
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	py := func(req, init string) map[string]string {
		return with(pyCall, "requirements.txt", "openai==2.1.0\n"+req+"\n", "app/main.py", "import sentry_sdk\n"+init+"\n")
	}
	js := func(ver, init string) map[string]string {
		return with(jsCall, "package.json", "{\n  \"dependencies\": {\n    \"openai\": \"^6.0.0\",\n    \"@sentry/node\": \""+ver+"\"\n  }\n}\n", "src/instrument.ts", "import * as Sentry from \"@sentry/node\";\n"+init+"\n")
	}
	const pyInit = "sentry_sdk.init(\n    dsn=DSN,\n    traces_sample_rate=0.2,\n)"
	const jsInit = "Sentry.init({\n  dsn,\n  tracesSampleRate: 0.2,\n});"
	checkCalled(t, []calledCase{
		{"langsmith on", with(pyCall, "docker-compose.yml", "services:\n  app:\n    environment:\n      LANGSMITH_TRACING: \"true\"\n"), "langsmith,openai"},
		{"langsmith off", with(pyCall, "docker-compose.yml", "services:\n  app:\n    environment:\n      LANGSMITH_TRACING: \"false\"\n      LANGSMITH_API_KEY: ${LANGSMITH_API_KEY}\n"), "openai"},
		{"langsmith off, list", with(pyCall, "docker-compose.yml", "services:\n  app:\n    environment:\n      - LANGCHAIN_TRACING_V2=false\n"), "openai"},
		{"langsmith off in kubernetes", with(pyCall, "k8s.yaml", "env:\n  - name: LANGSMITH_TRACING\n    value: \"false\"\n"), "openai"},
		{"langsmith off for one service only", with(pyCall, "docker-compose.yml", "services:\n  a:\n    environment:\n      LANGSMITH_TRACING: \"false\"\n  b:\n    environment:\n      LANGSMITH_TRACING: \"true\"\n"), "langsmith,openai"},
		{"langsmith off as a default", with(pyCall, "docker-compose.yml", "services:\n  app:\n    environment:\n      LANGSMITH_TRACING: ${LANGSMITH_TRACING:-false}\n      LANGSMITH_API_KEY: ${LANGSMITH_API_KEY}\n"), "langsmith,openai"},
		{"langsmith off in code", with(pyCall, "app/run.py", "import os\nos.environ[\"LANGSMITH_TRACING\"] = \"false\"\n"), "openai"},

		{"helicone base URL in compose", with(pyCall, "docker-compose.yml", "services:\n  app:\n    environment:\n      OPENAI_BASE_URL: https://oai.helicone.ai/v1\n"), "helicone,openai"},
		{"helicone base URL in a Dockerfile", with(pyCall, "Dockerfile", "FROM python\nENV OPENAI_BASE_URL=https://oai.helicone.ai/v1\n"), "helicone,openai"},
		{"helicone base URL in an env template", with(pyCall, ".env.example", "OPENAI_BASE_URL=https://oai.helicone.ai/v1\n"), "helicone,openai"},

		{"sentry python 3", py("sentry-sdk==3.1.0", pyInit), "openai,sentry-ai"},
		{"sentry python 3, extras", py("sentry-sdk[fastapi]>=3.0", pyInit), "openai,sentry-ai"},
		{"sentry python 2", py("sentry-sdk==2.78.0", pyInit), "openai"},
		{"sentry python, no version", py("sentry-sdk", pyInit), "openai"},
		{"sentry python below 3", py("sentry-sdk<3", pyInit), "openai"},
		{"sentry python 3, no tracing", py("sentry-sdk==3.1.0", "sentry_sdk.init(dsn=DSN)"), "openai"},
		{"sentry python 3, tracing 0", py("sentry-sdk==3.1.0", "sentry_sdk.init(dsn=DSN, traces_sample_rate=0.0)"), "openai"},
		{"sentry python 3, turned off", py("sentry-sdk==3.1.0", "sentry_sdk.init(dsn=DSN, traces_sample_rate=1.0, data_collection={\"gen_ai\": {\"inputs\": False, \"outputs\": False}})"), "openai"},
		{"sentry python 3, no AI SDK", map[string]string{"requirements.txt": "sentry-sdk==3.1.0\n", "app/main.py": "import sentry_sdk\n" + pyInit + "\n"}, ""},
		{"sentry node 11", js("^11.2.0", jsInit), "openai,sentry-ai"},
		{"sentry node 10", js("^10.78.2", jsInit), "openai"},
		{"sentry node 11, no tracing", js("^11.2.0", "Sentry.init({ dsn });"), "openai"},
		{"sentry node 11, turned off", js("^11.2.0", "Sentry.init({ dsn, tracesSampleRate: 1, dataCollection: { genAI: { inputs: false, outputs: false } } });"), "openai"},
		{"sentry node 11, browser config only", with(jsCall, "package.json", "{\"dependencies\": {\"openai\": \"^6.0.0\", \"@sentry/nextjs\": \"^11.2.0\"}}\n", "sentry.client.config.ts", "import * as Sentry from \"@sentry/nextjs\";\n"+jsInit+"\n"), "openai"},
		{"sentry python 3, google's old library", map[string]string{"requirements.txt": "sentry-sdk==3.1.0\n", "app/main.py": "import sentry_sdk\n" + pyInit + "\n", "app/g.py": "import google.generativeai as genai\nm = genai.GenerativeModel(\"gemini-1.5-pro\")\nr = m.generate_content(q)\n"}, "google-gemini"},
		{"sentry in pyproject", with(pyCall, "pyproject.toml", "[project]\ndependencies = [\n  \"openai>=2\",\n  \"sentry-sdk>=3.0\",\n]\n", "app/main.py", "import sentry_sdk\n"+pyInit+"\n"), "openai,sentry-ai"},
		{"sentry node 11 beside a python AI app", with(pyCall, "requirements.txt", "openai\n", "web/package.json", "{\"dependencies\": {\"@sentry/node\": \"^11.2.0\"}}\n", "web/i.ts", "import * as Sentry from \"@sentry/node\";\n"+jsInit+"\n"), "openai"},
	})
}

// A tracing vendor's own setting for leaving the prompt out. Which values each
// SDK accepts was checked by running it (lab/tracing-test, 2026-12-28).
func TestTraceTextSettings(t *testing.T) {
	const call = "from openai import OpenAI\nclient = OpenAI()\nr = client.chat.completions.create(model=\"gpt-4o\", messages=m)\n"
	const compose = "services:\n  app:\n    environment:\n"
	ls := func(kv ...string) map[string]string {
		m := map[string]string{"app/llm.py": call, "app/t.py": "from langsmith import traceable\n\n@traceable\ndef f(q):\n    return q\n"}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	py := func(src string) map[string]string { return map[string]string{"app/llm.py": call, "app/t.py": src} }
	ts := func(src string) map[string]string { return map[string]string{"app/llm.py": call, "src/t.ts": src} }
	for _, c := range []struct {
		name  string
		files map[string]string
		id    string
		want  string // the vendor's flags; "none" = the vendor is not listed
	}{
		{"langsmith both", ls("docker-compose.yml", compose+"      LANGSMITH_HIDE_INPUTS: \"true\"\n      LANGSMITH_HIDE_OUTPUTS: \"true\"\n"), "langsmith", "trace-inputs-hidden,trace-outputs-hidden"},
		{"langsmith inputs only, list", ls("docker-compose.yml", compose+"      - LANGCHAIN_HIDE_INPUTS=true\n"), "langsmith", "trace-inputs-hidden"},
		{"langsmith kubernetes", ls("k8s.yaml", "env:\n  - name: LANGSMITH_HIDE_INPUTS\n    value: \"true\"\n"), "langsmith", "trace-inputs-hidden"},
		{"langsmith in code", ls("app/run.py", "import os\nos.environ[\"LANGSMITH_HIDE_OUTPUTS\"] = \"true\"\n"), "langsmith", "trace-outputs-hidden"},
		{"langsmith True is ignored by the SDK", ls("Dockerfile", "FROM python\nENV LANGSMITH_HIDE_INPUTS=True\n"), "langsmith", "trace-hide-ignored"},
		{"langsmith 1 is ignored by the SDK", ls("app/run.py", "import os\nos.environ[\"LANGSMITH_HIDE_INPUTS\"] = \"1\"\n"), "langsmith", "trace-hide-ignored"},
		{"langsmith, a YAML boolean becomes true", ls("docker-compose.yml", compose+"      LANGSMITH_HIDE_INPUTS: True\n"), "langsmith", "trace-inputs-hidden"},
		{"langsmith from a condition", ls("app/run.py", "import os\nos.environ[\"LANGSMITH_HIDE_INPUTS\"] = \"true\" if hide else \"false\"\n"), "langsmith", ""},
		{"langsmith setdefault", ls("app/run.py", "import os\nos.environ.setdefault(\"LANGCHAIN_HIDE_INPUTS\", \"true\")\n"), "langsmith", "trace-inputs-hidden"},
		{"langsmith read with a default", ls("app/run.py", "import os\nhide = os.environ.get(\"LANGCHAIN_HIDE_INPUTS\", \"true\")\n"), "langsmith", ""},
		{"langsmith defaults dict", ls("app/run.py", "ENV = {\n    \"LANGSMITH_HIDE_INPUTS\": \"true\",\n}\n"), "langsmith", "trace-inputs-hidden"},
		{"langsmith render.yaml", ls("render.yaml", "services:\n  - type: web\n    envVars:\n      - key: LANGSMITH_HIDE_INPUTS\n        value: \"true\"\n"), "langsmith", "trace-inputs-hidden"},
		{"langsmith false", ls("docker-compose.yml", compose+"      LANGSMITH_HIDE_INPUTS: \"false\"\n"), "langsmith", ""},
		{"langsmith from outside", ls("docker-compose.yml", compose+"      LANGSMITH_HIDE_INPUTS: ${LANGSMITH_HIDE_INPUTS:-true}\n"), "langsmith", ""},
		{"langsmith env template", ls(".env.example", "LANGSMITH_HIDE_INPUTS=true\n"), "langsmith", ""},
		{"langsmith True in an env template", ls(".env.example", "LANGSMITH_HIDE_INPUTS=True\n"), "langsmith", "trace-hide-ignored"},
		{"langsmith yes is ignored by the SDK", ls("Dockerfile", "FROM python\nENV LANGSMITH_HIDE_INPUTS=yes\n"), "langsmith", "trace-hide-ignored"},
		{"langsmith production env file", ls(".env.production", "LANGSMITH_HIDE_INPUTS=true\nLANGSMITH_HIDE_OUTPUTS=TRUE\n"), "langsmith", "trace-hide-ignored,trace-inputs-hidden"},
		{"langsmith quoted in an env file", ls("deploy/prod.env", "export LANGSMITH_HIDE_INPUTS=\"true\"\n"), "langsmith", "trace-inputs-hidden"},
		{"langsmith in a developer's own .env", ls(".env", "LANGSMITH_HIDE_INPUTS=True\n"), "langsmith", ""},
		{"langsmith in a help text", ls("app/run.py", "print(\"set LANGSMITH_HIDE_INPUTS=true to hide prompts\")\n"), "langsmith", ""},
		{"langsmith compared", ls("app/run.py", "import os\nhidden = os.environ[\"LANGSMITH_HIDE_INPUTS\"] == \"true\"\n"), "langsmith", ""},
		{"langsmith commented out", ls("Dockerfile", "FROM python\n# ENV LANGSMITH_HIDE_INPUTS=true\n"), "langsmith", ""},
		{"langsmith from the environment only", map[string]string{"app/llm.py": call, "docker-compose.yml": compose + "      LANGSMITH_TRACING: \"true\"\n      LANGSMITH_HIDE_INPUTS: \"true\"\n"}, "langsmith", "trace-inputs-hidden"},
		{"a setting alone lists nobody", map[string]string{"app/llm.py": call, "docker-compose.yml": compose + "      LANGSMITH_HIDE_INPUTS: \"true\"\n"}, "langsmith", "none"},

		{"phoenix", map[string]string{"app/llm.py": call, "app/t.py": "import os\nfrom phoenix.otel import register\nos.environ[\"OPENINFERENCE_HIDE_INPUTS\"] = \"True\"\nregister(endpoint=E)\n"}, "arize-phoenix", "trace-inputs-hidden"},
		{"phoenix 1 is ignored by the SDK", map[string]string{"app/llm.py": call, "app/t.py": "import os\nfrom phoenix.otel import register\nos.environ[\"OPENINFERENCE_HIDE_INPUTS\"] = \"1\"\nregister(endpoint=E)\n"}, "arize-phoenix", "trace-hide-ignored"},
		{"traceloop", py("import os\nfrom traceloop.sdk import Traceloop\nos.environ[\"TRACELOOP_TRACE_CONTENT\"] = \"false\"\nTraceloop.init()\n"), "traceloop", "trace-inputs-hidden,trace-outputs-hidden"},
		{"traceloop on", py("import os\nfrom traceloop.sdk import Traceloop\nos.environ[\"TRACELOOP_TRACE_CONTENT\"] = \"true\"\nTraceloop.init()\n"), "traceloop", ""},

		{"posthog python", py("from posthog import Posthog\nfrom posthog.ai.openai import OpenAI\nph = Posthog(\"k\", privacy_mode=True)\nc = OpenAI(posthog_client=ph)\n"), "posthog-ai", "trace-inputs-hidden,trace-outputs-hidden"},
		{"posthog js", ts("import { PostHog } from \"posthog-node\";\nimport { OpenAI } from \"@posthog/ai\";\nconst ph = new PostHog(k, {\n  privacyMode: true,\n});\nconst c = new OpenAI({ posthog: ph });\n"), "posthog-ai", "trace-inputs-hidden,trace-outputs-hidden"},
		{"posthog off", py("from posthog import Posthog\nfrom posthog.ai.openai import OpenAI\nph = Posthog(\"k\", privacy_mode=False)\nc = OpenAI(posthog_client=ph)\n"), "posthog-ai", ""},

		{"langfuse mask", py("from langfuse import Langfuse\nlf = Langfuse(\n    mask=scrub,\n)\n"), "langfuse", "trace-mask"},
		{"langfuse no mask", py("from langfuse import Langfuse\nlf = Langfuse(mask=None)\n"), "langfuse", ""},
		{"langfuse mask js", ts("import { LangfuseSpanProcessor } from \"@langfuse/otel\";\nconst p = new LangfuseSpanProcessor({ mask: ({ data }) => scrub(data) });\n"), "langfuse", "trace-mask"},
		{"braintrust mask", py("import braintrust\nbraintrust.init_logger(project=\"p\")\nbraintrust.set_masking_function(scrub)\n"), "braintrust", "trace-mask"},
		{"opik anonymizer", py("import opik\nopik.hooks.add_anonymizer(a)\n" + "@opik.track\ndef f(q):\n    return q\n"), "opik", "trace-mask"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			got := "none"
			for _, p := range inv.Providers {
				if p.ID == c.id {
					fl := append([]string(nil), p.Flags...)
					sort.Strings(fl)
					got = strings.Join(fl, ",")
				}
			}
			if got != c.want {
				t.Errorf("flags %q, want %q", got, c.want)
			}
		})
	}
}

// Deepgram trains on every request that does not carry mip_opt_out=true
// (developers.deepgram.com/trust-security/your-data, read 2026-12-28).
func TestDeepgramTrainingOptOut(t *testing.T) {
	const py = "from deepgram import DeepgramClient\n\ndg = DeepgramClient()\n"
	const js = "const r = await fetch(`https://api.deepgram.com/v1/listen?model=nova-3%s`, { method: 'POST', headers: { Authorization: `Token ${process.env.DEEPGRAM_API_KEY}` }, body })\n"
	for _, c := range []struct {
		name, file, src string
		want            string // "none" = Deepgram is not a subprocessor row with a training flag
	}{
		{"not set", "app/stt.py", py + "r = dg.listen.v1.media.transcribe_file(request=b, model=\"nova-3\")\n", "train-default"},
		{"keyword", "app/stt.py", py + "r = dg.listen.v1.media.transcribe_file(request=b, model=\"nova-3\", mip_opt_out=True)\n", "train-opt-out"},
		{"string in a dict", "app/stt.py", py + "r = dg.listen.v1.media.transcribe_file(request=b, request_options={\"additional_query_parameters\": {\"mip_opt_out\": \"true\"}})\n", "train-opt-out"},
		{"set by key", "app/stt.py", py + "params[\"mip_opt_out\"] = \"true\"\nr = dg.listen.v1.media.transcribe_file(request=b, **params)\n", "train-opt-out"},
		{"false is the default", "app/stt.py", py + "r = dg.listen.v1.media.transcribe_file(request=b, mip_opt_out=False)\n", "train-default"},
		{"from a setting", "app/stt.py", py + "r = dg.listen.v1.media.transcribe_file(request=b, mip_opt_out=settings.optout)\n", "train-opt-out-var"},
		{"in a comment", "app/stt.py", py + "# mip_opt_out=True\nr = dg.listen.v1.media.transcribe_file(request=b)\n", "train-default"},
		{"address", "src/stt.ts", strings.Replace(js, "%s", "&mip_opt_out=true", 1), "train-opt-out"},
		{"address without it", "src/stt.ts", strings.Replace(js, "%s", "", 1), "train-default"},
		{"address from a variable", "src/stt.ts", strings.Replace(js, "%s", "&mip_opt_out=${out}", 1), "train-opt-out-var"},
		{"query builder", "src/stt.ts", "q.set('mip_opt_out', 'true');\n" + strings.Replace(js, "%s", "&${q}", 1), "train-opt-out"},
		{"ai sdk", "src/stt.ts", "import { deepgram } from '@ai-sdk/deepgram';\nimport { experimental_transcribe as transcribe } from 'ai';\nconst r = await transcribe({ model: deepgram.transcription('nova-3'), audio, providerOptions: { deepgram: { mipOptOut: true } } });\n", "train-opt-out"},
		{"only a type", "src/stt.ts", "interface O {\n  mip_opt_out?: boolean;\n}\n" + strings.Replace(js, "%s", "", 1), "train-default"},
		{"no deepgram", "app/x.py", "from openai import OpenAI\nc = OpenAI()\nr = c.responses.create(model=\"gpt-4o\", input=q, mip_opt_out=True)\n", "none"},
		{"only a mention", "app/x.py", "import os\nfrom openai import OpenAI\nc = OpenAI()\nk = os.environ[\"DEEPGRAM_API_KEY\"]\nr = c.responses.create(model=\"gpt-4o\", input=q)\n", "none"},
	} {
		t.Run(c.name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			got := "none"
			for _, p := range inv.Providers {
				for _, f := range p.Flags {
					if strings.HasPrefix(f, "train-") {
						got = f
					}
				}
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
	inv, _ := scanTree(t, map[string]string{"app/stt.py": py, "tests/test_stt.py": "def test_x():\n    call(mip_opt_out=True)\n"})
	for _, p := range inv.Providers {
		if p.ID == "deepgram" && strings.Join(p.Flags, ",") != "train-default" {
			t.Errorf("a test's setting counts: %v", p.Flags)
		}
	}
	var b strings.Builder
	if err := WriteQuestionnaire(&b, inv); err != nil || !strings.Contains(b.String(), "mip_opt_out") {
		t.Errorf("AI-21 does not name the setting: %v", err)
	}
}

// An address kept in a class constant and read through self, this, cls or the
// class name is sent like a module constant (AndyShaman/Soroka's Deepgram
// client, 12-28).
func TestClassConstantAddress(t *testing.T) {
	const cls = "import httpx\nimport requests\n\nclass C:\n    BASE = \"https://api.deepgram.com/v1\"\n\n    def t(self, b):\n"
	const ts = "class C {\n  private readonly base = \"https://api.deepgram.com/v1\";\n  static BASE = \"https://api.deepgram.com/v1\";\n  async t(b: Buffer) {\n"
	for name, c := range map[string]struct {
		file, src, tier string
	}{
		"self f-string":      {"app/c.py", cls + "        return requests.post(f\"{self.BASE}/listen\", data=b)\n", TierCalled},
		"self on its line":   {"app/c.py", cls + "        with httpx.Client() as client:\n            return client.post(\n                f\"{self.BASE}/listen\",\n                content=b,\n            )\n", TierCalled},
		"self plus":          {"app/c.py", cls + "        return requests.post(self.BASE + \"/listen\", data=b)\n", TierCalled},
		"class name":         {"app/c.py", cls + "        return requests.post(f\"{C.BASE}/listen\", data=b)\n", TierCalled},
		"cls":                {"app/c.py", cls + "        return requests.post(f\"{cls.BASE}/listen\", data=b)\n", TierCalled},
		"through a local":    {"app/c.py", cls + "        url = self.BASE\n        return requests.post(url, data=b)\n", TierCalled},
		"this":               {"src/c.ts", ts + "    return fetch(`${this.base}/listen`, { method: \"POST\", body: b });\n  }\n}\n", TierCalled},
		"static":             {"src/c.ts", ts + "    return fetch(C.BASE + \"/listen\", { method: \"POST\", body: b });\n  }\n}\n", TierCalled},
		"another object's":   {"app/c.py", cls + "        return requests.post(f\"{other.BASE}/listen\", data=b)\n", TierMentioned},
		"only printed":       {"app/c.py", cls + "        print(f\"{self.BASE}/listen\")\n", TierMentioned},
		"only a dict lookup": {"app/c.py", cls + "        return seen.get(self.BASE)\n", TierMentioned},
	} {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			wantTiers(t, inv, map[string]string{"deepgram": c.tier})
		})
	}
}

// An address defined or built in one file and requested in another that
// imports it (autonomous-ai/openharness's deepgramListenUrl, 12-28).
func TestAddressFromAnotherFile(t *testing.T) {
	const u = "https://api.deepgram.com/v1/listen"
	const tsConst = "export const DG = \"" + u + "\";\n"
	const tsFn = "export function dgUrl(p: string): string {\n  return `" + u + "?${p}`;\n}\n"
	const post = "export async function t(b: Buffer) {\n  return fetch(%s, { method: \"POST\", body: b });\n}\n"
	send := func(imp, arg string) string { return imp + "\n" + strings.Replace(post, "%s", arg, 1) }
	const pyFn = "def dg(p):\n    return f\"" + u + "?{p}\"\n"
	pySend := func(imp, arg string) string {
		return "import requests\n" + imp + "\n\ndef t(b):\n    return requests.post(" + arg + ", data=b)\n"
	}
	goSend := func(imp, arg string) string {
		return "package b\n\nimport (\n\t\"net/http\"\n" + imp + ")\n\nfunc t(b io.Reader) {\n\thttp.Post(" + arg + ", \"audio/wav\", b)\n}\n"
	}
	for name, c := range map[string]struct {
		files map[string]string
		tier  string
	}{
		"ts constant":            {map[string]string{"src/url.ts": tsConst, "src/b.ts": send(`import { DG } from "./url";`, "DG")}, TierCalled},
		"ts constant, .js path":  {map[string]string{"src/url.ts": tsConst, "src/b.ts": send(`import { DG } from "./url.js";`, "DG")}, TierCalled},
		"ts constant, alias":     {map[string]string{"src/url.ts": tsConst, "src/b.ts": send(`import { DG as X } from "@/url";`, "`${X}?a=1`")}, TierCalled},
		"ts namespace":           {map[string]string{"src/url.ts": tsConst, "src/b.ts": send(`import * as urls from "./url";`, "urls.DG")}, TierCalled},
		"ts list on lines":       {map[string]string{"src/url.ts": tsConst, "src/b.ts": send("import {\n  other,\n  DG,\n} from \"./url\";", "DG")}, TierCalled},
		"ts require":             {map[string]string{"src/url.js": "const DG = \"" + u + "\";\nmodule.exports = { DG };\n", "src/b.js": send(`const { DG } = require("./url");`, "DG")}, TierCalled},
		"ts folder index":        {map[string]string{"src/url/index.ts": tsConst, "src/b.ts": send(`import { DG } from "./url";`, "DG")}, TierCalled},
		"ts function":            {map[string]string{"src/url.ts": tsFn, "src/b.ts": send(`import { dgUrl } from "./url";`, `dgUrl("x")`)}, TierCalled},
		"ts function, local":     {map[string]string{"src/url.ts": tsFn, "src/b.ts": "import { dgUrl } from \"./url\";\nexport async function t(b: Buffer) {\n  const url = dgUrl(\"x\");\n  return fetch(url, { method: \"POST\", body: b });\n}\n"}, TierCalled},
		"ts arrow":               {map[string]string{"src/url.ts": "export const dgUrl = (p: string) => `" + u + "?${p}`;\n", "src/b.ts": send(`import { dgUrl } from "./url";`, `dgUrl("x")`)}, TierCalled},
		"py constant":            {map[string]string{"app/config.py": "DG = \"" + u + "\"\n", "app/b.py": pySend("from app.config import DG", "DG")}, TierCalled},
		"py relative, in lines":  {map[string]string{"app/config.py": "DG = \"" + u + "\"\n", "app/b.py": pySend("from .config import (\n    A,\n    DG,\n)", "DG")}, TierCalled},
		"py module":              {map[string]string{"app/config.py": "DG = \"" + u + "\"\n", "app/b.py": pySend("from app import config", "config.DG")}, TierCalled},
		"py function":            {map[string]string{"app/config.py": pyFn, "app/b.py": pySend("from app.config import dg", `dg("x")`)}, TierCalled},
		"go same package":        {map[string]string{"b/url.go": "package b\n\nconst dg = \"" + u + "\"\n", "b/b.go": goSend("", "dg")}, TierCalled},
		"go other package":       {map[string]string{"cfg/url.go": "package cfg\n\nconst DG = \"" + u + "\"\n", "b/b.go": goSend("\t\"example.com/x/cfg\"\n", "cfg.DG")}, TierCalled},
		"go const block":         {map[string]string{"b/url.go": "package b\n\nconst (\n\ta  = 1\n\tdg = \"" + u + "\"\n)\n", "b/b.go": goSend("", "dg")}, TierCalled},
		"go local variable":      {map[string]string{"b/url.go": "package b\n\nfunc x() {\n\ttgt := \"" + u + "\"\n\tprintln(tgt)\n}\n", "b/b.go": goSend("", "tgt")}, TierMentioned},
		"ts value on next line":  {map[string]string{"src/url.ts": "export const DG =\n  \"" + u + "\";\n", "src/b.ts": send(`import { DG } from "./url";`, "DG")}, TierCalled},
		"only printed":           {map[string]string{"src/url.ts": tsConst, "src/b.ts": "import { DG } from \"./url\";\nconsole.log(DG);\n"}, TierMentioned},
		"never imported":         {map[string]string{"src/url.ts": tsConst, "src/b.ts": send(`const DG = process.env.X;`, "DG")}, TierMentioned},
		"same name, other file":  {map[string]string{"src/url.ts": tsConst, "src/b.ts": send(`import { DG } from "./other";`, "DG")}, TierMentioned},
		"sent only by a script":  {map[string]string{"src/url.ts": tsConst, "scripts/b.ts": send(`import { DG } from "../src/url";`, "DG")}, TierMentioned},
		"commented out":          {map[string]string{"src/url.ts": tsConst, "src/b.ts": "import { DG } from \"./url\";\n// fetch(DG)\n"}, TierMentioned},
		"model list, still none": {map[string]string{"src/url.ts": "export const DG = \"https://api.openai.com/v1/models\";\n", "src/b.ts": send(`import { DG } from "./url";`, "DG")}, ""},
		"go, another package":    {map[string]string{"a/url.go": "package a\n\nconst dg = \"" + u + "\"\n", "b/b.go": goSend("", "dg")}, TierMentioned},
	} {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, c.files)
			if c.tier == "" {
				notCalled(t, inv, "openai")
				return
			}
			wantTiers(t, inv, map[string]string{"deepgram": c.tier})
		})
	}
}

// A zero-retention setting belongs to the vendor that reads it. OpenAI and
// Anthropic have no such request option, so a Firecrawl, OpenRouter or AI
// Gateway setting in the same file must not be reported as theirs.
func TestZeroRetentionSettingOwner(t *testing.T) {
	const ts = "import OpenAI from \"openai\";\nconst openai = new OpenAI();\nconst r = await openai.chat.completions.create({ model: \"gpt-4o\", messages });\n"
	const py = "import os\nfrom openai import OpenAI\noai = OpenAI()\nr = oai.chat.completions.create(model=\"gpt-4o\", messages=m)\n"
	const orFetch = "const q = await fetch(\"https://openrouter.ai/api/v1/chat/completions\", { method: \"POST\", headers: h, body: JSON.stringify({ model: \"x/y\", messages, provider: {\n  %s\n} }) });\n"
	for name, c := range map[string]struct{ file, src, want string }{
		"firecrawl js":    {"src/a.ts", ts + "import Firecrawl from \"@mendable/firecrawl-js\";\nconst fc = new Firecrawl({ apiKey: k });\nconst d = await fc.scrape(url, {\n  formats: [\"markdown\"],\n  zeroDataRetention: true,\n});\n", "firecrawl"},
		"firecrawl py":    {"app/a.py", py + "from firecrawl import Firecrawl\nfc = Firecrawl(api_key=K)\nd = fc.scrape(url, zero_data_retention=True)\n", "firecrawl"},
		"ai gateway":      {"src/a.ts", ts + "import { generateText } from \"ai\";\nimport { gateway } from \"@ai-sdk/gateway\";\nconst g = await generateText({ model: gateway(\"anthropic/claude-sonnet-4.5\"), prompt: p, providerOptions: { gateway: { zeroDataRetention: true } } });\n", "vercel-ai-gateway"},
		"openrouter zdr":  {"src/a.ts", ts + strings.Replace(orFetch, "%s", "zdr: true,", 1), "openrouter"},
		"openrouter deny": {"src/a.ts", ts + strings.Replace(orFetch, "%s", "data_collection: \"deny\",", 1), "openrouter"},
		"openrouter py":   {"app/a.py", py + "orc = OpenAI(base_url=\"https://openrouter.ai/api/v1\", api_key=K)\nq = orc.chat.completions.create(model=\"x/y\", messages=m, extra_body={\"provider\": {\"zdr\": True}})\n", "openrouter"},
		"openrouter only": {"app/a.py", "from openai import OpenAI\norc = OpenAI(base_url=\"https://openrouter.ai/api/v1\", api_key=K)\nq = orc.chat.completions.create(model=\"x/y\", messages=m, extra_body={\"provider\": {\"zdr\": True}})\n", "openrouter"},
		"own plan field":  {"src/a.ts", ts + "export const customer = { plan: \"x\", zeroDataRetention: true };\n", ""},
		"own model table": {"src/a.ts", ts + "export const M = [\n  { id: \"gpt-4o\", zdr: true },\n];\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{c.file: c.src})
			var got []string
			for _, p := range inv.Providers {
				if contains(p.Flags, "zdr-requested") {
					got = append(got, p.ID)
				}
			}
			if strings.Join(got, ",") != c.want {
				t.Errorf("zero retention credited to %v, want %q", got, c.want)
			}
		})
	}
}

// The Vercel AI SDK, any model behind it: Sentry 11 records its calls unless
// the call opts out. Run on ai 5.0.304, 6.0.352 and 7.1.21 with @sentry/node
// 11.29.0 (2026-12-28).
func TestSentryRecordsAISDKCalls(t *testing.T) {
	const gw, bedrock, openai = `"openai/gpt-5"`, `bedrock("anthropic.claude-sonnet-4-5")`, `openai("gpt-4o")`
	call := func(model, opts string) string {
		imp := map[string]string{bedrock: "import { bedrock } from \"@ai-sdk/amazon-bedrock\";\n", openai: "import { openai } from \"@ai-sdk/openai\";\n"}[model]
		return "import { generateText } from \"ai\";\n" + imp + "export const r = await generateText({\n  model: " + model + ",\n  prompt: q,\n" + opts + "});\n"
	}
	const off = "  experimental_telemetry: { isEnabled: true, recordInputs: false, recordOutputs: false },\n"
	for _, c := range []struct{ name, sentry, file, src, want string }{
		{"gateway string", "^11.2.0", "src/llm.ts", call(gw, ""), TierCalled},
		{"bedrock", "^11.2.0", "src/llm.ts", call(bedrock, ""), TierCalled},
		{"openai", "^11.2.0", "src/llm.ts", call(openai, ""), TierCalled},
		{"telemetry on", "^11.2.0", "src/llm.ts", call(bedrock, "  telemetry: { isEnabled: true },\n"), TierCalled},
		{"answers still go", "^11.2.0", "src/llm.ts", call(openai, "  experimental_telemetry: { recordInputs: false },\n"), TierCalled},
		{"text left out", "^11.2.0", "src/llm.ts", call(bedrock, off), ""},
		{"text left out, openai", "^11.2.0", "src/llm.ts", call(openai, off), ""},
		{"telemetry off", "^11.2.0", "src/llm.ts", call(openai, "  experimental_telemetry: { isEnabled: false },\n"), ""},
		{"telemetry from elsewhere", "^11.2.0", "src/llm.ts", call(openai, "  experimental_telemetry: aiTelemetry,\n"), TierMentioned},
		{"one call of two opts out", "^11.2.0", "src/llm.ts", call(openai, off) + "await generateText({ model: openai(\"gpt-4o\"), prompt: q });\n", TierCalled},
		{"old Sentry", "^10.2.0", "src/llm.ts", call(bedrock, ""), ""},
		{"only a test calls it", "^11.2.0", "src/llm.test.ts", call(bedrock, ""), ""},
		{"types only", "^11.2.0", "src/ui.ts", "import type { UIMessage } from \"ai\";\nexport type M = UIMessage;\n", ""},
		{"embeddings only", "^11.2.0", "src/llm.ts", "import { embed } from \"ai\";\nawait embed({ model: \"openai/text-embedding-3-small\", value: q });\n", ""},
	} {
		inv, _ := scanTree(t, map[string]string{"package.json": "{\"dependencies\": {\"ai\": \"^6.0.0\", \"@sentry/node\": \"" + c.sentry + "\"}}\n",
			c.file: c.src, "src/instrument.ts": "import * as Sentry from \"@sentry/node\";\nSentry.init({ dsn, tracesSampleRate: 1 });\n"})
		if got := tierOf(inv, "sentry-ai"); got != c.want {
			t.Errorf("%s: tier %q, want %q", c.name, got, c.want)
		}
	}
}

// Setting dataCollection for something else leaves prompt recording on. Run on
// @sentry/node 11.29.0 (2026-12-28); shapes from public repos.
func TestSentryDataCollectionWithoutGenAI(t *testing.T) {
	for _, c := range []struct{ name, file, opts, want string }{
		{"setup template, all commented out", "sentry.server.config.ts", "dataCollection: {\n    // userInfo: false,\n    // httpBodies: [],\n    // genAI: { inputs: false, outputs: false },\n  },", TierCalled},
		{"bodies only", "sentry.server.config.ts", "dataCollection: {\n    // Prompts stay out of Sentry.\n    httpBodies: [],\n  },", TierCalled},
		{"nested objects", "sentry.server.config.ts", "dataCollection: { userInfo: false, cookies: { deny: [\"a\"] } },", TierCalled},
		{"link in a comment", "sentry.server.config.ts", "// https://docs.sentry.io/options/#dataCollection", TierCalled},
		{"genAI off", "sentry.server.config.ts", "dataCollection: { userInfo: false, genAI: { inputs: false, outputs: false } },", ""},
		{"set elsewhere", "sentry.server.config.ts", "dataCollection: SHARED,", ""},
		{"shorthand", "sentry.server.config.ts", "dataCollection,", ""},
		{"spread inside", "sentry.server.config.ts", "dataCollection: { ...SHARED, userInfo: false },", ""},
		{"edge runtime is not traced", "sentry.edge.config.ts", "", ""},
		{"the browser's SDK", "web/src/monitoring.ts", "", ""},
	} {
		pkg := "@sentry/nextjs"
		if strings.HasPrefix(c.file, "web/") {
			pkg = "@sentry/react"
		}
		inv, _ := scanTree(t, map[string]string{"package.json": "{\"dependencies\": {\"openai\": \"^6.0.0\", \"@sentry/nextjs\": \"^11.2.0\"}}\n",
			"src/llm.ts": "import OpenAI from \"openai\";\nconst c = new OpenAI();\nawait c.chat.completions.create({ model: \"gpt-4o\", messages });\n",
			c.file:       "import * as Sentry from \"" + pkg + "\";\nSentry.init({\n  dsn,\n  tracesSampleRate: 1,\n  " + c.opts + "\n});\n"})
		if got := tierOf(inv, "sentry-ai"); got != c.want {
			t.Errorf("%s: tier %q, want %q", c.name, got, c.want)
		}
	}
}
