package scanner

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Shutdown: models in the code that their vendor stops serving, or has stopped serving, on its own API.
type Shutdown struct {
	Models      []string `json:"models"` // as written in the code
	Date        string   `json:"date"`
	Replacement string   `json:"replacement,omitempty"` // the vendor's own pick; left out when that one is on the list too
	Source      string   `json:"source"`
	Text        string   `json:"text"`
	Dev         bool     `json:"dev_only,omitempty"` // called only outside the product: scripts, notebooks, examples, evals
	Rerouted    bool     `json:"rerouted,omitempty"` // the vendor still answers, with the replacement
}

type shutdownRow struct {
	date, replacement, models string
	rerouted                  bool // the vendor keeps answering, with the replacement
}

// shutdownsRead is the day every page below was read. A later date can still move, so the text never says "stopped" for one.
const shutdownsRead = "2027-01-01"

// shutdownVendors is keyed by provider id: only calls to that vendor's API. Azure, Bedrock and Vertex AI set their own dates
// for other makers' models, so they have their own rows. The gateways have no entry. Together, Groq, Cerebras and Fireworks do have one: they host other makers' models. Ids are exactly the ones each page lists, less OpenAI's and Mistral's agents, the "-completions" and "ft-" names, and those stopped before September 2024.
// ponytail: a hand-kept table; read the four pages again before a release and move shutdownsRead.
var shutdownVendors = map[string]struct {
	company, api, source string
	rows                 []shutdownRow
}{
	"openai": {"OpenAI", "OpenAI API", "https://developers.openai.com/api/docs/deprecations", []shutdownRow{
		{"2027-06-01", "gpt-realtime-2.1", "gpt-realtime-2", false},
		{"2027-06-01", "gpt-live-1.1", "gpt-live-1", false},
		{"2027-04-01", "gpt-6.2-sol", "gpt-5.3-codex gpt-5.1 gpt-5.1-2025-11-13", false},
		{"2027-04-01", "gpt-6-luna", "gpt-5.4-nano gpt-5.4-nano-2026-03-17", false},
		{"2027-02-26", "gpt-live-transcribe or gpt-transcribe", "whisper-1 gpt-4o-transcribe gpt-4o-mini-transcribe gpt-4o-mini-transcribe-2025-12-15 gpt-4o-transcribe-diarize", false},
		{"2027-02-10", "gpt-image-2.6-sunburst or gpt-image-2.6-flare", "gpt-image-2 gpt-image-2-2026-04-21", false},
		{"2027-02-01", "", "gpt-5.5-cyber-preview", false},
		{"2027-01-20", "gpt-realtime-2.1", "gpt-4o-realtime gpt-realtime gpt-realtime-2025-08-28", false},
		{"2027-01-20", "gpt-audio-1.5", "gpt-4o-audio gpt-4o-mini-audio gpt-audio gpt-audio-2025-08-28 gpt-audio-mini gpt-audio-mini-2025-12-15", false},
		{"2027-01-20", "gpt-realtime-2.1-mini", "gpt-4o-mini-realtime gpt-realtime-mini gpt-realtime-mini-2025-12-15", false},
		{"2027-01-20", "", "gpt-4o-mini-transcribe-2025-03-20", false},
		{"2027-01-14", "gpt-6-luna", "gpt-4o gpt-4o-2024-08-06 gpt-4o-2024-11-20 gpt-4o-mini gpt-4o-mini-2024-07-18 gpt-4.1 gpt-4.1-2025-04-14 gpt-4.1-mini gpt-4.1-mini-2025-04-14", false},
		{"2027-01-06", "gpt-realtime-2.1-mini", "tts-1 tts-1-hd gpt-4o-mini-tts gpt-4o-mini-tts-2025-03-20 gpt-4o-mini-tts-2025-12-15", false},
		{"2026-12-11", "gpt-6.2-sol", "gpt-5 gpt-5-2025-08-07 o3 o3-2025-04-16", false},
		{"2026-12-11", "gpt-6.1-terra", "gpt-5-mini gpt-5-mini-2025-08-07", false},
		{"2026-12-11", "gpt-6-luna", "gpt-5-nano gpt-5-nano-2025-08-07", false},
		{"2026-12-11", "gpt-6.2-sol (reasoning.mode: pro) in the Responses API", "gpt-5-pro gpt-5-pro-2025-10-06 o3-pro o3-pro-2025-06-10", false},
		{"2026-12-01", "gpt-image-2.6-sunburst or gpt-image-2.6-flare", "gpt-image-1-mini gpt-image-1.5 gpt-image-1.5-2025-12-16 chatgpt-image-latest", false},
		{"2026-10-23", "gpt-5.6-terra", "gpt-3.5-turbo-0125 gpt-3.5-turbo o4-mini-2025-04-16 o4-mini", false},
		{"2026-10-23", "gpt-5.6-sol", "gpt-4-0613 gpt-4 gpt-4-1106-preview gpt-4-turbo gpt-4-turbo-2024-04-09 gpt-4o-2024-05-13 o1 o1-2024-12-17 o3-mini-2025-01-31 o3-mini", false},
		{"2026-10-23", "gpt-5.6-luna", "gpt-4.1-nano gpt-4.1-nano-2025-04-14", false},
		{"2026-10-23", "gpt-image-2.5-sunburst or gpt-image-2.5-flare", "gpt-image-1", false},
		{"2026-10-23", "gpt-5.6-sol (reasoning.mode: pro)", "o1-pro-2025-03-19 o1-pro", false},
		{"2026-10-01", "", "gpt-5.4-cyber", false},
		{"2026-09-28", "gpt-5.6-terra", "gpt-3.5-turbo-instruct gpt-3.5-turbo-1106 babbage-002 davinci-002", false},
		{"2026-09-24", "", "sora-2 sora-2-pro sora-2-2025-10-06 sora-2-2025-12-08 sora-2-pro-2025-10-06", false},
		{"2026-08-10", "gpt-5.6-sol", "gpt-5.2-chat-latest gpt-5.3-chat-latest", false},
		{"2026-07-23", "gpt-5.6-terra", "gpt-4o-mini-search-preview-2025-03-11 gpt-4o-search-preview-2025-03-11 gpt-5.1-codex-mini computer-use-preview computer-use-preview-2025-03-11", false},
		{"2026-07-23", "gpt-5.6-sol", "gpt-5-chat-latest gpt-5-codex gpt-5.1-chat-latest gpt-5.1-codex gpt-5.1-codex-max o3-deep-research-2025-06-26 o3-deep-research o4-mini-deep-research-2025-06-26 o4-mini-deep-research gpt-5.2-codex", false},
		{"2026-07-23", "gpt-audio-1.5", "gpt-audio-mini-2025-10-06", false},
		{"2026-07-23", "gpt-realtime-2.1-mini", "gpt-realtime-mini-2025-10-06", false},
		{"2026-05-12", "", "dall-e-2 dall-e-3", false},
		{"2026-05-07", "gpt-realtime-1.5", "gpt-4o-realtime-preview gpt-4o-realtime-preview-2025-06-03 gpt-4o-realtime-preview-2024-12-17", false},
		{"2026-05-07", "", "gpt-4o-mini-realtime-preview gpt-4o-mini-audio-preview", false},
		{"2026-05-07", "gpt-audio-1.5", "gpt-4o-audio-preview", false},
		{"2026-03-26", "", "gpt-4-0314 gpt-4-0125-preview gpt-4-turbo-preview", false},
		{"2026-02-17", "", "chatgpt-4o-latest", false},
		{"2026-02-12", "gpt-5-codex-mini", "codex-mini-latest", false},
		{"2025-10-27", "omni-moderation", "text-moderation-stable text-moderation-latest text-moderation-007", false},
		{"2025-10-27", "", "o1-mini", false},
		{"2025-10-10", "gpt-realtime-1.5", "gpt-4o-realtime-preview-2024-10-01", false},
		{"2025-10-10", "gpt-audio-1.5", "gpt-4o-audio-preview-2024-10-01", false},
		{"2025-07-28", "", "o1-preview", false},
		{"2025-07-14", "", "gpt-4.5-preview", false},
		{"2025-06-06", "", "gpt-4-32k gpt-4-32k-0613 gpt-4-32k-0314", false},
		{"2024-12-06", "", "gpt-4-vision-preview gpt-4-1106-vision-preview", false},
		{"2024-09-13", "", "gpt-3.5-turbo-0613 gpt-3.5-turbo-16k-0613 gpt-3.5-turbo-0301", false},
		{"2024-01-04", "", "text-davinci-003 text-davinci-002 text-davinci-001 text-curie-001 text-babbage-001 text-ada-001 davinci curie babbage ada code-davinci-002 text-davinci-edit-001 code-davinci-edit-001", false},
		{"2024-01-04", "text-embedding-3-small", "text-similarity-ada-001 text-similarity-babbage-001 text-similarity-curie-001 text-similarity-davinci-001 text-search-ada-doc-001 text-search-ada-query-001 text-search-babbage-doc-001 text-search-babbage-query-001 text-search-curie-doc-001 text-search-curie-query-001 text-search-davinci-doc-001 text-search-davinci-query-001 code-search-ada-code-001 code-search-ada-text-001 code-search-babbage-code-001 code-search-babbage-text-001", false},
		{"2023-03-23", "", "code-davinci-001 code-cushman-002 code-cushman-001", false},
	}},
	// The page lists the dated ids. Their aliases (-latest, -4-0, claude-opus-4-1) are in Anthropic's own SDKs with the same
	// dates: DEPRECATED_MODELS in anthropic-sdk-python v0.115.0, and for claude-3-opus-latest message.go in anthropic-sdk-go
	// v1.19.0. claude-3-5-sonnet-latest has no date in either, so it is left out.
	"anthropic": {"Anthropic", "Claude API", "https://platform.claude.com/docs/en/about-claude/model-deprecations", []shutdownRow{
		{"2027-01-22", "claude-opus-5-6 or claude-opus-5-5", "claude-opus-4-5 claude-opus-4-5-20251101", false},
		{"2026-11-30", "claude-sonnet-5-6", "claude-sonnet-4-5 claude-sonnet-4-5-20250929", false},
		{"2026-08-05", "claude-opus-4-8", "claude-opus-4-1 claude-opus-4-1-20250805", false},
		{"2026-06-15", "claude-sonnet-5-5", "claude-sonnet-4-0 claude-sonnet-4-20250514", false},
		{"2026-06-15", "claude-opus-4-8", "claude-opus-4-0 claude-opus-4-20250514", false},
		{"2026-04-20", "claude-haiku-4-5-20251001", "claude-3-haiku-20240307", false},
		{"2026-02-19", "claude-haiku-4-5-20251001", "claude-3-5-haiku-latest claude-3-5-haiku-20241022", false},
		{"2026-02-19", "claude-sonnet-5-5", "claude-3-7-sonnet-latest claude-3-7-sonnet-20250219", false},
		{"2026-01-05", "claude-opus-4-8", "claude-3-opus-latest claude-3-opus-20240229", false},
		{"2025-10-28", "claude-sonnet-5-5", "claude-3-5-sonnet-20240620 claude-3-5-sonnet-20241022", false},
		{"2025-07-21", "claude-opus-4-8", "claude-2.0 claude-2.1", false},
		{"2025-07-21", "claude-sonnet-5-5", "claude-3-sonnet-20240229", false},
		{"2024-11-06", "claude-haiku-4-5-20251001", "claude-1.0 claude-1.1 claude-1.2 claude-1.3 claude-instant-1.0 claude-instant-1.1 claude-instant-1.2", false},
	}},
	// The page names replacements by product name. GLM is Z.ai's model and other hosts serve it too, see stoppingModels.
	"mistral": {"Mistral", "Mistral API", "https://docs.mistral.ai/models", []shutdownRow{
		{"2027-04-30", "Mistral Large 4", "mistral-large-2512 mistral-medium-3-5 mistral-medium-latest", false},
		{"2027-04-30", "Voxtral Mini Transcribe 3", "voxtral-mini-2602 voxtral-mini-latest", false},
		{"2027-04-30", "Voxtral Mini Transcribe Realtime 3", "voxtral-mini-transcribe-realtime-2602 voxtral-mini-realtime-latest", false},
		{"2027-04-30", "Voxtral Mini TTS 3", "voxtral-mini-tts-2603", false},
		{"2026-12-31", "", "codestral-2508 codestral-latest", false},
		{"2026-10-31", "GLM 5.3", "zai-glm-5-2 glm-5-2", false},
		{"2026-09-30", "OCR 4.1", "mistral-ocr-4-0", false},
		{"2026-09-30", "", "labs-leanstral-1-5", false},
		{"2026-08-31", "", "mistral-medium-2505 mistral-medium-2508", false},
		{"2026-07-31", "", "magistral-medium-2509 magistral-medium-latest devstral-2512 devstral-latest devstral-medium-latest", false},
		{"2026-07-31", "Mistral Small 4", "mistral-small-2506 magistral-small-2509 magistral-small-latest", false},
		{"2026-07-31", "Ministral 3 (8B)", "open-mistral-nemo-2407 open-mistral-nemo", false},
		{"2026-06-30", "Mistral Moderation 2", "mistral-moderation-2411", false},
		{"2026-06-30", "", "labs-leanstral-2603", false},
		{"2026-05-31", "", "pixtral-large-2411 pixtral-large-latest mistral-large-2411 devstral-medium-2507 voxtral-mini-2507", false},
		{"2026-05-31", "OCR 4.1", "mistral-ocr-2505", false},
		{"2026-05-31", "Mistral Small 4", "devstral-small-2507", false},
		{"2026-04-30", "Ministral 3 (8B)", "labs-mistral-small-creative", false},
		{"2026-03-31", "", "labs-devstral-small-2512 devstral-small-latest", false},
		{"2025-12-31", "Ministral 3 (14B)", "pixtral-12b-2409", false},
		{"2025-12-31", "Ministral 3 (3B)", "ministral-3b-2410", false},
		{"2025-12-31", "Ministral 3 (8B)", "ministral-8b-2410", false},
		{"2025-12-31", "OCR 4.1", "mistral-ocr-2503", false},
		{"2025-11-30", "Mistral Small 4", "mistral-small-2409 mistral-small-2501 mistral-small-2503 magistral-small-2506 magistral-small-2507", false},
		{"2025-11-30", "", "codestral-2501 devstral-small-2505 magistral-medium-2506 magistral-medium-2507", false},
		{"2025-09-30", "Mistral Small 4", "mistral-saba-2502 mistral-saba-latest", false},
		{"2025-06-16", "", "codestral-2405 mistral-medium-2312 mistral-large-2402", false},
		{"2025-06-16", "Mistral Small 4", "mistral-small-2402", false},
		{"2025-06-06", "", "open-codestral-mamba", false},
		{"2025-03-30", "Mistral Small 4", "open-mixtral-8x7b open-mixtral-8x22b", false},
		{"2025-03-30", "Ministral 3 (8B)", "open-mistral-7b", false},
		{"2025-03-30", "", "mistral-large-2407", false},
	}},
	"google-gemini": {"Google", "Gemini API", "https://ai.google.dev/gemini-api/docs/deprecations", []shutdownRow{
		{"2028-05-14", "gemini-embedding-2", "gemini-embedding-001", false},
		{"2027-05-07", "gemini-3.5-flash-lite", "gemini-3.1-flash-lite", false},
		{"2027-03-31", "gemini-live-1", "gemini-2.5-flash-native-audio-preview-12-2025", false},
		{"2027-03-15", "gemini-3.1-flash-lite-image", "gemini-2.5-flash-image", false},
		{"2027-01-30", "gemini-3.8-flash-tts or gemini-3.8-flash-lite-tts", "gemini-3.1-flash-tts-preview gemini-2.5-flash-preview-tts gemini-2.5-pro-preview-tts", false},
		{"2026-12-15", "gemini-4-carbon", "gemini-4-argon", true},
		{"2026-12-15", "", "lyria-realtime-exp", false},
		{"2026-12-10", "gemini-omni-1.2-flash", "gemini-omni-1.1-flash", true},
		{"2026-12-01", "gemini-3.8-flash", "gemini-2.5-pro", true},
		{"2026-12-01", "gemini-3.5-flash-lite", "gemini-2.5-flash", true},
		{"2026-11-06", "gemini-embedding-2", "gemini-embedding-2-preview", true},
		{"2026-10-23", "deep-research-preview-04-2026", "deep-research-pro-preview-12-2025", false},
		{"2026-10-22", "gemini-omni-1.2-flash", "gemini-omni-flash-preview veo-3.1-lite-generate-preview veo-3.1-generate-preview veo-3.1-fast-generate-preview", false},
		{"2026-10-08", "gemini-3.8-flash", "gemini-3.7-flash", true},
		{"2026-10-08", "gemini-3.6-flash", "gemini-3.5-flash", true},
		{"2026-10-05", "antigravity-preview-09-2026", "antigravity-preview-05-2026", false},
		{"2026-08-31", "gemini-robotics-er-2-preview", "gemini-robotics-er-1.6-preview", false},
		{"2026-08-17", "gemini-nano-banana-3", "imagen-4.0-generate-001 imagen-4.0-ultra-generate-001 imagen-4.0-fast-generate-001", false},
		{"2026-07-28", "gemini-3.8-flash", "gemini-2.5-computer-use-preview-10-2025", false},
		{"2026-06-30", "gemini-omni-1.2-flash", "veo-3.0-generate-001 veo-3.0-fast-generate-001 veo-2.0-generate-001", false},
		{"2026-06-25", "gemini-nano-banana-3", "gemini-3.1-flash-image-preview", false},
		{"2026-06-25", "gemini-3-pro-image", "gemini-3-pro-image-preview", false},
		{"2026-06-01", "gemini-3.6-flash", "gemini-2.0-flash gemini-2.0-flash-001", false},
		{"2026-06-01", "", "gemini-2.0-flash-lite gemini-2.0-flash-lite-001", false},
		{"2026-05-25", "", "gemini-3.1-flash-lite-preview", false},
		{"2026-04-30", "gemini-robotics-er-2-preview", "gemini-robotics-er-1.5-preview", false},
		{"2026-03-31", "", "gemini-2.5-flash-lite-preview-09-2025", false},
		{"2026-03-09", "gemini-3.1-pro-preview", "gemini-3-pro-preview", false},
		{"2026-02-17", "gemini-3.5-flash-lite", "gemini-2.5-flash-preview-09-2025", false},
		{"2026-02-17", "gemini-nano-banana-3", "imagen-4.0-generate-preview-06-06 imagen-4.0-ultra-generate-preview-06-06", false},
		{"2026-01-15", "gemini-nano-banana-3", "gemini-2.5-flash-image-preview", false},
		{"2026-01-14", "gemini-embedding-2", "text-embedding-004", false},
		{"2025-12-09", "", "gemini-2.0-flash-lite-preview gemini-2.0-flash-lite-preview-02-05", false},
		{"2025-12-09", "gemini-4-live", "gemini-2.0-flash-live-001 gemini-live-2.5-flash-preview", false},
		{"2025-12-09", "", "gemini-2.0-flash-exp gemini-2.0-pro-exp gemini-2.0-pro-exp-02-05", false},
		{"2025-12-02", "gemini-3.8-flash", "gemini-2.5-pro-preview-03-25 gemini-2.5-pro-preview-05-06 gemini-2.5-pro-preview-06-05", false},
		{"2025-12-02", "", "gemini-2.0-flash-thinking-exp gemini-2.0-flash-thinking-exp-01-21 gemini-2.0-flash-thinking-exp-1219", false},
		{"2025-11-18", "gemini-3.6-flash", "gemini-2.5-flash-preview-05-20", false},
		{"2025-11-18", "", "gemini-2.5-flash-lite-preview-06-17", false},
		{"2025-11-14", "gemini-nano-banana-3", "gemini-2.0-flash-preview-image-generation", false},
		{"2025-11-14", "", "gemini-2.0-flash-exp-image-generation", false},
		{"2025-11-12", "gemini-omni-1.2-flash", "veo-3.0-generate-preview veo-3.0-fast-generate-preview", false},
		{"2025-11-10", "gemini-nano-banana-3", "imagen-3.0-generate-002", false},
		{"2025-10-30", "gemini-embedding-2", "gemini-embedding-exp gemini-embedding-exp-03-07 embedding-001 embedding-gecko-001", false},
		{"2025-10-20", "gemini-2.5-flash-native-audio-preview-09-2025", "gemini-2.5-flash-preview-native-audio-dialog gemini-2.5-flash-exp-native-audio-thinking-dialog", false},
		{"2025-09-29", "", "gemini-1.5-pro gemini-1.5-flash gemini-1.5-flash-8b", false}, // the changelog does not name the -latest, -001 and -002 ids
		{"2025-06-26", "", "gemini-2.5-pro-exp-03-25", false},
	}},
	// FLUX.1-schnell-free stands on the page with a small f, the code of its users has FLUX.1-schnell-Free: both are in.
	// Together's page names models with their maker ("black-forest-labs/FLUX.2-pro"). A model with two dates has the later
	// one. Left out: the ids without a maker, which are other spellings of old models. The page is only about the serverless
	// API: some of these still run on a dedicated endpoint. shutdowns matches the whole id here, not the part after the "/".
	"together": {"Together AI", "serverless Together API", "https://docs.together.ai/docs/deprecations", []shutdownRow{
		{"2027-01-04", "", "stabilityai/stable-diffusion-xl-base-1.0 Qwen/Qwen3.8-Flash Qwen/Qwen4-Max Qwen/Qwen3.7-Max Qwen/Qwen3.7-Plus Qwen/Qwen3.6-Plus Wan-AI/wan2.7-t2v Wan-AI/wan2.7-i2v Wan-AI/wan2.7-r2v Wan-AI/wan2.7-videoedit alibaba/happyhorse-1.1-t2v alibaba/happyhorse-1.1-i2v alibaba/happyhorse-1.1-r2v alibaba/happyhorse-1.0-t2v alibaba/happyhorse-1.0-i2v alibaba/happyhorse-1.0-r2v HappyHorse/HappyHorse-1.0-T2V HappyHorse/HappyHorse-1.0-I2V alibaba/happyhorse-1.0-video-edit black-forest-labs/FLUX.1.1-pro black-forest-labs/FLUX.1-kontext-pro black-forest-labs/FLUX.1-kontext-max black-forest-labs/FLUX.2-max black-forest-labs/FLUX-3 black-forest-labs/FLUX.2-pro black-forest-labs/FLUX.2-flex black-forest-labs/FLUX.2-dev google/gemini-3-pro-image google/flash-image-3.1 google/flash-image-3.1-lite google/flash-image-2.5 openai/gpt-image-2 openai/gpt-image-1.5 Qwen/Qwen-Image Qwen/Qwen-Image-2.0 Qwen/Qwen-Image-2.0-Pro ByteDance/Seedream-5.0-lite ByteDance-Seed/Seedream-4.0 ByteDance-Seed/Seedream-3.0 ideogram/ideogram-4.0 ideogram/ideogram-3.0 prunaai/p-image-ideogram Rundiffusion/Juggernaut-Lightning-Flux RunDiffusion/Juggernaut-pro-flux Wan-AI/Wan2.6-image google/veo-3.1 google/veo-3.1-lite ByteDance/Seedance-2.5 ByteDance/Seedance-2.0 ByteDance/Seedance-1.0-pro ByteDance/Seedance-1.0-lite MiniMaxAI/MiniMax-H3 minimax/hailuo-02 minimax/video-01-director pixverse/pixverse-v6 pixverse/pixverse-v5.6 pixverse/pixverse-v5 prunaai/p-video-animate prunaai/p-video-replace vidu/vidu-q3 vidu/vidu-q3-turbo vidu/vidu-q1 cartesia/sonic-3", false},
		{"2026-12-18", "thinkingmachines/Inkling-2-Small", "reflection/Beam-1.0-501B-A23B", false},
		{"2026-12-09", "", "deepseek-ai/DeepSeek-V4-Pro-0813 thinkingmachines/Inkling openai/gpt-oss-120b together/Tev1-4B-experimental", false},
		{"2026-12-01", "", "canopylabs/orpheus-3b-0.1-ft", false},
		{"2026-11-07", "", "MiniMaxAI/MiniMax-M3", false},
		{"2026-11-04", "", "Qwen/Qwen3.8-2.4T-A95B", false},
		{"2026-10-22", "", "meta-llama/Llama-3.3-70B-Instruct-Turbo deepseek-ai/DeepSeek-V4-Flash-0731", false},
		{"2026-09-15", "zai-org/GLM-5.3-Flash", "google/gemma-4-31B-it thinkingmachines/Inkling-Small", false},
		{"2026-09-15", "Qwen/Qwen3.5-9B", "openai/gpt-oss-20b", false},
		{"2026-09-15", "", "intfloat/multilingual-e5-large-instruct", false},
		{"2026-08-27", "", "nvidia/Nemotron-3-ultra-550b-a55b pearl-ai/gemma-4-31b-it deepseek-ai/DeepSeek-V4-Pro moonshotai/Kimi-K2.7-Code", false},
		{"2026-08-25", "", "meta-llama/Llama-Guard-4-12B google/gemma-3n-E4B-it", false},
		{"2026-08-21", "", "deepcogito/cogito-v2-1-671b", false},
		{"2026-08-19", "", "black-forest-labs/FLUX.1-schnell Qwen/Qwen2.5-7B moonshotai/Kimi-K2.6", false},
		{"2026-07-10", "", "Qwen/Qwen3-235B-A22B-Instruct-2507-tput meta-llama/Meta-Llama-3-8B-Instruct-Lite zai-org/GLM-5.1", false},
		{"2026-06-29", "", "Qwen/Qwen3.5-397B-A17B", false},
		{"2026-06-22", "", "zai-org/GLM-5", false},
		{"2026-06-11", "", "mistralai/Voxtral-Mini-3B-2507", false},
		{"2026-06-04", "", "Qwen/Qwen3-Coder-480B-A35B-Instruct-FP8", false},
		{"2026-05-27", "", "black-forest-labs/FLUX.1-krea-dev", false},
		{"2026-05-21", "", "moonshotai/Kimi-K2.5", false},
		{"2026-05-14", "", "deepseek-ai/DeepSeek-R1 deepseek-ai/DeepSeek-V3.1 Qwen/Qwen3-Coder-Next-FP8", false},
		{"2026-04-16", "", "Qwen/Qwen3-VL-8B-Instruct Qwen/Qwen3-235B-A22B-Thinking-2507 mistralai/Mixtral-8x7B-Instruct-v0.1", false},
		{"2026-04-03", "", "ServiceNow-AI/Apriel-1.5-15b-Thinker ServiceNow-AI/Apriel-1.6-15b-Thinker", false},
		{"2026-04-02", "", "zai-org/GLM-4.5-Air-FP8 zai-org/GLM-4.7 mistralai/Mistral-Small-24B-Instruct-2501 Qwen/Qwen3-Next-80B-A3B-Instruct", false},
		{"2026-03-31", "", "meta-llama/Llama-4-Maverick-17B-128E-Instruct-FP8", false},
		{"2026-03-06", "", "mixedbread-ai/Mxbai-Rerank-Large-V2 meta-llama/Meta-Llama-3.1-8B-Instruct-Turbo moonshotai/Kimi-K2-Thinking moonshotai/Kimi-K2-Instruct-0905 meta-llama/Llama-3.2-3B-Instruct-Turbo", false},
		{"2026-02-25", "", "black-forest-labs/FLUX.1-dev black-forest-labs/FLUX.1-dev-lora black-forest-labs/FLUX.1-Kontext-dev Qwen/Qwen3-VL-32B-Instruct meta-llama/Llama-3.2-3B-Instruct-Turbo-Classifier mistralai/Ministral-3-14B-Instruct Qwen/Qwen3-Next-80B-A3B-Thinking Alibaba-NLP/gte-modernbert-base BAAI/bge-base-en-v1.5-vllm meta-llama/Meta-Llama-3.1-70B-Instruct-Turbo meta-llama/Llama-Guard-3-11B-Vision-Turbo meta-llama/LlamaGuard-2-8b marin-community/Marin-8B-Instruct nvidia/Nvidia-Nemotron-Nano-9B-v2", false},
		{"2026-02-06", "", "togethercomputer/m2-bert-80M-32k-retrieval Salesforce/Llama-Rank-V1 togethercomputer/Refuel-Llm-V2 togethercomputer/Refuel-Llm-V2-Small Qwen/Qwen3-235B-A22B-fp8-tput meta-llama/Llama-4-Scout-17B-16E-Instruct Qwen/Qwen2.5-72B-Instruct-Turbo meta-llama/Meta-Llama-3.1-405B-Instruct-Turbo BAAI/bge-large-en-v1.5", false},
		{"2026-02-03", "", "deepseek-ai/DeepSeek-R1-0528-tput", false},
		{"2026-01-05", "", "Qwen/Qwen2.5-VL-72B-Instruct", false},
		{"2025-12-23", "", "deepseek-ai/DeepSeek-R1-Distill-Llama-70B meta-llama/Meta-Llama-3-70B-Instruct-Turbo black-forest-labs/FLUX.1-schnell-free black-forest-labs/FLUX.1-schnell-Free meta-llama/Meta-Llama-Guard-3-8B", false},
		{"2025-11-19", "", "deepcogito/cogito-v2-preview-deepseek-671b", false},
		{"2025-11-17", "", "arcee-ai/virtuoso-large arcee-ai/maestro-reasoning arcee_ai/arcee-spotlight arcee-ai/coder-large", false},
		{"2025-11-13", "", "deepseek-ai/DeepSeek-R1-Distill-Qwen-14B mistralai/Mistral-7B-Instruct-v0.1 Qwen/Qwen2.5-Coder-32B-Instruct Qwen/QwQ-32B deepseek-ai/DeepSeek-R1-Distill-Llama-70B-free meta-llama/Llama-3.3-70B-Instruct-Turbo-Free", false},
		{"2025-08-28", "", "Qwen/Qwen2-VL-72B-Instruct nvidia/Llama-3.1-Nemotron-70B-Instruct-HF perplexity-ai/r1-1776 meta-llama/Meta-Llama-3-8B-Instruct google/gemma-2-27b-it Qwen/Qwen2-72B-Instruct meta-llama/Llama-Vision-Free Qwen/Qwen2.5-14B meta-llama/Llama-3.2-11B-Vision-Instruct-Turbo NousResearch/Nous-Hermes-2-Mixtral-8x7B-DPO deepseek-ai/DeepSeek-R1-Distill-Qwen-1.5B black-forest-labs/FLUX.1-depth black-forest-labs/FLUX.1-redux meta-llama/Llama-3-8b-chat-hf black-forest-labs/FLUX.1-canny meta-llama/Llama-3.2-90B-Vision-Instruct-Turbo", false},
		{"2025-07-25", "", "arcee-ai/caller arcee-ai/arcee-blitz arcee-ai/virtuoso-medium-v2", false},
		{"2025-04-24", "", "meta-llama/Llama-2-13b-chat-hf", false},
		{"2025-04-04", "", "meta-llama/Meta-Llama-3.1-8B-Instruct-Turbo-lora", false},
		{"2025-03-27", "", "mistralai/Mistral-7B-v0.1", false},
		{"2025-03-25", "", "Qwen/QwQ-32B-Preview", false},
		{"2025-03-11", "", "meta-llama/Meta-Llama-3-70B-Instruct-Lite", false},
		{"2025-03-08", "", "Meta-Llama/Llama-Guard-7b", false},
		{"2025-02-06", "", "sentence-transformers/msmarco-bert-base-dot-v5", false},
		{"2024-10-29", "", "Qwen/Qwen1.5-72B-Chat Qwen/Qwen1.5-110B-Chat", false},
		{"2024-10-07", "", "NousResearch/Nous-Hermes-2-Yi-34B NousResearch/Hermes-3-Llama-3.1-405B-Turbo", false},
	}},
	// Groq hosts other makers' models. A model with two dates has the later one. Where Groq names two replacements and one is
	// going too, only the other is here. shutdowns matches the whole id, because "qwen/qwen3-32b" has its maker in it.
	"groq": {"Groq", "Groq API", "https://console.groq.com/docs/deprecations", []shutdownRow{
		{"2026-09-21", "", "groq/compound groq/compound-mini", false},
		{"2026-09-14", "qwen/qwen3.8-27b", "qwen/qwen3.6-27b", false},
		{"2026-08-16", "openai/gpt-oss-20b", "llama-3.1-8b-instant", false},
		{"2026-08-16", "openai/gpt-oss-120b", "llama-3.3-70b-versatile", false},
		{"2026-07-17", "openai/gpt-oss-120b", "qwen/qwen3-32b meta-llama/llama-4-scout-17b-16e-instruct", false},
		{"2026-04-15", "openai/gpt-oss-120b", "moonshotai/kimi-k2-instruct-0905", false},
		{"2026-03-09", "openai/gpt-oss-120b", "meta-llama/llama-4-maverick-17b-128e-instruct", false},
		{"2026-03-05", "openai/gpt-oss-safeguard-20b", "meta-llama/llama-guard-4-12b", false},
		{"2025-12-31", "canopylabs/orpheus-v1-english", "playai-tts", false},
		{"2025-12-31", "canopylabs/orpheus-arabic-saudi", "playai-tts-arabic", false},
		{"2025-10-10", "openai/gpt-oss-120b", "moonshotai/kimi-k2-instruct", false},
		{"2025-10-08", "", "gemma2-9b-it", false},
		{"2025-10-02", "openai/gpt-oss-120b", "deepseek-r1-distill-llama-70b", false},
		{"2025-08-30", "", "llama3-70b-8192 llama3-8b-8192", false},
		{"2025-08-23", "whisper-large-v3-turbo", "distil-whisper-large-v3-en", false},
		{"2025-07-30", "", "mistral-saba-24b", false},
		{"2025-07-14", "", "qwen-qwq-32b", false},
		{"2025-06-06", "", "llama-guard-3-8b", false},
		{"2025-04-14", "openai/gpt-oss-120b", "qwen-2.5-coder-32b", false},
		{"2025-04-14", "", "llama-3.2-1b-preview llama-3.2-3b-preview llama-3.2-11b-vision-preview llama-3.2-90b-vision-preview deepseek-r1-distill-qwen-32b qwen-2.5-32b llama-3.3-70b-specdec deepseek-r1-distill-llama-70b-specdec", false},
		{"2025-03-20", "", "mixtral-8x7b-32768", false},
		{"2025-01-24", "", "llama-3.1-70b-versatile llama-3.1-70b-specdec", false},
		{"2025-01-06", "", "llama3-groq-8b-8192-tool-use-preview llama3-groq-70b-8192-tool-use-preview", false},
		{"2024-12-18", "", "gemma-7b-it", false},
		{"2024-11-25", "", "llama-3.2-90b-text-preview", false},
		{"2024-10-28", "", "llava-v1.5-7b-4096-preview llama-3.2-11b-text-preview", false},
	}},
	// Cohere calls these "Deprecated" (September 2025) or "retired" (April 2026), and its API answers both the same way:
	// "model 'command-r' was removed on September 15, 2025" (vercel/ai pull requests 25965 and 25967, December 8, 2026).
	// Left out: "command" and "summarize", too short to tell from any other word, and parse-v5.0. That one is "deprecated"
	// on February 15, 2027, and Cohere's page does not say that calls fail from then on.
	"cohere": {"Cohere", "Cohere API", "https://docs.cohere.com/docs/deprecations", []shutdownRow{
		{"2026-04-04", "embed-english-v3.0, embed-multilingual-v3.0 or embed-v4.0", "embed-english-v2.0 embed-english-light-v2.0 embed-multilingual-v2.0", false},
		{"2026-04-04", "command-r7b-12-2024, command-a-03-2025 or command-a-reasoning-08-2025", "c4ai-aya-expanse-8b c4ai-aya-vision-8b", false},
		{"2025-09-15", "command-r-08-2024, command-r-plus-08-2024 or command-a-03-2025", "command-r command-r-03-2024 command-r-plus command-r-plus-04-2024 command-light", false},
		{"2025-04-30", "rerank-v3.5", "rerank-english-v2.0 rerank-multilingual-v2.0", false},
	}},
	// The "Retirement Date" column. MongoDB has the same dates for ai.mongodb.com. rerank-2 and -lite: Voyage names rerank-2.5
	// and -lite, which go the same day. voyage-3 and older are not on the list, so they have no date.
	"voyage": {"Voyage AI", "Voyage API", "https://docs.voyageai.com/docs/choose-a-model", []shutdownRow{
		{"2028-02-13", "voyage-code-4", "voyage-code-3", false},
		{"2027-12-30", "voyage-context-4", "voyage-context-3", false},
		{"2027-12-01", "voyage-4-large", "voyage-3-large", false},
		{"2027-12-01", "voyage-4", "voyage-3.5 voyage-finance-2 voyage-law-2", false},
		{"2027-12-01", "voyage-4-lite", "voyage-3.5-lite", false},
		{"2027-12-01", "voyage-code-4", "voyage-code-2", false},
		{"2027-12-01", "voyage-multimodal-3.5", "voyage-multimodal-3", false},
		{"2027-09-01", "rerank-3", "rerank-2.5", false},
		{"2027-09-01", "rerank-3-lite", "rerank-2.5-lite", false},
		{"2027-09-01", "", "rerank-2 rerank-2-lite", false},
	}},
	// The "Retirement" column. On January 2, 2027 the page still called the seven of January 1 "Deprecated", so the text says that
	// the day has passed. The ids in the docs carry "mixedbread-ai/". All but the two listwise ones have open weights: a name without a call to the API has no day.
	"mixedbread": {"Mixedbread", "Mixedbread API", "https://www.mixedbread.com/docs/production/model-lifecycle", []shutdownRow{
		{"2027-01-01", "mxbai-rerank-large-v2", "mxbai-rerank-base-v2 mxbai-rerank-large-v1 mxbai-rerank-base-v1 mxbai-rerank-xsmall-v1", false},
		{"2027-01-01", "mxbai-embed-large-v1", "mxbai-embed-2d-large-v1 deepset-mxbai-embed-de-large-v1", false},
		{"2027-01-01", "mxbai-rerank-v3.1-listwise", "mxbai-rerank-v2-listwise-large-exp-preview", true},
		{"2026-09-28", "mxbai-rerank-v3.1-listwise", "mxbai-rerank-v3-listwise", true},
	}},
	// Moonshot's changelog gives a month and no day, so these are the last day of it and the text names the month. Of the last three
	// its pricing page says "We plan to retire all K2 series models by the end of December 2026". Only its own API: other hosts run the open weights.
	"moonshot": {"Moonshot AI", "Moonshot API", "https://platform.kimi.ai/docs/platform-changelog", []shutdownRow{
		{"2026-12-31", "kimi-k3.1-pro", "kimi-k2.7-code kimi-k2.7-code-highspeed kimi-k2.6", false},
		{"2026-08-31", "kimi-k3", "kimi-k2.5 moonshot-v1-8k moonshot-v1-32k moonshot-v1-128k moonshot-v1-auto moonshot-v1-8k-vision-preview moonshot-v1-32k-vision-preview moonshot-v1-128k-vision-preview", false},
		{"2026-05-31", "kimi-k3", "kimi-k2-0905-preview kimi-k2-0711-preview kimi-k2-turbo-preview kimi-k2-thinking kimi-k2-thinking-turbo", false},
		{"2026-01-31", "", "kimi-latest", false},
		{"2025-11-30", "", "kimi-thinking-preview", false},
	}},
	// Cerebras hosts other makers' models. Its page says "Deprecated" with a day, and its catalog of "all models available" no
	// longer has them. The replacement is left out when that one is on the list too. Dedicated Inference has its own endpoint
	// ids, so a plain id is Shared Inference.
	"cerebras": {"Cerebras", "Cerebras API", "https://inference-docs.cerebras.ai/support/deprecation", []shutdownRow{
		{"2026-09-03", "qwen-3.8-27b", "gemma-4-31b", false},
		{"2026-08-17", "", "zai-glm-4.7", false},
		{"2026-05-27", "gpt-oss-120b", "llama3.1-8b qwen-3-235b-a22b-instruct-2507", false},
		{"2026-02-16", "gpt-oss-120b", "llama-3.3-70b qwen-3-32b", false},
		{"2026-01-20", "", "zai-glm-4.6", false},
		{"2025-11-14", "gpt-oss-120b", "qwen-3-235b-a22b-thinking-2507", false},
		{"2025-11-05", "", "qwen-3-coder-480b", false},
		{"2025-11-03", "gpt-oss-120b", "llama-4-scout-17b-16e-instruct", false},
		{"2025-10-15", "gpt-oss-120b", "llama-4-maverick-17b-128e-instruct", false},
		{"2025-08-12", "", "deepseek-r1-distill-llama-70b", false},
		{"2025-07-29", "", "qwen-3-235b-a22b", false},
		{"2025-01-17", "", "llama3.1-70b", false},
	}},
	// Fireworks hosts other makers' models. Each row is an entry in its changelog, for serverless only. Every one was also
	// "Serverless: Not supported" on its own model page on the read date. Left out: qwen3-8b (on the May list, but the August
	// entry names it as a replacement), glm-5p1 (off, but no entry), audio and image models (no ids), training, the -us, -fast
	// and -turbo routers (the entries give no ids). Nemotron and GLM 5.3 Flash were announced and stayed.
	"fireworks": {"Fireworks AI", "serverless Fireworks API", "https://docs.fireworks.ai/updates/changelog", []shutdownRow{
		{"2026-11-20", "", "gpt-oss-120b inkling", false},
		{"2026-09-25", "deepseek-v4p1-flash", "deepseek-v4-pro-0813 deepseek-v4-flash-0731 deepseek-v4-flash-vision-exp", false},
		{"2026-09-25", "nemotron-lightning-3p5-30b-a3b", "muse-glimmer-30b", false},
		{"2026-09-25", "glm-5p3 or kimi-k3", "kimi-k2p6 kimi-k2p7-code", false},
		{"2026-09-25", "glm-5p3", "glm-5p2", false},
		{"2026-08-27", "minimax-m3", "minimax-m2p7", false},
		{"2026-08-27", "", "gpt-oss-20b deepseek-v4-pro", false},
		{"2026-08-14", "", "deepseek-v4-flash", false},
		{"2026-06-26", "", "kimi-k2p5 qwen3p6-plus", false},
		{"2026-06-17", "", "minimax-m2p5", false},
		{"2026-05-14", "", "deepseek-v3p1 deepseek-v3p2 glm-4p7 glm-5 qwen3-vl-30b-a3b-thinking qwen3-vl-30b-a3b-instruct llama-v3p3-70b-instruct", false},
	}},
	// The change log of April 24, 2026 gave deepseek-chat and deepseek-reasoner their last day. No later entry says they are
	// off, the API reference just doesn't list them any more. The V4 Flash names are "temporarily routed".
	"deepseek": {"DeepSeek", "DeepSeek API", "https://api-docs.deepseek.com/updates", []shutdownRow{
		{"2026-09-10", "deepseek-flash", "deepseek-v4-flash deepseek-v4-flash-vision-exp", true},
		{"2026-07-24", "", "deepseek-chat deepseek-reasoner", false},
	}},
	// xAI mostly keeps an old name and answers it with a newer model, at that one's price. grok-code-fast-1 went to
	// grok-build-0.1, which is off too. grok-imagine-image-pro follows -quality since November 2. Left out: grok-4, grok-3-mini,
	// grok-2 and the -latest names, they are on neither page. grok-voice-2.0 is "deprecated" without a day.
	"xai": {"xAI", "xAI API", "https://docs.x.ai/developers/release-notes", []shutdownRow{
		{"2026-11-19", "", "grok-build-0.1", false},
		{"2026-11-02", "grok-imagine-image-2.0", "grok-imagine-image-quality grok-imagine-image-pro", true},
		{"2026-10-02", "grok-voice-transcribe-2.0", "grok-voice-transcribe-1.0", true},
		{"2026-05-15", "grok-4.3", "grok-3 grok-4-0709 grok-4-fast-reasoning grok-4-fast-non-reasoning grok-4-1-fast-reasoning grok-4-1-fast-non-reasoning", true},
		{"2026-05-15", "", "grok-code-fast-1", false},
	}},
	// The "Deprecated Time" column: from then on the old name gets an error. A week or more before, calls already went to the
	// replacement. Left out: the replacement of mimo-v2-pro, -omni and -flash, it stopped on October 21 too.
	"xiaomi-mimo": {"Xiaomi", "Xiaomi MiMo API", "https://mimo.mi.com/docs/en-US/updates/deprecate", []shutdownRow{
		{"2026-10-21", "mimo-v2.6-pro", "mimo-v2.5-pro", false},
		{"2026-10-21", "mimo-v2.6-flash", "mimo-v2.5", false},
		{"2026-06-30", "mimo-v2.5-tts", "mimo-v2-tts", false},
		{"2026-06-30", "", "mimo-v2-pro mimo-v2-omni mimo-v2-flash", false},
	}},
	// The list for api.stepfun.ai. The one for api.stepfun.com has six voice models more (rowSource, stepfunNote). Both pages were
	// written before the December days. Left out: step-1x-edit, gone on a day it doesn't give, and step-router-v1 and step-5-preview,
	// which only left the Step Plan. step-1x-medium had step-2x-large as its replacement, and that one went too.
	"stepfun": {"StepFun", "StepFun API", "https://platform.stepfun.ai/docs/en/guides/model-migration", []shutdownRow{
		{"2026-12-31", "stepaudio-3-realtime", "stepaudio-3-realtime-preview", false},
		{"2026-12-31", "stepaudio-3-chat", "stepaudio-3-chat-preview", false},
		{"2026-12-31", "stepaudio-3-gen", "stepaudio-3-gen-preview", false},
		{"2026-12-31", "stepaudio-3-music", "stepaudio-3-music-preview", false},
		{"2026-12-24", "stepaudio-3-realtime", "stepaudio-2.5-realtime", false},
		{"2026-12-24", "stepaudio-3-realtime", "step-audio-2 step-audio-2-mini step-1o-audio", false},
		{"2026-12-24", "stepaudio-3-tts", "step-tts-2 step-tts-vivid", false},
		{"2026-12-24", "stepaudio-2.5-asr", "step-asr-1.1", false},
		{"2026-10-10", "", "step-2x-large step-image-edit-2", false},
		{"2026-07-08", "step-3.7-flash", "step-3", false},
		{"2026-07-08", "step-1o-turbo-vision", "step-1-8k step-1-32k step-1v-8k step-1v-32k step-2-mini step-1o-vision-32k step-2-16k", false},
		{"2026-07-08", "", "step-1x-medium", false},
	}},
	// Left out: r1-1776 (August 1, 2025), an open model that others host under the same name, and the other makers' models on
	// its Agent and Orchestrator APIs.
	"perplexity": {"Perplexity", "Perplexity API", "https://docs.perplexity.ai/docs/resources/changelog", []shutdownRow{
		{"2026-12-28", "pplx-decider-flash-v1.3", "pplx-decider-flash-v1.2", false},
		{"2025-12-15", "sonar-reasoning-pro", "sonar-reasoning", false},
		{"2025-02-22", "sonar or sonar-pro", "llama-3.1-sonar-small-128k-online llama-3.1-sonar-large-128k-online llama-3.1-sonar-huge-128k-online", false},
	}},
	// A call without a model id gets music_v1 or eleven_text_to_sound_v2 too: elevendefault.go. Voice
	// Changer v1 and the turbo models are "deprecated" without a day. scribe_v1: the day of the changelog entry,
	// which says scribe_v3 answers all four names. The models page suggests scribe_v2 for scribe_v1: shutdowns() says both.
	"elevenlabs": {"ElevenLabs", "ElevenLabs API", "https://elevenlabs.io/docs/overview/models", []shutdownRow{
		{"2027-03-01", "eleven_text_to_sound_v3", "eleven_text_to_sound_v2", false},
		{"2027-01-31", "music_v2_5", "music_v1", false},
		{"2026-11-30", "scribe_v3", "scribe_v1 scribe_v1_base scribe_v1_turbo scribe_v1_experimental", true},
	}},
	// The "Tentative retirement date" column. A retired speech-to-text model is answered by its replacement. universal-3-5-pro
	// has two days, the text has the second. Left out: u3-rt-pro (retired, no day on the page). Its Voice Agent API has no
	// model in the call: assemblyai.go.
	"assemblyai": {"AssemblyAI", "AssemblyAI API", "https://www.assemblyai.com/docs/getting-started/model-versions-and-deprecations", []shutdownRow{
		{"2027-03-31", "assemblyai-stt-3-7-realtime", "whisper-rt", true},
		{"2027-02-01", "assemblyai-stt-3-7-realtime", "universal-streaming-english universal-streaming-multilingual", true},
		{"2027-02-01", "assemblyai-stt-3-7-realtime-agent", "universal-3-5-pro", true},
		{"2027-02-01", "assemblyai-stt-3-7", "universal-3-pro", true},
	}},
	// Bedrock: models it launched before September 7, 2026. Newer ones have their day on their own model card, none had one yet
	// when this was read. Days go by region: the row has the one of most regions, bedrockRegions the others. Left out:
	// marengo-embed-3-0, which only goes in Seoul. Two names for one model: the second is the one on bedrock-mantle.
	"bedrock": {"Amazon", "Amazon Bedrock API", "https://docs.aws.amazon.com/bedrock/latest/userguide/model-lifecycle-legacy.html", []shutdownRow{
		{"2027-05-23", "", "anthropic.claude-opus-4-5-20251101-v1:0", false},
		{"2027-05-09", "", "stability.sd3-5-large-v1:0 stability.stable-conservative-upscale-v1:0 stability.stable-image-control-sketch-v1:0 stability.stable-image-control-structure-v1:0 stability.stable-image-core-v1:1 stability.stable-creative-upscale-v1:0 stability.stable-image-erase-object-v1:0 stability.stable-fast-upscale-v1:0 stability.stable-image-inpaint-v1:0 stability.stable-outpaint-v1:0 stability.stable-image-remove-background-v1:0 stability.stable-image-search-recolor-v1:0 stability.stable-image-search-replace-v1:0 stability.stable-image-style-guide-v1:0 stability.stable-style-transfer-v1:0 stability.stable-image-ultra-v1:1", false},
		{"2027-04-08", "", "anthropic.claude-sonnet-4-5-20250929-v1:0", false},
		{"2027-03-30", "", "deepseek.r1-v1:0 deepseek.v3-v1:0 deepseek.v3.1 google.gemma-3-12b-it google.gemma-3-27b-it google.gemma-3-4b-it meta.llama3-70b-instruct-v1:0 meta.llama3-8b-instruct-v1:0 meta.llama3-1-70b-instruct-v1:0 meta.llama3-1-8b-instruct-v1:0 meta.llama3-3-70b-instruct-v1:0 meta.llama4-maverick-17b-instruct-v1:0 meta.llama4-scout-17b-instruct-v1:0 minimax.minimax-m2 minimax.minimax-m2.1 mistral.devstral-2-123b mistral.mistral-7b-instruct-v0:2 mistral.mixtral-8x7b-instruct-v0:1 mistral.voxtral-mini-3b-2507 mistral.voxtral-small-24b-2507 moonshot.kimi-k2-thinking moonshotai.kimi-k2-thinking nvidia.nemotron-nano-12b-v2 nvidia.nemotron-nano-9b-v2 qwen.qwen3-coder-30b-a3b-v1:0 qwen.qwen3-coder-30b-a3b-instruct qwen.qwen3-coder-480b-a35b-v1:0 qwen.qwen3-coder-480b-a35b-instruct zai.glm-4.7 zai.glm-4.7-flash", false},
		{"2027-03-22", "", "twelvelabs.pegasus-1-2-v1:0", false},
		{"2027-03-21", "", "writer.palmyra-x5-v1:0", false},
		{"2027-03-09", "", "writer.palmyra-x4-v1:0", false},
		{"2027-01-08", "", "anthropic.claude-opus-4-1-20250805-v1:0", false},
		{"2026-11-30", "", "twelvelabs.marengo-embed-2-7-v1:0", false},
		{"2026-11-26", "", "ai21.jamba-1-5-large-v1:0 ai21.jamba-1-5-mini-v1:0", false},
		{"2026-11-13", "", "anthropic.claude-3-sonnet-20240229-v1:0 anthropic.claude-3-5-sonnet-20240620-v1:0 anthropic.claude-3-5-sonnet-20241022-v2:0 anthropic.claude-3-7-sonnet-20250219-v1:0", false},
		{"2026-10-14", "", "anthropic.claude-sonnet-4-20250514-v1:0", false},
		{"2026-09-30", "", "amazon.nova-canvas-v1:0 amazon.nova-reel-v1:0 amazon.nova-reel-v1:1", false},
		{"2026-09-14", "", "amazon.nova-sonic-v1:0", false},
		{"2026-09-10", "", "anthropic.claude-3-haiku-20240307-v1:0", false},
		{"2026-08-19", "", "cohere.command-r-v1:0 cohere.command-r-plus-v1:0", false},
		{"2026-07-07", "", "meta.llama3-1-405b-instruct-v1:0 meta.llama3-2-11b-instruct-v1:0 meta.llama3-2-1b-instruct-v1:0 meta.llama3-2-3b-instruct-v1:0 meta.llama3-2-90b-instruct-v1:0", false},
	}},
	// Azure: the last day of any version, azureVersions has the earlier ones. Left out: days in 2028, previews without a named
	// replacement (their day is a "not sooner than"), gpt-chat-latest and model-router (they move on by themselves), and
	// Microsoft's, Nixtla's and NTT's own models. Fine-tuned models have later days.
	"azure-openai": {"Microsoft", "Azure OpenAI and Foundry API", "https://learn.microsoft.com/en-us/azure/foundry/openai/concepts/model-retirement-schedule", []shutdownRow{
		{"2027-11-09", "", "gpt-realtime-translate gpt-realtime-whisper", false},
		{"2027-11-04", "", "gpt-image-2.6-flare gpt-image-2.6-sunburst Kimi-K3.1-Pro", false},
		{"2027-11-02", "DeepSeek-V4.1-Flash", "DeepSeek-V3.2", false},
		{"2027-11-01", "DeepSeek-V4-Pro", "DeepSeek-V3.2-Speciale", false},
		{"2027-10-26", "", "gpt-5.5 gpt-6.1-terra", false},
		{"2027-10-05", "", "grok-4.7", false},
		{"2027-10-01", "", "mistral-ocr-4-0", false},
		{"2027-09-21", "", "gpt-5.4-mini gpt-5.4-nano", false},
		{"2027-09-15", "", "gpt-oss-120b", false},
		{"2027-09-14", "Cohere-rerank-v5-fast", "Cohere-rerank-v4.0-fast", false},
		{"2027-09-14", "Cohere-rerank-v5-pro", "Cohere-rerank-v4.0-pro", false},
		{"2027-09-09", "", "gpt-image-2.5-flare gpt-image-2.5-sunburst", false},
		{"2027-09-07", "", "gpt-5.4-pro", false},
		{"2027-09-02", "", "gpt-5.4", false},
		{"2027-09-01", "", "claude-opus-4-8", false},
		{"2027-08-24", "", "gpt-5.3-codex gpt-audio-1.5", false},
		{"2027-08-10", "", "Cohere-Embed-V5-Fast Cohere-Embed-V5-Pro Cohere-rerank-v5-fast Cohere-rerank-v5-pro", false},
		{"2027-07-13", "", "gpt-5-mini gpt-5.1 gpt-5.2-codex", false},
		{"2027-07-08", "", "claude-opus-5", false},
		{"2027-06-30", "", "claude-sonnet-5", false},
		{"2027-06-15", "gpt-transcribe or gpt-live-transcribe", "gpt-4o-mini-transcribe", false},
		{"2027-06-15", "its own voices, like MAI-Voice-2.1,", "gpt-4o-mini-tts", false},
		{"2027-06-15", "gpt-audio-1.5", "gpt-audio-mini", false},
		{"2027-06-15", "gpt-realtime-2.1-mini", "gpt-realtime-mini", false},
		{"2027-06-08", "", "gpt-5.2", false},
		{"2027-06-01", "Cohere-embed-v5-fast or Cohere-embed-v5-pro", "embed-v-4-0", false},
		{"2027-05-19", "", "grok-4-1-fast-non-reasoning grok-4-1-fast-reasoning", false},
		{"2027-05-18", "", "gpt-5.1-codex-max", false},
		{"2027-05-15", "", "gpt-5.1-codex gpt-5.1-codex-mini", false},
		{"2027-04-15", "its own models, like MAI-Transcribe-2.5,", "gpt-4o-transcribe-diarize", false},
		{"2027-04-14", "gpt-6-luna (regional deployments: gpt-5.1)", "gpt-4o", false},
		{"2027-04-14", "gpt-6-luna (regional deployments: gpt-5-mini)", "gpt-4o-mini gpt-4.1-mini", false},
		{"2027-04-14", "", "gpt-4.1 gpt-4.1-nano", false},
		{"2027-04-07", "", "gpt-5-pro", false},
		{"2027-04-06", "", "claude-opus-4-7", false},
		{"2027-04-06", "gpt-audio-1.5", "gpt-audio-mini-2025-10-06", false},
		{"2027-04-06", "gpt-realtime-2.1-mini", "gpt-realtime-mini-2025-10-06", false},
		{"2027-03-17", "", "gpt-5-codex", false},
		{"2027-03-02", "gpt-audio-1.5", "gpt-audio", false},
		{"2027-03-02", "gpt-realtime-2.1", "gpt-realtime", false},
		{"2027-03-01", "gpt-image-2.6-flare", "gpt-image-1-mini gpt-image-1.5", false},
		{"2027-03-01", "gpt-image-2.6-flare or gpt-image-2.6-sunburst", "gpt-image-2", false},
		{"2027-02-26", "gpt-transcribe or gpt-live-transcribe", "gpt-4o-transcribe whisper", false},
		{"2027-02-22", "claude-opus-5-5", "claude-opus-4-5", false},
		{"2027-02-15", "Cohere-embed-v5-fast or Cohere-embed-v5-pro", "Cohere-embed-v3-english Cohere-embed-v3-multilingual", false},
		{"2027-02-15", "mistral-large-4-latest", "Codestral-2501", false},
		{"2027-02-15", "mistral-ocr-4-0", "mistral-document-ai-2512", false},
		{"2027-02-15", "mistralai-mistral-small-4-119b-2603", "mistral-small-2503", false},
		{"2027-02-15", "Command A+ from the Hugging Face collection", "cohere-command-a", false},
		{"2027-02-09", "", "gpt-5 gpt-5-nano", false},
		{"2027-02-03", "", "Llama-3.3-70B-Instruct Llama-4-Maverick-17B-128E-Instruct-FP8 Llama-4-Scout-17B-16E-Instruct grok-4 grok-code-fast-1", false},
		{"2027-01-20", "gpt-transcribe or gpt-live-transcribe", "gpt-4o-mini-transcribe-2025-03-20", false},
		{"2027-01-20", "its own voices, like MAI-Voice-2.1,", "gpt-4o-mini-tts-2025-03-20 tts tts-hd", false},
		{"2027-01-20", "gpt-realtime-2.1", "gpt-realtime-2", false},
		{"2027-01-20", "", "FLUX.2-flex FLUX.2-pro", false},
		{"2027-01-17", "microsoft--phi-4 on Foundry Managed Compute", "Phi-4 Phi-4-mini-instruct Phi-4-mini-reasoning Phi-4-multimodal-instruct Phi-4-reasoning", false},
		{"2027-01-14", "gpt-5.1", "gpt-4o-2024-05-13", false},
		{"2027-01-05", "", "FLUX-1.1-pro FLUX.1-Kontext-pro", false},
		{"2026-12-09", "mistral-medium-3-5", "mistral-medium-2505", false},
		{"2026-12-09", "ministral-ministral-4b-instruct", "Ministral-3B", false},
		{"2026-11-30", "claude-sonnet-5-5", "claude-sonnet-4-5", false},
		{"2026-11-19", "gpt-5.6-sol", "o1 o1-pro o3 o3-pro o3-deep-research", false},
		{"2026-11-19", "gpt-5.6-terra", "o3-mini o4-mini", false},
		{"2026-11-17", "", "codex-mini", false},
		{"2026-10-16", "Command A+ from the Hugging Face collection", "Cohere-command-a-plus-05-2026", false},
	}},
	// Vertex AI: two pages, the one for Claude and Jamba is in shutdowns(). Left out: days with "or later" behind them. Gemini 2.5
	// is still in the list of available models on December 25, after its day, so the text only says that the day has passed.
	// The Claude ids in code have their day behind an @.
	"google-vertex": {"Google", "Vertex AI API", "https://docs.cloud.google.com/gemini/platform/models/model-versions", []shutdownRow{
		{"2027-04-01", "", "text-embedding-005 text-embedding-004 text-multilingual-embedding-002 multimodalembedding@001", false},
		{"2027-03-31", "gemini-3.8-live", "gemini-live-2.5-flash-native-audio", false},
		{"2027-03-15", "gemini-3.1-flash-lite-image", "gemini-2.5-flash-image", false},
		{"2027-01-28", "gemini-4-hydrogen", "gemini-3.7-flash gemini-3.6-flash", false},
		{"2027-01-22", "", "claude-opus-4-5", false},
		{"2026-12-08", "Claude Sonnet 4.6", "claude-sonnet-4-5", false},
		{"2026-10-20", "gemini-3.8-flash or gemini-3.5-flash", "gemini-2.5-pro", false},
		{"2026-10-20", "gemini-3.8-flash or gemini-3.5-flash-lite", "gemini-2.5-flash", false},
		{"2026-10-20", "gemini-3.8-flash, gemini-3.5-flash-lite or Gemma 4", "gemini-2.5-flash-lite", false},
		{"2026-08-23", "", "claude-3-haiku", false},
		{"2026-07-05", "", "claude-3-5-haiku", false},
		{"2026-06-30", "veo-3.1-generate-001", "veo-3.0-generate-001 veo-2.0-generate-001", false},
		{"2026-06-30", "veo-3.1-fast-generate-001", "veo-3.0-fast-generate-001", false},
		{"2026-06-30", "", "imagen-4.0-generate-001 imagen-4.0-ultra-generate-001 imagen-3.0-generate-002 imagen-3.0-generate-001 imagegeneration@006 imagegeneration@005 imagegeneration@004 imagegeneration@003 imagegeneration@002", false},
		{"2026-06-01", "gemini-3.5-flash-lite", "gemini-2.0-flash gemini-2.0-flash-lite", false},
		{"2026-05-11", "", "claude-3-7-sonnet", false},
		{"2026-02-27", "", "jamba-1.5-large jamba-1.5-mini", false},
		{"2026-02-19", "", "claude-3-5-sonnet-v2 claude-3-5-sonnet", false},
		{"2025-09-24", "", "gemini-1.5-pro-002 gemini-1.5-flash-002", false},
		{"2025-08-01", "", "claude-3-opus", false},
		{"2025-05-24", "", "gemini-1.5-pro-001 gemini-1.5-flash-001", false},
		{"2025-05-24", "gemini-embedding-001", "textembedding-gecko@003 textembedding-gecko-multilingual@001", false},
		{"2025-04-21", "", "gemini-1.0-pro-001 gemini-1.0-pro-002 gemini-1.0-pro-vision-001 text-bison chat-bison code-gecko", false},
		{"2025-04-21", "gemini-embedding-001", "textembedding-gecko@002 textembedding-gecko@001", false},
	}},
}

