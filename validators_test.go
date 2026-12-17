package main

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// fakeAPI serves canned responses by path and returns its base URL.
func fakeAPI(t *testing.T, routes map[string]func(w http.ResponseWriter, r *http.Request)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h, ok := routes[r.URL.Path]; ok {
			h(w, r)
			return
		}
		w.WriteHeader(404)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func reply(status int, body string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(body))
	}
}

func withBase(t *testing.T, base *string, url string) {
	old := *base
	*base = url
	t.Cleanup(func() { *base = old })
}

func TestAnthropicNoCredit(t *testing.T) {
	withBase(t, &anthropicBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1/models":   reply(200, `{"data":[{"id":"claude-sonnet-4-5"},{"id":"claude-haiku-4-5"}]}`),
		"/v1/messages": reply(400, `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the Anthropic API."}}`),
	}))
	res := validateAnthropic("sk-ant-api03-test")
	if res.Status != StatusNoQuota {
		t.Fatalf("status = %s (%s), want no_quota", res.Status, res.Error)
	}
	if !res.Valid() {
		t.Error("a key with no credit is still a genuine key")
	}
	if !strings.HasPrefix(res.Tested, "claude-haiku-4-5") {
		t.Errorf("credit check should use the cheapest model, used %q", res.Tested)
	}
}

func TestAnthropicServerErrorIsNotValid(t *testing.T) {
	withBase(t, &anthropicBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1/models": reply(500, `{"error":{"message":"internal"}}`),
	}))
	if res := validateAnthropic("sk-ant-api03-test"); res.Status != StatusError {
		t.Fatalf("status = %s, want error", res.Status)
	}
}

func TestAnthropicAdminKey(t *testing.T) {
	withBase(t, &anthropicBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1/organizations/me": reply(200, `{"id":"org_1","name":"Acme","type":"organization"}`),
	}))
	res := validateAnthropic("sk-ant-admin01-test")
	if res.Status != StatusValid || res.KeyType != "Admin API key" {
		t.Fatalf("got %s / %q", res.Status, res.KeyType)
	}
}

func TestOpenAIRestrictedKeyAndQuota(t *testing.T) {
	withBase(t, &openaiBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1/models":           reply(401, `{"error":{"message":"You have insufficient permissions for this operation. Missing scopes: api.model.read."}}`),
		"/v1/chat/completions": reply(429, `{"error":{"message":"You exceeded your current quota.","code":"insufficient_quota"}}`),
	}))
	res := validateOpenAI("sk-proj-test")
	if res.Status != StatusNoQuota {
		t.Fatalf("status = %s (%s), want no_quota", res.Status, res.Error)
	}
}

func TestGeminiKeyInHeaderAndPagination(t *testing.T) {
	calls := 0
	withBase(t, &geminiBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1beta/models": func(w http.ResponseWriter, r *http.Request) {
			calls++
			if r.URL.Query().Get("key") != "" || r.Header.Get("x-goog-api-key") != "AIzaTEST" {
				t.Errorf("key must be sent only in the x-goog-api-key header")
			}
			if r.URL.Query().Get("pageToken") == "" {
				w.Write([]byte(`{"models":[{"name":"models/gemini-2.5-pro"}],"nextPageToken":"p2"}`))
				return
			}
			w.Write([]byte(`{"models":[{"name":"models/imagen-4.0-generate-001"}]}`))
		},
	}))
	res := validateGemini("AIzaTEST")
	if res.Status != StatusValid || calls != 2 || len(res.Models) != 2 {
		t.Fatalf("status=%s calls=%d models=%v", res.Status, calls, res.Models)
	}
}

func TestDeepSeekBalance(t *testing.T) {
	withBase(t, &deepseekBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/models":       reply(200, `{"data":[{"id":"deepseek-chat"},{"id":"deepseek-reasoner"}]}`),
		"/user/balance": reply(200, `{"is_available":false,"balance_infos":[{"currency":"USD","total_balance":"0.00"}]}`),
	}))
	res := validateDeepSeek("sk-test")
	if res.Status != StatusNoQuota {
		t.Fatalf("status = %s, want no_quota", res.Status)
	}
}

func TestPerplexityForbiddenIsNotValid(t *testing.T) {
	withBase(t, &perplexityBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/chat/completions": reply(500, `{}`),
	}))
	if res := validatePerplexity("pplx-test"); res.Valid() {
		t.Fatalf("a 500 must not report the key as valid, got %s", res.Status)
	}
}

func TestProbeFallsBackToNextCandidate(t *testing.T) {
	withBase(t, &openaiBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1/models": reply(401, `{"error":{"message":"Incorrect API key provided"}}`),
	}))
	withBase(t, &deepseekBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/models":       reply(200, `{"data":[{"id":"deepseek-chat"}]}`),
		"/user/balance": reply(200, `{"is_available":true,"balance_infos":[{"currency":"USD","total_balance":"5.00"}]}`),
	}))
	res := probe("sk-test", []Provider{ProviderOpenAI, ProviderDeepSeek})
	if res.Provider != ProviderDeepSeek || res.Status != StatusValid {
		t.Fatalf("got %s/%s", res.Provider, res.Status)
	}
	if len(res.Tried) != 1 || res.Tried[0] != ProviderOpenAI {
		t.Errorf("tried = %v, want [openai]", res.Tried)
	}
}

