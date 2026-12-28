package scanner

import (
	"maps"
	"testing"
)

func TestDirectManifestDependencies(t *testing.T) {
	for _, tc := range []struct {
		file, text string
		want       map[int]string
	}{
		{"App.csproj", `<Project>
<ItemGroup>
 <PackageReference Include="OpenAI" Version="2.1.0" />
 <PackageReference Include="ANTHROPIC.sdk"/>
 <PackageReference Include="Google.GenAI" Version="2.7.0" />
 <!--
 <PackageReference Include="OllamaSharp" />
 -->
</ItemGroup></Project>`, map[int]string{3: "openai", 4: "anthropic", 5: "google-gemini"}},
		{"mix.exs", `defp deps do
 [
   {:openai_ex, "~> 0.9"},
   {:anthropix, "~> 0.6"},
   {:ollama, "1", only: :test},
   {:langchain, "1", only: [:dev, :test]},
   {:ollama, "~> 2",
    only: [:test]},
   # {:openai, "1"}
 ]
end`, map[int]string{3: "openai", 4: "anthropic"}},
		{"Package.swift", `// swift-tools-version:5.9
import PackageDescription
let package = Package(
 name: "App",
 dependencies: [
   .package(url: "https://github.com/MacPaw/OpenAI.git", from: "0.3.0"),
   // .package(url: "https://github.com/kevinhermawan/OllamaKit"),
   .package(url: "https://github.com/jamesrochabrun/swiftanthropic", from: "1.0.0")
 ])`, map[int]string{6: "openai", 8: "anthropic"}},
		{"pubspec.yaml", `name: app
dependencies:
  dart_openai: ^5.1.0
  google_generative_ai: ^0.4.6
  other:
    ollama_dart: ignored
dev_dependencies:
  anthropic_sdk_dart: any
dependency_overrides:
  mistralai_dart: any`, map[int]string{3: "openai", 4: "google-gemini"}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			inv, _ := scanTree(t, map[string]string{tc.file: tc.text + "\n"})
			got := map[int]string{}
			for _, f := range inv.Findings {
				if f.Kind == "dependency" {
					got[f.Line] = f.Provider
				}
			}
			if !maps.Equal(got, tc.want) {
				t.Errorf("dependencies by line = %v, want %v", got, tc.want)
			}
			for _, id := range tc.want {
				wantTiers(t, inv, map[string]string{id: TierMentioned})
			}
		})
	}
}