// bedrockRegions: what the page says about other regions, for the ids where that differs.
var bedrockRegions = map[string]string{
	"anthropic.claude-sonnet-4-5-20250929-v1:0": "GovCloud has until 2027-04-27.",
	"meta.llama3-70b-instruct-v1:0":             "GovCloud has until 2027-05-09.",
	"meta.llama3-8b-instruct-v1:0":              "GovCloud has until 2027-05-09.",
	"anthropic.claude-3-haiku-20240307-v1:0":    "It ran until 2026-11-13 in ap-northeast-2, ap-south-1, ap-southeast-1, eu-central-2 and sa-east-1, and until 2026-11-27 in ca-central-1.",
	"anthropic.claude-3-sonnet-20240229-v1:0":   "That is for ap-south-1, ap-southeast-1, eu-west-2 and sa-east-1. It ran until 2026-11-27 in ca-central-1, and the page has no day for other regions.",
	"anthropic.claude-3-5-sonnet-20240620-v1:0": "That is for ap-northeast-2, ap-south-1 and ap-southeast-1. The page has no day for other regions.",
	"anthropic.claude-3-5-sonnet-20241022-v2:0": "That is for ap-northeast-2, ap-south-1 and ap-southeast-1. The page has no day for other regions.",
	"anthropic.claude-3-7-sonnet-20250219-v1:0": "That is for ap-south-1 and eu-west-2. The page has no day for other regions.",
}

