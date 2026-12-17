package main

import "strings"

var anthropicBase = "https://api.anthropic.com"

const anthropicVersion = "2023-06-01"

func anthropicHeaders(key string, extra ...string) map[string]string {
	h := map[string]string{"x-api-key": key, "anthropic-version": anthropicVersion}
	for i := 0; i+1 < len(extra); i += 2 {
		h[extra[i]] = extra[i+1]
	}
	return h
}

var anthropicGroups = []modelGroup{
	{"Claude Opus", idHas("opus")},
	{"Claude Sonnet", idHas("sonnet")},
	{"Claude Haiku", idHas("haiku")},
}

func validateAnthropic(key string) ValidationResult {
	switch {
	case strings.HasPrefix(key, "sk-ant-admin"):
		return validateAnthropicAdmin(key, "Admin API key")
	case strings.HasPrefix(key, "sk-ant-oat"):
		return validateAnthropicOAuth(key)
	}

	res := ValidationResult{Provider: ProviderAnthropic, KeyType: "API key"}

	// The models list is free and returns only the models this key can use.
	resp, err := getJSON(anthropicBase+"/v1/models?limit=1000", anthropicHeaders(key))
	if !res.accept(resp, err) {
		// Claude Enterprise admin keys share the sk-ant-api01- prefix with
		// older developer keys, and cannot list models.
		if strings.HasPrefix(key, "sk-ant-api01-") && res.Status == StatusInvalid {
			if admin := validateAnthropicAdmin(key, "Enterprise Admin API key"); admin.Status == StatusValid {
				return admin
			}
		}
		return res
	}
	res.addHeaderDetail(resp, "anthropic-organization-id", "Org ID")
	models := anthropicModels(resp)
	res.Models = modelIDs(models)
	res.Capabilities = groupModels(models, anthropicGroups)

	// One 1-token message on the cheapest model: the only reliable way to see
	// whether the organization has credit left.
	model := "claude-haiku-4-5"
	for _, id := range res.Models { // newest first
		if strings.Contains(id, "haiku") {
			model = id
			break
		}
	}
	res.Tested = model + " (1-token message to check credit)"

	var mresp *response
	var merr error
	var batches, files Capability
	parallel(
		func() {
			mresp, merr = postJSON(anthropicBase+"/v1/messages", anthropicHeaders(key), map[string]any{
				"model":      model,
				"max_tokens": 1,
				"messages":   []map[string]string{{"role": "user", "content": "hi"}},
			})
		},
		func() {
			batches = probeCapability("Batch API", "Asynchronous bulk message processing",
				anthropicBase+"/v1/messages/batches?limit=1", anthropicHeaders(key))
		},
		func() {
			files = probeCapability("Files API", "Upload files to use in messages",
				anthropicBase+"/v1/files?limit=1", anthropicHeaders(key, "anthropic-beta", "files-api-2025-04-14"))
		},
	)
	res.applyUsageCheck(mresp, merr)
	res.Capabilities = append(res.Capabilities, batches, files)
	return res
}

func anthropicModels(resp *response) []modelInfo {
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
	return models
}

func validateAnthropicAdmin(key, keyType string) ValidationResult {
	res := ValidationResult{Provider: ProviderAnthropic, KeyType: keyType}
	resp, err := getJSON(anthropicBase+"/v1/organizations/me", anthropicHeaders(key))
	if !res.accept(resp, err) {
		return res
	}
	var org struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	decode(resp, &org)
	res.addDetail("Org", org.Name)
	res.addDetail("Org ID", org.ID)
	res.Capabilities = []Capability{
		{"Admin API", true, "Manage members, workspaces, invites and API keys"},
		{"Messages API", false, "Admin keys cannot call Claude"},
	}
	return res
}

func validateAnthropicOAuth(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderAnthropic, KeyType: "OAuth access token (Claude subscription)"}
	resp, err := getJSON(anthropicBase+"/v1/models?limit=1000", map[string]string{
		"Authorization":     "Bearer " + key,
		"anthropic-version": anthropicVersion,
		"anthropic-beta":    "oauth-2025-04-20",
	})
	if !res.accept(resp, err) {
		return res
	}
	models := anthropicModels(resp)
	res.Models = modelIDs(models)
	res.Capabilities = groupModels(models, anthropicGroups)
	res.addDetail("Note", "OAuth tokens are short-lived; usage limits come from the subscription")
	return res
}
