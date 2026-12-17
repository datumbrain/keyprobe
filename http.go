package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

type response struct {
	Status int
	Body   []byte
	Header http.Header
}

// doRequest sends one request. Keys travel only in headers, and errors are
// stripped of the request URL, so a key can never end up in the output.
func doRequest(method, endpoint string, headers map[string]string, body []byte) (*response, error) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, endpoint, rdr)
	if err != nil {
		return nil, errors.New("could not build request")
	}
	req.Header.Set("User-Agent", "keyprobe/"+version)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return &response{Status: resp.StatusCode, Body: b, Header: resp.Header}, nil
}

func getJSON(endpoint string, headers map[string]string) (*response, error) {
	return doRequest("GET", endpoint, headers, nil)
}

func postJSON(endpoint string, headers map[string]string, payload any) (*response, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return doRequest("POST", endpoint, headers, body)
}

func decode(r *response, v any) bool {
	return r != nil && json.Unmarshal(r.Body, v) == nil
}

func bearer(key string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + key}
}

// sanitizeErr keeps the host and the cause but drops the full URL.
func sanitizeErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		host := "request"
		if u, perr := url.Parse(ue.URL); perr == nil && u.Host != "" {
			host = u.Host
		}
		if ue.Timeout() {
			return fmt.Errorf("%s: request timed out", host)
		}
		return fmt.Errorf("%s: %v", host, ue.Err)
	}
	return err
}

// ─── Response classification ──────────────────────────────────────────────────

type Status string

const (
	StatusValid       Status = "valid"
	StatusInvalid     Status = "invalid"
	StatusNoQuota     Status = "no_quota"
	StatusRateLimited Status = "rate_limited"
	StatusError       Status = "error"
)

// classify maps a provider response to a status and a human-readable reason.
func classify(r *response) (Status, string) {
	msg := errorMessage(r.Body)
	switch {
	case r.Status >= 200 && r.Status < 300:
		return StatusValid, ""
	case r.Status == 401:
		return StatusInvalid, orDefault(msg, "key rejected (HTTP 401)")
	case r.Status == 402:
		return StatusNoQuota, orDefault(msg, "payment required (HTTP 402)")
	case r.Status == 429:
		if isQuotaMessage(msg) {
			return StatusNoQuota, msg
		}
		return StatusRateLimited, orDefault(msg, "rate limited (HTTP 429)")
	case (r.Status == 400 || r.Status == 403) && isQuotaMessage(msg):
		return StatusNoQuota, msg
	case (r.Status == 400 || r.Status == 403) && isInvalidKeyMessage(msg):
		return StatusInvalid, msg
	case r.Status == 403:
		return StatusInvalid, orDefault(msg, "access forbidden (HTTP 403)")
	default:
		if msg != "" {
			return StatusError, fmt.Sprintf("unexpected HTTP %d: %s", r.Status, msg)
		}
		return StatusError, fmt.Sprintf("unexpected HTTP %d", r.Status)
	}
}

// errorMessage pulls the message out of the error shapes providers use.
func errorMessage(body []byte) string {
	var v map[string]any
	if json.Unmarshal(body, &v) != nil {
		var arr []map[string]any
		if json.Unmarshal(body, &arr) == nil && len(arr) > 0 {
			v = arr[0]
		} else {
			s := strings.TrimSpace(string(body))
			if s == "" || strings.HasPrefix(s, "<") {
				return ""
			}
			return truncate(s, 200)
		}
	}
	if e, ok := v["error"]; ok {
		switch e := e.(type) {
		case string:
			return e
		case map[string]any:
			if m, ok := e["message"].(string); ok {
				return m
			}
		}
	}
	for _, k := range []string{"message", "detail", "error_description"} {
		switch m := v[k].(type) {
		case string:
			return m
		case map[string]any: // e.g. ElevenLabs: {"detail":{"message":...}}
			if msg, ok := m["message"].(string); ok {
				return msg
			}
		}
	}
	return ""
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func isQuotaMessage(msg string) bool {
	return containsAny(strings.ToLower(msg),
		"quota", "credit", "billing", "balance", "payment", "insufficient funds")
}

func isInvalidKeyMessage(msg string) bool {
	m := strings.ToLower(msg)
	return containsAny(m, "api key", "api_key", "apikey", "token") &&
		containsAny(m, "invalid", "not valid", "incorrect", "expired", "revoked", "malformed")
}

func isPermissionMessage(msg string) bool {
	return containsAny(strings.ToLower(msg), "insufficient permissions", "missing scopes", "missing scope",
		"missing the permission", "missing_permissions")
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