// azureVersions: an older version of the model that goes before the day in the table.
var azureVersions = map[string]string{
	"gpt-4o":                 "Version 2024-05-13 already stops on 2027-01-14.",
	"gpt-4o-mini-transcribe": "Version 2025-03-20 already stops on 2027-01-20.",
	"gpt-4o-mini-tts":        "Version 2025-03-20 already stops on 2027-01-20.",
	"gpt-audio-mini":         "Version 2025-10-06 already stops on 2027-04-06.",
	"gpt-realtime-mini":      "Version 2025-10-06 already stops on 2027-04-06.",
}

const vertexPartners = "https://docs.cloud.google.com/gemini/platform/models/deprecations/partner-models"

// cloudWords: Azure's model names that are everyday words in code. Only end-date knows them, a scan never reports one.
var cloudWords = []string{"whisper", "tts", "tts-hd"}

// clouds sell other makers' models under their own dates.
var clouds = []string{"azure-openai", "bedrock", "google-vertex"}

var (
	bedrockGeoRe = regexp.MustCompile(`^(?:us|eu|apac|global|us-gov|au|ca|jp)\.`)
	bedrockCtxRe = regexp.MustCompile(`(:\d+):\d+k$`) // "...-v1:0:200k", the same model with its context size
	dayEndRe     = regexp.MustCompile(`-20\d\d-\d\d-\d\d$`)
)

