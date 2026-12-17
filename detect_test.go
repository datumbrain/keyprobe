package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestDetectProviders(t *testing.T) {
	hex32 := strings.Repeat("a1b2c3d4", 4)
	tests := []struct {
		name string
		key  string
		want []Provider
	}{
		{"anthropic api key", "sk-ant-api03-abcDEF123", []Provider{ProviderAnthropic}},
		{"anthropic admin key", "sk-ant-admin01-abcDEF123", []Provider{ProviderAnthropic}},
		{"anthropic oauth token", "sk-ant-oat01-abcDEF123", []Provider{ProviderAnthropic}},
		{"openrouter", "sk-or-v1-" + hex32 + hex32, []Provider{ProviderOpenRouter}},
		{"openai project", "sk-proj-" + strings.Repeat("x", 120), []Provider{ProviderOpenAI}},
		{"openai service account", "sk-svcacct-abc", []Provider{ProviderOpenAI}},
		{"openai admin", "sk-admin-abc", []Provider{ProviderOpenAI}},
		{"openai legacy", "sk-" + strings.Repeat("A", 20) + "T3BlbkFJ" + strings.Repeat("b", 20), []Provider{ProviderOpenAI}},
		{"deepseek", "sk-" + hex32, []Provider{ProviderDeepSeek, ProviderOpenAI}},
		{"other sk- key", "sk-" + strings.Repeat("z", 60), []Provider{ProviderOpenAI, ProviderDeepSeek}},
		{"gemini", "AIzaSyD" + strings.Repeat("x", 32), []Provider{ProviderGemini}},
		{"groq", "gsk_abc", []Provider{ProviderGroq}},
		{"replicate", "r8_abc", []Provider{ProviderReplicate}},
		{"huggingface", "hf_abc", []Provider{ProviderHuggingFace}},
		{"xai", "xai-abc", []Provider{ProviderXAI}},
		{"perplexity", "pplx-abc", []Provider{ProviderPerplexity}},
		{"together new", "tgp_v1_abc", []Provider{ProviderTogether}},
		{"together legacy 64 hex", hex32 + hex32, []Provider{ProviderTogether}},
		{"cohere 40 alnum", strings.Repeat("aB3", 13) + "x", []Provider{ProviderCohere}},
		{"mistral 32 alnum", strings.Repeat("aB3d", 8), []Provider{ProviderMistral}},
		{"fireworks", "fw_abc", []Provider{ProviderFireworks}},
		{"cerebras", "csk-abc", []Provider{ProviderCerebras}},
		{"pinecone", "pcsk_abc", []Provider{ProviderPinecone}},
		{"langsmith", "lsv2_pt_abc", []Provider{ProviderLangSmith}},
		{"tavily", "tvly-abc", []Provider{ProviderTavily}},
		{"elevenlabs", "sk_" + hex32 + "0123456789abcdef", []Provider{ProviderElevenLabs}},
		{"stripe is not elevenlabs", "sk_live_abc", nil},
		{"voyage", "pa-" + strings.Repeat("Ab1_", 10), []Provider{ProviderVoyage}},
		{"firecrawl", "fc-" + hex32, []Provider{ProviderFirecrawl}},
		{"unknown", "not-a-key", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := detectProviders(tt.key); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("detectProviders(%q) = %v, want %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestEveryDetectedProviderIsRegistered(t *testing.T) {
	for _, r := range detectRules {
		for _, p := range r.candidates {
			if _, ok := lookupProvider(p); !ok {
				t.Errorf("detection rule names unregistered provider %q", p)
			}
		}
	}
}
