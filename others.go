package main

import (
	"fmt"
	"strings"
)

var (
	openrouterBase  = "https://openrouter.ai"
	mistralBase     = "https://api.mistral.ai"
	groqBase        = "https://api.groq.com/openai"
	cohereBase      = "https://api.cohere.com"
	togetherBase    = "https://api.together.xyz"
	perplexityBase  = "https://api.perplexity.ai"
	deepseekBase    = "https://api.deepseek.com"
	xaiBase         = "https://api.x.ai"
	huggingfaceBase = "https://huggingface.co"
	replicateBase   = "https://api.replicate.com"
)

// listModels reads an OpenAI-style {"data":[{"id":...}]} model list.
func listModels(resp *response) []modelInfo {
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	decode(resp, &list)
	models := make([]modelInfo, 0, len(list.Data))
	for _, m := range list.Data {
		models = append(models, modelInfo{ID: m.ID})
	}
	return sortedDesc(models)
}

// validateModelList covers providers whose only key-specific endpoint is an
// OpenAI-style model list.
func validateModelList(p Provider, endpoint string, headers map[string]string, groups []modelGroup) ValidationResult {
	res := ValidationResult{Provider: p}
	resp, err := getJSON(endpoint, headers)
	if !res.accept(resp, err) {
		return res
	}
	models := listModels(resp)
	res.Models = modelIDs(models)
	res.Capabilities = groupModels(models, groups)
	return res
}

// ─── OpenRouter ───────────────────────────────────────────────────────────────

func validateOpenRouter(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderOpenRouter, KeyType: "API key"}
	resp, err := getJSON(openrouterBase+"/api/v1/key", bearer(key))
	if !res.accept(resp, err) {
		return res
	}
	var info struct {
		Data struct {
			Label          string   `json:"label"`
			Usage          float64  `json:"usage"`
			Limit          *float64 `json:"limit"`
			LimitRemaining *float64 `json:"limit_remaining"`
			IsFreeTier     bool     `json:"is_free_tier"`
		} `json:"data"`
	}
	decode(resp, &info)
	d := info.Data
	res.addDetail("Label", d.Label)
	res.addDetail("Usage", fmt.Sprintf("$%.4f", d.Usage))
	if d.Limit != nil {
		res.addDetail("Limit", fmt.Sprintf("$%.2f", *d.Limit))
	} else {
		res.addDetail("Limit", "none")
	}
	if d.LimitRemaining != nil {
		res.addDetail("Remaining", fmt.Sprintf("$%.4f", *d.LimitRemaining))
		if *d.LimitRemaining <= 0 {
			res.Status, res.Error = StatusNoQuota, "key has reached its credit limit"
		}
	}
	res.addDetail("Free tier", yesNo(d.IsFreeTier))
	return res
}

// ─── Mistral ──────────────────────────────────────────────────────────────────

var mistralGroups = []modelGroup{
	{"Chat", not(idHas("embed", "ocr", "moderation", "codestral", "devstral", "pixtral", "voxtral"))},
	{"Code (Codestral, Devstral)", idHas("codestral", "devstral")},
	{"Vision (Pixtral)", idHas("pixtral")},
	{"Audio (Voxtral)", idHas("voxtral")},
	{"OCR", idHas("ocr")},
	{"Embeddings", idHas("embed")},
	{"Moderation", idHas("moderation")},
}

func validateMistral(key string) ValidationResult {
	return validateModelList(ProviderMistral, mistralBase+"/v1/models", bearer(key), mistralGroups)
}

// ─── Groq ─────────────────────────────────────────────────────────────────────

var groqGroups = []modelGroup{
	{"Chat", not(idHas("whisper", "tts", "playai", "guard"))},
	{"Speech-to-text", idHas("whisper")},
	{"Text-to-speech", idHas("tts", "playai")},
	{"Safety (Guard)", idHas("guard")},
}

func validateGroq(key string) ValidationResult {
	return validateModelList(ProviderGroq, groqBase+"/v1/models", bearer(key), groqGroups)
}