// rowSource: the page of a row, by its first model, when it isn't the vendor's main one.
var rowSource = map[string]string{
	"grok-3":                     "https://docs.x.ai/developers/migration/may-15-retirement",
	"grok-code-fast-1":           "https://docs.x.ai/developers/migration/may-15-retirement",
	"grok-imagine-image-quality": "https://docs.x.ai/developers/migration/imagine-image-quality-nov-2",
	"scribe_v1":                  "https://elevenlabs.io/docs/changelog",
	"kimi-k2.7-code":             "https://platform.kimi.ai/docs/pricing/chat",
	"step-2x-large":              "https://platform.stepfun.ai/docs/en/announcements/image-model-retirement",
	"step-audio-2":               stepfunChina,
	"step-tts-2":                 stepfunChina,
	"step-asr-1.1":               stepfunChina,
}

const stepfunChina = "https://platform.stepfun.com/docs/zh/guides/models/deprecations"

// fireworksNoted: the entries that say "is deprecated from serverless" and give no day. The date is the entry's own.
var fireworksNoted = map[string]bool{"2026-08-14": true, "2026-06-26": true, "2026-06-17": true}

// groqTiers: the days whose notice says "This deprecation applies to free and developer-tier usage; enterprise customers with
// a committed-spend contract are not affected."
var groqTiers = map[string]bool{"2026-07-17": true, "2026-08-16": true, "2026-09-14": true}

