package scanner

import "testing"

func TestLuma(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"agents TypeScript quickstart", map[string]string{
			"package.json": `{"dependencies":{"luma-agents":"^0.1.2"}}`,
			"image.ts": `import Luma from "luma-agents";
const client = new Luma();
await client.generations.create({ prompt: "Iced coffee", aspect_ratio: "16:9" });`,
		}, TierCalled},
		{"agents Python", map[string]string{
			"image.py": `from luma_agents import Luma
client = Luma()
client.generations.create(prompt="Iced coffee")`,
		}, TierCalled},
		{"legacy TypeScript", map[string]string{
			"video.ts": `import LumaAI from "lumaai";
const client = new LumaAI();
await client.generations.create({ prompt: "Ocean waves" });`,
		}, TierCalled},
		{"legacy Python", map[string]string{
			"video.py": `from lumaai import LumaAI
client = LumaAI()
client.generations.create(prompt="Ocean waves")`,
		}, TierCalled},
		{"AI SDK", map[string]string{
			"image.ts": `import { generateImage } from "ai";
import { luma } from "@ai-sdk/luma";
await generateImage({ model: luma.image("photon-1"), prompt: "Iced coffee" });`,
		}, TierCalled},
		{"agents API host", map[string]string{
			"image.ts": `await fetch("https://agents.lumalabs.ai/v1/generations", { method: "POST" });`,
		}, TierCalled},
		{"legacy API host", map[string]string{
			"video.ts": `await fetch("https://api.lumalabs.ai/dream-machine/v1/generations", { method: "POST" });`,
		}, TierCalled},
		{"documentation hosts", map[string]string{
			"guides.ts": `await fetch("https://docs.agents.lumalabs.ai/guides/quickstart/");
await fetch("https://docs.lumalabs.ai/docs/javascript-video-generation");`,
		}, ""},
		{"calendar", map[string]string{
			"events.ts": `await fetch("https://api.lu.ma/public/v1/calendar/list-events", {
  headers: { "x-luma-api-key": process.env.LUMA_API_KEY },
});`,
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inv, _ := scanTree(t, tc.files)
			wantTiers(t, inv, map[string]string{"luma": tc.want})
		})
	}
}
