package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
)

type Capability struct {
	Name        string
	Available   bool
	Description string
}

type Detail struct {
	Key   string
	Value string
}

type ValidationResult struct {
	Provider     Provider
	Status       Status
	Error        string
	KeyType      string
	Tested       string
	Details      []Detail
	Capabilities []Capability
	Models       []string
	Tried        []Provider // other providers tried for an ambiguous key
	Key          string     // masked key, for display
	Source       string     // where the key came from, in batch mode
}

// Valid reports whether the provider accepted the key as genuine, even if it
// cannot be used right now (no credit, rate limited).
func (r ValidationResult) Valid() bool {
	return r.Status == StatusValid || r.Status == StatusNoQuota || r.Status == StatusRateLimited
}

func (r *ValidationResult) addDetail(k, v string) {
	if v != "" {
		r.Details = append(r.Details, Detail{k, v})
	}
}

func (r *ValidationResult) addHeaderDetail(resp *response, header, label string) {
	if resp != nil {
		r.addDetail(label, resp.Header.Get(header))
	}
}

// accept records the outcome of a provider's authentication check and reports
// whether probing should continue.
func (r *ValidationResult) accept(resp *response, err error) bool {
	if err != nil {
		r.Status, r.Error = StatusError, err.Error()
		return false
	}
	r.Status, r.Error = classify(resp)
	return r.Status == StatusValid
}

// applyUsageCheck folds a cheap real request (one that spends credit) into the
// result, so keys with no credit or quota are reported as such.
func (r *ValidationResult) applyUsageCheck(resp *response, err error) {
	if err != nil {
		r.addDetail("Credit check", "skipped: "+err.Error())
		return
	}
	st, msg := classify(resp)
	switch {
	case st == StatusValid:
	case st == StatusInvalid && isPermissionMessage(msg):
		r.addDetail("Credit check", "inconclusive: key lacks permission to call models")
	case st == StatusNoQuota || st == StatusRateLimited || st == StatusInvalid:
		r.Status, r.Error = st, msg
	default:
		r.addDetail("Credit check", "inconclusive: "+msg)
	}
}

// parallel runs fns concurrently and waits for all of them.
func parallel(fns ...func()) {
	var wg sync.WaitGroup
	for _, f := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f()
		}()
	}
	wg.Wait()
}

func probeCapability(name, desc, endpoint string, headers map[string]string) Capability {
	resp, err := getJSON(endpoint, headers)
	return Capability{Name: name, Available: err == nil && resp.Status >= 200 && resp.Status < 300, Description: desc}
}

// ─── Model grouping ───────────────────────────────────────────────────────────

type modelInfo struct {
	ID   string
	Tags []string
}

type modelGroup struct {
	Name  string
	Match func(modelInfo) bool
}

func idHas(subs ...string) func(modelInfo) bool {
	return func(m modelInfo) bool { return containsAny(strings.ToLower(m.ID), subs...) }
}

func idPrefix(prefixes ...string) func(modelInfo) bool {
	return func(m modelInfo) bool {
		for _, p := range prefixes {
			if strings.HasPrefix(m.ID, p) {
				return true
			}
		}
		return false
	}
}

func idMatches(pattern string) func(modelInfo) bool {
	re := regexp.MustCompile(pattern)
	return func(m modelInfo) bool { return re.MatchString(m.ID) }
}

func tagIs(tags ...string) func(modelInfo) bool {
	return func(m modelInfo) bool {
		for _, t := range m.Tags {
			for _, want := range tags {
				if t == want {
					return true
				}
			}
		}
		return false
	}
}

func not(f func(modelInfo) bool) func(modelInfo) bool {
	return func(m modelInfo) bool { return !f(m) }
}

func all(fs ...func(modelInfo) bool) func(modelInfo) bool {
	return func(m modelInfo) bool {
		for _, f := range fs {
			if !f(m) {
				return false
			}
		}
		return true
	}
}

func anyOf(fs ...func(modelInfo) bool) func(modelInfo) bool {
	return func(m modelInfo) bool {
		for _, f := range fs {
			if f(m) {
				return true
			}
		}
		return false
	}
}

// groupModels turns a model list into one capability per group. A model may
// fall in several groups; models in none are listed under "Other models".
func groupModels(models []modelInfo, groups []modelGroup) []Capability {
	matched := make([]bool, len(models))
	var caps []Capability
	for _, g := range groups {
		var ids []string
		for i, m := range models {
			if g.Match(m) {
				ids = append(ids, m.ID)
				matched[i] = true
			}
		}
		caps = append(caps, Capability{Name: g.Name, Available: len(ids) > 0, Description: summarize(ids)})
	}
	var other []string
	for i, m := range models {
		if !matched[i] {
			other = append(other, m.ID)
		}
	}
	if len(other) > 0 {
		caps = append(caps, Capability{Name: "Other models", Available: true, Description: summarize(other)})
	}
	return caps
}

func summarize(ids []string) string {
	if len(ids) == 0 {
		return "none available to this key"
	}
	const show = 3
	noun := "models"
	if len(ids) == 1 {
		noun = "model"
	}
	sample := ids
	if len(sample) > show {
		sample = sample[:show]
	}
	s := fmt.Sprintf("%d %s: %s", len(ids), noun, strings.Join(sample, ", "))
	if len(ids) > show {
		s += fmt.Sprintf(", +%d more", len(ids)-show)
	}
	return s
}

// sortedDesc sorts model infos by ID, newest-looking names first.
func sortedDesc(models []modelInfo) []modelInfo {
	sort.Slice(models, func(i, j int) bool { return models[i].ID > models[j].ID })
	return models
}

func modelIDs(models []modelInfo) []string {
	ids := make([]string, len(models))
	for i, m := range models {
		ids[i] = m.ID
	}
	return ids
}

func firstPresent(ids []string, prefer ...string) string {
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	for _, p := range prefer {
		if set[p] {
			return p
		}
	}
	return ""
}