// pageRead: the pages read on another day than shutdownsRead.
var pageRead = map[string]string{"together": "2026-12-31", "groq": "2026-12-31", "cohere": "2026-12-31", "voyage": "2026-12-31", "cerebras": "2026-12-31", "fireworks": "2027-01-01", "xiaomi-mimo": "2027-01-02", "mixedbread": "2027-01-02", "moonshot": "2027-01-02", "stepfun": "2027-01-02"}

const geminiChangelog = "https://ai.google.dev/gemini-api/docs/changelog"

// geminiLog: the rows (by their first model) that only geminiChangelog dates; the deprecations page does not list them,
// or gives no date. true: it says the model is off, or that calls go to another one. false: it only announced the day.
var geminiLog = map[string]bool{
	"gemini-3.7-flash": true, "gemini-3.5-flash": true, "gemini-1.5-pro": true, "gemini-2.5-pro-exp-03-25": true,
	"gemini-2.5-flash-preview-native-audio-dialog": true,
	"gemini-2.0-flash-exp":                         false, "gemini-2.0-flash-thinking-exp": false, "gemini-2.5-flash-lite-preview-06-17": false,
	"gemini-2.0-flash-exp-image-generation": false,
}

// endedHosts: the hosts of other makers' models that publish their own end dates.
var endedHosts = []string{"groq", "together", "cerebras"}

