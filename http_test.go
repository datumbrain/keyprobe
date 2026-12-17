package main

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   Status
	}{
		{"ok", 200, `{}`, StatusValid},
		{"unauthorized", 401, `{"error":{"message":"invalid x-api-key"}}`, StatusInvalid},
		{"payment required", 402, `{}`, StatusNoQuota},
		{"openai quota", 429, `{"error":{"message":"You exceeded your current quota, please check your plan and billing details.","code":"insufficient_quota"}}`, StatusNoQuota},
		{"rate limited", 429, `{"error":{"message":"Rate limit reached"}}`, StatusRateLimited},
		{"anthropic low credit", 400, `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the Anthropic API."}}`, StatusNoQuota},
		{"gemini bad key", 400, `{"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT"}}`, StatusInvalid},
		{"xai bad key", 400, `{"error":"Incorrect API key provided: xa***xx."}`, StatusInvalid},
		{"forbidden", 403, `{"message":"Forbidden"}`, StatusInvalid},
		{"other 400", 400, `{"error":{"message":"model not found"}}`, StatusError},
		{"server error", 500, `<html>oops</html>`, StatusError},
		{"overloaded", 529, `{}`, StatusError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, msg := classify(&response{Status: tt.status, Body: []byte(tt.body)})
			if got != tt.want {
				t.Errorf("classify(%d, %s) = %s (%q), want %s", tt.status, tt.body, got, msg, tt.want)
			}
		})
	}
}

func TestErrorMessage(t *testing.T) {
	tests := map[string]string{
		`{"error":{"message":"nested"}}`: "nested",
		`{"error":"flat"}`:               "flat",
		`{"message":"top"}`:              "top",
		`{"detail":"fastapi"}`:           "fastapi",
		`[{"error":{"message":"arr"}}]`:  "arr",
		`plain text`:                     "plain text",
		`<html></html>`:                  "",
		``:                               "",
	}
	for body, want := range tests {
		if got := errorMessage([]byte(body)); got != want {
			t.Errorf("errorMessage(%q) = %q, want %q", body, got, want)
		}
	}
}

func TestSanitizeErrDropsURL(t *testing.T) {
	err := sanitizeErr(&url.Error{Op: "Get", URL: "https://example.com/v1?key=SECRET", Err: errors.New("connection refused")})
	if strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("error leaks the URL: %v", err)
	}
	if !strings.Contains(err.Error(), "example.com") {
		t.Fatalf("error should name the host: %v", err)
	}
}

func TestGroupModels(t *testing.T) {
	models := []modelInfo{{ID: "gpt-4o"}, {ID: "text-embedding-3-small"}, {ID: "babbage-002"}}
	caps := groupModels(models, []modelGroup{
		{"Chat", idPrefix("gpt-")},
		{"Embeddings", idHas("embedding")},
		{"Images", idHas("dall-e")},
	})
	want := map[string]bool{"Chat": true, "Embeddings": true, "Images": false, "Other models": true}
	if len(caps) != len(want) {
		t.Fatalf("got %d capabilities, want %d: %+v", len(caps), len(want), caps)
	}
	for _, c := range caps {
		if c.Available != want[c.Name] {
			t.Errorf("%s available = %v, want %v", c.Name, c.Available, want[c.Name])
		}
	}
}
