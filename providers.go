package main

import (
	"regexp"
	"strings"
)

type Provider string

const (
	ProviderAnthropic   Provider = "anthropic"
	ProviderOpenAI      Provider = "openai"
	ProviderGemini      Provider = "gemini"
	ProviderOpenRouter  Provider = "openrouter"
	ProviderMistral     Provider = "mistral"
	ProviderGroq        Provider = "groq"
	ProviderCohere      Provider = "cohere"
	ProviderTogether    Provider = "together"
	ProviderPerplexity  Provider = "perplexity"
	ProviderDeepSeek    Provider = "deepseek"
	ProviderXAI         Provider = "xai"
	ProviderFireworks   Provider = "fireworks"
	ProviderCerebras    Provider = "cerebras"
	ProviderHuggingFace Provider = "huggingface"
	ProviderReplicate   Provider = "replicate"
	ProviderElevenLabs  Provider = "elevenlabs"
	ProviderVoyage      Provider = "voyage"
	ProviderPinecone    Provider = "pinecone"
	ProviderLangSmith   Provider = "langsmith"
	ProviderTavily      Provider = "tavily"
	ProviderFirecrawl   Provider = "firecrawl"
	ProviderUnknown     Provider = "unknown"
)

type providerSpec struct {
	ID       Provider
	Label    string
	Validate func(key string) ValidationResult
}

// registry is the single list of supported providers. Its order is the order
// of the provider names in the help text.
var registry []providerSpec

func init() {
	registry = []providerSpec{
		{ProviderAnthropic, "Anthropic", validateAnthropic},
		{ProviderOpenAI, "OpenAI", validateOpenAI},
		{ProviderGemini, "Google Gemini", validateGemini},
		{ProviderOpenRouter, "OpenRouter", validateOpenRouter},
		{ProviderMistral, "Mistral AI", validateMistral},
		{ProviderGroq, "Groq", validateGroq},
		{ProviderCohere, "Cohere", validateCohere},
		{ProviderTogether, "Together AI", validateTogether},
		{ProviderPerplexity, "Perplexity AI", validatePerplexity},
		{ProviderDeepSeek, "DeepSeek", validateDeepSeek},
		{ProviderXAI, "xAI (Grok)", validateXAI},
		{ProviderFireworks, "Fireworks AI", validateFireworks},
		{ProviderCerebras, "Cerebras", validateCerebras},
		{ProviderHuggingFace, "Hugging Face", validateHuggingFace},
		{ProviderReplicate, "Replicate", validateReplicate},
		{ProviderElevenLabs, "ElevenLabs", validateElevenLabs},
		{ProviderVoyage, "Voyage AI", validateVoyage},
		{ProviderPinecone, "Pinecone", validatePinecone},
		{ProviderLangSmith, "LangSmith", validateLangSmith},
		{ProviderTavily, "Tavily", validateTavily},
		{ProviderFirecrawl, "Firecrawl", validateFirecrawl},
	}
}

func lookupProvider(id Provider) (providerSpec, bool) {
	for _, p := range registry {
		if p.ID == id {
			return p, true
		}
	}
	return providerSpec{}, false
}

func providerLabel(id Provider) string {
	if p, ok := lookupProvider(id); ok {
		return p.Label
	}
	return "Unknown"
}

// ─── Detection ────────────────────────────────────────────────────────────────

type detectRule struct {
	match      func(string) bool
	candidates []Provider
	// weak rules match on length and alphabet only. They are used for keys
	// the user passed explicitly, never for values found while scanning.
	weak bool
}

func prefix(ps ...string) func(string) bool {
	return func(key string) bool {
		for _, p := range ps {
			if strings.HasPrefix(key, p) {
				return true
			}
		}
		return false
	}
}

func pattern(expr string) func(string) bool {
	return regexp.MustCompile(expr).MatchString
}