// endedAt: the host's table has this exact id.
func endedAt(host, id string) bool {
	return slices.ContainsFunc(shutdownVendors[host].rows, func(r shutdownRow) bool { return contains(strings.Fields(r.models), id) })
}

// hostedID: the id as the host's own list has it, without what a library puts in front.
func hostedID(host, m string) string {
	switch host {
	case "together": // LiteLLM, LangChain and Pydantic AI, the AI SDK and Puter, Mastra
		for _, pre := range []string{"together_ai/", "together:", "togetherai:", "togetherai/"} {
			if id, ok := strings.CutPrefix(m, pre); ok {
				if listed := togetherIDs[strings.ToLower(id)]; listed != "" { // Puter has them in small letters too
					return listed
				}
				return id
			}
		}
	case "groq":
		if !strings.HasPrefix(m, "groq/compound") { // LiteLLM, and LangChain's "groq:"
			return strings.TrimPrefix(strings.TrimPrefix(m, "groq/"), "groq:")
		}
	case "fireworks": // its own ids only: accounts/acme/models/gpt-oss-120b is acme's. LiteLLM also takes the short form.
		lite, short := strings.CutPrefix(m, "fireworks_ai/")
		own, long := strings.CutPrefix(strings.TrimPrefix(strings.TrimPrefix(lite, "fireworks:"), "fireworks-ai/"), "accounts/fireworks/models/")
		if !long && !short {
			return "" // a bare name is no id at Fireworks
		}
		return own
	case "bedrock": // "bedrock/us.anthropic...", "bedrock/converse/...", an ARN
		return bedrockCtxRe.ReplaceAllString(bedrockGeoRe.ReplaceAllString(m[strings.LastIndex(m, "/")+1:], ""), "$1")
	case "azure-openai": // a deployment is often named after the model and its version
		id := m[strings.LastIndexAny(m, "/:")+1:]
		if !endedAt(host, id) {
			id = dayEndRe.ReplaceAllString(id, "")
		}
		return id
	case "google-vertex": // claude-opus-4-5@20251101
		id := m[strings.LastIndexAny(m, "/:")+1:]
		if strings.HasPrefix(id, "claude-") {
			id, _, _ = strings.Cut(id, "@")
		}
		return id
	}
	return m
}