func TestOpenRouterLimitReached(t *testing.T) {
	withBase(t, &openrouterBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/api/v1/key": reply(200, `{"data":{"label":"k","usage":10,"limit":10,"limit_remaining":0,"is_free_tier":false}}`),
	}))
	if res := validateOpenRouter("sk-or-v1-test"); res.Status != StatusNoQuota {
		t.Fatalf("status = %s, want no_quota", res.Status)
	}
}

func TestElevenLabsScopedKey(t *testing.T) {
	withBase(t, &elevenlabsBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1/user/subscription": reply(401, `{"detail":{"status":"missing_permissions","message":"The API key you used is missing the permission user_read to execute this operation."}}`),
	}))
	if res := validateElevenLabs("sk_test"); res.Status != StatusValid {
		t.Fatalf("status = %s (%s), want valid", res.Status, res.Error)
	}
}

func TestElevenLabsQuotaUsedUp(t *testing.T) {
	withBase(t, &elevenlabsBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1/user/subscription": reply(200, `{"tier":"free","character_count":10000,"character_limit":10000}`),
	}))
	if res := validateElevenLabs("sk_test"); res.Status != StatusNoQuota {
		t.Fatalf("status = %s, want no_quota", res.Status)
	}
}

func TestTavilyKeyLimit(t *testing.T) {
	withBase(t, &tavilyBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/usage": reply(200, `{"key":{"usage":1000,"limit":1000},"account":{"current_plan":"Researcher","plan_usage":1000,"plan_limit":1000}}`),
	}))
	if res := validateTavily("tvly-test"); res.Status != StatusNoQuota {
		t.Fatalf("status = %s, want no_quota", res.Status)
	}
}

func TestFirecrawlCredits(t *testing.T) {
	withBase(t, &firecrawlBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v2/team/credit-usage": reply(200, `{"success":true,"data":{"remainingCredits":250,"planCredits":500}}`),
	}))
	res := validateFirecrawl("fc-test")
	if res.Status != StatusValid || len(res.Details) != 2 {
		t.Fatalf("status = %s, details = %v", res.Status, res.Details)
	}
}

func TestVoyageBadRequestStillMeansValidKey(t *testing.T) {
	withBase(t, &voyageBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1/embeddings": reply(400, `{"detail":"Model voyage-4-lite is not supported."}`),
	}))
	if res := validateVoyage("pa-test"); res.Status != StatusValid {
		t.Fatalf("status = %s (%s), want valid", res.Status, res.Error)
	}
}

func TestFireworksModelNames(t *testing.T) {
	withBase(t, &fireworksBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/inference/v1/models": reply(200, `{"data":[{"id":"accounts/fireworks/models/llama-v3p1-8b-instruct"}]}`),
	}))
	res := validateFireworks("fw_test")
	if len(res.Models) != 1 || res.Models[0] != "llama-v3p1-8b-instruct" {
		t.Fatalf("models = %v", res.Models)
	}
}

func TestOpenAICompatibleBaseURL(t *testing.T) {
	withBase(t, &openaiBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1/models":           reply(200, `{"data":[{"id":"Qwen/Qwen3-8B"}]}`),
		"/v1/chat/completions": reply(200, `{}`),
	}))
	res := validateOpenAI("anything")
	if res.Status != StatusValid || res.KeyType != "OpenAI-compatible endpoint" {
		t.Fatalf("got %s / %q", res.Status, res.KeyType)
	}
	if !strings.HasPrefix(res.Tested, "Qwen/Qwen3-8B") {
		t.Errorf("quota check should use a served model, used %q", res.Tested)
	}
}

func TestCheckAllKeepsOrderAndMasks(t *testing.T) {
	withBase(t, &groqBase, fakeAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"/v1/models": func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "Bearer gsk_good_key_123456" {
				w.Write([]byte(`{"data":[{"id":"llama-3.3-70b-versatile"}]}`))
				return
			}
			w.WriteHeader(401)
		},
	}))
	inputs := []keyInput{
		{Key: "gsk_bad_key_1234567", Source: "a", Candidates: []Provider{ProviderGroq}},
		{Key: "gsk_good_key_123456", Source: "b", Candidates: []Provider{ProviderGroq}},
		{Key: "zzz", Source: "c", Err: "unknown"},
	}
	res := checkAll(inputs, nil, 2)
	got := []Status{res[0].Status, res[1].Status, res[2].Status}
	want := []Status{StatusInvalid, StatusValid, StatusError}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("statuses = %v, want %v", got, want)
	}
	if strings.Contains(res[1].Key, "good_key") || res[1].Source != "b" {
		t.Errorf("key must be masked and source kept: %+v", res[1])
	}
}
