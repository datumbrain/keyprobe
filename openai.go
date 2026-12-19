package main

import "strings"

const defaultOpenAIBase = "https://api.openai.com"

// openaiBase is overridden by --base-url to check keys for OpenAI-compatible
// servers (vLLM, LiteLLM, Ollama and the like).
var openaiBase = defaultOpenAIBase

var openaiGroups = []modelGroup{
	{"Chat / reasoning", all(
		anyOf(idPrefix("gpt-", "chatgpt-"), idMatches(`^o\d`)),
		not(idHas("image", "audio", "realtime", "tts", "transcribe", "search", "embedding")),
	)},
	{"Realtime / audio", idHas("realtime", "audio", "tts", "transcribe", "whisper")},
	{"Image generation", idHas("dall-e", "gpt-image")},
	{"Video generation", idHas("sora")},
	{"Embeddings", idHas("embedding")},
	{"Moderation", idHas("moderation")},
}

func openaiKeyType(key string) string {
	switch {
	case strings.HasPrefix(key, "sk-proj-"):
		return "Project key"
	case strings.HasPrefix(key, "sk-svcacct-"):
		return "Service account key"
	case strings.HasPrefix(key, "sk-admin-"):
		return "Admin key"
	default:
		return "User key (legacy)"
	}
}

func validateOpenAI(key string) ValidationResult {
	if strings.HasPrefix(key, "sk-admin-") {
		return validateOpenAIAdmin(key)
	}
	res := ValidationResult{Provider: ProviderOpenAI, KeyType: openaiKeyType(key)}
	custom := openaiBase != defaultOpenAIBase
	if custom {
		res.KeyType = "OpenAI-compatible endpoint"
		res.addDetail("Endpoint", openaiBase)
	}

	resp, err := getJSON(openaiBase+"/v1/models", bearer(key))
	restricted := false
	if !res.accept(resp, err) {
		// A restricted key without the models read scope is still a real key.
		if res.Status != StatusInvalid || !isPermissionMessage(res.Error) {
			return res
		}
		restricted = true
		res.Status, res.Error = StatusValid, ""
		res.addDetail("Scope", "restricted key (cannot list models)")
	}
	res.addHeaderDetail(resp, "openai-organization", "Org")
	res.addHeaderDetail(resp, "openai-project", "Project")

	var ids []string
	if !restricted {
		var list struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		decode(resp, &list)
		var models []modelInfo
		for _, m := range list.Data {
			models = append(models, modelInfo{ID: m.ID})
		}
		models = sortedDesc(models)
		ids = modelIDs(models)
		res.Models = ids
		res.Capabilities = groupModels(models, openaiGroups)
	}

	// A 1-token completion is the only way to see whether the account has quota.
	// gpt-4o, gpt-4o-mini, gpt-4.1 and gpt-4.1-mini retire on 2027-01-14, so
	// they are not used here: once gone, the check would fail with
	// model_not_found instead of reporting quota.
	model := firstPresent(ids, "gpt-4.1-nano", "gpt-5-nano", "gpt-3.5-turbo")
	if model == "" && custom && len(ids) > 0 {
		model = ids[len(ids)-1]
	}
	if model == "" {
		// Restricted keys cannot list models, so fall back to one that stays.
		model = "gpt-4.1-nano"
	}
	res.Tested = model + " (1-token completion to check quota)"

	assistantsHeaders := bearer(key)
	assistantsHeaders["OpenAI-Beta"] = "assistants=v2"
	var cresp *response
	var cerr error
	var assistants, fineTuning Capability
	parallel(
		func() {
			cresp, cerr = postJSON(openaiBase+"/v1/chat/completions", bearer(key), map[string]any{
				"model":                 model,
				"max_completion_tokens": 1,
				"messages":              []map[string]string{{"role": "user", "content": "hi"}},
			})
		},
		func() {
			assistants = probeCapability("Assistants API", "Stateful assistant threads with tools",
				openaiBase+"/v1/assistants?limit=1", assistantsHeaders)
		},
		func() {
			fineTuning = probeCapability("Fine-tuning", "Custom model training jobs",
				openaiBase+"/v1/fine_tuning/jobs?limit=1", bearer(key))
		},
	)
	res.applyUsageCheck(cresp, cerr)
	res.Capabilities = append(res.Capabilities, assistants, fineTuning)
	return res
}

func validateOpenAIAdmin(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderOpenAI, KeyType: "Admin key"}
	resp, err := getJSON(openaiBase+"/v1/organization/projects?limit=1", bearer(key))
	if !res.accept(resp, err) {
		return res
	}
	res.addHeaderDetail(resp, "openai-organization", "Org")
	res.Capabilities = []Capability{
		{"Administration API", true, "Manage projects, users, invites and keys"},
		{"Model API", false, "Admin keys cannot call models"},
	}
	return res
}
