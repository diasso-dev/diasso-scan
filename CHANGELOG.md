# Changelog

All notable changes to Diasso Scan, called ai-inventory before v0.4.0. Versions follow [semantic versioning](https://semver.org).

## Unreleased

## v0.5.50 (2027-01-02)

- If your C, C++ or Arduino code takes a few steps to get to the AI vendor's address, you see the vendor as called now, with the end dates of its models. Before, we only said the address is in the file. It works when the address is written into a buffer with `snprintf`, set as `.url` in an ESP-IDF config, returned by a function like `getEndpoint()`, or handed to your own helper, also over several lines. Gemini addresses with the model in the middle, like `models/%s:generateContent`, count too.
- If you use CrewAI or DSPy and your model is the default of a setting in another file, like `default_llm_model: str = "anthropic/claude-sonnet-4-5-20250929"`, you see the vendor, the model and its end date now. Before, we only did this when LiteLLM was in the repo too, and CrewAI doesn't always bring it. If your app also sends to a router like OpenRouter, the model stays a mention, because we can't tell who gets it.
- If you call StepFun, you see the names of its models now, and which ones are gone. `step-2-mini`, `step-1-8k`, `step-3` and six more have been off since July 8. Its image API went on October 10, so for images a new name doesn't help, and the note says that. Some voice models were due to stop on December 24 and 31. If another company runs the model for you, you don't get this note. `end-date` and the MCP server know these models too.
- If your app keeps the price of a model it no longer uses, like `'gpt-4o': { input: 2.5, output: 10 }`, that row gives no end date now. Before, `lint` and the weekly check warned about it. In LibreChat that was 40 lines of its price table. If the name is also set somewhere, you still get the date. A row with a label or token limits keeps its date, because that is often the list people choose from. So does a price that is spread over several lines.
- If your app keeps a list of models that stop, to warn the people who still use one, those rows give no end date now. It works for rows like `Retirement("gpt-4o", JAN_14, "gpt-6-luna")`, and for Kotlin lists like `val RETIRED_MODELS = setOf("gpt-4o")`. Before, `lint` and the weekly check warned about each row. In one Android keyboard app that was 28 of 30 warnings. If the name is also set somewhere, you still get the date.

## v0.5.49 (2027-01-02)

- C, C++ and Arduino code is read now. Before, we skipped those files and said there were no AI calls. If your ESP32 talks to OpenAI, you see the vendor, the model and its end date, also when the whole request is one long string like `"{\"model\": \"gpt-4o-mini\"}"`. It works with the OpenAI-ESP32 library too. In big C++ projects a scan takes longer than before, for DuckDB 21 seconds and not 7.
- If your Java, Kotlin, Go, PHP or Swift code writes the whole request as text, like `"{\"model\": \"gpt-4o\"}"`, you get the model and its end date now. Before, we only named the vendor.
- Models and keys in `.hocon` files count now, as in the agent networks of neuro-san.
- If your code reads web pages through Bright Data, the scan names it now. It knows the Python and Node packages and the address. Thanks to nikhiljangid120.
- If you turn PDFs into text with Datalab, the scan names it now. It knows the Python package and the address. Thanks to Kswami3.
- If your code gives web tasks to Skyvern, the scan names it now. It knows the Python and Node packages and the address. The same package can talk to a server you run yourself, and the row says so. Thanks to isMeeet.
- If you check recordings for deepfakes with Resemble AI, the scan names it now. Their open tool resemble-enhance runs on your own machine and gives no row. Thanks to isMeeet.
- If your app talks to people with an Ultravox voice agent, the scan names it now. It knows the JavaScript and Python clients and the address. If you run their open model yourself, you don't get a row. Thanks to gravion-ux.
- If your code searches the web with Valyu, the scan names it now. It knows the Python and Node packages, the tools for the AI SDK and the address. Thanks to Ankitkumar1141.
- If you call Kimi models at Moonshot's own API, the scan tells you now which ones are gone. `kimi-k2.5` and all `moonshot-v1` models went in August 2026, and Moonshot says such a call gives a 404. `kimi-k2.6` and `kimi-k2.7-code` were due to go by the end of December. Moonshot only gives the month, so the note does too. It also tells you that the new models return an error for any temperature but 1.0. If another company runs the model for you, you don't get this note. `end-date` and the MCP server know these models too.
- If you rerank or embed with Mixedbread, the scan names it now, and the models that are past their end date. Seven had their last day on December 31, like `mxbai-rerank-large-v1`, and LlamaIndex's Mixedbread reranker still starts with that one. If you run the open weights yourself, you get no note. `end-date` and the MCP server know these models too.
- If your Rust app keeps old model names in a list like `const RETIRED_MODELS: &[&str] = &["gpt-4o"]`, to move people off them, those names get no end date now. We already did this for JavaScript, Python and Go. `diasso-scan lint` failed on such a list before, and the code was right.
- If your code only checks for a model name, like `if (model === "gpt-4o")` or `if "gpt-4o" in model:`, that line gives no end date now. Before, `lint` and the weekly check warned about it, also when your app sends something else. If the name is also set somewhere, you still get the date, with the line that sets it. A list of whole names like `["gpt-4o", "gpt-4.1"].includes(model)` keeps its date too, because people can often choose those.
- If your repo or folder has the same name as the AI host you call, like `OpenAI(base_url="https://api.clod.io/v1")` in a folder called `clod`, we said you call OpenAI. That was wrong. Now you see the host itself, to check by hand, and a note that it may be your own service.
- If you point another vendor's client at a different address, like `createMistral({ baseURL: "https://..." })` from the AI SDK, the calls in that file don't count for Mistral any more. OpenAI, Anthropic and Gemini clients already worked like this.
- If your Rust code builds the address with `format!` inside a request, like `url: format!("https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent")`, it counts as a call now. Before, we only said the address is in the file, so a Gemini model that's gone got no note.

## v0.5.48 (2027-01-02)

- New: `diasso-scan lint .` only prints the lines that call a model that has stopped or stops in the next 90 days. There is a MegaLinter plugin and a pre-commit hook for it, see docs/megalinter.md.

## v0.5.47 (2027-01-02)

- If you make voiceovers with Murf, the scan names it now. It knows the Python package and the address, also the ones per region like `in.api.murf.ai`. Thanks to 77sorryz.
- If you change videos or a live camera stream with Decart, the scan names it now. It knows the Node and Python packages and the address. Thanks to TurkishTM.
- If your code asks for `claude-sonnet-4`, `claude-3-5-sonnet` or `claude-opus-4.1`, you get the day that model stopped. Anthropic only lists the long names, like `claude-sonnet-4-20250514`, so we said nothing before. The note tells you which long name the day belongs to. We only do this where you set the name as your model, not where you compare it or keep it in a table. `end-date` and the MCP server know these names too.
- If your Python code gets its models through Esperanto, like podcast-creator does, the scan finds them now. Before, it said there were no AI calls.
- If you call Xiaomi's MiMo models, you see their names now, and which ones are gone. `mimo-v2.5-pro` and `mimo-v2.5` have given an error since October 21, and that's still the default in some big projects. `end-date` and the MCP server know them too.
- If your LiveKit agent has `openai.TTS(model="tts-1")` or one of the other voices that stop on January 6, we said you need new code. With LiveKit you don't. Update their OpenAI plugin to 1.9.8 and change the name at the same time. Only the update gives you an error, and only the new name doesn't work either. The note says so now, with the line.
- Xiaomi's batch address, like `batch-api-sgp.xiaomimimo.com`, counts as Xiaomi now. Before, it was an unlisted endpoint.

## v0.5.46 (2027-01-02)

- If you read documents with Mindee, the scan names it now. It works with the Node and Python packages, and when you call the address yourself. Thanks to TurkishTM.
- If an agent of yours opens web pages with Anchor Browser, the scan shows it now. Thanks to TurkishTM.
- If you call your models through Azure OpenAI, Amazon Bedrock or Vertex AI, you get end dates too now. They're the cloud's own dates, because those are often different. `gpt-4o` stops on January 14 at OpenAI, but on April 14 on Azure. `end-date` and the MCP server know them too.
- For Phi-4 on Azure and Claude Sonnet 4.5 on Vertex AI the note also tells you which model Microsoft and Google name instead.
- On Azure your code only has the name of your deployment. If you named it after the model, you get the date, and we ask you to check the version. With another name we can't tell.
- Bedrock sometimes has another day in some regions. Then the note says so.
- A default model written as `provider + "/gpt-4o"` is found now. We only looked at whole names before, so this one slipped through.
- TwelveLabs models, `deepseek.v3.1` and `moonshotai.kimi-k2-thinking` on Bedrock are found now. We skipped those names before. The same goes for OpenAI's `gpt-image-2.6-flare`, `gpt-image-2.6-sunburst` and `gpt-realtime-translate`.
- For some OpenAI models a new name alone gives you an error, and we didn't say so. `gpt-realtime-2.1-mini`, the replacement for `tts-1` and `gpt-4o-mini-tts`, doesn't work on `/v1/audio/speech`. For `whisper-1` OpenAI names two models, and only `gpt-transcribe` works on `/v1/audio/transcriptions`. And `gpt-3.5-turbo-instruct` ran on `/v1/completions`, where `gpt-5.6-terra` doesn't. The note tells you now.
- If your LiveKit agent speaks with `openai.TTS()` and you never picked a model, you get `gpt-4o-mini-tts` up to release 1.9.7 of their OpenAI plugin. That one stops on January 6. The scan shows you the line now, when your lock file or requirements keep you on such a release. From 1.9.8 on LiveKit uses a newer model, so updating is enough. If nothing in your repo says which release you have, we say nothing.
- When the weekly check can't download our newest dates, it uses the ones in the release. That's a warning on the run now, so you see it. It was only a line in the log.

## v0.5.45 (2027-01-01)

- If you look at the Security tab on GitHub, your ending models can be there too now. Use `sarif: "true"` in the Action, or `--sarif` if you run the scan on your own, and then upload the file. I added the whole job to the docs so you can just copy it.
- Some old code still asks for `text-davinci-003`, or has `engine="davinci"`. OpenAI turned those off in January 2024 and we did not tell you. Now we do. It also works for the first embedding models and for Codex.
- We told you that `o3` and `o1` had no end date. That was wrong. OpenAI turned o1 off on October 23, and o3 was due to go on December 11. `end-date` and the MCP server know it now.
- If your code has `model="o3"` or `model="o1"`, the scan shows it. We used to skip both because the names are so short.
- `https://api.anthropic.com${path}` is found now. We missed it because of the `${path}` at the end.
- New addresses for Baseten, Azure speech, Stagehand, SageMaker and Claude on AWS. They were unlisted before.
- If you build voice agents with LiveKit or Pipecat, the scan now finds the vendors behind the plugins. `deepgram.STT()` or `CartesiaTTSService()` gave you nothing before, or only a mention. It works for the vendors we have, so Rime, Gladia and a few others are still missing.
- Your OpenAI model in a Pipecat bot gets its end date now. A `gpt-4o` there stops on January 14, and we didn't say so.
- Pipecat's `OpenAITTSService()` without a model uses `gpt-4o-mini-tts`, and OpenAI turns that off on January 6. You can't find it by searching for the name, so the scan shows you the line.
- When one import line names several LiveKit plugins, each vendor counts. We only took the first.
- If your product is an eval tool, the scan reads it now. We take a folder named `evals` for test code, and that was wrong when the folder is the package you publish. OpenAI's own `evals` repo got "No AI vendor calls found". Your models get their end dates there too.
- If a Ruby class of yours has the vendor's address and a shared module sends the request, the vendor counts as called. We only listed it as mentioned.
- If you write Elixir, the scan reads your settings in `config/runtime.exs` and `config/config.exs`. A default model there gets its end date. Your `.ex` files are still not read.
- If your code keeps a list of old model names to replace, like `RETIRED_MODELS` or `DEPRECATED_MODEL_UPGRADES`, those names no longer get an end date. You had already moved off them, and we still told you that they stop. The new name in such a list still counts.

## v0.5.44 (2027-01-01)

- The GitHub Action can watch your models now. Put `watch: "true"` in a weekly job, and it opens an issue when a model you call gets an end date.
- `--fail-on-ending 30` fails the build when you call a model that stops within 30 days. The Action has it as `fail-on-ending`.
- `diasso-scan end-date gpt-4o` tells you when a model stops, and doesn't scan anything.
- Your coding agent can check a model name before it writes it. The MCP server has a new tool for that, `model_end_date`.
- AssemblyAI turns off its Voice Agent API on February 1, and the scan shows you the line that calls it. It also knows when `universal-3-pro`, `universal-3-5-pro`, the two `universal-streaming` models and `whisper-rt` retire. Those calls get a newer model, and for a voice agent it's not the one AssemblyAI recommends.
- AssemblyAI counts as called now when you open its live audio address yourself, or use it through LiveKit or Pipecat. We missed all three.
- If you use Semgrep, you can run our vendor list there now. It's in `semgrep/ai-vendors.yaml`, see [docs/semgrep.md](docs/semgrep.md).
- We said OpenAI "stopped serving" gpt-5-mini and the others from December 11. But someone still got answers from it on December 20. So now it only says that the date has passed.
- You now get the shutdown date for a model you only call from a script, a notebook or an example. Before, we only said it for your product code. But a script stops working on the same day. The note names the file, so you can see it's not your product.
- Some notebooks are saved with all the code on one line, or a whole cell on one line. We read nothing there, and now we do. In Anthropic's cookbook that was a real Deepgram call we only had as "mentioned".
- If your code sets OpenAI's address from its own option, like `openaiBaseUrl`, it counts as an OpenAI call now. It's OpenAI unless somebody fills that in. The same goes for Anthropic.
- A picture from Wikimedia is no longer listed as an unlisted AI endpoint.
- If you use LiteLLM and the model is the default of a setting, like `model: str = "gpt-4.1"` or `--model` with a default, it counts as a call to that vendor now. So you see the shutdown date too. We only do this if there's no other AI client in your code and no other address in the file with the call.
- The same for Pydantic AI, when your code puts `openai:` in front of a model name it gets from somewhere else.
- Google has some end dates only in its changelog, and we didn't read those. `gemini-2.0-flash-exp`, `gemini-2.5-pro-exp-03-25` and nine more have one now. And if you use `gemini-3.5-flash` or `gemini-3.7-flash`, we tell you that Google has answered those calls with a newer model since October 8.
- Some code keeps `fetch` under another name, like `const http = options.fetch ?? fetch`. A call through that name counts now. In one repo that was ElevenLabs, AssemblyAI, Soniox and Composio, and we only had them as "mentioned".
- PHP was mostly openai-php until now. Anthropic's own PHP SDK counts now, also on Bedrock, Vertex AI and Foundry. So do anthropic-php, the Gemini packages (google-gemini-php and gemini-api-php) and orhanerday/open-ai. It works when a WordPress plugin keeps the package under its own namespace too.
- Some apps keep each AI provider in a JSON file, with the address and the name of the setting for the key. That counts as a call now. In Libre WebUI we didn't name OpenAI before, and now you also see that its speech models stop on January 6.
- Big TypeScript repos scan in about half the time now. We tried it on Sim and agentes-chat. Other repos get faster too, but often just a little. The results are the same, we compared the reports of 11 repos.
- Together AI takes 63 models off its serverless API on January 4, mostly for images and video. If your code calls one through Together, you see the date now. The models it removed since September 2024 are in there too. We only say this for calls that go to Together, because other hosts have the same models.
- Image and speech calls with Together's own SDK count as calls now, and you see the model, like `black-forest-labs/FLUX.2-pro`.
- A model that your code loads on your own machine, like with `from_pretrained`, is no longer listed under an API vendor from the same file.
- Extend is found, in Python and Node and when you call the API directly. Thanks @drdixit (#177).
- Luma is found, with both of its SDKs, in the AI SDK and when you call the API directly. Thanks @Phoenix0531-sudo (#178).
- Manus is found when you call its API. Thanks @Saksham576 (#179).
- ScrapingBee is found, in Python and Node and when you call the API directly. Thanks @0xDemigod (#185).
- Scrapfly is found, in Python and Node and when you call the API directly. Thanks @SunWithCloude (#186).
- Java and Kotlin apps often keep each vendor's address in an enum, like `OPENAI("OpenAI", "https://api.openai.com/v1")`, and call it from another file. That counts as a call now. In one Burp Suite plugin we said there were no AI calls, and it calls OpenAI, Anthropic, Gemini and Azure OpenAI.
- If your code has a table of AI vendors with their addresses, one we don't know is now listed as an unlisted AI endpoint, no matter how long the entries are. Before, it could show up as new just because you added another vendor next to it. That could fail your pull request for a line you didn't change.
- LangChain4j in Java: a Mistral, Qwen, Zhipu or SiliconFlow model counts as a call to that vendor now, also when the address comes from a setting. Those classes only speak that vendor's own API. For OpenAI and Anthropic classes we still say "set by configuration", because other vendors copy those two APIs.
- If your Java or Kotlin app keeps the vendors' addresses in an enum and gives them to an SDK client, those vendors count as calls. In JabRef we only had Gemini. Now you also see OpenAI, Anthropic, Mistral and Hugging Face, and that one Claude model in its list has stopped.
- Groq turned off `llama-3.3-70b-versatile` and `llama-3.1-8b-instant` on August 16, and a lot of code still asks for them. If yours does, you see the date now, and the model Groq names instead. The other models it removed since September 2024 are in there too. We only say this for calls that go to Groq. With an enterprise contract you may still have some of them, and the note says so.
- We didn't open code files named for prices or costs, like `prices.py` or `estimate-costs.ts`, because most of them are price lists. But if yours calls a model, we said nothing about it. Now that call counts. A price list still doesn't, and neither does a script that only reads your bill at OpenAI or Anthropic.
- Go code often parses an address first and sends it a few lines later, like `u, err := url.Parse(...)` and then `u.String()`. We lost it on the way, and now we follow it. In flexprice that was a Gemini call we didn't have at all.
- More Go: an address you set with your own option, like `WithOpenAIBaseURL("https://api.groq.com/openai/v1")`, counts as a call now. So does one that a method called `GetRequestURL` gives back. In OpenCode we only had Groq, OpenRouter and xAI as "mentioned".
- Cohere turned off `command-r`, `command-r-plus` and `command-light` in September 2025, and its v2.0 embedding models in April 2026. If your code still asks Cohere for one, you see the date now, and the models Cohere names instead. Its page says "deprecated", but the API answers that the model was removed. We only say this for calls that go to Cohere, because Bedrock and Ollama have models with the same names.
- If you ask a reseller like Eden AI, Requesty, AiHubMix or GitHub Models for a model, that model is listed under the reseller now. Before, it could go to OpenAI just because you call OpenAI somewhere else in the repo. And then you got OpenAI's shutdown date for it, which may not be true at the reseller.
- The Responses API note said "OpenAI stores responses by default", also when your call goes to Azure or Amazon Bedrock. Now it names the right one. Both keep responses for 30 days by default too. For other vendors it tells you to check.
- An n8n Code node that calls a vendor by itself counts as a call now, in JavaScript and Python. So you see the shutdown date of the model in it too. Before, we only had the vendor as "mentioned". It also counts if the Code node only writes the address and an HTTP Request node takes it from there. Somebody asked us about this on Bluesky.
- Voyage AI has end dates for its older embedding models and rerankers now, from September 2027 to February 2028. If your code calls one, like `voyage-3-large` or `rerank-2.5`, you see the date and the model Voyage names instead. We only say this for calls that go to Voyage.
- If your code asks Cerebras for a model it has removed, like `zai-glm-4.7` or `llama-3.3-70b`, you see the day it went and the model Cerebras names instead, if that one still runs. We only say this for calls that go to Cerebras. Venice and others still sell a `llama-3.3-70b`.
- If your VS Code extension has a setting for the model, like `"default": "gpt-5"` in package.json, that counts as a call now, and you see the shutdown date. We only do this if the setting says whose model it is and your code reads it. Checkmarx's extension and Microsoft's POML have one, and before we only had OpenAI as "mentioned" there.
- The same for a GitHub Action that takes an OpenAI key and has a default for its model input.
- WordPress plugins name a vendor and a model together, like `array( 'openai', 'gpt-4o-mini-tts' )`, and give that to WordPress's AI client. That counts as a call now.
- Ansible's Molecule tests are skipped like other tests now. In one collection a test asks for gpt-4o to see that it fails, and we warned about gpt-4o.
- If your code has a list of AI vendors, each with its own model, the model is listed under the vendor of its own entry now. Before, it could go to another vendor in the same file, or to nobody. In Codewhale's list Groq had models from ModelScope and others. The same goes for a setting like `groq_model` or `GROQ_MODEL`. So you see Groq's shutdown date there, and you no longer get OpenAI's date for a model you ask CometAPI for.
- JavaScript in a folder like `public/scripts/` counts as your product now, because the browser loads it. We took it for a repo script. In SillyTavern that hid the default models, and some of them have stopped.
- In Python, a default model and its provider are often two constants, like `DEFAULT_COMPLETION_MODEL = "gpt-4.1"` and `DEFAULT_MODEL_PROVIDER = "openai"`. If your code calls LiteLLM, that counts as a call now, so you see the shutdown date. In Microsoft's GraphRAG we only had OpenAI as "mentioned".
- A Java enum can hold a client made with the vendor's address, like `OPENAI(new OpenAi("https://api.openai.com/v1"))`. If another file gives that vendor's model and a path like `chat/completions` to a call, it counts now. In Neo4j's APOC you see OpenAI and its shutdown dates.
- If a PHP plugin has the vendor's address as the default of a form field, and sends to what's in the field, that's a call now. In Moodle that was OpenAI and DeepSeek. We also had DeepSeek's models under Amazon Bedrock there.
- If your Python code says `model_provider="azure"` next to a model, the model is listed under Azure OpenAI. Before, it could get OpenAI's shutdown date.
- A security tool can have a table of services it looks for in other people's code or traffic, with entries like `hostSuffixes: ['openai.com']` and the address next to it. If most of the table is ordinary services like Stripe and Datadog, its AI vendors are only "mentioned" now. In AKA's ai-tc we said the code calls five AI vendors, and gave shutdown dates for them. That was wrong.
- If you scan with your own `.env` next to the code, you may have missed a shutdown date. A line like `LLM_MODEL=gpt-4o-mini` in there hid the same model in your code, because we hide text from your code that is also a value in your `.env`. It could be a secret. The same happened with a vendor's name and a region, like `AWS_REGION=eu-central-1`. Now a vendor's name, a region and a model from a vendor's public list are no longer hidden, unless the setting's name sounds like a secret. The name of your own fine-tuned model stays hidden.
- If your Python code uses the swarms package, an agent like `Agent(model_name="gpt-4o-mini")` counts as a call to that model's vendor now, so you see the shutdown date. Before, we only had OpenAI as "mentioned". In AutoHedge that's all five agents. If you hand the agent a client of your own with `llm=`, we don't count the model name.
- Mistral also hosted GLM 5.2 and retired it on October 31, 2026. If your code still asks Mistral for `zai-glm-5-2` or `glm-5-2`, you see the date now, and that Mistral names GLM 5.3 instead. We only say this for calls that go to Mistral, because Z.ai and others serve GLM too.
- `OpenAIChat` and `OpenAIFunctionCaller` from the swarm_models package, or from an older swarms, count as OpenAI calls now. So you see the shutdown date of the model in them. If you give `OpenAIChat` another address, like Groq's, it counts for that vendor.
- If you call LiteLLM with a model like `gpt-4o-mini`, and the same file has an OpenAI client that points at Groq, we listed the LiteLLM call under Groq. OpenAI could be missing from the report. Now each call keeps its own vendor.
- If you keep a model name in another file than the client, like `export const IMAGE_MODEL = "black-forest-labs/FLUX.2-dev"`, we often didn't list it for Together, Groq or Cerebras. Now you see it with its shutdown date, if that vendor has stopped it or set a day. We only do this if your product calls no other AI vendor and runs no model itself. In BlinkShot and EasyEdit the default image models stop on January 4, and we didn't say so.
- `FLUX.1-schnell-Free` with a capital F is known as the model Together removed in December 2025. Its page writes it with a small one.
- Nebius now has an address for each region, like `api.tokenfactory.eu-south1.nebius.com`, and its docs tell you to use that one. A call to it counts as a Nebius call now. Before, we only knew the address without a region.
- Fireworks AI takes models off its serverless API too, but it only says so in its changelog. Since May that's 23 models we could check, like `gpt-oss-120b`, `llama-v3p3-70b-instruct` and `kimi-k2p6`. If your code calls one at Fireworks, you see the day now, and the model Fireworks names instead if that one still runs. Do you call a dedicated deployment? Then you get no note, because those keep working.
- If you build agents with Agno, we often said there were no AI vendor calls. Each vendor has its own class there, like `OpenAIChat`, `Claude`, `Gemini` or `Groq`, and we didn't know them. Now they count as calls, and so do the embedders and the short form `model="openai:gpt-4o"`. `OpenRouter` and `Cerebras` showed up as OpenAI before, and that's fixed too.
- `Fireworks()` in Agno without a model starts with `gpt-oss-120b`, and Fireworks took that one off its serverless API in November. The name isn't in your code, so you couldn't see it. Now the report says so.
- PHP code scans faster, WordPress plugins most of all. Uncanny Automator takes a bit over half the time it took before. Eleven plugins in one folder take about a third less. The results are the same, we compared the reports of 37 plugins and repos.
- DeepSeek said in April that `deepseek-chat` and `deepseek-reasoner` would go on July 24, 2026. A lot of code still asks for them. If yours does, you see the date now. We say that DeepSeek announced it, because we didn't find a later note that it happened. `deepseek-v4-flash` is there too: a newer model answers it. We only say this for calls that go to DeepSeek.
- ElevenLabs removes `music_v1` on January 31 and `eleven_text_to_sound_v2` on March 1. If one of them is in your code, you see the date and the new name. Calls without a model id get the old model as well, so in Python, JavaScript and TypeScript we tell you about those too. We only do that when we can read the whole request in the same file. If you still ask for `scribe_v1`, we tell you that `scribe_v3` answers it since November 30.
- xAI answers `grok-3` and the fast Grok 4 models with `grok-4.3` since May 15, 2026, at that model's price. `grok-build-0.1` is gone since November. You see both now. The same for models Perplexity removed, like `sonar-reasoning`.
- If you use LiteLLM, and a provider in your code has its own address next to a model like `openai/gpt-4.1-mini`, the model is listed under that provider now. Before, it went to the model's maker, with the maker's shutdown date. In MoneyPrinterTurbo that was wrong for eight resellers.
- C#: we follow an address through your own code now, until a request takes it. That can be a property like `BaseUri`, a `switch`, a method like `PostJson(client, url, body)` or the base class of your client. In MindWork AI Studio we only had Gemini, Hugging Face and Tavily. Now you also see OpenAI, Anthropic, Mistral and eight more. It's one file at a time, so a list of addresses that another file reads is still only "mentioned".
- In C#, a variable no longer counts as sent just because another method sends one with the same name.
- Unity keeps a game's code in a folder called `Scripts`, and we took that for helper scripts of the repo. C# files in there count as your product now. In ChatdollKit we said there were no AI calls, and it calls OpenAI, Anthropic, Gemini and Google's two speech services.
- If your code has a class like `AnthropicProvider` with a Claude model in it, and the address comes from an option like `baseUrl`, it counts as an Anthropic call now. It's Anthropic unless somebody fills that in, and the report says the address can be changed. The same goes for OpenAI. Before, we only said "set by configuration" there. We don't do this if the class is for any OpenAI-compatible server, or has another vendor's model in it.
- LangChain and Pydantic AI let you write the host and the model in one string, like `together:meta-llama/Llama-3.3-70B-Instruct-Turbo` or `groq:qwen/qwen3-32b`. We didn't read those if the model has a slash in it, and with only that in your code we said there were no AI calls. Now it counts as a call to that host, and you see the shutdown date. It works for Together, Groq, Fireworks, OpenRouter, Hugging Face, NVIDIA and Baseten. The AI SDK and Mastra write `togetherai`, and we read that too. In Puter you now see that its default image model stops on January 4.
- If your code picks the vendor's address with a comparison, like `baseURL = provider === "openai" ? "https://api.openai.com/v1" : ...`, that counts as a call now. The same in Python with `if` and `else`, and in PHP. Before, we only had those vendors as "mentioned", and with only that in your code we said there were no AI vendor calls. In RisuAI that was OpenRouter, in Ancient Beast it was OpenAI, Anthropic, Groq and OpenRouter.
- A Python table of addresses also counts when your code makes the name lower case first, like `base_urls.get(provider.lower())`. In kolega-code you see MiniMax, xAI and the others from its table now. And `--fail-on-added` stops the change that added MiniMax there. Before, it let it through.
- GitHub Models is gone since July 30, 2026, and the scan says so now when your code still calls it. It also finds it in your workflows: `actions/ai-inference` up to version 2, and `gh models run`. Version 3 of that action asks GitHub Copilot, so that's what we list there. Home Assistant still has version 2 in two workflows, and before, we only showed OpenAI for them.
- When a pull request adds an AI vendor and the model already has an end date, the changes file says that too. Before, it only did that for a new model at a vendor you had.
- OpenAI ends its audio translations endpoint on February 26, and a new model name doesn't fix that. If your code calls it, you now see the line and what OpenAI offers for it. Before, we only named a new model for `whisper-1`, and that one is for transcripts. You see it too when the model comes from a variable.
- Two of Google's agents are in the list of models with an end date: `antigravity-preview-05-2026` and `deep-research-pro-preview-12-2025`. Both are already off.
- If you use Mastra, its voice packages count as calls now, like `new ElevenLabsVoice()` from `@mastra/voice-elevenlabs`. We know 13 of them. And if `OpenAIVoice()` gets no model, you see which one it takes, and when that stops: `tts-1` for speech on January 6, `whisper-1` for listening on February 26. If your app only listens, you don't get the note about speech.
- If your Java or Kotlin app speaks or listens with OpenAI through Spring AI, that counts as a call now. And if you never set a model, you see the one Spring AI takes for you, and when it stops: `tts-1` or `gpt-4o-mini-tts` for speech on January 6, `whisper-1` for listening on February 26. We look in your properties and yml files first. If a model or another address is set there, you don't get the note.
- Simli is found, with both of its SDKs and when you call the API directly. Thanks @ds0008 (#191).

## v0.5.43 (2026-12-31)

- The Action compares your pull request in a repo with submodules too now, as long as the job doesn't check them out. It used to stop at any `.gitmodules` file, even an empty one.
- A scan could get stuck for minutes on one very long file. That's fixed. One repo took 202 seconds and now takes 18.
- Speechify, LandingAI and Letta are found, in the SDKs and when you call the API directly. Thanks @jamalstingray (#171, #172, #173).

## v0.5.42 (2026-12-30)

- You can use `fail-on-added` in the GitHub Action without a baseline file now. It scans your base branch and compares with that. Before, it just passed if you didn't have the file. I think that was easy to miss.
- The GitLab component does the same. A merge request is compared with its target branch, and a push to another branch with your default branch.
- We find a lot more in Java, Kotlin, C# and PHP now. If your code called an API by its address and not with the vendor's SDK, we often said "mentioned" when it was a real call. So a plain `PostAsync` or `HttpRequest` counts now. It works for Spring, Retrofit and Ktor too.
- WaveSpeedAI is found in Python and JavaScript, and when you call its API directly. Thanks @ds0008 (#165).

## v0.5.41 (2026-12-30)

- We missed n8n HTTP Request nodes. If one calls a vendor like OpenAI, it counts as a call now, and you see the model. Models you typed in a Set or Code node show up too. I think that's where most people forget one.
- Go code often names a model like `openai.GPT4o`. We just said OpenAI for that, and now you see the model too. So the shutdown date shows up as well.
- LiveKit's OpenAI plugin counts as a call now, for example `openai.TTS()`. If you don't name a model we don't guess one.
- Names like `claude-3-5-haiku-latest` have an end date now, and so do the Gemini 1.5 models. They're all switched off already, so I think you want to know.

## v0.5.40 (2026-12-30)

- You can run it with `npx` from the release file, no npm account or registry needed. The command is in [docs/install.md](docs/install.md).
- The MCP Registry entry has an install command now (`uvx diasso-scan mcp`), so catalogs that copy it can show one.
- Buildkite is in [docs/other-ci.md](docs/other-ci.md), and the pre-commit example uses a baseline name the scanner doesn't read as code.
- We read n8n workflow exports now. Each AI node counts as a call, with its model, and nodes you turned off don't count.
- New vendors: Reducto (#138), Steel (#141) and the current Hume AI packages (#143), all from @binaryguru101.
- New vendor: DeepL (@Fr0styBox, #154).
- New vendors: Supermemory (#155), Amazon Transcribe (#156), Soniox (#157) and Browser Use Cloud (#158), all from @binaryguru101.

## v0.5.39 (2026-12-30)

- New vendor: Azure AI Speech, for the Python and Node SDKs (@maxlongartist, #150).
- The last line of a scan is plain now, like "Your code calls 2 AI vendors". Lines we don't need stay out of it. If a script of yours reads that line, read `ai-subprocessors.json` instead.
- The Action's job summary lists models with an end date. Before, that was only in the log.
- The README has the whole workflow file for the Action, and the command that starts a baseline works in a repo without a `.github` folder.

## v0.5.38 (2026-12-30)

- New vendors: Composio (@9jaDevo, #126), Google Cloud Text-to-Speech and DigitalOcean Inference (@crypto09killer, #130 and #131), Azure Translator (@Phoenix0531-sudo, #132), Speechmatics (@namanraii, #133), Databricks model serving, Retell AI and Vapi (@binaryguru101, #137, #139 and #140).
- OpenRouter's own SDKs count as a call now, and so does DeepInfra's npm package. Both are from @binaryguru101 (#135, #136).
- In Rust we missed a dependency that has its own table in `Cargo.toml`, like `[dependencies.async-openai]`. @xmacg198620 fixed it (#134).

## v0.5.37 (2026-12-30)

- `gpt-realtime`, `gpt-audio` and their mini versions stop on 2027-01-20, and the scan tells you now. We missed those, and also Sora, Veo, Imagen and a few older OpenAI and Google models.
- LangChain's `OpenAI()` uses `gpt-3.5-turbo-instruct` if you don't name a model, and OpenAI stopped that one on 2026-09-28. The scan says so now, if you import it from `langchain_openai`.
- Stop dates for Mistral models are in now. The first one is close: `codestral-latest` stops on 2026-12-31, and Mistral's table has no replacement for it.

## v0.5.36 (2026-12-30)

- The terminal output now shows a file and line for each vendor. So you know where to look first.
- If you give it a GitHub link, it now tells you where to scan that repo in the browser. You just got a path error before.
- We missed some calls in Rust. One was a Bedrock host built with the `format` macro and then passed on in a struct. The other was a Vertex AI address that the code picks in an `if`. Both were in aichat, and they show up as called now.
- We missed three search vendors in a Kotlin app, gpt_mobile. It passes the address to a class with a field like `endpointUrl`. That counts as a call now.
- gpt-researcher calls MiniMax, and we said it didn't. The address was in a Python table that the code reads with `.get()`. That works now.
- Leonardo.Ai and Vultr Serverless Inference are found now. So is Roboflow.
- Google Cloud Translation, Document AI and Dialogflow are found now. So is Amazon Rekognition.

## v0.5.35 (2026-12-30)

- Amazon Textract is found now, in Node and in Python through `boto3`. @9jaDevo added it (#125).

## v0.5.34 (2026-12-29)

- If a model in your code is about to be switched off, the scan now says so in the terminal too. Before this you had to open the report to see it.
- You can ask for the AI-BOM from inside your coding agent now. I added an MCP tool for it, `ai_bom`. You get the same file as with `--cyclonedx`. If it's too long for one answer, it just tells you which command to run.
- I rewrote the tool descriptions that agents read. They say what each tool does, and the first thing they name is the vendors and models in a repo.

## v0.5.33 (2026-12-29)

- Is a model in your code about to be switched off? The report now gives you the date, the replacement and a link to the vendor's page. For example, `gpt-4o` stops on 2027-01-14 on the OpenAI API. It covers OpenAI, Anthropic and the Gemini API, and models that have already stopped too. If you call them through Azure, Bedrock, Vertex AI or a gateway, it says nothing, because those have their own dates.
- The downloads now include `NOTICE`, with the licences of models.dev and Go. It was missing from the archives, the Python package, the Claude Desktop bundle and the Docker image.

## v0.5.32 (2026-12-29)

- sbomify has a checker for AI-BOM files, and ours was missing a few things it needs. So I fixed that. In `--cyclonedx` every model now says who makes it and which version it is, and it has a model card. It passes there now.

## v0.5.31 (2026-12-29)

- Does your code call Claude Opus 5.6? The report now tells you that Anthropic keeps prompts for that model for about 30 days by default. It's the same for Fable 5 and Mythos 5. You need an approval to get zero data retention on them. If a PR moves you to one of these, the PR comment says so too.

## v0.5.30 (2026-12-29)

- `LANGSMITH_HIDE_INPUTS=True` gives you a warning in env files too now. I mean the ones you commit, like `.env.production`. LangSmith ignores that spelling, so your prompts still go out. We only read that one setting there and not your keys.

## v0.5.29 (2026-12-29)

- Sarvam AI is found now, in Python, JavaScript or a plain request. @9jaDevo added it (#120).
- Pydantic Logfire shows up when your code turns on its AI recording, like `logfire.instrument_openai()`. Plain logging with it doesn't count. Thanks @ds0008 (#119).
- LangWatch is found when your Python code calls `langwatch.setup()`. Also from @ds0008 (#118).
- Google Cloud Speech-to-Text is found now. That one is from @sarthakshetty94 (#121).

## v0.5.28 (2026-12-28)

- You can install it in Gemini CLI now: `gemini extensions install https://github.com/diasso-dev/diasso-scan`. It needs [uv](https://docs.astral.sh/uv/) on your machine.
- We missed a few key names, so I added them. One is `KIMI_API_KEY`. Zhipu, watsonx and Vertex had one each too.

## v0.5.27 (2026-12-28)

- Java and Kotlin apps that use the official Google Gen AI or Cohere client now show the vendor as called. A Gemini client set to Vertex AI shows as Vertex AI. This one is from @Nitjsefnie (#117).
- We missed a lot of new model names. Claude Fable was one. DeepSeek v4 and Kimi were too. So were the newer Claude names on Bedrock. They show up in the report now. The list is checked against [models.dev](https://models.dev) every week.

## v0.5.26 (2026-12-28)

- We got "zero data retention requested" wrong. Say your code sets it for OpenRouter, Firecrawl or the Vercel AI Gateway. Then the report could say you asked OpenAI for it, or Groq, just because that was the first AI vendor in the file. I think that's the worst bug we've had so far. It's fixed. If you have an old report with that note, please run it again.
- Some tracing tools have a setting that leaves the prompt out. If your code sets it, the report shows it now with the file and line. It works for LangSmith, Phoenix, Traceloop and PostHog.
- Langfuse wants a mask function you write yourself. The report says it's there. We can't tell what it removes, so read it. Same for Braintrust and Opik.
- `LANGSMITH_HIDE_INPUTS=True` does nothing. I tested it and the prompts still go out. LangSmith only takes `true` in small letters. You get a warning for that now. `1` doesn't work either.
- Deepgram trains on your audio unless the request has `mip_opt_out=true`. The report tells you if your code sends it or not. You need it on every call, and we only check that it's there at all.
- We missed a call when the address was kept in the class, like `self.BASE` in Python or `this.host` in TypeScript. Now it's found, for all vendors. I ran it on 65 public repos and it found 4 more calls in 3 of them. I read all 4 and they are real.
- We also missed a call when one file has the address and another file imports it and sends the request. That works now for Python, TypeScript and Go. On 137 public repos it changed just one, and it was right there. A big repo takes about 10% longer to scan.
- Sentry 11 for JavaScript and Sentry 3 for Python record your prompts by default. We missed that for some apps. One is the Vercel AI SDK with Bedrock or the Vercel gateway, another is when you set `dataCollection` but forget `genAI`. I ran both and the prompts go out. It's fixed. And if you turned recording off, on the call or with `auto_enabling_integrations=False`, the report respects that now.
- C# apps that use the official Anthropic or Google Gen AI client now show the vendor as called. Before it was only a mention. This one is from @Nitjsefnie (#107).
- A payload class from another vendor isn't a call anymore. `models.FieldCondition()` from Qdrant only builds a filter, it doesn't send anything. @TurkishTM found it and fixed it (#108).
- Groq, OpenAI and Anthropic are found when you use them through TanStack AI. Thanks @flaviomartil (#111).
- Anthropic and Mistral are found in Go when the app uses langchaingo. Thanks @ds0008 (#112).

## v0.5.25 (2026-12-28)

- Sentry's new SDKs record prompts and answers by default once tracing is on. That's Python 3 and JavaScript 11. If your repo has one of them next to OpenAI, Anthropic or LangChain, Sentry is on the list now. You don't need to have set up its AI integration. I ran it on 119 public repos that use Sentry and AI, and it added Sentry to 13.
- When we can't tell from the code, Sentry shows up as a mention to check by hand. Say the trace rate comes from a setting, or an option takes integrations out.
- `LANGSMITH_TRACING=false` means off. LangSmith was still listed as called.
- An env template that sets `OPENAI_BASE_URL` to `https://oai.helicone.ai/v1` lists Helicone too, next to OpenAI.

## v0.5.24 (2026-12-28)

- If your LiteLLM config has `success_callback: ["langfuse"]`, LiteLLM sends a copy of each request to Langfuse. We missed that. Now Langfuse is on the list, and so are LangSmith, Datadog and the other tools it can log to. `litellm.success_callback = [...]` in Python is read too.
- I ran it on 488 public proxy configs. The last version got the full list for 400 of them and this one gets 471. Some of the rest are just copies of the same LiteLLM test file.
- You can also have `litellm_params: {model: ...}` on one line. We did not read that before, so those models were not on the list.

## v0.5.23 (2026-12-28)

- The Docker image is public: `registry.gitlab.com/diasso-dev1/diasso-scan`, for amd64 and arm64.
- A LiteLLM proxy config now counts as calling the vendors it routes to, wildcards like `anthropic/*` too. Before, a repo with just a `litellm_config.yaml` came out empty, or the vendor was only a mention. I tried it on 16 public configs. The old version did not get the full list for any of the 15 that use a known vendor, and this one gets all 15.
- ENV lines in a Dockerfile are read, like the ones in a compose file. If yours points `OPENAI_BASE_URL` at OpenRouter, the report says OpenRouter now and not OpenAI.

## v0.5.22 (2026-12-28)

Mostly wrong rows this time. If you use Bedrock from Python, or PHP, run it again.

Vendors it missed:

- A request split over several lines counts now, so `client` and then `.post("https://api.openai.com/...")` on the next line. That's in Rust, JavaScript, Kotlin, Go and Ruby. Before, you only got a mention.
- PHP requests count: `curl_init`, `CURLOPT_URL`, `wp_remote_post`, Laravel's `Http::` and Guzzle's `->post`. So do OkHttp's `.url()`, Go resty and Ruby's `Net::HTTP.post`.
- `boto3.client(` with `"bedrock-runtime"` on the next line is Amazon Bedrock. It was missing from the report before. `service_name=`, sessions, aioboto3 and aiobotocore work too.
- A vendor URL that a function in the same file returns counts when a request uses it, like `fetch(runtimeUrl(region))`.
- Default addresses are found in four more places: a table of URLs, a constant picked by `a ? b : c`, a host in brackets with the scheme left off, and Rust's `api_endpoint.unwrap_or("https://...")`.

Vendors it got wrong:

- `OpenAI(provider=vertex(...))` is Google Vertex AI. We listed it as OpenAI.
- If your repo has its own Python package called `groq`, it's not read as the Groq SDK any more (same for other vendor names). If the SDK is in your dependencies, it still is.
- Helpers like `openai.NotGiven()`, `toFile()` and `zodResponseFormat()` don't add an OpenAI row to an app that only uses Azure OpenAI. Same for Anthropic's helpers next to a Bedrock client.
- A Go OpenAI client that points somewhere else, say Groq or Bedrock, is followed when the address is built with `fmt.Sprintf`, comes from a variable or is set in both branches of an `if`. A model name like `openai.ChatModel("my-deployment")` isn't a call either.
- `OPENAI_BASE_URL` in an env template only counts for the package it sits in and the ones below it.
- `<name>.cognitiveservices.azure.com` is shared by all of Azure's AI services. It's Azure OpenAI only with an `/openai/` path or an OpenAI client near it.
- RubyLLM's `config.openai_api_base` and `OPENAI_BASE_URL` in the Laravel package are read, so a local server isn't listed as OpenAI.

Also:

- Some big files were very slow. One with the same client line thousands of times took up to a minute and a half, and now it's a second or two.
- `docs/other-ci.md` shows the setup for Bitbucket Pipelines, Azure DevOps, Jenkins and CircleCI.
- You can download the signed build provenance of each release as `diasso-scan.intoto.jsonl`.

## v0.5.21 (2026-12-28)

Update if your code holds MCP server URLs with a key in them. Earlier versions copied up to 60 characters of such a URL into `ai-subprocessors.json` and `ai-questionnaire-draft.md`, so a key in the path or the query could end up in a report. If you shared one of those files, search it for `://` and replace any key you find. Nothing was sent anywhere: the scan runs on your machine.

- MCP server URLs are reported by host only.
- A user name, password or token written before the `@` in a URL is dropped before the rules read the line. It could be reported as the vendor's host, in every report, the CycloneDX file and the MCP answers.
- The name of a file over the size limit is quoted in the warning and the reports, like every other path. A line break in it could start a new line in a CI log.
- Browserbase is in the vendor table: its Node and Python SDKs, requests to `api.browserbase.com`, and Playwright connections to `connect.browserbase.com`. (#99) @9jaDevo added this in #100. Thank you.

## v0.5.20 (2026-12-27)

- A model name after an empty or one-letter string on the same line is read, as in `new Agent({ name: "a", model: "openai/gpt-5" })`. It was skipped before.
- Mastra model names that start with `openrouter/` give an OpenRouter row.
- `OpenAI::Client.new(api_type: :azure)` in Ruby is Azure OpenAI.
- A client pointed at `oai.helicone.ai` or `anthropic.helicone.ai` lists OpenAI or Anthropic next to Helicone, because Helicone passes the prompt on to them.
- Upstage is in the vendor table, so a client pointed at `api.upstage.ai` gives an Upstage row. (#97) @MeHalogen added this in #98. Thank you.

## v0.5.19 (2026-12-27)

v0.5.18 fixed OpenAI models on Bedrock being reported as OpenAI. We then wrote 131 small projects where one vendor's SDK sends to another vendor, and about 20 of them still got the wrong name. Those are fixed here. Rules are at version 25, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.19
```

- The Claude Agent SDK goes to Bedrock or Vertex AI when the repo sets `CLAUDE_CODE_USE_BEDROCK` or `CLAUDE_CODE_USE_VERTEX`. If the setting sits behind an `if`, or is commented out or 0, it stays Anthropic.
- Gemini clients go to Vertex AI when the repo sets `GOOGLE_GENAI_USE_VERTEXAI`, and in Go with `genai.BackendVertexAI`.
- The cloud clients in the Cohere, Mistral and AI21 SDKs (`cohere.BedrockClientV2`, `MistralAzure`, `AI21BedrockClient` and others) are reported as that cloud.
- An OpenAI or Anthropic client with another address no longer adds the SDK's maker in these forms: `openai.api_base` and `openai.api_type`, `OpenAI(**config)`, `with_options(base_url=...)`, `AzureOpenAI` imported under another name, `option.WithBaseURL` and go-openai's `BaseURL` in Go, `with_api_base` and `AzureConfig` in Rust, the Azure fields of LangChain JS, `api_base` and `custom_llm_provider` in LiteLLM, and `spring.ai.openai.base-url`.
- Kubernetes `name` / `value` pairs that set `OPENAI_BASE_URL` or one of the settings above are read.
- In the AI SDK, a plain `"openai/gpt-5"` model string goes to Vercel AI Gateway, so that is the row you get.
- C# (`ChatClient`, `OpenAIClient`), PHP (`OpenAI::client`, `OpenAI::factory`, the Laravel facade), Strands Agents, Google ADK, mem0, AutoGen, Semantic Kernel and Instructor clients are calls. Before, most were mentions or missing.
- Weaviate is detected from the `@weaviate/node` package. (#81) @namanraii added this in #95. Thank you.
- Parallel's Python SDK (`from parallel import Parallel`) is a call. Other modules named `parallel`, and joblib's `Parallel`, are left alone. (#90) @namanraii added this in #96. Thank you.
- A Weaviate server on your own machine (`connect_to_local`, `connectToLocal`) is no longer a call to Weaviate.
- Still not visible: an address set only on your server, and `ENV` lines in a Dockerfile.

## v0.5.18 (2026-12-27)

A user calls OpenAI models on Amazon Bedrock with the OpenAI SDK, and the scan reported OpenAI. The data goes to AWS, under AWS's DPA and its own retention rules, so that row named the wrong subprocessor. This release fixes that report and the same mistake in the other SDKs and clouds. Rules are at version 24.

```
go install github.com/diasso-dev/diasso-scan@v0.5.18
```

- `OpenAI()` with no address in the code goes to Bedrock when the model id exists only there, like `openai.gpt-oss-120b` or `us.openai.gpt-5.6-sol`. The id can be in the same file or in a settings file. A plain `gpt-5.5` stays OpenAI.
- If an env template, compose file or other config in the repo sets `OPENAI_BASE_URL` or `ANTHROPIC_BASE_URL` to one known vendor, a client that takes its address from there belongs to that vendor. Two different values, or a commented line, change nothing.
- The OpenAI SDK's own Bedrock clients are read: `OpenAI(provider=bedrock(...))`, `BedrockOpenAI` and `AsyncBedrockOpenAI`. So is a base URL from a `BEDROCK_*` setting, and a client that gets `AWS_BEARER_TOKEN_BEDROCK` as its key.
- `AnthropicBedrockMantle`, the newer Claude on Bedrock client, is Bedrock. It was reported as Anthropic.
- The same for Go, Java and Ruby: `anthropic.NewClient(bedrock.With...)`, `vertex.With...` and `azure.With...`, `bedrock.NewMantleClient`, `BedrockBackend`, `BedrockMantleBackend` and `VertexBackend`, `Anthropic::BedrockClient`, `Anthropic::VertexClient` and `OpenAI::Providers.azure`. Go helpers such as `openai.String()` and `anthropic.NewUserMessage()` are no longer calls.
- Pydantic AI models built with another vendor's provider class (`OpenAIChatModel(..., provider=DeepSeekProvider(...))`) no longer add OpenAI or Anthropic. `VercelProvider` is Vercel AI Gateway.
- Bedrock model classes in Strands (`BedrockModel`), Agno (`AwsBedrock`) and smolagents (`AmazonBedrockModel`) are calls.
- A base URL kept in a constant in the same file is followed, so it no longer adds an "endpoint set by configuration" row next to the real vendor.
- `openai.gpt-oss-120b` sent to Oracle's OCI no longer adds a Bedrock mention.
- Still not visible: a base URL that is set only on your server. If your code says `OpenAI()` with `gpt-5.5` and the address lives in a secret store, the scan can only say OpenAI.
- xAI is detected from `@xai-official/sdk` too, the older name of `@grok/sdk` on npm. (#89) @Anshieee added this in #92. Thank you.
- Baseten has its own row. An OpenAI client pointed at `inference.baseten.co` used to be reported as OpenAI. (#91) @Anshieee added this in #93. Thank you.
- The `serpapi` and `turbopuffer` Ruby gems count, and `SerpApi::Client.new` and `Turbopuffer::Client.new` are calls. (#88) @Anshieee added this in #94. Thank you.

## v0.5.17 (2026-12-27)

Outside contributors sent four of these fixes. Rust Bedrock calls are read now. So are imports under an alias and Python imports written over several lines. About 90 more packages count. Rules are at version 23, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.17
```

- Building a vendor SDK's configuration object is not a call. `genai.types.GenerateContentConfig(temperature=0.2)` sends nothing, but a file that only set request options reported the vendor as a subprocessor, which is the expensive direction to be wrong in for a compliance inventory. A call whose namespace is `types`, `config` or `errors` is now read as configuration, whether the namespace is the name the file binds (`from google.genai import types`) or the first step of the chain (`from google import genai` then `genai.types.…`). The same exclusion already applied when those names were imported (#44). @TurkishTM fixed this in #85. Thank you.
- SambaNova's own SDK is a call. `SambaNova(...)` from the `sambanova` package on PyPI or npm gives a SambaNova Cloud row at "called in code". Before, such an app had no AI provider row, only the key name under "not called in code". #79 @Kartikey22196 fixed this in #86. Thank you.
- xAI is detected from the `@grok/sdk` npm package and from OpenAI-compatible clients pointed at `api.grok.com` (the host used by the current xAI quickstart). `api.x.ai` still counts. (#76) @Anshieee fixed this in #83. Thank you.
- Perplexity's own SDKs are now detected. The Python package `perplexityai` (imported as `perplexity`) and the npm package `@perplexity-ai/perplexity_ai` now produce a Perplexity row, so an app that calls Perplexity through its own SDK is reported as "Called in code" instead of missed. (#77) @Anshieee fixed this in #84. Thank you.
- A Bedrock call in Rust written through the client type is a call. `bedrock::Client::converse_stream(&client)`, with the crate imported as `use aws_sdk_bedrockruntime as bedrock`, used to leave Bedrock at "mentioned", because only the method form `client.converse_stream()` was read. `bedrock::Client::new(&config)` and `invoke_model_with_bidirectional_stream` count too.
- A vendor class imported under an alias with a leading underscore counts. `from tavily import TavilyClient as _TavilyClient` and then `_TavilyClient(api_key=...)` is a Tavily call. The underscore check now looks at the SDK's own name, so a private SDK helper under a public alias is not a call.
- An OpenAI or Anthropic client class under an alias follows its base URL like the plain name does. `OpenAI as _VertexOpenAI` with a base URL from config is an unlisted endpoint, not OpenAI. A tracing wrapper under an alias, `import { OpenAI as PostHogOpenAI } from "@posthog/ai"`, still counts for PostHog.
- More dynamic import forms in JavaScript are read: a call on an inline import, `(await import("@ai-sdk/xai")).createXai(settings)`, an import inside `yield* Effect.promise(() => import("pkg"))`, a module kept on the object with `this.fal = await import("@fal-ai/client")`, a class taken from a loader function that is given the package name, and a `require` or `await import` that the formatter moved to the next line.
- An SDK request function handed to a wrapper is a call: `trace_sdk_call(provider, base_url, dashscope.Generation.call, model=...)`.
- Spring AI model builders count for vendors other than OpenAI and Anthropic. `VertexAiGeminiChatModel.builder()` under `org.springframework.ai` is Vertex AI. The OpenAI and Anthropic builders take their base URL elsewhere, so they are left to the endpoint rules.
- The Claude Agent SDK (`@anthropic-ai/claude-agent-sdk` on npm, `claude_agent_sdk` in Python) is in the table under Anthropic. Only `query()` and `ClaudeSDKClient` are calls. `tool()`, `createSdkMcpServer()`, `HookMatcher`, the options object and the session file readers send nothing, so alone they stay a mention.
- Also new in the table: 19 official `@ai-sdk/*` provider packages for vendors that already had a row, the Go `customsearch` module (Google Programmable Search), `edge-tts-universal` and `venice-ai-sdk-provider`.
- Some SDK names are no longer read as calls: an exported constant (`HUMAN_PROMPT.split()`), the HTTP client helpers (`DefaultAsyncHttpxClient`, `DefaultHttpxClient`, `DefaultAioHttpClient`), a returned sentinel (`return OMIT`) and a method passed to `inspect.signature(...)`.
- `aiplatform.us.rep.googleapis.com` and `aiplatform.eu.rep.googleapis.com` are Vertex AI. They used to show up as unlisted endpoints.
- A Python import written over several lines is read. `from deepgram import (` with the names on the next lines, which is what black and ruff produce for any long import, used to bind no name, so the client built below it was not seen and the vendor stayed "mentioned". A backslash continuation is read the same way. Every Haystack integration import is long enough to be wrapped, so those were hit most.
- A class that extends an SDK data, event or callback type is not a call: `class ThoughtDeltaEvent(ContentDeltaEvent)` or `class Collector(ResultCallback)` no longer counts as code that calls the vendor. A class that extends a client class still does.
- Haystack's `GoogleGenAIChatGenerator(api="vertex", ...)` is Vertex AI, not the Gemini API.
- About 90 more packages count for vendors that already had a row. Each one was checked on its registry and on the vendor's or the framework's docs page.
  - Vendor SDKs on npm: `ai21`, `@daytona/sdk`, `@elevenlabs/client`, `@heygen/streaming-avatar`, `@heygen/liveavatar-web-sdk`, `@llamaindex/llama-cloud`, `olostep`, `parallel-web`, `replicate-stainless`, `unstructured-transform-client`, `google-search-results-nodejs`, `@google-cloud/agentplatform`, `@braintrust/otel`, `opik-openai`, `opik-langchain`, `opik-vercel`.
  - Vendor SDKs in Python: `olostep`, `youdotcom`, `zai` (Zhipu / Z.ai, with `ZAI_API_KEY`), `kagiapi`, `unstructured_transform_client`, `serpapi_search_tools`, `sagemaker.serve` and `sagemaker.predictor`, `snowflake.cortex`.
  - Go modules: Daytona, ElevenLabs, LlamaCloud (`llama-parse-go`), Olostep, Zep, turbopuffer, Upstash Vector, SerpApi, Firecrawl's new path, Deepgram, AssemblyAI, Kagi, Spider, Arize (`arize-otel-go`), Datadog (`dd-trace-go/v2/llmobs`) and PostHog (`posthog-go/otel`).
  - LangChain packages: `langchain_openrouter`, `langchain_nebius`, `langchain_linkup`, `langchain_firecrawl`, `langchain_olostep`, `langchain_parallel`, `langchain_litellm`, `@langchain/openrouter`, `@langchain/together-ai`, `@langchain/qdrant`, `@langchain/pgvector`, `@langchain/google`, `@parallel-web/langchain`.
  - LlamaIndex modules: `llama_index.tools.tavily_research`, `.tools.exa`, `.tools.brave_search`, `.tools.linkup_research`, `.tools.elevenlabs`, `.postprocessor.cohere_rerank`, `.embeddings.deepinfra`, `.llms.nebius`, `.llms.helicone`, `.llms.vercel_ai_gateway`, `.readers.apify`, `.readers.assemblyai`, `.retrievers.you`. In LlamaIndex.TS, `openai()`, `openaiResponses()` and `OpenAIEmbedding` from `@llamaindex/openai`.
  - AI SDK providers and tools: `@exalabs/ai-sdk`, `@tavily/ai-sdk`, `firecrawl-aisdk`, `linkup-ai-sdk`, `@olostep/ai-sdk`, `@spider-cloud/ai-sdk`, `@parallel-web/ai-sdk-tools`, `@youdotcom-oss/ai-sdk-plugin`, `sambanova-ai-provider`, `voyage-ai-provider`, `workers-ai-provider`, `@mem0/vercel-ai-provider`, `@portkey-ai/vercel-provider`, `ollama-ai-provider-v2`.
  - Haystack classes: `AmazonBedrockChatGenerator`, `MistralChatGenerator`, `OpenAIResponsesChatGenerator`, `AzureOpenAIResponsesChatGenerator`, `HuggingFaceAPIChatGenerator`, `GoogleAIGeminiChatGenerator`, `VertexAIGeminiChatGenerator`, `AnthropicVertexChatGenerator`, `LiteLLMChatGenerator` and `assemblyai_haystack`.
- Classes from a shared framework module count by name: LangChain JS `ChatNovitaAI`, `Serper`, `ApifyDatasetLoader`, `AudioTranscriptLoader` (AssemblyAI) and `LangChainTracer` (LangSmith); LangChain `AssemblyAIAudioTranscriptLoader` and `SpiderLoader`; LlamaIndex `FireCrawlWebReader` and `SpiderWebReader`. `BraveSearch.from_search_kwargs(` and `OpenSearchVectorSearch.from_documents(` count like the plain constructors.
- A general SDK counts only through its AI call. The Cloudflare SDK (`cloudflare` on PyPI and npm, `cloudflare-go`) is Workers AI at `client.ai.run("@cf/...")`, and so is `createAI({ binding: env.AI })`. `dd-trace` is Datadog LLM Observability at `tracer.init({ llmobs: { ... } })` and `tracer.WithLLMObsEnabled(true)`. `googleapis` is Programmable Search at `google.customsearch(` and `build("customsearch", ...)`. Firebase AI Logic is the Gemini API at `new GoogleAIBackend()`. A SQL string that starts `SELECT AI_COMPLETE(` or `SELECT SNOWFLAKE.CORTEX.` is Snowflake Cortex. Creating a DNS zone or starting plain APM tracing gives no row.
- `langchain_unstructured` is the hosted Unstructured API only with `partition_via_api=True`, and LlamaIndex `Mem0Memory` is Mem0 Platform only through `Mem0Memory.from_client(`. Without those the code runs locally.
- LangChain JS `new ChatGoogle({ platformType: "gcp" })` is Vertex AI.
- `new OpenAI({ posthog })` from `@posthog/ai/openai` adds PostHog LLM analytics next to OpenAI. The same goes for the Anthropic wrapper.
- `oci.generative_ai_inference.AsyncGenerativeAiInferenceClient(` counts like the sync client.
- `ChatLiteLLM(model="openai/...")`, LlamaIndex `LiteLLM("gpt-...")` and Haystack `LiteLLMChatGenerator(model=...)` name the vendor in the model id, the way `litellm.completion` does. `ai.get_model("openai:gpt-...")` from the AI SDK for Python is read the same way.
- New hosts for vendors already in the table, each taken from the vendor's docs: Mistral regional hosts (`api.eu.mistral.ai`, `api.us.mistral.ai`), Alibaba Model Studio workspace hosts (`<workspace>.<region>.maas.aliyuncs.com`), `api.hyperbolic.ai`, AssemblyAI's LLM Gateway and speech hosts (`llmgw.us.assemblyai.com`, `tts.us.assemblyai.com`, and `eu`), Unstructured Transform (`transform.unstructured.io`), `ydc-index.io` without `api.` in front (You.com), the Langfuse gateway (`gateway.cloud.langfuse.com` and its regions) and Apify's hosted MCP server (`mcp.apify.com`, with `APIFY_TOKEN`). They used to show up as unlisted endpoints or not at all.
- Two path rules: `api.datadoghq.com/api/intake/llm-obs/` (any Datadog site) is Datadog LLM Observability, and a Snowflake Cortex base URL that ends at `/api/v2/cortex` counts without a trailing slash, which is the form Snowflake gives for the Anthropic SDK.

## v0.5.16 (2026-12-26)

The AI SDK's evaluate call, base URL defaults read by name, `from google import genai`, and fewer calls read out of text. Rules are at version 22, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.16
```

- The AI SDK's `experimental_evaluate` is a call now. It counts under the name the file imports it by, so `import { experimental_evaluate as evaluate } from "ai"` and then `evaluate({ model: "typesafe-ai/jev", ... })` gives a TypeSafe AI row with the file and line of the call. A method call like Playwright's `page.evaluate(` does not count, and neither does an `evaluate` imported from another package.
- A `typesafe-ai/jev` model id names TypeSafe AI in the other AI SDK calls too.
- A URL that is the default of a base URL setting read by name is an endpoint. That covers `api_url("SERPER_BASE_URL", "https://google.serper.dev")`, `conf().get("linkai_api_base", "https://api.link-ai.tech")` and `os.environ.get("OPENAI_API_BASE", "https://api.openai.com/v1")` as a value in a dict. The name and the URL can sit on separate lines. Before, the host was only a mention unless the variable it was assigned to had base URL in its name. It counts for a vendor's host or a URL that looks like an API, so a test report server behind an `ENDPOINT` name gets no row.
- A call quoted in a string is text. `"Check your LLM(model=...) configuration"` in an error message and `new OpenAI()` inside a usage string used to count as calls. Code inside the braces of an f-string or a template literal still counts.
- A vendor module imported one level down from its namespace now counts. The Google Gen AI SDK is imported as `from google import genai`, and Vertex as `from google.cloud import aiplatform`. Both lines name only the namespace, so a file that built a client and sent a request was reported as mentioning a model id, with no subprocessor row. On mem0 this adds `genai.Client()` and `generate_content` evidence to the Gemini row and `aiplatform.init()` to the Vertex row, and changes no other row. `import google.generativeai`, `import google.genai`, the `@google/genai` npm package and `from google.genai import types` were already read correctly. @TurkishTM fixed this in #75. Thank you.
- `from langchain_aws import SagemakerEndpoint` is SageMaker. It used to add Bedrock evidence as well, and a helper imported from `langchain_aws.llms.sagemaker_endpoint` made Bedrock a called row.

We found the first three by reading two repos by hand that are not in our report. We reran the 104 pinned apps of our AI supply chain report with v0.5.15 and v0.5.16. 85 reports are the same apart from the version line. In 18 apps only the evidence changes, and the rows stay the same. One app changes a row. In DB-GPT the 01.AI (Yi) row goes from mentioned to called, because its config sets `https://api.lingyiwanwu.com/v1` as the default of `YI_API_BASE` for its Yi client.

## v0.5.15 (2026-12-26)

Two new vendors, more Go SDKs, and fewer false endpoints. Rules are at version 21, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.15
```

- Amazon SageMaker AI endpoints is a new row. It comes from the npm package `@aws-sdk/client-sagemaker-runtime`, the Go `sagemakerruntime` packages (SDK v1 and v2), `runtime.sagemaker.<region>.amazonaws.com` hosts, `boto3.client("sagemaker-runtime")`, LangChain `SagemakerEndpoint` and `SageMakerRuntimeClient`.
- OCI Generative AI (Oracle Cloud) is a new row. It comes from the Python modules `oci.generative_ai_inference` and `langchain_oci`, the npm package `oci-generativeaiinference`, the Go module `oci-go-sdk/v65/generativeaiinference`, `inference.generativeai.<region>.oci.oraclecloud.com` hosts and `ChatOCIGenAI`. The vendor table now has 114 model APIs, up from 112.
- More Go and Kotlin clients count. Go: the `charm.land/fantasy` providers (OpenAI, Azure, Anthropic, Google, Bedrock, Vercel and OpenRouter), `github.com/IBM/watsonx-go`, `github.com/hupe1980/go-huggingface` and the v1 SDK's `aws-sdk-go/service/bedrockruntime`. Kotlin: the `BedrockRuntimeClient { }` builder.
- `codestral.mistral.ai` is Mistral. It used to show up as an unlisted endpoint.
- Code split over lines is read. That covers a Python `base_url` default chain (`cfg.url` then `or os.getenv(...)` then `or "https://..."`, one per line), a lazy load whose call spans lines (`await loadPeer(` ... `import("x")` ... `)`) and a URL ternary with `? "https://..."` and `: "https://..."` on their own lines.
- Some URLs are no longer read as AI endpoints. A link to a vendor's web page (`ollama.com/library`, `/download`, `/blog`, `/pricing`, `/install.sh`) is not an API call, and neither is a `modelsUrl` link. An OAuth, token or userinfo URL is a login, so it no longer makes an unlisted AI endpoint row.

We found these by checking 12 AI repos by hand that are not in our report. We reran the 104 pinned apps of our AI supply chain report with v0.5.14 and v0.5.15. 80 reports are the same apart from the version line. In 10 apps only the evidence changes, and the rows stay the same. 14 apps change rows. Seven lose unlisted endpoint rows that were login or token URLs (jcode, Decepticon, hermes-agent, goose, gitdiagram, orca and zeroclaw). In meetily, DB-GPT and OpenMausBot, Ollama Cloud goes from called to mentioned, because the only evidence was a link to the ollama.com download or library page. The You.com row in anything-llm and the Serper row in SillyTavern go from mentioned to called. promptfoo gains a called SageMaker row. In cline the unlisted Oracle host becomes a called OCI Generative AI row, and goose gains that row as mentioned.

## v0.5.14 (2026-12-26)

Chroma is now found from its client packages. Rules are at version 20, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.14
```

- Chroma got a row only from `CHROMA_API_KEY` or its cloud host `api.trychroma.com`. An app that used the client without either got no row at all. Now the Python imports count (`chromadb`, `langchain_chroma` and `llama_index.vector_stores.chroma`). So do the pip and npm packages `chromadb` and `chromadb-client` and the Go module `github.com/amikos-tech/chroma-go`. The row is named Chroma now, not Chroma Cloud. It has the same note as Qdrant and Weaviate: you can host Chroma yourself, so it's a subprocessor only if you use Chroma Cloud. Reported by @TurkishTM in #74.

We reran the 104 pinned apps of our AI supply chain report with v0.5.13 and v0.5.14. 93 reports are the same apart from the version line. Eight apps gain a Chroma row. Seven of them call it (dify, open-webui, DB-GPT, LangBot, kotaemon, textgen and serviette) and promptfoo only mentions it. In anything-llm and n8n the Chroma row goes from mentioned to called. In langflow only the row name changes. In kotaemon one `llama_index.vector_stores.chroma` import moves from the LlamaIndex row to the Chroma row. No other finding changed.

## v0.5.13 (2026-12-26)

Three fixes: LiteLLM model ids in repos that declare LiteLLM, a false vendor row from an app's own function named after a vendor, and Clojure support. Rules are at version 19, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.13
```

- LiteLLM `provider/model` ids (`openai/gpt-4o`, `gemini/gemini-2.0-flash`) were routed to their vendor only when the code imported `litellm`. They now also route when the repo lists `litellm` in `requirements*.txt` or `pyproject.toml`, or pins it in a pip `*constraints.txt`. An app that runs LiteLLM as a proxy from config, or from a launcher that pins it, now gets those vendors as called instead of mentioned.
- `function OpenAI(` or `def OpenAI(` is the app's own declaration, not a call to the vendor. An SVG icon component named `OpenAI` made a called OpenAI row. Declarations no longer count as calls.
- Clojure is read. `.clj`, `.cljs` and `.cljc` files get the language-neutral line rules (with `;` comments skipped), and `deps.edn` and `project.clj` are matched against the JVM artifact table.

We reran the 104 pinned apps of our AI supply chain report with v0.5.12 and v0.5.13. 99 reports are byte-for-byte the same. DeepTutor, airi and pentagi lose declaration findings but keep the same vendor rows. openui gains Gemini and Mistral as called, through its LiteLLM proxy config. langflow reads one more file, so only its counts change.

## v0.5.12 (2026-12-25)

Scans now use about a third of the CPU time, and two fixes from @TurkishTM find vendors that v0.5.11 missed. Rules are at version 18, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.12
```

- A package folder named `build`, `dist`, `out` or `coverage` was skipped as build output wherever it sat, so a vendor called from `internal/build/` never reached the report. Those four names are now skipped only at the repository root or next to a package manifest (`packages/app/dist` beside `packages/app/package.json` is still build output). `target` is still skipped anywhere, because a Rust workspace member built on its own writes to `crates/foo/target`. @TurkishTM fixed this in #72.
- An npm alias dependency (`"my-openai": "npm:openai@^4.0.0"`) was looked up under the alias name, so the package it installs wasn't reported. The alias now resolves to the package it names. @TurkishTM fixed this in #73.
- Scans are about 3x faster. On one core, n8n went from 83 s to 26 s and openclaw from 260 s to 79 s. A line rule now runs only on files and lines that contain a word every match of that rule needs. On its own, this change leaves the reports byte-for-byte the same on n8n, openclaw, simonw/llm and the 104 pinned apps of our AI supply chain report.

We reran those 104 apps at their pinned commits with v0.5.11 and v0.5.12. In 102 the vendor rows and findings are the same. Two apps gain findings from folders that are no longer skipped: AutoGPT's Next.js route folder `(platform)/build/` (a Vercel AI SDK import) and strix's `strix/tools/coverage/` package (an OpenAI Agents SDK import and its tools). No finding was dropped. In 19 apps the file counts in the report header go up for the same reason.

Thanks to @TurkishTM for both fixes.

## v0.5.11 (2026-12-24)

This release fixes wrong and missed vendors in apps built on LangChain4j, LiteLLM, Haystack, Mastra, LlamaIndex, Semantic Kernel and Pydantic AI. Rules are at version 17, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.11
```

Wrong results that are fixed:

- LlamaIndex's `HuggingFaceLLM` downloads the weights and runs the model in your process. It was listed as a Hugging Face Inference call. It's now "Hugging Face models run locally" (#57).
- In a Maven or Gradle project, a package folder named `example` under `src/main/java` made the code count as sample code. Folders below `src/main/java`, `kotlin`, `scala` and `groovy` are now read as package names (#60).
- A class named like `AnthropicChatModelTest.java` under `src/main/java` was skipped as a test. In a main source set it now counts as product code (#61).
- LiteLLM: `def completion(...)` was read as a call. And `litellm.completion(**kwargs)`, whose model comes with each request, took its vendor from another import in the file, such as `import openai.error`. A definition is no longer a call, and a LiteLLM call with no model names no vendor (#63).
- An Ollama or vLLM client whose base URL comes from config was listed as an unlisted "configured" endpoint. It now stays that self-hosted server. A watsonx.ai base URL from config stays IBM watsonx.ai.

Vendors that were missed:

- LangChain4j: `PineconeEmbeddingStore`, `AzureAiSearchEmbeddingStore`, `TavilyWebSearchEngine` and `SearchApiWebSearchEngine` builders count as calls. Stores you can host yourself (Qdrant, Milvus, Chroma and so on) still count only through their cloud host names (#62). `WatsonxChatModel` is IBM watsonx.ai.
- Semantic Kernel (C#): `AddOpenAIChatCompletion`, `AddAzureOpenAIChatCompletion`, `AddGoogleAIGeminiChatCompletion`, `AddVertexAIGeminiChatCompletion`, `AddMistralChatCompletion` and the embedding ones count as calls. `AddOpenAIChatCompletion` with an `endpoint` goes where the endpoint points (#59).
- LlamaIndex.TS packages such as `@llamaindex/mistral`, `@llamaindex/anthropic` and `@llamaindex/groq` map to their vendor (#58).
- Haystack components map to their vendor: `OpenAIGenerator`, `OpenAIChatGenerator`, `OpenAITextEmbedder`, `OpenAIDocumentEmbedder`, and `haystack_integrations` ones like `AnthropicChatGenerator`. An `api_base_url` moves them like any base URL (#66).
- Mastra: in a file that imports `@mastra/core`, a model-router id like `model: 'openai/gpt-4.1'` is a call to that vendor (#67).
- Pydantic AI: the `google:` model prefix is the Gemini API (#69).
- New vendor: Supabase, through LangChain's and LlamaIndex's `SupabaseVectorStore`. A plain Supabase client is your app's database, so it isn't listed (#56).
- `agent.olostep.com` is Olostep (#42). `opencode.ai/inference/...` is OpenCode's gateway and is listed as OpenCode Zen (#43).
- Microsoft.Extensions.AI NuGet packages are read as mentions. @TurkishTM did this in #54 (issue #35). Thank you.

We reran 106 open-source AI apps at their pinned commits: the 100 apps of our AI supply chain report and 6 more from earlier runs. Rows changed in 12 of them, and we read each changed row at its line. OpenCode's gateway is now named in 6 apps, where it was an unlisted endpoint or missing. Supabase is new in Flowise, Langflow and n8n. Cloudflare's AI endpoint is named in 2 apps, and Olostep is a call in khoj. No vendor row was dropped.

## v0.5.10 (2026-12-23)

Package registries were showing up as unlisted AI endpoints. That's fixed. Rules are at version 16, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.10
```

- A file that used a model and also searched `registry.npmjs.org` got the registry listed as an unlisted AI endpoint. That was wrong. Package registry hosts such as npm and PyPI now never count as AI endpoints. The full host list is in #53.
- @TurkishTM fixed this in #53 (issue #39). Thank you.
- A scan run in a terminal that finds at least one AI vendor now prints one line to stderr asking for a star on this repo. It isn't printed when stderr is piped, when `CI` is set, or when `DIASSO_NO_STAR` is set. The GitHub Action adds the same line at the end of the job summary when it finds a vendor. The PR comment doesn't get it.
- We reran the 50 apps of our 50-app report at their pinned commits. The rows and findings match v0.5.9 for all 50, so none of them had a registry row.

## v0.5.9 (2026-12-23)

This release adds `diasso-scan push drata`. It sends the results of an earlier scan to a Drata Custom Connection. Detection didn't change, so rules stay at version 15.

```
go install github.com/diasso-dev/diasso-scan@v0.5.9
```

- `diasso-scan push drata --connection-id ID` reads the `ai-subprocessors.json` an earlier scan wrote. It sends Drata one record per AI vendor, with up to 200 `file:line` locations. It doesn't send any lines of your code. See [docs/drata.md](docs/drata.md).
- With `--drata-vendors` it also adds each AI subprocessor to Drata Vendors and marks it as a subprocessor. If your Drata plan lacks TPRM, it prints one line and skips that step.
- The API key comes from `DRATA_API_KEY` and is never printed. Set `DRATA_API_URL` for an EU or APAC account. It has to be https.
- A plain scan still makes no network calls. The network is used only when you run `push`, and only to the Drata URL you set.
- The GitHub Action has four new inputs: `drata-token`, `drata-connection-id`, `drata-vendors` and `drata-api-url`. Push runs after the scan, and only when `drata-token` is set.
- So far we've tested push against a local stand-in for the Drata API. It hasn't run against a live Drata account yet.

## v0.5.8 (2026-12-23)

This release reads every dependency in a `package.json`, minified ones too. Rules are at version 15, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.8
```

- A `package.json` dependency was missed when it didn't start its own line (for example `"dependencies": { "openai": "^4.0.0", "@anthropic-ai/sdk": "^0.20.0" }` on one line). Now every `"name": "version"` pair on a line is read. A pair inside a string, such as a `scripts` command or the `description`, still doesn't count.
- A minified `package.json` is now read. The scanner skips lines over 2,000 bytes as generated code, and that used to drop the whole manifest. The 512 KB file limit still applies. A 389 KB one-line manifest takes about 0.4 s to scan.
- @TurkishTM reported this in #20 and fixed it in #49. Thank you.
- Rules are at version 15. We reran the 50 apps of our 50-app report at their pinned commits. No row changed, and each app has the same number of findings as with v0.5.7.

## v0.5.7 (2026-12-23)

This release reads Java, Kotlin, C#, PHP and Swift source and fixes a crash on PostHog/posthog. Rules are at version 14, so a diff against an older baseline prints a rules note.

```
go install github.com/diasso-dev/diasso-scan@v0.5.7
```

- Fixed a crash on PostHog/posthog: v0.5.5 and v0.5.6 stopped with "slice bounds out of range" on a request URL that ends its line after short `${...}` or `%s` placeholders. That line is now read like any other.
- The Action can now comment on a PR. Set `comment: "true"` next to `previous` and it lists each AI vendor the PR adds, with file and line. Later pushes edit the same comment. It needs `pull-requests: write`. On a fork PR it only logs a warning. See [docs/github-action.md](docs/github-action.md#pr-comment).
- Java, Kotlin, C#, PHP and Swift files are now read with the line rules the other languages use: vendor hosts and base URLs, env var names, model ids and known client calls. There is no parser for them, so imports aren't tracked. These files no longer count as "not analysed" in the report header. Scala, Elixir, Dart and C++ still do. On camunda/connectors the report now lists all 8 vendors the code calls (3 before). On Renset/macai, a Swift app, it lists 6 of 7 (0 before).
- In Java and Kotlin, SDK client builders count as calls: `AnthropicOkHttpClient`, `OpenAIOkHttpClient`, `BedrockRuntimeClient`, and LangChain4j `*ChatModel.builder()` in a file that imports `dev.langchain4j`. An OpenAI or Anthropic client built for another vendor's API is listed under that vendor. The scanner sees this from a `.baseUrl(...)` in the builder chain or from the other vendor's host in the same file.
- Test classes named `FooTest`, `FooTests` or `FooFixture` in those five languages are skipped like other tests. A type that only declares a vendor-like name, such as `public record ElasticsearchVectorStore(...)`, is no longer read as a call. A bare `converse(...)` (an app's own method) is no longer a Bedrock call; `client.converse(...)` still is.
- An "Unlisted AI endpoint" row now names the company when its host is in the [models.dev](https://models.dev) catalog (MIT), for example "Regolo AI (api.regolo.ai, named from the models.dev catalog)". The tier stays the same. With this release the binary grows by 28 KB (3.71 MB to 3.74 MB, stripped linux/amd64). A weekly workflow opens a PR when the models.dev catalog changes. The license is in [NOTICE](NOTICE).
- A build from the pre-commit hook (a checkout without tags) now shows the release version in the report header. Before, it showed a Go pseudo-version such as `v0.0.0-20261223075945-1b2c34060b76`.
- Rules are at version 14. On the 60 pinned open-source AI apps of our 50-app report and set C, no row changed. Three large repos with no AI (bitwarden/server, jellyfin, spring-petclinic) still give 0 rows.

## v0.5.6 (2026-12-23)

You can now run the scanner from GitLab CI or as a pre-commit hook. The scanner itself is the same as in v0.5.5. Rules stay at version 13, and apart from the version in the header the reports match v0.5.5.

```
go install github.com/diasso-dev/diasso-scan@v0.5.6
```

- GitLab CI component in `templates/diasso-scan.yml`. It has the same baseline check as the Action. In a merge request it reads the baseline from the target branch, so the MR can't edit the baseline to hide a vendor it adds. See [docs/gitlab-ci.md](docs/gitlab-ci.md).
- `.pre-commit-hooks.yaml`, so pre-commit users can add diasso-scan as a hook. See [docs/install.md](docs/install.md#pre-commit).
- Internal rename only: the Go package `internal/aiinv` is now `internal/scanner` and the CLI source is `scanner_cli.go`. The binary, flags, output files, exit codes, MCP tools, Action inputs and the JSON schema id `diasso.ai-inventory/v1` are unchanged.

## v0.5.5 (2026-12-23)

This release adds a CycloneDX 1.6 AI-BOM as a fourth output. No rule changed, so rules stay at version 13 and a diff against a v0.5.4 baseline prints no rules note. Apart from the version in the header, the three reports match v0.5.4.

```
go install github.com/diasso-dev/diasso-scan@v0.5.5
```

- `--cyclonedx` also writes `ai-bom.cdx.json`, a CycloneDX 1.6 AI-BOM for SBOM tools such as Dependency-Track. Vendors are services, model ids are `machine-learning-model` components and AI packages are `library` components with a purl. Each entry keeps its file and line. The Action has a `cyclonedx` input and output for it. A test checks the file against the official 1.6 schema, and cyclonedx-cli 0.33.1 accepted the BOMs for our test apps and the three examples. See [usage](docs/usage.md#cyclonedx-ai-bom---cyclonedx).
- The `diasso:tier` property keeps our split between a vendor the code calls and one it only mentions, so an SBOM tool can filter on it.

## v0.5.4 (2026-12-23)

This release fixes 13 issues in what the scanner reads. @TurkishTM found two of them (#31, #32) by checking our MaxKB and NextChat reports line by line in #20. Thanks. We found the rest by scanning more open-source AI apps. Rules are at version 13, so a diff against a v0.5.3 baseline will say the rules changed.

```
go install github.com/diasso-dev/diasso-scan@v0.5.4
```

- Deno `npm:` imports like `npm:openai@4` and `npm:@ai-sdk/groq@1` resolve to the same package as a plain import, so SDK clients in Supabase Edge Functions show up. #27
- A vendor URL set as the default of a settings field (pydantic `Field(default=...)`, envalid's `{ default: ... }`, `getattr(settings, "X", "https://...")`) counts like a plain constant. A request in another file that reads it is a call to that vendor. #21
- Ollama Cloud is its own vendor. Requests to `ollama.com` and calls to `ollama.web_search()` or `ollama.web_fetch()` show up as Ollama Cloud. A local Ollama on `localhost:11434` stays self-hosted and isn't listed as a subprocessor. #30
- Vendor URLs inside Django migration files are mentions, not calls. MaxKB had Bocha and Google Programmable Search as called because one data migration stores their URLs. Found by @TurkishTM. #31
- NextChat's Azure path (`deployments/{name}/chat/completions?api-version=...`) reads as an Azure OpenAI call. `sharegpt.com` is listed as an outbound host, not an AI vendor. Found by @TurkishTM. #32
- Strings in translation and locale files (`lang/`, `locales/`, `i18n/`, `translation.toml`) are mentions. mealie's 43 language files no longer make Ollama "called". #38
- The scanner reads Pydantic AI now. Imports from `pydantic_ai.models` and `pydantic_ai.providers`, and model strings like `"google-gla:gemini-2.5-pro"`, point at their vendor. Pydantic AI itself is listed as a library. Stirling-PDF now shows Anthropic and OpenAI as called. #40
- A provider class named for a vendor in an AI provider folder (`AI::Provider::Azure` in Zammad) is read as that vendor. If the URL and key come from admin config, the row is marked as the customer's own key. The project's own `ai.` host (`ai.zammad.com`) is listed as an unlisted AI endpoint instead of being dropped as the project's own domain. #41
- The same rule covers Discourse AI's endpoint classes. Cohere, Mistral, SambaNova and Hugging Face show up there as customer-key rows, not as Discourse's subprocessors. #48
- Tool helpers and context types from a vendor SDK (`BetaToolsetCallContext`, `@beta_async_tool`) and the SDK's private modules don't count as calls. Skyvern still shows Anthropic as called, from its `Anthropic()` client. #44
- A request or client whose key is a literal placeholder (`YOUR_API_KEY`, `unused`, `d`, `sk-...`, `<your-key>`) is a mention. big-AGI's Deepgram stub no longer counts as a call. A placeholder used only as an env default still counts. So does a dummy key next to a base URL, since the request goes to that URL. #45
- In each vendor's file list (the JSON `files` array and the "client call in ..." lines), product files come before dev-only ones like `.github/workflows`, `ai_evals`, `.agents` and `scripts`. #46
- If an AI package's code isn't in the repo, the report header says so. That covers an npm dependency on a folder outside the repo (`file:../`, `link:`) and an LLM crate the scanner has no rules for (`llm_adapter`). The JSON lists them in a new field, `ai_dependencies_outside_repo`. AFFiNE and obsidian-smart-connections both get the note. #47

We ran v0.5.3 and v0.5.4 on the 50 apps in our report, at the same commits. 21 rows changed. Called rows went from 1046 to 1053, and Ollama Cloud and NextChat's Azure are among the new ones. We checked every changed row by hand.

## v0.5.3 (2026-12-23)

Three of the scanner changes in this release are pull requests from people outside the team. Thanks @haseemajaz and @TurkishTM. Rules are at version 12, so a diff against a v0.5.2 baseline will say the rules changed.

```
go install github.com/diasso-dev/diasso-scan@v0.5.3
```

- Read pip requirements from a `requirements/` folder (`requirements/base.txt`, `backend/requirements/default.txt`) and from pip-tools `requirements.in` files, not just `requirements*.txt`. A plain `.txt` outside a `requirements/` folder and `constraints.txt` are still skipped. By @haseemajaz in #33.
- A static method on a vector store's class counts as a call, the way its constructor does. Flowise builds Astra DB with `AstraDBVectorStore.fromExistingIndex(...)` and `AstraDBVectorStore.fromDocuments(...)`, and Milvus with `Milvus.fromExistingCollection(...)`. The report listed both as "to confirm" with no client call, because the call pattern stopped at `AstraDBVectorStore(` and `Milvus(`. It now allows `.method(` after the class name. A mention on its own, and a call written in a comment, still don't count. By @TurkishTM in #36.
- Composer: `laravel/ai` is mapped, so a PHP app that requires it now shows the Laravel AI SDK in the libraries list, at the line the package is declared on. The package sits in front of several vendors and doesn't name one. The vendors come from `config/ai.php`, which the scanner doesn't read yet, so the row is a library and never a subprocessor. By @TurkishTM in #37.
- The GitHub Action prints a README badge after each scan: a line of Markdown that says `AI vendors: N`, where N is how many vendors your code calls. It's in the log, the step summary and the new `badge` output, so you can copy it from any of them. For a public repo on github.com the badge links to that repo's scan on diasso.dev. Otherwise it links to this repo.
- The README has the TensorBlock MCP Index badge, from @wilsonccccc in #34.

## v0.5.2 (2026-12-22)

A user read our three example reports line by line and sent us five problems. All five were real. This release fixes them. Rules are at version 11, so a diff against a v0.5.1 baseline will say the rules changed.

```
go install github.com/diasso-dev/diasso-scan@v0.5.2
```

- LangChain model strings count as calls now. If product code calls `init_chat_model` or `initChatModel`, a `provider:model` string like `"anthropic:claude-haiku-4-5"` tells you which vendor gets the prompt. It works the way LiteLLM routes already did. A `provider/model` string counts too, but only when the repo has a `load_chat_model` helper that splits it and passes `model_provider=`. So does `model_provider="fireworks"` handed to a wrapper that forwards it. The string has to be a value in code. A lookup-table key, a quoted word in a prompt or help text, and anything under tests, docs or examples stay mentions. A class imported from a `langchain_<vendor>` package already counted when the code builds it. If the code only uses it in `isinstance()` or a type hint, it is still a mention. The chat-langchain example now has Anthropic, OpenAI, Gemini and Fireworks as called, each at the line in `src/agent/config.py` where its model is set.
- A vendor's login and console hosts are that vendor's. `auth.openai.com`, `platform.openai.com` and `console.anthropic.com` now count as mentions of OpenAI and Anthropic, never as an unlisted AI endpoint. Other hosts under a vendor's domain stay unlisted endpoints, because they can be another product: `api.inference.wandb.ai` is W&B Inference, not W&B Weave. Shared cloud domains (googleapis.com, amazonaws.com, azure.com and a few more) don't name a vendor.
- Unlisted endpoints that all come from one file share one row in the Markdown reports, with a count. That file is usually a provider catalog. The old fabric example had 63 of these rows. The new one has 3: one for the 47 hosts in fabric's provider catalog, and two hosts on their own. The JSON still has one entry per host.
- The Markdown reports name the scanner version and rules version in the header. The JSON already did.
- Pass `--repo github.com/owner/name` and `--commit <sha>` and each evidence line in the Markdown reports links to that line on GitHub. Local scans, other hosts and branch names stay plain text. The GitHub Action now passes the host with the repo name, so its reports get the links.
- The example reports in `examples/` dated from v0.1.0 and didn't say so. We ran v0.5.2 again on the same commits. A test now fails the release if they come from another version.
- The README's accuracy line quoted v0.3.2. It now quotes our latest first-contact run, v0.3.4 on 12 apps it had never seen.
- Windows fixes that missed v0.5.1. Yievu sent us the list of tests that fail on Windows. Five were test setup that only works on Unix. Two pointed at real bugs. An MCP root like `file://C:/repo` or `file:///C:repo` was read as a path relative to the working folder. Roots have to be absolute paths now, and a root on another host is refused outside Windows. A Windows junction is now refused like a symlink. Before, one inside an allowed folder could take the scan outside it, and one in `--out` could move where the reports are written. The home-folder check ignores case on Windows. CI runs the tests on Windows and macOS too.

We ran v0.5.1 and v0.5.2 side by side on the 50 apps in our report, at the same commits. No called row changed in any of them. 13 unlisted endpoints went away: 12 were `auth.openai.com` and one was `auth.x.ai`. Two apps got a new Hugging Face mention, for a `huggingface.co` link in their settings screens. None of the 50 sets LangChain model strings this way, so the LangChain rule only shows up in the chat-langchain example and our tests.

Still open. A model id quoted in a prompt can still show up in a called vendor's Models column. chat-langchain's prompt tells the agent not to invent ids like `claude-3-5-sonnet-20241022`, and that id is listed under Anthropic. A model that `init_chat_model` reads from config or the environment at run time is still not resolved.

## v0.5.1 (2026-12-22)

Three pull requests from people outside the team went in this time. Thanks to Yievu and TurkishTM. Four more vendors are found now, and the scan reads dependency files for more languages. See the list below. Rules are at version 10, so a diff against a v0.5.0 baseline will say the rules changed.

- Detect Cartesia, Portkey, Runway and Writer SDKs and API hosts.
- Report direct SDK dependencies from .csproj, mix.exs, Package.swift and pubspec.yaml as mentions.
- Composer: `composer.json` is read for the first time, so a PHP app that declares `openai-php/client` or `openai-php/laravel` in `require` now shows OpenAI as mentioned, at the line the package is declared on. The row is a mention, not a call: nothing in `composer.json` shows the library being called.

Still open. Only those two packages are mapped, and only the top-level `require` object is read: `require-dev` is skipped, and a package that arrives inside another one is not seen. PHP source is not read at all, so a vendor reached through a hand-written PHP HTTP client is missed.

## v0.5.0 (2026-12-21)

Your coding agent can run the scan now. Ask Claude Code, Cursor or VS Code which AI vendors a repo sends data to. It calls the scanner and answers with the vendors and the lines behind them, so it doesn't have to grep for SDK names and guess.

```
go install github.com/diasso-dev/diasso-scan@v0.5.0
claude mcp add diasso-scan -- diasso-scan mcp
```

- `diasso-scan mcp` starts an MCP server over stdio. It has three tools. One gives back the JSON. One gives back `AI-SUBPROCESSORS.md`, and one the questionnaire draft. The rules and reports are the same as a normal run.
- It only reads. It writes no files. It scans inside the folders you pass, the client's MCP roots, or the folder it was started in. It won't scan `/` or your home folder. Big answers stop at about 80 KB so they fit in the agent's context. A cut answer says so.
- There's a Claude Code plugin too. Run `/plugin marketplace add diasso-dev/diasso-scan` and then `/plugin install diasso-scan@diasso`. It sets up the server and adds a skill that tells Claude when to use it. You still need the binary on your PATH.
- For Claude Desktop the release has `diasso-scan-0.5.0.mcpb`. It holds the macOS, Linux and Windows builds. Desktop asks which folders it may read.
- Setup for Codex, Cursor, VS Code and the rest is in docs/agents.md. So are a Cursor rule and an `AGENTS.md` snippet.
- Detection rules didn't change. They're still version 9, and the JSON schema is the same.
- One catch. If you have a folder called `mcp`, scan it as `diasso-scan ./mcp`. Plain `diasso-scan mcp` starts the server now.

## v0.4.3 (2026-12-20)

- We want to know when the scan gets a row wrong. So a run in a terminal now ends with a link to a new issue form, "A row is wrong or missing". It is just one line. When you pipe the output, or run it in CI or the GitHub Action, it is not there, and the report files never have it.
- That form takes the place of "Missed vendor or wrong finding". It asks for four things. Which repo or snippet, which row, what is true, and your version. The issue page also links to the docs on how the scan works, so you can check what a tier means first.

## v0.4.2 (2026-12-20)

We ran the 50-app report again on v0.4.1, with the same 50 apps at the same pinned commits, and fixed what it found. A few first-user QA items are in too. On those apps, vendors called in code went from 989 to 1011. Every row v0.4.1 had stays. Rows the hand check marked right stayed right, and the three confirmed rows v0.4.1 had lost (open-notebook OpenAI, Aider Cohere, langflow TypeSafe) are back. We read 33 of the rows added since v0.2.1 at their cited lines. All 33 were right.

Still open. A key passed inside an object spread (`createGoogle({ ...creds, baseURL })` in n8n) is missed, so that client still reads as "set by configuration". LiteLLM routes work like a provider registry: they show which providers an app can reach, and a given deployment uses one or two of them. Aider went from 2 called vendors to 14. Files over the size limits are now named, but the scanner still skips them, so a vendor listed only inside a big catalog file is still missed.

```
go install github.com/diasso-dev/diasso-scan@v0.4.2
```

- Rules version 9. A `--diff` against a v0.4.1 baseline lists vendors found only by the new rules as "added (scanner update)".
- Fixed a regression from v0.3.0: an AI SDK client built with a base URL from config (`createAmazonBedrock({ baseURL: config.baseUrl })`, `createVertex(...)`, `new GoogleGenerativeAIEmbeddings({ apiKey, baseUrl: credentials.host })`) was moved to "OpenAI-compatible endpoint set by configuration", and the vendor dropped to "mentioned". Bedrock, Vertex AI and Azure clients sign requests for their own cloud, so a configured address is still that cloud. Any other vendor SDK that gets the vendor's own API key keeps the vendor. A dummy key (`''`, `'no-key'`), no key, or a URL built in place (`${origin}/gateway/...`) still means the client points elsewhere. cline, n8n and OpenMAIC get their Bedrock, Vertex AI and Gemini rows back.
- A vendor's `/v1/models` URL still counts when a key goes with it: a model list fetched with `Authorization: Bearer <key>`, or an address in a provider registry that names the vendor's API key (`ProviderSpec(..., required_env=("OPENAI_API_KEY",), openai_compat_discovery_url=...)`, where a library such as esperanto sends the prompts). A public model list read without a key is still only a mention.
- LiteLLM routes: in a repo that imports LiteLLM, a `provider/model` id in product code or shipped settings (`cohere_chat/command-a-03-2025`, `gemini/gemini-2.5-pro`, `bedrock/...`) counts as a call to that provider, because the prefix is where LiteLLM sends the prompt. The report says so next to the model id. Bare ids such as `gpt-4o` stay mentions.
- Files are scanned in parallel (one worker per CPU). Output order does not change. A large repo scans 3 to 6 times faster.
- Files skipped or cut short by the size limits are named: the first three paths go on stderr after the summary and into the report header. A provider catalog over 512 KB no longer disappears without a word.
- Helicone's proxy hosts (`oai.hconeai.com`, `anthropic.hconeai.com`, `gateway.hconeai.com`) are Helicone, and `gov.chatgpt.com` (ChatGPT's FedRAMP backend) is OpenAI, not unlisted endpoints.
- The "Incomplete" banner lists every language the scanner reads: Python and notebooks, JavaScript / TypeScript with Svelte, Vue and Astro components, Go, Ruby and Rust.

## v0.4.1 (2026-12-19)

Fixes from a scan of 15 young startup repos (15 reported issues, 10 of them real), from bench run 10 (12 repos, AA1-AA8) and from one false "completion logging" finding in activepieces. We compared v0.4.0 and v0.4.1 on 39 repos, each pinned to a commit. No row that v0.4.0 got right is wrong in v0.4.1. Still open: Sim's hosted and bring-your-own-key tools look the same in code, so all its tool vendors stay "called"; n8n hosts that come from credential definitions, and 18 openclaw extension folders, are still missed.

```
go install github.com/diasso-dev/diasso-scan@v0.4.1
```

- Rules version 8. A `--diff` against a v0.4.0 baseline lists vendors found only by the new rules as "added (scanner update)".
- A web link to a consumer chat site (`claude.ai`, `chatgpt.com`) picked by a ternary (`isClaude ? CLAUDE_URL : CHATGPT_URL`) is a link the user opens, not a request (Onlook).
- pi-ai (`@earendil-works/pi-ai`, `@mariozechner/pi-ai`): `getModel("anthropic", ...)` with a literal provider is a call to that provider (Traceroot). A provider from a variable stays unknown.
- New vendors: Daytona (agent sandboxes: `@daytonaio/sdk`, `daytona`, `DAYTONA_API_KEY`, `app.daytona.io` with its `proxy.` and `analytics.` hosts) and Maritime (agent hosting: `api.maritime.sh`, `MARITIME_API_KEY`).
- A URL constant used as a parameter default in a one-line function signature (`function maritimeApi(key, base = MARITIME_API)`) counts as sent when that parameter reaches a request in the next 80 lines (Rowboat).
- `*-example.ts`, `*_example.py` and similar files are examples, unless the name is a verb phrase such as `generate-example.ts`. Folders named `sdk-playground`, `sdks_playground` or `playground-sdk` are dev code. A plain `playground/` folder is still the product (Supermemory).
- `posthog_client = Posthog(...)` with spaces around `=` is a plain PostHog analytics client, not PostHog LLM analytics (Notte). `posthog_client=...` as a keyword argument still counts.
- Cloudflare Workers AI: `env.AI.run(...)` counts as a call, including when `env` is imported from the app's own module (Zero).
- A function call written inside a JSON string (a test case's code field) is not a call.
- Regional hosts are the vendor, not unlisted endpoints: `eu.`, `apac.` and `aws.api.smith.langchain.com` (LangSmith), `api-eu.braintrust.dev` (Braintrust) and `us.`, `eu.`, `jp.` and `hipaa.cloud.langfuse.com` (Langfuse). Tracing vendor findings under `import/` or `importers/` folders, or in `import-*.ts` files, are dev code: they read the customer's traces from those vendors (Latitude).
- A code sample or template literal made of `NAME=value` env lines (onboarding snippets) is sample text, not code.
- A vendor named like the scanned repo or its package scope (Laminar's own repo) keeps its row but gets a note: if it is your own product, those calls go to your own service.
- JSON and YAML files over 256 KB are skipped and listed under size limits, like code files over 512 KB. The report header and the new `files_size_limited` JSON field count every file skipped or cut short for size.
- A vendor host constant behind a fallback reaches the request: `fetch((process.env.GROQ_API_HOST || DEFAULT_GROQ_HOST) + path)`, and one hop through a local built by a host or URL helper (`const groqHost = llmsFixupHost(access.oaiHost || DEFAULT_GROQ_HOST, apiPath)`, then `url: llmsApiUrl(groqHost, apiPath)`). big-AGI now shows 10 more vendors as called.
- `httpx.AsyncClient().get(url)` and `.post(url)` are requests, and so is a URL passed to a verb-named JSON, HTTP or API helper (`self._post_search_json("https://kagi.com/...", headers, body)`, `getJSON(url)`). nanobot's Kagi, Exa and Serper search now show as called.
- Test doubles by file name are test code: `mock-db.ts`, `mocks.py`, `client.mock.ts`, `openai_fake.py`. `mock-interview.ts` and `mockup.tsx` are still product code (airi's pgvector row).
- A provider plugin's address counts with no AI library in the file: an `ApiEndpoint("https://...")` object or a `base_url=` inside a `ModelProvider(`, `ProviderProfile(` or `ProviderSpec(` registration (hermes-agent plugins, nanobot), and a `*_BASE_URL` constant next to a model table with `contextWindow` or `maxTokens` (openclaw extensions). Unknown hosts there are listed as unlisted AI endpoints.
- A static model catalog file (`models.dev/api.json`, NVIDIA's `featured-models.json`, any `.../models.json` or `catalog.json`) is a download, never an AI endpoint (openclaw, n8n).
- E2B, Daytona and Maritime have the new kind `sandbox` ("Agent sandbox / hosting") instead of `llm`.
- A word like "completion" or "prompt" inside a long log message (over 160 characters) is text, not a logged LLM completion. activepieces logged "this will NOT self-heal on deploy completion" and was reported as logging completions.
- A vendor's evidence in the report lists client calls before request URLs, so a billing-link table or proxy allowlist is no longer the first line cited (hermes-agent's Groq row).
- Speed: every rule now checks a literal string it needs before running its regular expression. Scan times on young startup repos: Onlook 31 s to 9 s, Latitude 116 s to 24 s, Cua 187 s to 49 s, Sim 594 s to 136 s.

## v0.4.0 (2026-12-19)

ai-inventory is now Diasso Scan. The rules (version 7) and the reports are the same as in v0.3.4; the names changed, and since the Go module path is one of them, this is v0.4.0 and not a patch.

```
go install github.com/diasso-dev/diasso-scan@v0.4.0
```

- The repository is github.com/diasso-dev/diasso-scan. GitHub redirects the old URL, so existing clones and links keep working.
- The Go module path is `github.com/diasso-dev/diasso-scan`. New versions ship only under that path, so update `go install` lines.
- The Action is `uses: diasso-dev/diasso-scan@v0.4.0`. Its default report folder is `$RUNNER_TEMP/diasso-scan`; the artifact is still called `ai-subprocessors`.
- The binary is `diasso-scan`, and release archives are named `diasso-scan_<version>_<os>_<arch>`.
- The default `--out` folder is `./diasso-scan` (it was `./ai-inventory`), or `./diasso-scan-report` when you run the binary from its own folder. Pass `--out ai-inventory` to keep the old folder.
- Reports start with "Generated by `diasso-scan`". The JSON schema id is still `diasso.ai-inventory/v1`, so an `ai-subprocessors.json` from v0.3.x works as a `--diff` baseline.

## v0.3.4 (2026-12-19)

Fixes from bench run 9 (10 company product repos at pinned commits, bug classes X10-X19) and from a second team's run 9 (Z1-Z4, Z7). On the 10 run 9 repos, 51 scored rows are right and none are wrong, up from 39 right and 5 wrong in v0.3.3, out of 58 vendors the products really call.

- Rules version 7. A `--diff` against a v0.3.3 baseline lists vendors found only by the new rules as "added (scanner update)".
- `const { OpenAI } = require("openai")` inside a docs template literal is a code sample, as `const OpenAI = require(...)` already was (Sentry's onboarding snippets).
- A base URL passed as `...(baseURL ? { baseURL } : {})` may be unset, so the vendor stays called (Formbricks' `createVertex`).
- `dev_settings.py`, `test_settings.py`, `settings_dev.py` and similar files are development config.
- Test folder names match in any case (`testHelpers`, `Tests`). Other skipped folder names still match only in lower case, so a component folder named `Build` or `Coverage` is scanned.
- A Python script with a `uv run --script` shebang or a `# /// script` header is repo tooling when it sits in a folder (Zulip's triage bot under `tools/`). One at the repo root, such as a single-file MCP server, is still the product.
- A constant or setting that holds a vendor's model list URL (`.../v1/models`) is a catalog read, not a call (Sentry's OpenRouter price list). Gemini and Replicate run models under that path, so their `/models` base still counts.
- A JS/TS named import split over several lines (`import {\n  TypeSafeClient,\n} from '@typesafe-ai/sdk'`) binds its names like a one-line import.
- Go: `github.com/anthropics/anthropic-sdk-go/bedrock` is Amazon Bedrock, and a `%s` in a `fmt.Sprintf` host (`bedrock-runtime.%s.amazonaws.com`) is a templated label (Coder's AI Bridge).
- Bifrost provider constants (`schemas.Anthropic`, `schemas.Bedrock`, ...) in a file that imports `github.com/maximhq/bifrost/core/schemas` are calls to those vendors (Mattermost Agents).
- In Camunda `io.camunda:http-json` element templates, the request URL counts as a call (the OpenAI, Hugging Face and ElevenLabs connectors).
- A file whose only Milvus or Qdrant client is a local store (Milvus Lite, embedded Qdrant) no longer credits that vendor with the generic retriever calls in the file. A URI read from the environment with a Lite file as its default still counts, since production can point it at Zilliz Cloud.
- Azure OpenAI's `openai/deployments/<name>/chat/completions` path appended to an endpoint from config is Azure OpenAI.
- Rust `test_*.rs` files (`test_cases_09.rs`, pulled into a test module with `include!`) are tests.
- The search hosts of consumer search engines (`baidu.com`, `sogou.com`, `so.com` and their `www.` hosts, `yandex.com`, `yandex.ru`, `search.yahoo.com`, `search.naver.com`), scraped as HTML, are never unlisted AI endpoints. Other hosts on those domains can still be listed, such as Baidu AI Studio's LLM API at `aistudio.baidu.com`.
- New vendors: Cursor (Background Agents API), E2B, the `@typesafe-ai/sdk` package for TypeSafe AI, Mathpix, Zidong Taichu, and the search APIs AnySearch, Context.dev, Outcrawl, SpecStream and TinyFish.

## v0.3.3 (2026-12-19)

Fixes from bench run 8 (10 company product repos at pinned commits, bug classes X2, X3, X4, X6 and X9). On those repos 39 of the 42 scored rows are right, up from 35 of 62 in v0.3.2.

- Rules version 6. A `--diff` against a v0.3.2 baseline lists vendors found only by the new rules as "added (scanner update)".
- An OpenAI or Anthropic client whose base URL comes from that vendor's own override setting (`baseURL: config.OPENAI_BASE_URL`, `base_url=settings.ANTHROPIC_BASE_URL`) now counts as a call to that vendor, as `process.env.OPENAI_BASE_URL` already did. The "endpoint set by configuration" row stays, because the setting can point elsewhere. v0.3.2 showed OpenAI as "mentioned" for Firecrawl's `createOpenAI` in `generic-ai.ts`.
- A URL whose path starts with `/mcp` is an MCP server. It shows up as MCP use, including deeper paths like `/mcp/sse` and URLs in template strings, and is no longer listed as an unlisted AI endpoint or a call to the vendor's API. Until now only GitHub's MCP server got this treatment. inkeep's MCP catalog (`mcp.exa.ai/mcp`, `mcp.granola.ai/mcp` and 8 more) drops 9 unlisted endpoints and an Exa "called" row, and lobe-chat's official MCP list drops 19 unlisted endpoints and a Parallel row.
- New vendors: Google Cloud Vision API (`vision.googleapis.com`, `google-cloud-vision`, `@google-cloud/vision`; roboflow's OCR block), Chutes (`llm.chutes.ai`, `api.chutes.ai`) and Tinfoil (`inference.tinfoil.sh`).
- ETL source connectors read the customer's own account at a vendor (`source-openai` pulls the organization usage API, `source-anthropic` pulls cost reports), so their requests are not calls and their findings show as mentioned. This covers Airbyte's `connectors/source-*`, PostHog's `warehouse_sources/sources/<vendor>` and top-level folders like Estuary's `source-anthropic`. A top-level `source-*` folder only counts when the rest of its name is a vendor id, so a product folder such as `source-app` still reports its calls. Destination connectors still count.
- A request URL on its own line counts as sent when comment lines sit between it and the call (`fetch(`, a comment, then the URL). The scanner looked only at the 3 lines above the URL, so 3 comment lines hid PostHog's ElevenLabs text-to-speech request in its desktop app.

## v0.3.2 (2026-12-19)

Fixes from bench run 7 (10 new repos at pinned commits, bugs W1-W4): vendors shown as "mentioned" that the app calls, registry base URLs that were not listed, and 3 wrong rows.

- Rules version 5. A `--diff` against a v0.3.1 baseline lists vendors found only by the new rules as "added (scanner update)".
- A vendor host set as `apiHost` (also `api_host`, `defaultApiHost`, `MOONSHOT_AI_API_HOST =`) is that vendor's address, like `baseURL`. chatbox's provider definitions now show Groq, Moonshot, SiliconFlow, Fish Audio, Tencent Hunyuan, Xiaomi MiMo, Zhipu, GitHub Copilot, Qwen and xAI as called, not mentioned.
- A URL passed by position into a field or parameter named for an address, of a class or function defined in the same file, is that address. deer-flow's `ManagedModelProvider("anthropic", "Anthropic", "https://api.anthropic.com")` (dataclass field `endpoint`) and cherry-studio's web-search catalog `capability('searchKeywords', 'required', 'https://api.tavily.com')` (parameter `defaultApiHost`) now count. One-line calls only.
- The app's own Python class that subclasses a vendor SDK class (`class GeminiChatModel(ChatGoogleGenerativeAI)`) uses that vendor (deer-flow). A subclass of a class whose base URL decides the vendor (`ChatOpenAI`, `ChatAnthropic`, `OpenAI`) or of an SDK error, warning or data type (`types.Part`, `openai.BaseModel`) does not count.
- A base URL in a provider-registry file that imports no AI library is listed as an unlisted AI endpoint when an LLM client name is a few lines away (`openaiCompatible({ baseUrl: 'https://api.qnaigc.com' })` in cherry-studio's provider registry, chatbox's LongCat). The client name must be in use there: a call, a member (`ModelProviderType.OpenAI`), a value (`adapterFamily: 'openai'`) or a quoted key. Words in prose strings ("enables LLMs to ..."), declared names (`OPENAI_MODEL =`, `function OpenAISettings()`), bare keys (`OpenAI: 'openai.png'`) and OTel tracers do not count, so an app's own API base, a CDN, PostHog's `api_host` or a trace collector next to them stays out. A URL passed into an address parameter (above) is not listed this way, and neither is an OAuth URL (`tokenEndpoint: 'https://auth.openai.com/oauth/token'`, `/userinfo`, `/revoke`, `/.well-known/...`).
- Not AI endpoints: a vendor's bare site root under a `url:` key (`url: 'https://metaso.cn/'` in cherry-studio's mini-app list), and chat or social platforms (WeCom and other `qq.com` hosts, LinkedIn, DingTalk, Feishu / Lark, Slack, Discord, Telegram). A cloud cluster's root URL (`https://abc-123.eu-central.aws.cloud.qdrant.io`) still counts.
- New web search and crawl vendors, named like Tavily instead of "Unlisted AI endpoint": Tencent Cloud Web Search API (Yuanbao), Crawl4AI Cloud, Desearch and SerpKite (cherry-studio's web-search catalog).
- `api.minimax.cn` is MiniMax, and a `dashscope.aliyuncs.com` subdomain (`coding.dashscope.aliyuncs.com`) is DashScope.

## v0.3.1 (2026-12-19)

Fixes from the v0.3.0 bench (23 repos at their run 6 commits): 5 vendors that v0.3.0 lost and 8 wrong rows.

- Rules version 4. A `--diff` against a v0.3.0 baseline lists vendors found only by the new rules as "added (scanner update)".
- The app's own class that extends a vendor SDK class of the same name, or a LangChain base class, counts as that vendor's client again. Flowise: `ChatXAI extends LCChatXAI` (from `@langchain/xai`), `ChatPerplexity` and `MongoDBAtlasVectorSearch extends VectorStore` bring back xAI, Perplexity and MongoDB Atlas, lost in v0.3.0. A same-name class that wraps no SDK class (nanobot's `MemoryClient`) still does not count. With xAI found again, `grok-beta` is credited to xAI, not OpenRouter.
- `createAzure({ baseURL })` with a base URL from config counts as Azure OpenAI again: the URL is the customer's Azure resource (langfuse, twenty).
- `https://api.githubcopilot.com/mcp/` is GitHub's MCP server, not the GitHub Copilot API. It now counts only as MCP use (Flowise, langfuse, twenty). Copilot's token exchange and chat hosts still count.
- Code inside a vendor's own SDK package built in the scanned repo (a `package.json` or `pyproject.toml` below the root named like the vendor's package) is that SDK, not a call to the vendor. Calls from code outside that folder still count. dify no longer lists "Dify Cloud API" as called from its own `sdks/nodejs-client`; it is mentioned, from UI docs demos. The Dify SDKs (`dify-client`, `dify_client`) are now detected in other apps.
- A docs host (`docs.*`, `*-docs.*`) is never an unlisted AI endpoint (lobe-chat's `modelsUrl` links to docs.cohere.com, inference-docs.cerebras.ai and docs.aihubmix.com). Test helper files (`providerTestUtils.ts`, `test_utils.py`) are tests.

## v0.3.0 (2026-12-19)

Fixes from a hand check of our 50-app report (AI vendors in 50 open-source AI apps): 45 rows were wrong and 142 vendors were missed.

- Rules version 3. A `--diff` against a v0.2.1 baseline lists vendors found only by the new rules as "added (scanner update)".
- Any vendor SDK client built with a base URL goes where that URL points, as OpenAI and Anthropic clients already did. `createMistral({ baseURL })`, `new GoogleGenAI({ httpOptions: { baseUrl: host } })` and `NVIDIAEmbeddings(base_url=self.base_url)` are no longer Mistral, Gemini or NVIDIA calls. A base URL from config reads "not determined". An optional override (`process.env.X`) keeps the SDK's vendor. Shorthand `{ baseURL }` counts as a base URL. A `/openai/v1` path names Azure only for an OpenAI SDK.
- Rust `tests.rs` and `*_tests.rs`, `test_data.py` and `*_test_data.*` files are tests. Static-site folders (`_data`, `_posts`, `_includes`) are dev-only, so a docs site's leaderboard YAML no longer confirms DashScope or Hyperbolic.
- A link key (`docsUrl`, `docs_url`, `helpUrl`, `signupUrl`, `apiKeyUrl` and similar) is a link for people to open, never a request, even on a vendor's API host. A URL inside a longer string (`'LLM_DEEPSEEK_BASE_URL=https://api.deepseek.com'` as help text) is not a base-URL setting.
- In-process and embedded modes are not hosted calls. `QdrantClient(path=...)`, `:memory:` and Milvus Lite (`uri="....db"`) no longer count as Called. LangChain `HuggingFaceEmbeddings` and LlamaIndex `HuggingFaceEmbedding` are listed as "Hugging Face models run locally".
- A class imported from the app's own code that shares a vendor SDK's name (`MemoryClient`, `OpenAI`, `ExaSearchResults`) is not that vendor's client. An SDK's private helper (`_create_usage_metadata`) and an SDK exception built in code (`anthropic.BadRequestError(...)`) are not calls.
- Env var names in an allowlist, a `<NAME>` placeholder or a JSON catalog no longer switch on a tracing vendor (Helicone, Opik, Langfuse). Reading the variable still does.
- A base URL in a plugin or provider manifest (`*.plugin.json`, `provider_descriptors.json`) configures the client and counts as an endpoint. Other JSON is still data.
- New vendors: fal.ai, Black Forest Labs, Stability AI, Baidu Qianfan / ERNIE, Tencent Hunyuan, iFlytek Spark, ModelScope, Meta Llama API, Xiaomi MiMo, StepFun, 01.AI, IBM watsonx.ai, Gemini Code Assist API, GitHub Copilot API, Cloudflare Workers AI, Snowflake Cortex, Dify Cloud, FastGPT, LinkAI, Nous Portal, Vercel v0, BytePlus ModelArk, OpenCode Zen, Venice AI, HeyGen, Fish Audio, Higgsfield, Kling AI, TwelveLabs, Microsoft Edge read-aloud TTS (`edge-tts`), MinerU, Alibaba Document Mind, ModelBest, Doc2X. Gateways and resellers: 302.AI, API2D, CometAPI, PPIO, Gitee AI, APIpie, Tetrate Agent Router Service, PayPerQ, Eden AI, Requesty, AiHubMix, x6.ai, Anspire. Search APIs: Microsoft Web IQ, Keenable, Traversaal Ares, Querit, Metaso, GroundRoute. More hosts for known vendors: `api.bocha.cn`, `mcp.exa.ai`, `mcp.parallel.ai`, `api.you.com`, `*.hf.space`, Volcengine `openspeech.bytedance.com`.

## v0.2.1 (2026-12-19)

- `--help` printed the name of the private build it came from; it now reads `Usage: ai-inventory [PATH] [flags]`.
- Run from the folder that holds the downloaded binary, the default `--out ai-inventory` hit the binary file and failed with "not a directory". The reports now go to `./ai-inventory-report` in that case, and the tool says so on stderr. An explicit `--out` is unchanged.
- Rules version 2 (`rules_version` in the JSON). A `--diff` against a v0.2.0 baseline lists vendors found only by the new rules as "added (scanner update)", which does not trip `--fail-on-added`.
- The README is shorter. Flags, the JSON schema, Action inputs, install steps and the full list of limits moved to [`docs/`](docs/). The README's vendor table is generated from the rules, and a test fails when they drift.

Fixes from a second QA run on five open-source repos (Chatwoot, Activepieces, Twenty, Skyvern, Windmill) and from bench run 5 (open-webui, dify, Flowise, onyx, langflow, quivr).

- Ruby is read: `.rb` files, more gems (`ruby_llm`, `ruby-anthropic`, `gemini-ai`, `langfuse`, `firecrawl-sdk` and others), `OpenAI::Client.new` / `Anthropic::Client.new` (with `uri_base:` / `base_url:`), `Aws::BedrockRuntime::Client.new`, langchainrb `Langchain::LLM::*` classes, RubyLLM `config.<provider>_api_key` and `provider: :openrouter`, ruby-openai `chat(parameters:)` / `audio.transcribe`, HTTParty and Faraday requests, `ENV.fetch("X", "https://...")` defaults, and Rails `*.yml.erb`. `_spec.rb` / `_test.rb` files are tests. Chatwoot: 1 vendor Called (Langfuse) before, 4 now (OpenAI, OpenRouter, Firecrawl, Langfuse).
- Rust is read: `.rs` files and `Cargo.toml` (async-openai, rig, AWS Bedrock SDK, qdrant-client and others), `use` imports, base-URL constants (`pub const X_BASE_URL: &str = "..."`), rig `<provider>::Client::from_env()`, async-openai `Client::with_config(...with_api_base(...))`, `.chat().create(...)`. `#[cfg(test)]` modules are skipped. A vendor URL returned by a function named for a base URL or endpoint (`AIProvider::Groq => Ok("https://api.groq.com/...")` in `get_base_url`, or a Python `return`) is an address.
- Prompt-trace exports are AI-data subprocessors: PostHog LLM analytics (`@posthog/ai`, `posthog.ai`, `posthog_client=`, `$ai_generation` events, the `/i/v0/ai/otel` exporter path), Sentry AI integrations (`vercelAIIntegration`, `openAIIntegration`, `OpenAIIntegration(...)`, `gen_ai.*` span ops), Langfuse's OTLP path `/api/public/otel` and `@langfuse/*` packages. AI-27 lists trace attributes that carry prompts or outputs (`langfuse.observation.input`, `gen_ai.prompt`, `recordInputs: true`, `include_prompts=True`, AI SDK `experimental_telemetry`). Plain PostHog analytics and Sentry error monitoring do not count.
- New vendors: Tavily, Exa, Brave Search, Bing Search, SearchApi, Jina AI, Kagi, Linkup, Parallel, You.com, Serply, Bocha, Spider, Apify, Olostep; AssemblyAI, Deepgram, Unstructured, Zep Cloud, Mem0 Platform; Volcengine Ark (with its region), Inception Labs, TypeSafe AI; Astra DB, Upstash Vector, Azure AI Search, turbopuffer, and Elasticsearch, OpenSearch, Couchbase and MongoDB Atlas through their vector-store classes; Arize / Phoenix, Weave, Opik, Traceloop, Laminar, AgentOps, Lunary, Datadog LLM Observability.
- Dev-only: community integration catalogs (`pieces/community/`, `community-nodes/` and similar), `*_evals/`, `*-evals/`, `evaluation/`, `integration_tests/` and `*_tests/` folders. Windmill: the 3 vendors Called before all came from `ai_evals/`; now 13 are Called from the Rust backend.
- An OpenAI-compatible client named for Azure or sending an `api-key` header (`createOpenAICompatible({ name: "azure-foundry", ... })`) is Azure OpenAI / Azure AI Foundry. Code that writes `NAME=...` into an env file (a dev stack setting `LANGSMITH_TRACING=false`) no longer confirms a tracing vendor. A URL after `cfg.get("x") or "https://..."` is followed to its request.
- An AI SDK factory passed by reference to a builder (`buildProvider(config, createAnthropic)`) is a client, like one called in place. Twenty: OpenAI, Anthropic, Gemini, Groq and Mistral are Called from its provider switch (before, OpenAI and Anthropic were Called only from `claude.ai` / `chatgpt.com` links).
- Evidence lists start with product client calls and requests, then other product rows, model ids, and dev-only rows last.
- A UTF-8 source file with a single literal NUL (`lines.join('\x00')`) is read instead of skipped as binary. A consumer app link (`url: "https://claude.ai/..."` in a listing) is no longer an API endpoint.

## v0.2.0 (2026-12-19)

- Moved from github.com/jtizdev/ai-inventory to github.com/diasso-dev/ai-inventory; update `go install` paths and `uses:` lines.

Fixes from a QA run as a new user on 6 repos outside the bench list (rag-postgres-openai-python, e2b fragments, mods, maybe, spring-petclinic-ai, RAG_Techniques) and from bench run 4.

- Python: the closing `"""` of an assigned multi-line string (a prompt template) on its own line no longer opens a fake docstring. Every `"""` / `'''` opener and closer is tracked (with `r` / `f` / `b` / `u` prefixes), so code after a prompt is read and later docstring examples are not calls. RAG_Techniques: Amazon Bedrock is now found (`helper_functions.py:360`).
- Notebooks: the 512 KB cap applies to the code cells, not to saved outputs (whole file up to 20 MB). RAG_Techniques: 3 notebooks no longer skipped.
- A source file with a NUL byte is no longer dropped silently: it is listed in `truncated` as `skipped, binary content`, counted in `files_skipped_binary` and in the report header. UTF-16 files with a byte order mark are decoded and read.
- Unreadable files and folders are listed in `truncated`, counted in `files_unreadable` and in the report header, and the command prints a warning.
- Azure OpenAI through its v1 endpoint (`base_url=f"{AZURE_OPENAI_ENDPOINT}/openai/v1/"`, or any `AZURE_OPENAI_*` setting) is credited to Azure OpenAI. An `OLLAMA_*` base URL is listed as self-hosted Ollama.
- Java / Kotlin: Maven `pom.xml`, Gradle `build.gradle(.kts)` and version catalogs are read for AI SDKs (Spring AI, LangChain4j, openai-java, anthropic-java, azure-ai-openai, google-genai, AWS `bedrockruntime`). A Spring AI / LangChain4j starter plus its `api-key` property (`.properties` or YAML) counts as Called. spring-petclinic-ai: OpenAI and Azure OpenAI move from Mentioned to Called. Asked for in #4.
- JS/TS: an SDK loaded lazily (`await import("x")`, or a loader wrapping `() => import("x")`) and built from the module object (`new sdk.Mistral(...)`) counts as Called.
- The JSON records `tool_version` and `rules_version`. `--diff` against a baseline from other rules prints a note; a vendor whose evidence (file and match) was already in the baseline is listed as "added (scanner update)" and does not fail `--fail-on-added`. Any other addition still fails.
- `--fail-on-added` without `--diff` is an error. A run without `--diff` removes a stale `ai-subprocessors-changes.md` from `--out`. Reports are written to a temp file and renamed.
- Action: the step summary keeps the command's lines (text block), and each added vendor gets an `::error::` annotation.
- A call on a client built by a function in another file of the repo (`const client = await clientFor(id)`, `clientFor` imported from your own code) is credited to the vendor that function builds, with its flags (`store: false`).
- pgvector similarity searches in SQL (`ORDER BY embedding <=> $1::vector`) are retrieval calls; a `WHERE workspace_id = ...` filter in the statement counts as tenant scoping for AI-17.
- `.sql` files are read for key-named columns (AI-32) and `CREATE EXTENSION vector`. A column in an ORM schema and in its SQL migration is listed once.
- A model id with one unknown word after a versioned name (`gpt-6-luna`) is still that vendor's model. Bare Mistral ids are never Bedrock's (Bedrock ids carry a `mistral.` prefix), and newer Bedrock ids without a `-vN` suffix (`zai.glm-4.7-flash`) are read.
- A URL passed to `sign()` (aws4fetch) is a request. A region set as a default (`AI_GATEWAY_BEDROCK_REGION: z.string().default("us-east-1")`) is read, and a setting named for a vendor credits that vendor.
- Dev-only: `samples/`, `seed/`, `seeds/`, `storybook*` folders and `samples.*` / `seed*` files. Model price lists and catalogs (`defaultPrices.ts`, `model-catalog.json`) are skipped like price tables. trigger.dev: Langfuse no longer Called from sample webhook bodies; OpenAI's model list went from 82 ids to 5.
- AI-61: `*_AI_*_ENABLED` / `*_AGENT_ENABLED` settings, `aiGatewayEnabled`-style flags and early returns on a missing AI key (`if (!env.OPENAI_API_KEY)`) are kill switches.
- AI-25: a Responses API call without `store: false` (`responses.create`, or the AI SDK's `openai("...")` with `@ai-sdk/openai` 2.x or later) is reported: OpenAI stores those by default.
- A Go module cache (`pkg/mod` holding `cache/download`) inside the scanned tree is skipped. A progress line is printed every 30 s off a terminal too, with a warning when the path is `/` or the home folder. `--help` shows the `[PATH]` synopsis.

## v0.1.6 (2026-12-18)

Fixes from a bench run that checked a questionnaire draft for khoj by hand, and from a 20-repo run.

- New vendor: Google Programmable Search (Custom Search JSON API): `www.googleapis.com/customsearch/...` and `customsearch.googleapis.com` requests, `GOOGLE_CSE_ID`, LangChain `GoogleSearchAPIWrapper`.
- pgvector is recognised (`pgvector` Python, npm and Go packages, `langchain_postgres`, LlamaIndex Postgres store, `VectorField`, `VectorExtension`, `PGVector`, `CREATE EXTENSION vector`). AI-18 lists it as a vector store; it runs inside your own Postgres, so it is never a subprocessor.
- A regional label in front of a vendor API host (`au.api.openai.com`, `jp.api.openai.com`) is that vendor, with the label as its region, instead of an unlisted endpoint. `*.openai.azure.com` stays Azure OpenAI.
- A base URL taken from a variable or env var is reported as "OpenAI-compatible endpoint set by configuration". Its JSON id is now `endpoint:(configured)` so it no longer reads as a host named `config`; `--diff` treats the old `endpoint:config` id in a baseline as the same entry.
- AI-32 lists provider keys stored in database columns, with file and line: Django `CharField` / `TextField` in a models file, SQLAlchemy `Column` / `mapped_column`, Prisma `String` fields, named `*api_key`, `*apiKey`, `*api_token` or `*secret_key`. Only in a repo that uses an AI vendor. `.prisma` files are now read.
- The report header and the command's summary say how many files were skipped by type (`files_skipped_by_type` in the JSON).

## v0.1.5 (2026-12-18)

Fixes from a Show HN dry run on five public repos, plus two community contributions.

- New vendor: SerpAPI (`google-search-results` and `serpapi` packages, `SERPAPI_API_KEY` / `SERP_API_KEY`, `serpapi.com`, LangChain `SerpAPIWrapper`). Thanks @limeefun (#7).
- Report supported Ruby gems declared in `Gemfile` or the `DEPENDENCIES` section of `Gemfile.lock` as Mentioned. Ruby calls are not analysed. Thanks @pradeep123935 (#6).
- A call shape several vendors share (`messages.create`, `rerank`, `chat.completions.create`, `embed_content`...) is credited to a vendor only when its receiver was built from that vendor's client in the same file (`x = Client(...)`, `with Client(...) as x`, `self.x: Client`, two hops such as `index = pc.Index(...)`), or the file imports that vendor. A client of another class (Azure AI Foundry `AIProjectClient`, ZeroEntropy) no longer lends its call to Anthropic or Cohere, and a client passed in from another file leaves the call unattributed.
- `azure.ai.projects` / `azure.ai.agents` (`@azure/ai-projects`, `@azure/ai-agents`) are Azure AI Foundry.
- `documentation/` folders are dev-only, like `docs/` and `doc/`.
- Evidence lists put product rows first and tag rows from examples, docs, scripts, evals and CI with `(dev-only)`.
- When most references are in sample or dev paths (openai-cookbook), the report header says so, lists the product subprocessors and the vendors mentioned in samples with their counts.
- README: curl install for macOS and Linux with a checksum check, a complete Action workflow with its `on:` trigger, how to create the first baseline, an openai-cookbook FAQ entry.

## v0.1.4 (2026-12-18)

Fixes from a 20-repo bench run.

- A host outside the vendor table is an "Unlisted AI endpoint" only when its call site carries an AI payload (model, messages, prompt), an AI-shaped path (completions, embeddings, inference, speech), an LLM client or tracer name, or the host is named for AI. Other requests from AI code (weather, Airtable, Google Drive, OAuth logins, MCP catalogs) move to "Other hosts called from AI-related code".
- The project's own hosts are never reported: derived from the repo folder name, the npm scope, the root package name and package `homepage` / `url` fields.
- `upsert`, `query`, `similarity_search` and `as_retriever` count for a vector store only when its client is imported or built in the same file. A Qdrant or Chroma upsert is no longer Pinecone's.
- Dev-only: any dot-folder (`.github`, `.agents`, `.claude`...), `*-docs/` and `*fixture*/` folders, and test runner / CI files (`pytest.ini`, `tox.ini`, `noxfile.py`, `.gitlab-ci.yml`, ...).
- Svelte, Vue and Astro `<script>` blocks (and Astro frontmatter) and Jupyter notebook code cells are read. Line numbers point into the original file.
- `google/gemma*`, `google/embeddinggemma*` and other open-weights ids under a vendor prefix (T5, BERT, SigLIP, `openai/whisper-*`, `openai/gpt-oss-*`) are no longer read as the vendor's API.
- New vendor: Milvus / Zilliz Cloud (`pymilvus`, `@zilliz/milvus2-sdk-node`, `MILVUS_URI`, `ZILLIZ_*`, Zilliz Cloud hosts).
- Reports: from 8 LLM vendors called in code, the header says the list is what the code can call (a provider picker), not what one deployment uses.
- README "Limits": the rules above, plugin architectures and speed on large monorepos.

## v0.1.3 (2026-12-18)

- Fewer false positives. Gateway routing (Vercel AI Gateway, OpenRouter) claims calls repo-wide only when the gateway, set up in product code, is the product's only LLM client. A vendor used only in examples, scripts or evals no longer receives calls made elsewhere.
- OpenAPI, Swagger and AsyncAPI documents: `servers` entries are mentions, not calls.
- JS/TS: multi-line template literals holding an import line or an install/curl command (sample code in docs or dashboards) are ignored.
- README: new limits (Python sample-code strings, managed-key proxies, benchmark folders) and an FAQ.

## v0.1.2 (2026-12-18)

- New vendors: Serper (Google search API) and Firecrawl (page reading), kind `web`. Questionnaire rows label them as web search / scraping.
- README: demo GIF, quick start, binary install line, contributing guide, issue templates.
- Action: Marketplace branding and a shorter description. No change to inputs or behaviour.

## v0.1.1 (2026-12-18)

- `--version`.
- "no such path" error for a missing path.
- `--ignore` globs: a `\` is read as `/`; invalid globs are rejected.
- The refs column widens for long vendor names; "1 AI subprocessor" plurals.
- Progress line on stderr every 5 seconds when stderr is a terminal.
- Repos with no AI drop the empty Evidence heading.
- Action and CI: Go 1.26.12, pinned checkout, setup-go and upload-artifact versions.
- SECURITY.md: report through GitHub private vulnerability reporting.

## v0.1.0 (2026-12-18)

- First release: scans Python, JavaScript/TypeScript and Go source plus config and dependency files; writes `ai-subprocessors.json`, `AI-SUBPROCESSORS.md` and `ai-questionnaire-draft.md`; `--diff` and `--fail-on-added` for subprocessor change notices; GitHub Action.