// detectRules are checked in order; the first match wins. A rule with several
// candidates means the format is shared, and each is tried in turn.
var detectRules = []detectRule{
	{match: prefix("sk-ant-"), candidates: []Provider{ProviderAnthropic}},
	{match: prefix("sk-or-"), candidates: []Provider{ProviderOpenRouter}},
	{match: prefix("sk-proj-", "sk-svcacct-", "sk-admin-"), candidates: []Provider{ProviderOpenAI}},
	{match: prefix("AIza"), candidates: []Provider{ProviderGemini}},
	{match: prefix("gsk_"), candidates: []Provider{ProviderGroq}},
	{match: prefix("r8_"), candidates: []Provider{ProviderReplicate}},
	{match: prefix("hf_"), candidates: []Provider{ProviderHuggingFace}},
	{match: prefix("xai-"), candidates: []Provider{ProviderXAI}},
	{match: prefix("pplx-"), candidates: []Provider{ProviderPerplexity}},
	{match: prefix("tgp_v1_"), candidates: []Provider{ProviderTogether}},
	{match: prefix("fw_"), candidates: []Provider{ProviderFireworks}},
	{match: prefix("csk-"), candidates: []Provider{ProviderCerebras}},
	{match: prefix("pcsk_"), candidates: []Provider{ProviderPinecone}},
	{match: prefix("lsv2_"), candidates: []Provider{ProviderLangSmith}},
	{match: prefix("tvly-"), candidates: []Provider{ProviderTavily}},
	// Short or shared prefixes are matched with their full shape, so a
	// Stripe sk_live_ key is never sent to ElevenLabs, for example.
	{match: pattern(`^sk_[0-9a-f]{48}$`), candidates: []Provider{ProviderElevenLabs}},
	{match: pattern(`^pa-[A-Za-z0-9_-]{30,}$`), candidates: []Provider{ProviderVoyage}},
	{match: pattern(`^fc-[0-9a-f]{32}$`), candidates: []Provider{ProviderFirecrawl}},
	// DeepSeek: sk- followed by 32 hex characters.
	{match: pattern(`^sk-[0-9a-f]{32}$`), candidates: []Provider{ProviderDeepSeek, ProviderOpenAI}},
	// Legacy OpenAI user keys: sk- followed by 48 characters.
	{match: pattern(`^sk-[A-Za-z0-9]{48}$`), candidates: []Provider{ProviderOpenAI}},
	{match: prefix("sk-"), candidates: []Provider{ProviderOpenAI, ProviderDeepSeek}},
	// Legacy Together keys: 64 hex characters.
	{match: pattern(`^[0-9a-f]{64}$`), candidates: []Provider{ProviderTogether}, weak: true},
	{match: pattern(`^[A-Za-z0-9]{40}$`), candidates: []Provider{ProviderCohere}, weak: true},
	{match: pattern(`^[A-Za-z0-9]{32}$`), candidates: []Provider{ProviderMistral}, weak: true},
}

// detect returns the providers a key could belong to, most likely first, and
// whether the match rests on a distinctive prefix. It returns nil if the
// format is not recognised.
func detect(key string) ([]Provider, bool) {
	for _, r := range detectRules {
		if r.match(key) {
			return r.candidates, !r.weak
		}
	}
	return nil, false
}

func detectProviders(key string) []Provider {
	c, _ := detect(key)
	return c
}

// probe validates the key against each candidate in turn and returns the
// first result the provider did not reject.
func probe(key string, candidates []Provider) ValidationResult {
	var first ValidationResult
	var rejected []Provider
	for i, id := range candidates {
		spec, _ := lookupProvider(id)
		res := scrubKey(spec.Validate(key), key)
		if res.Status != StatusInvalid {
			res.Tried = rejected
			return res
		}
		if i == 0 {
			first = res
		}
		rejected = append(rejected, id)
	}
	if len(candidates) > 1 {
		first.Tried = rejected[1:]
	}
	return first
}

// scrubKey masks the key wherever a provider echoed it back.
func scrubKey(r ValidationResult, key string) ValidationResult {
	if len(key) < 8 {
		return r
	}
	m := maskKey(key)
	r.Error = strings.ReplaceAll(r.Error, key, m)
	for i := range r.Details {
		r.Details[i].Value = strings.ReplaceAll(r.Details[i].Value, key, m)
	}
	return r
}

// maskKey keeps enough of a key to recognise it: its start and last 4 chars.
func maskKey(key string) string {
	if len(key) < 12 {
		return strings.Repeat("*", len(key))
	}
	head := len(key) / 4
	if head > 8 {
		head = 8
	}
	return key[:head] + "…" + key[len(key)-4:]
}