// togetherIDs: Together's listed ids by their small letters.
var togetherIDs = func() map[string]string {
	m := map[string]string{}
	for _, r := range shutdownVendors["together"].rows {
		for _, id := range strings.Fields(r.models) {
			m[strings.ToLower(id)] = id
		}
	}
	return m
}()

// stoppingModels: every id in the table -> its model family, so the scanner reads the ones the patterns in families do not know.
var stoppingModels = func() map[string]string {
	m := map[string]string{}
	for _, host := range append(slices.Clone(endedHosts), "elevenlabs", "assemblyai") { // their ids, like music_v1 or whisper-rt, could be anybody's: only next to its client
		for _, r := range shutdownVendors[host].rows {
			for _, id := range strings.Fields(r.models) {
				m[id] = host
			}
		}
	}
	for _, host := range []string{"azure-openai", "google-vertex"} { // only what no pattern knows. Bedrock's ids have their own.
		for _, r := range shutdownVendors[host].rows {
			for _, id := range strings.Fields(r.models) {
				known := slices.ContainsFunc(families, func(fm family) bool { return fm.re.MatchString(id) })
				if !known && catalogModels[id] == "" && !shortNameRe.MatchString(id) && !contains(cloudWords, id) {
					m[id] = host
				}
			}
		}
	}
	for _, fm := range families {
		for _, r := range shutdownVendors[fm.def].rows {
			for _, id := range strings.Fields(r.models) {
				if shortNameRe.MatchString(id) {
					continue // only as a model's value, see shortModel
				}
				m[id] = fm.name
				if fm.def == "voyage" && strings.HasPrefix(id, "rerank-") {
					m[id] = "voyage-rerank"
				}
				if fm.def == "mistral" && strings.Contains(id, "glm-") {
					m[id] = "mistral-glm"
				}
			}
		}
	}
	return m
}()

// now is the clock for dates in reports. SOURCE_DATE_EPOCH pins it for reproducible output; tests replace it.
var now = func() time.Time {
	if s, err := strconv.ParseInt(os.Getenv("SOURCE_DATE_EPOCH"), 10, 64); err == nil {
		return time.Unix(s, 0)
	}
	return time.Now()
}

// otherEndpoint: OpenAI's models whose replacement doesn't run where the old one did, so a new name alone gives an error.
// From the endpoint table on each new model's page and the text-to-speech guide, read 2027-01-01.
var otherEndpoint = func() map[string]string {
	m := map[string]string{}
	for ids, t := range map[string]string{
		"tts-1 tts-1-hd gpt-4o-mini-tts gpt-4o-mini-tts-2025-03-20 gpt-4o-mini-tts-2025-12-15":                           "It doesn't work on /v1/audio/speech, so changing the name is not enough: you need new code for the Realtime API.",
		"whisper-1 gpt-4o-transcribe gpt-4o-mini-transcribe gpt-4o-mini-transcribe-2025-12-15 gpt-4o-transcribe-diarize": "Of the two, only gpt-transcribe works on /v1/audio/transcriptions.",
		"gpt-3.5-turbo-instruct babbage-002 davinci-002":                                                                 "It doesn't work on /v1/completions, so changing the name is not enough: you need new code for the Responses or Chat Completions API.",
	} {
		for _, id := range strings.Fields(ids) {
			m[id] = t
		}
	}
	return m
}()

// shortClaude: names people write for a Claude model that aren't on Anthropic's list, with a "-" for each dot -> the listed
// id, the newest one if there are more: claude-sonnet-4, claude-3.5-sonnet. The model behind such a name is the one that stopped.
var shortClaude = func() map[string]string {
	m := map[string]string{"claude-2": "claude-2.1", "claude-instant-1": "claude-instant-1.2"}
	for _, r := range shutdownVendors["anthropic"].rows {
		for _, id := range strings.Fields(r.models) {
			key := strings.ReplaceAll(id, ".", "-")
			m[key] = id // claude-3.5-sonnet-20241022
			if short := claudeDayRe.ReplaceAllString(key, ""); short != key && id > m[short] {
				m[short] = id
			}
		}
	}
	return m
}()

