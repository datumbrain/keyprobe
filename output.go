package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// ─── Colors ───────────────────────────────────────────────────────────────────

const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorCyan   = "\033[36m"
	colorBold   = "\033[1m"
	colorDim    = "\033[2m"
)

// useColor is set at startup: off when stdout is not a terminal, when
// NO_COLOR is set, or with --no-color.
var useColor = true

func paint(code, s string) string {
	if !useColor {
		return s
	}
	return code + s + colorReset
}

func green(s string) string  { return paint(colorGreen, s) }
func red(s string) string    { return paint(colorRed, s) }
func yellow(s string) string { return paint(colorYellow, s) }
func cyan(s string) string   { return paint(colorCyan, s) }
func bold(s string) string   { return paint(colorBold, s) }
func dim(s string) string    { return paint(colorDim, s) }

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// ─── Single result ────────────────────────────────────────────────────────────

func statusLabel(s Status) string {
	switch s {
	case StatusValid:
		return green("✓ VALID")
	case StatusRateLimited:
		return yellow("✓ VALID, RATE LIMITED (results may be incomplete)")
	case StatusNoQuota:
		return yellow("! VALID, BUT NO CREDIT OR QUOTA")
	case StatusInvalid:
		return red("✗ INVALID")
	default:
		return red("? ERROR (could not verify the key)")
	}
}

func printResult(w io.Writer, r ValidationResult) {
	line := func(label, value string) {
		fmt.Fprintf(w, "%s %s\n", bold(padRight(label+":", 13)), value)
	}
	line("Provider", cyan(providerLabel(r.Provider)))
	if r.Key != "" {
		line("Key", dim(r.Key))
	}
	if r.Source != "" {
		line("Source", dim(r.Source))
	}
	if r.KeyType != "" {
		line("Key type", r.KeyType)
	}
	line("Status", statusLabel(r.Status))
	if r.Error != "" {
		line("Reason", dim(r.Error))
	}
	if len(r.Tried) > 0 {
		names := make([]string, len(r.Tried))
		for i, p := range r.Tried {
			names[i] = providerLabel(p)
		}
		line("Rejected by", dim(strings.Join(names, ", ")))
	}
	if !r.Valid() {
		return
	}
	if r.Tested != "" {
		line("Tested", dim(r.Tested))
	}
	for _, d := range r.Details {
		line(d.Key, dim(d.Value))
	}
	if len(r.Capabilities) > 0 {
		fmt.Fprintf(w, "\n%s\n", bold("Capabilities:"))
		for _, c := range r.Capabilities {
			icon := green("✓")
			if !c.Available {
				icon = red("✗")
			}
			fmt.Fprintf(w, "  %s  %-30s %s\n", icon, c.Name, dim(c.Description))
		}
	}
}

func padRight(s string, n int) string {
	if l := len([]rune(s)); l < n {
		return s + strings.Repeat(" ", n-l)
	}
	return s
}

// ─── Batch table ──────────────────────────────────────────────────────────────

func statusShort(s Status) string {
	switch s {
	case StatusValid:
		return green(padRight("valid", 12))
	case StatusRateLimited:
		return yellow(padRight("rate limited", 12))
	case StatusNoQuota:
		return yellow(padRight("no credit", 12))
	case StatusInvalid:
		return red(padRight("invalid", 12))
	default:
		return red(padRight("error", 12))
	}
}

func printBatch(w io.Writer, results []ValidationResult) {
	srcW := len("SOURCE")
	for _, r := range results {
		if l := len([]rune(displayPath(r.Source))); l > srcW {
			srcW = l
		}
	}
	if srcW > 40 {
		srcW = 40
	}
	fmt.Fprintf(w, "%s  %s  %s  %s  %s\n",
		bold(padRight("SOURCE", srcW)), bold(padRight("KEY", 16)), bold(padRight("PROVIDER", 14)),
		bold(padRight("STATUS", 12)), bold("NOTE"))
	counts := map[Status]int{}
	for _, r := range results {
		counts[r.Status]++
		note := r.Error
		if note == "" && len(r.Details) > 0 {
			note = r.Details[0].Key + ": " + r.Details[0].Value
		}
		fmt.Fprintf(w, "%s  %s  %s  %s  %s\n",
			padRight(truncateLeft(displayPath(r.Source), srcW), srcW),
			dim(padRight(r.Key, 16)),
			cyan(padRight(providerLabel(r.Provider), 14)),
			statusShort(r.Status),
			dim(truncateRunes(note, 70)))
	}
	var parts []string
	for _, s := range []struct {
		st   Status
		name string
	}{
		{StatusValid, "valid"}, {StatusRateLimited, "rate limited"}, {StatusNoQuota, "no credit"},
		{StatusInvalid, "invalid"}, {StatusError, "error"},
	} {
		if counts[s.st] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[s.st], s.name))
		}
	}
	noun := "keys"
	if len(results) == 1 {
		noun = "key"
	}
	fmt.Fprintf(w, "\n%d %s: %s\n", len(results), noun, strings.Join(parts, ", "))
}

// displayPath shortens a source for the table: the home directory becomes ~.
func displayPath(src string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(src, home+string(os.PathSeparator)) {
		return "~" + src[len(home):]
	}
	return src
}

// truncateLeft keeps the end of s, where a path's file name and line are.
func truncateLeft(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return "…" + string(r[len(r)-n+1:])
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// ─── JSON ─────────────────────────────────────────────────────────────────────

type jsonCapability struct {
	Name        string `json:"name"`
	Available   bool   `json:"available"`
	Description string `json:"description"`
}

type jsonResult struct {
	Provider     string            `json:"provider"`
	ProviderID   string            `json:"provider_id"`
	Status       Status            `json:"status"`
	Valid        bool              `json:"valid"`
	Key          string            `json:"key,omitempty"`
	Source       string            `json:"source,omitempty"`
	KeyType      string            `json:"key_type,omitempty"`
	Error        string            `json:"error,omitempty"`
	Model        string            `json:"model,omitempty"`
	Details      map[string]string `json:"details,omitempty"`
	Capabilities []jsonCapability  `json:"capabilities,omitempty"`
	Models       []string          `json:"models,omitempty"`
	Tried        []string          `json:"tried,omitempty"`
}

func toJSON(r ValidationResult) jsonResult {
	out := jsonResult{
		Provider:   providerLabel(r.Provider),
		ProviderID: string(r.Provider),
		Status:     r.Status,
		Valid:      r.Valid(),
		Key:        r.Key,
		Source:     r.Source,
		KeyType:    r.KeyType,
		Error:      r.Error,
		Model:      r.Tested,
		Models:     r.Models,
	}
	if len(r.Details) > 0 {
		out.Details = map[string]string{}
		for _, d := range r.Details {
			out.Details[strings.ReplaceAll(strings.ToLower(d.Key), " ", "_")] = d.Value
		}
	}
	for _, c := range r.Capabilities {
		out.Capabilities = append(out.Capabilities, jsonCapability(c))
	}
	for _, p := range r.Tried {
		out.Tried = append(out.Tried, string(p))
	}
	return out
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func printResultJSON(w io.Writer, r ValidationResult) {
	writeJSON(w, toJSON(r))
}

func printBatchJSON(w io.Writer, results []ValidationResult) {
	out := make([]jsonResult, len(results))
	for i, r := range results {
		out[i] = toJSON(r)
	}
	writeJSON(w, out)
}