// ─── Cohere ───────────────────────────────────────────────────────────────────

var cohereGroups = []modelGroup{
	{"Chat", tagIs("chat")},
	{"Embeddings", tagIs("embed")},
	{"Rerank", tagIs("rerank")},
	{"Classify", tagIs("classify")},
}

func validateCohere(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderCohere}
	var resp, mresp *response
	var err, merr error
	parallel(
		func() { resp, err = doRequest("POST", cohereBase+"/v1/check-api-key", bearer(key), nil) },
		func() { mresp, merr = getJSON(cohereBase+"/v1/models?page_size=1000", bearer(key)) },
	)
	if !res.accept(resp, err) {
		return res
	}
	var check struct {
		Valid          bool   `json:"valid"`
		OrganizationID string `json:"organization_id"`
	}
	if decode(resp, &check) && !check.Valid {
		res.Status, res.Error = StatusInvalid, "key rejected"
		return res
	}
	res.addDetail("Org ID", check.OrganizationID)

	if merr == nil && mresp.Status == 200 {
		var list struct {
			Models []struct {
				Name      string   `json:"name"`
				Endpoints []string `json:"endpoints"`
			} `json:"models"`
		}
		decode(mresp, &list)
		var models []modelInfo
		for _, m := range list.Models {
			models = append(models, modelInfo{ID: m.Name, Tags: m.Endpoints})
		}
		models = sortedDesc(models)
		res.Models = modelIDs(models)
		res.Capabilities = groupModels(models, cohereGroups)
	}
	return res
}

// ─── Together ─────────────────────────────────────────────────────────────────

var togetherGroups = []modelGroup{
	{"Chat / language", tagIs("chat", "language", "code")},
	{"Image generation", tagIs("image")},
	{"Video generation", tagIs("video")},
	{"Audio", tagIs("audio", "transcribe")},
	{"Embeddings", tagIs("embedding")},
	{"Rerank", tagIs("rerank")},
	{"Moderation", tagIs("moderation")},
}

func validateTogether(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderTogether}
	resp, err := getJSON(togetherBase+"/v1/models", bearer(key))
	if !res.accept(resp, err) {
		return res
	}
	var list []struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	}
	decode(resp, &list)
	var models []modelInfo
	for _, m := range list {
		models = append(models, modelInfo{ID: m.ID, Tags: []string{m.Type}})
	}
	models = sortedDesc(models)
	res.Models = modelIDs(models)
	res.Capabilities = groupModels(models, togetherGroups)
	return res
}

// ─── Perplexity ───────────────────────────────────────────────────────────────

func validatePerplexity(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderPerplexity, Tested: "sonar (1-token request)"}
	// Perplexity has no free key-specific endpoint, so this spends one token.
	resp, err := postJSON(perplexityBase+"/chat/completions", bearer(key), map[string]any{
		"model":      "sonar",
		"max_tokens": 1,
		"messages":   []map[string]string{{"role": "user", "content": "hi"}},
	})
	if !res.accept(resp, err) {
		return res
	}
	res.Capabilities = []Capability{{"Sonar chat completions", true, "Web-grounded chat (sonar)"}}
	return res
}

// ─── DeepSeek ─────────────────────────────────────────────────────────────────

var deepseekGroups = []modelGroup{
	{"Chat", idHas("chat")},
	{"Reasoning", idHas("reasoner")},
}

func validateDeepSeek(key string) ValidationResult {
	var res ValidationResult
	var bresp *response
	var berr error
	parallel(
		func() { res = validateModelList(ProviderDeepSeek, deepseekBase+"/models", bearer(key), deepseekGroups) },
		func() { bresp, berr = getJSON(deepseekBase+"/user/balance", bearer(key)) },
	)
	if res.Status != StatusValid || berr != nil || bresp.Status != 200 {
		return res
	}
	var bal struct {
		IsAvailable  bool `json:"is_available"`
		BalanceInfos []struct {
			Currency     string `json:"currency"`
			TotalBalance string `json:"total_balance"`
		} `json:"balance_infos"`
	}
	if !decode(bresp, &bal) {
		return res
	}
	var parts []string
	for _, b := range bal.BalanceInfos {
		parts = append(parts, b.TotalBalance+" "+b.Currency)
	}
	res.addDetail("Balance", strings.Join(parts, ", "))
	if !bal.IsAvailable {
		res.Status, res.Error = StatusNoQuota, "insufficient balance"
	}
	return res
}

