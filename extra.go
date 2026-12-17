package main

import (
	"fmt"
	"strings"
)

var (
	fireworksBase  = "https://api.fireworks.ai"
	cerebrasBase   = "https://api.cerebras.ai"
	elevenlabsBase = "https://api.elevenlabs.io"
	voyageBase     = "https://api.voyageai.com"
	pineconeBase   = "https://api.pinecone.io"
	langsmithBase  = "https://api.smith.langchain.com"
	tavilyBase     = "https://api.tavily.com"
	firecrawlBase  = "https://api.firecrawl.dev"
)

// ─── Fireworks ────────────────────────────────────────────────────────────────

var fireworksGroups = []modelGroup{
	{"Chat / language", not(idHas("embed", "flux", "stable-diffusion", "sdxl", "whisper", "rerank"))},
	{"Image generation", idHas("flux", "stable-diffusion", "sdxl")},
	{"Embeddings", idHas("embed")},
	{"Speech-to-text", idHas("whisper")},
}

func validateFireworks(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderFireworks}
	resp, err := getJSON(fireworksBase+"/inference/v1/models", bearer(key))
	if !res.accept(resp, err) {
		return res
	}
	models := listModels(resp)
	for i := range models {
		// "accounts/fireworks/models/llama-v3p1-8b-instruct" → the last part
		models[i].ID = models[i].ID[strings.LastIndex(models[i].ID, "/")+1:]
	}
	res.Models = modelIDs(models)
	res.Capabilities = groupModels(models, fireworksGroups)
	return res
}

// ─── Cerebras ─────────────────────────────────────────────────────────────────

func validateCerebras(key string) ValidationResult {
	return validateModelList(ProviderCerebras, cerebrasBase+"/v1/models", bearer(key),
		[]modelGroup{{"Chat", idHas("")}})
}

// ─── ElevenLabs ───────────────────────────────────────────────────────────────

func validateElevenLabs(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderElevenLabs}
	resp, err := getJSON(elevenlabsBase+"/v1/user/subscription", map[string]string{"xi-api-key": key})
	if !res.accept(resp, err) {
		// Keys can be scoped; one without user_read is still a real key.
		if res.Status == StatusInvalid && isPermissionMessage(res.Error) {
			res.Status, res.Error = StatusValid, ""
			res.addDetail("Scope", "restricted key (cannot read the subscription)")
		}
		return res
	}
	var sub struct {
		Tier           string  `json:"tier"`
		Status         string  `json:"status"`
		CharacterCount float64 `json:"character_count"`
		CharacterLimit float64 `json:"character_limit"`
	}
	decode(resp, &sub)
	res.addDetail("Tier", sub.Tier)
	res.addDetail("Billing", sub.Status)
	if sub.CharacterLimit > 0 {
		res.addDetail("Characters", fmt.Sprintf("%.0f of %.0f used", sub.CharacterCount, sub.CharacterLimit))
		if sub.CharacterCount >= sub.CharacterLimit {
			res.Status, res.Error = StatusNoQuota, "character quota for this billing period is used up"
		}
	}
	return res
}

// ─── Voyage ───────────────────────────────────────────────────────────────────

func validateVoyage(key string) ValidationResult {
	const model = "voyage-4-lite"
	res := ValidationResult{Provider: ProviderVoyage, Tested: model + " (1-token embedding)"}
	// Voyage has no free key-specific endpoint, so this embeds one word.
	resp, err := postJSON(voyageBase+"/v1/embeddings", bearer(key), map[string]any{
		"input": []string{"hi"},
		"model": model,
	})
	if !res.accept(resp, err) {
		// Authentication runs before request validation, so a 400 about the
		// request itself still means the key was accepted.
		if res.Status == StatusError && resp != nil && resp.Status == 400 {
			res.addDetail("Credit check", "inconclusive: "+res.Error)
			res.Status, res.Error = StatusValid, ""
		}
		if res.Status != StatusValid {
			return res
		}
	}
	res.Capabilities = []Capability{{"Embeddings", true, "Text embeddings (voyage-4 family)"}}
	return res
}

// ─── Pinecone ─────────────────────────────────────────────────────────────────

