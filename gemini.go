package main

import (
	"net/url"
	"strings"
)

var geminiBase = "https://generativelanguage.googleapis.com"

var geminiGroups = []modelGroup{
	{"Gemini (text + multimodal)", all(
		idPrefix("gemini-"),
		not(idHas("embedding", "image", "tts", "live", "native-audio")),
	)},
	{"Image generation", anyOf(idPrefix("imagen-"), idHas("image"))},
	{"Video generation (Veo)", idPrefix("veo-")},
	{"Speech / live audio", idHas("tts", "live", "native-audio")},
	{"Embeddings", idHas("embedding")},
	{"Gemma (open models)", idPrefix("gemma-")},
}

func validateGemini(key string) ValidationResult {
	res := ValidationResult{Provider: ProviderGemini, KeyType: "Google API key"}
	// The key goes in a header, never the URL, so it cannot leak into errors.
	headers := map[string]string{"x-goog-api-key": key}

	var models []modelInfo
	token := ""
	for page := 0; page < 20; page++ {
		endpoint := geminiBase + "/v1beta/models?pageSize=1000"
		if token != "" {
			endpoint += "&pageToken=" + url.QueryEscape(token)
		}
		resp, err := getJSON(endpoint, headers)
		if !res.accept(resp, err) {
			return res
		}
		var list struct {
			Models []struct {
				Name string `json:"name"`
			} `json:"models"`
			NextPageToken string `json:"nextPageToken"`
		}
		decode(resp, &list)
		for _, m := range list.Models {
			models = append(models, modelInfo{ID: strings.TrimPrefix(m.Name, "models/")})
		}
		if list.NextPageToken == "" {
			break
		}
		token = list.NextPageToken
	}
	models = sortedDesc(models)
	res.Models = modelIDs(models)
	res.Capabilities = groupModels(models, geminiGroups)
	return res
}