// ─── xAI ──────────────────────────────────────────────────────────────────────

var xaiGroups = []modelGroup{
	{"Grok chat", all(idPrefix("grok"), not(idHas("image", "imagine", "video")))},
	{"Image generation", idHas("image", "imagine")},
	{"Video generation", idHas("video")},
}

func validateXAI(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderXAI}
	var resp, mresp *response
	var err, merr error
	parallel(
		func() { resp, err = getJSON(xaiBase+"/v1/api-key", bearer(key)) },
		func() { mresp, merr = getJSON(xaiBase+"/v1/models", bearer(key)) },
	)
	if !res.accept(resp, err) {
		return res
	}
	var info struct {
		Name           string `json:"name"`
		TeamID         string `json:"team_id"`
		APIKeyBlocked  bool   `json:"api_key_blocked"`
		APIKeyDisabled bool   `json:"api_key_disabled"`
		TeamBlocked    bool   `json:"team_blocked"`
	}
	decode(resp, &info)
	switch {
	case info.APIKeyDisabled:
		res.Status, res.Error = StatusInvalid, "key is disabled"
		return res
	case info.APIKeyBlocked:
		res.Status, res.Error = StatusInvalid, "key is blocked"
		return res
	case info.TeamBlocked:
		res.Status, res.Error = StatusNoQuota, "team is blocked (often a billing issue)"
	}
	res.addDetail("Key name", info.Name)
	res.addDetail("Team ID", info.TeamID)

	if merr == nil && mresp.Status == 200 {
		models := listModels(mresp)
		res.Models = modelIDs(models)
		res.Capabilities = groupModels(models, xaiGroups)
	}
	return res
}

// ─── Hugging Face ─────────────────────────────────────────────────────────────

func validateHuggingFace(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderHuggingFace, KeyType: "Access token"}
	resp, err := getJSON(huggingfaceBase+"/api/whoami-v2", bearer(key))
	if !res.accept(resp, err) {
		return res
	}
	var who struct {
		Name string `json:"name"`
		Type string `json:"type"`
		Orgs []struct {
			Name string `json:"name"`
		} `json:"orgs"`
		Auth struct {
			AccessToken struct {
				DisplayName string `json:"displayName"`
				Role        string `json:"role"`
			} `json:"accessToken"`
		} `json:"auth"`
	}
	decode(resp, &who)
	res.addDetail("User", who.Name)
	res.addDetail("Token", who.Auth.AccessToken.DisplayName)
	var orgs []string
	for _, o := range who.Orgs {
		orgs = append(orgs, o.Name)
	}
	res.addDetail("Orgs", strings.Join(orgs, ", "))

	switch role := who.Auth.AccessToken.Role; role {
	case "read", "write":
		res.addDetail("Role", role)
		res.Capabilities = []Capability{
			{"Read", true, "Download models and datasets, call inference"},
			{"Write", role == "write", "Push to repos, create Spaces"},
		}
	case "fineGrained":
		res.addDetail("Role", "fine-grained (permissions set per resource)")
	default:
		res.addDetail("Role", role)
	}
	return res
}

// ─── Replicate ────────────────────────────────────────────────────────────────

func validateReplicate(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderReplicate}
	resp, err := getJSON(replicateBase+"/v1/account", bearer(key))
	if !res.accept(resp, err) {
		return res
	}
	var acct struct {
		Type     string `json:"type"`
		Username string `json:"username"`
	}
	decode(resp, &acct)
	res.addDetail("Account", acct.Username)
	res.addDetail("Type", acct.Type)
	return res
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