func validatePinecone(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderPinecone}
	resp, err := getJSON(pineconeBase+"/indexes", map[string]string{
		"Api-Key":                key,
		"X-Pinecone-API-Version": "2025-04",
	})
	if !res.accept(resp, err) {
		return res
	}
	var list struct {
		Indexes []struct {
			Name string `json:"name"`
		} `json:"indexes"`
	}
	decode(resp, &list)
	names := make([]string, len(list.Indexes))
	for i, ix := range list.Indexes {
		names[i] = ix.Name
	}
	res.addDetail("Indexes", countList(names))
	return res
}

// ─── LangSmith ────────────────────────────────────────────────────────────────

func validateLangSmith(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderLangSmith}
	switch {
	case strings.HasPrefix(key, "lsv2_pt_"):
		res.KeyType = "Personal access token"
	case strings.HasPrefix(key, "lsv2_sk_"):
		res.KeyType = "Service key"
	}
	resp, err := getJSON(langsmithBase+"/api/v1/workspaces", map[string]string{"X-Api-Key": key})
	if !res.accept(resp, err) {
		return res
	}
	var ws []struct {
		DisplayName string `json:"display_name"`
	}
	decode(resp, &ws)
	names := make([]string, len(ws))
	for i, w := range ws {
		names[i] = w.DisplayName
	}
	res.addDetail("Workspaces", countList(names))
	return res
}

// ─── Tavily ───────────────────────────────────────────────────────────────────

func validateTavily(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderTavily}
	resp, err := getJSON(tavilyBase+"/usage", bearer(key))
	if !res.accept(resp, err) {
		return res
	}
	var u struct {
		Key struct {
			Usage float64  `json:"usage"`
			Limit *float64 `json:"limit"`
		} `json:"key"`
		Account struct {
			CurrentPlan string   `json:"current_plan"`
			PlanUsage   float64  `json:"plan_usage"`
			PlanLimit   *float64 `json:"plan_limit"`
			PaygoLimit  *float64 `json:"paygo_limit"`
		} `json:"account"`
	}
	decode(resp, &u)
	res.addDetail("Plan", u.Account.CurrentPlan)
	res.addDetail("Key usage", usageOf(u.Key.Usage, u.Key.Limit))
	res.addDetail("Plan usage", usageOf(u.Account.PlanUsage, u.Account.PlanLimit))
	switch {
	case u.Key.Limit != nil && u.Key.Usage >= *u.Key.Limit:
		res.Status, res.Error = StatusNoQuota, "key has reached its credit limit"
	case u.Account.PlanLimit != nil && u.Account.PlanUsage >= *u.Account.PlanLimit &&
		(u.Account.PaygoLimit == nil || *u.Account.PaygoLimit == 0):
		res.Status, res.Error = StatusNoQuota, "plan credits are used up"
	}
	return res
}

// ─── Firecrawl ────────────────────────────────────────────────────────────────

func validateFirecrawl(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderFirecrawl}
	resp, err := getJSON(firecrawlBase+"/v2/team/credit-usage", bearer(key))
	if !res.accept(resp, err) {
		return res
	}
	var cu struct {
		Data struct {
			RemainingCredits *float64 `json:"remainingCredits"`
			PlanCredits      *float64 `json:"planCredits"`
		} `json:"data"`
	}
	decode(resp, &cu)
	if r := cu.Data.RemainingCredits; r != nil {
		res.addDetail("Credits", fmt.Sprintf("%.0f remaining", *r))
		if *r <= 0 {
			res.Status, res.Error = StatusNoQuota, "no credits remaining"
		}
	}
	if p := cu.Data.PlanCredits; p != nil {
		res.addDetail("Plan", fmt.Sprintf("%.0f credits per period", *p))
	}
	return res
}

// ─── Helpers ──────────────────────────────────────────────────────────────────

func usageOf(used float64, limit *float64) string {
	if limit == nil {
		return fmt.Sprintf("%.0f (no limit)", used)
	}
	return fmt.Sprintf("%.0f of %.0f", used, *limit)
}

// countList renders "3: a, b, c" with at most 5 names.
func countList(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	shown := names
	if len(shown) > 5 {
		shown = shown[:5]
	}
	s := fmt.Sprintf("%d: %s", len(names), strings.Join(shown, ", "))
	if len(names) > 5 {
		s += fmt.Sprintf(", +%d more", len(names)-5)
	}
	return s
}