// shortClaudeID: the listed id a model name stands for when Anthropic's list doesn't have that name, or "".
func shortClaudeID(m string) string {
	id := m[strings.LastIndexAny(m, "/:")+1:]
	if !strings.HasPrefix(id, "claude-") || endedAt("anthropic", id) {
		return ""
	}
	return shortClaude[strings.ReplaceAll(id, ".", "-")]
}

// datedModels is ms without the short names that the code never sets as the model: "claude-3-opus" in model, a key in a
// table of sizes and a list of prefixes say nothing about what is called.
func datedModels(ms []string, set func(string) bool) []string {
	return slices.DeleteFunc(slices.Clone(ms), func(m string) bool { return shortClaudeID(m) != "" && !set(m) })
}

// A name set as the model: model="x", 'model' => 'x', MODEL: str = "x", getenv("MODEL", "x"), and the default behind
// opts.model ?? "x". Not model == "x", and not "x" in model.
var (
	shortSetRe      = regexp.MustCompile("(?i)model(?:_?(?:id|name))?[\"'`]?\\s*(?:(?::\\s*[\\w.\\[\\]| ?]+)?=>?|:=?|[(,])\\s*[\"'`]?$")
	shortDefaultRe  = regexp.MustCompile(`(?i)model.*(?:\?\?=?|\?:|\|\|=?|\bor)\s*$`)
	shortComparedRe = regexp.MustCompile("^(?:[\"'`][^\"'`]*[\"'`])\\s*(?:(?:not\\s+)?in\\b|[=!]=|=>|:)")
)

// setsModel: col is where the name starts in line.
func setsModel(line string, col int) bool {
	before := line[:col]
	return (shortSetRe.MatchString(before) || shortDefaultRe.MatchString(before)) && !shortComparedRe.MatchString(line[col:])
}

var claudeDayRe = regexp.MustCompile(`-20\d{6}$`)

// shutdowns lists what the vendor's page says about these model ids, one entry per row of the table.
func shutdowns(provider string, models []string) []Shutdown {
	v, read := shutdownVendors[provider], shutdownsRead
	if d := pageRead[provider]; d != "" {
		read = d
	}
	var out []Shutdown
	for _, r := range v.rows {
		var short, listed []string // names the list doesn't have, and the ids it has for them
		s := Shutdown{Date: r.date, Replacement: strings.TrimRight(r.replacement, ","), Source: v.source, Rerouted: r.rerouted}
		for _, m := range models {
			id := m[strings.LastIndexAny(m, "/:")+1:] // "openai/gpt-4o", "models/gemini-2.5-pro"
			switch provider {
			case "together", "groq", "fireworks", "bedrock", "azure-openai", "google-vertex":
				id = hostedID(provider, m)
			}
			if contains(strings.Fields(r.models), id) {
				s.Models = append(s.Models, m)
			} else if full := shortClaudeID(m); provider == "anthropic" && full != "" && contains(strings.Fields(r.models), full) {
				s.Models, short, listed = append(s.Models, m), addU(short, m), addU(listed, full)
			}
		}
		if s.Models == nil {
			continue
		}
		first := strings.Fields(r.models)[0]
		off, logged := geminiLog[first]
		logged = logged && provider == "google-gemini" // Vertex AI has some of the same names
		if logged {
			s.Source = geminiChangelog
		}
		if src := rowSource[first]; src != "" && !contains(clouds, provider) {
			s.Source = src
		}
		partner := provider == "google-vertex" && (strings.HasPrefix(first, "claude-") || strings.HasPrefix(first, "jamba-"))
		if partner {
			s.Source = vertexPartners
		}
		// Only the date is known: that OpenAI batch still answered on December 20 (openhack issue 80), and Mistral's page was read hours after Codestral's day. DeepSeek only announced it. Microsoft's page still calls
		// its past ones "Deprecated", and Google's says "will be shut down" for all partner models but Claude Sonnet 4.5.
		announced := logged && !off || provider == "openai" && r.date >= "2026-12-11" || provider == "mistral" && r.date == "2026-12-31" || provider == "deepseek" || provider == "mixedbread" || provider == "stepfun" && r.date >= "2026-12-24" ||
			provider == "azure-openai" || provider == "google-vertex" && (r.date == "2026-10-20" || partner && first != "claude-sonnet-4-5")
		what, passed, early := strings.Join(s.Models, ", ")+" on the "+v.api, now().UTC().Format(time.DateOnly) > r.date, provider == "google-gemini" && !announced
		switch {
		case provider == "assemblyai":
			s.Text = assemblyText(what, r, now().UTC().Format(time.DateOnly) > r.date)
		case provider == "moonshot":
			s.Text = moonshotText(what, r.date, passed)
		case r.rerouted:
			s.Text = fmt.Sprintf("From %s, %s answers calls to %s with %s.", r.date, v.company, what, r.replacement)
		case provider == "fireworks" && fireworksNoted[r.date]:
			s.Text = fmt.Sprintf("%s took %s off the %s, in a note of %s.", v.company, strings.Join(s.Models, ", "), v.api, r.date)
		case r.date <= read && passed && !announced:
			s.Text = fmt.Sprintf("%s stopped serving %s on %s.", v.company, what, r.date)
		case early && passed: // Google: "the earliest possible dates on which a model might be retired"
			s.Text = fmt.Sprintf("The earliest date %s gave for stopping %s, %s, has passed.", v.company, what, r.date)
		case early:
			s.Text = fmt.Sprintf("%s may stop serving %s from %s, the earliest date it gives.", v.company, what, r.date)
		case passed:
			s.Text = fmt.Sprintf("%s said it would stop serving %s on %s, and that date has passed.", v.company, what, r.date)
		default:
			s.Text = fmt.Sprintf("%s stops serving %s on %s.", v.company, what, r.date)
		}
		if r.replacement != "" && !r.rerouted {
			s.Text += fmt.Sprintf(" %s names %s as the replacement.", v.company, r.replacement)
			if provider == "mistral" { // its lifecycle page: a call to a retired model fails, or the replacement answers it
				s.Text += " Old calls may go to that one."
			}
			if provider == "moonshot" { // its parameter reference, read 2027-01-02: "passing any other value returns an error"
				s.Text += " It returns an error for any temperature but 1.0."
			}
			if provider == "openai" {
				for _, m := range s.Models {
					if t := otherEndpoint[m[strings.LastIndexAny(m, "/:")+1:]]; t != "" && !strings.Contains(s.Text, t) {
						s.Text += " " + t
					}
				}
			}
		}
		if short != nil {
			s.Text += fmt.Sprintf(" Anthropic's list doesn't have the name %s, so this is the day of %s.", strings.Join(short, ", "), strings.Join(listed, ", "))
		}
		if provider == "elevenlabs" && contains(s.Models, "scribe_v1") {
			s.Text += " Its models page suggests scribe_v2 instead of the old one."
		}
		if provider == "mixedbread" && r.replacement == "mxbai-embed-large-v1" {
			s.Text += " The embeddings of the two models don't fit together, so embed your documents again."
		}
		if provider == "mixedbread" && first == "mxbai-rerank-v3-listwise" { // answered by v3.1, but the page suggests a newer one
			s.Text += " Its page says to use mxbai-rerank-v4 instead."
		}
		if provider == "stepfun" {
			s.Text += stepfunNote(s.Source, first)
		}
		if provider == "groq" && groqTiers[r.date] {
			s.Text += " This is for the free and developer tiers: Groq says enterprise customers with a committed-spend contract are not affected."
		}
		if provider == "fireworks" {
			s.Text += " This is only for serverless: dedicated deployments keep working."
		}
		switch provider {
		case "bedrock":
			for _, m := range s.Models {
				if t := bedrockRegions[hostedID(provider, m)]; t != "" && !strings.Contains(s.Text, t) {
					s.Text += " " + t
				}
			}
		case "azure-openai":
			s.Text += " On Azure this is the name of a deployment, so check which model and version it runs."
			for _, m := range s.Models {
				if t := azureVersions[m[strings.LastIndexAny(m, "/:")+1:]]; t != "" && !strings.Contains(s.Text, t) {
					s.Text += " " + t
				}
			}
		}
		if provider == "cerebras" && contains(strings.Fields(r.models), "gemma-4-31b") {
			s.Text += " This is for Shared Inference: Cerebras says it still runs this model on Dedicated Inference."
		}
		s.Text += fmt.Sprintf(" Source: %s (read %s).", s.Source, read)
		out = append(out, s)
	}
	return out
}

// moonshotText names the month, because Moonshot gives no day. Of the models of December 2026 it only said that they would go.
func moonshotText(what, date string, passed bool) string {
	d, _ := time.Parse(time.DateOnly, date)
	month := d.Format("January 2006")
	switch {
	case date < "2026-12-31":
		return fmt.Sprintf("Moonshot AI stopped serving %s in %s.", what, month)
	case passed:
		return fmt.Sprintf("Moonshot AI said it would stop serving %s by the end of %s, and that has passed.", what, month)
	}
	return fmt.Sprintf("Moonshot AI stops serving %s by the end of %s.", what, month)
}

// stepfunNote: what a new model name alone doesn't fix, and which of StepFun's two sites says it.
func stepfunNote(source, first string) string {
	switch {
	case first == "step-2x-large":
		return " Its image APIs went the same day, so a new name is not enough."
	case first == "step-1x-medium":
		return " Its image APIs went on 2026-10-10, so a new name is not enough."
	case source == stepfunChina:
		return " This is from its page for api.stepfun.com. The page for api.stepfun.ai doesn't name it."
	}
	return ""
}

// devShutdowns is shutdowns for models called only outside the product. files: model -> the first file that calls it.
func devShutdowns(provider string, files map[string]string) []Shutdown {
	out := shutdowns(provider, slices.Sorted(maps.Keys(files)))
	for i := range out {
		in := map[string]string{}
		for _, m := range out[i].Models {
			in[m] = files[m]
		}
		out[i].Dev = true
		out[i].Text += outsideText(in)
	}
	return out
}

// outsideText says which files outside the product make these calls. files: one entry for each call, with its file.
func outsideText(files map[string]string) string {
	var in []string
	for _, k := range slices.Sorted(maps.Keys(files)) {
		in = addU(in, mdCode(files[k]))
	}
	more := ""
	if n := len(in) - 3; n > 0 {
		in, more = in[:3], fmt.Sprintf(" and %d more", n)
	}
	return " " + either(len(files) > 1, "Those calls are", "That call is") + " outside your product code, in " + strings.Join(in, ", ") + more + "."
}

func shutdownText(ss []Shutdown) string {
	var out []string
	for _, s := range ss {
		if !s.Dev { // the questionnaire is about the product
			out = append(out, s.Text)
		}
	}
	return strings.Join(out, " ")
}
