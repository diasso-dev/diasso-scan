package scanner

import "testing"

// Issue #109: Anthropic and Mistral were missed as called-in-code when used
// through langchaingo's llms/anthropic and llms/mistral packages.
func TestIssue109LangchaingoAnthropicAndMistral(t *testing.T) {
	inv, _ := scanTree(t, map[string]string{
		"go.mod": "module example.com/demo\n\ngo 1.24\n\nrequire github.com/tmc/langchaingo v0.1.13\n",
		"main.go": `package main

import (
	"context"
	"log"

	"github.com/tmc/langchaingo/llms"
	"github.com/tmc/langchaingo/llms/anthropic"
)

func main() {
	llm, err := anthropic.New(anthropic.WithModel("claude-3-5-sonnet-20240620"))
	if err != nil {
		log.Fatal(err)
	}
	llms.GenerateFromSinglePrompt(context.Background(), llm, "Hi claude")
}
`,
	})
	wantTiers(t, inv, map[string]string{"anthropic": TierCalled})

	inv, _ = scanTree(t, map[string]string{
		"go.mod": "module example.com/demo\n\ngo 1.24\n\nrequire github.com/tmc/langchaingo v0.1.13\n",
		"main.go": `package main

import (
	"context"
	"log"

	"github.com/tmc/langchaingo/llms"
	"github.com/tmc/langchaingo/llms/mistral"
)

func main() {
	llm, err := mistral.New()
	if err != nil {
		log.Fatal(err)
	}
	llms.GenerateFromSinglePrompt(context.Background(), llm, "Hi mistral")
}
`,
	})
	wantTiers(t, inv, map[string]string{"mistral": TierCalled})
}
