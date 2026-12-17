package main

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// keyInput is one key to check and where it came from.
type keyInput struct {
	Key        string
	Source     string
	Candidates []Provider
	Err        string // set when no provider could be matched
}

// nameHints map words in a variable name to a provider, so that keys with no
// distinctive prefix (Mistral, Cohere, ...) are still found in .env files.
var nameHints = []struct {
	words []string
	p     Provider
}{
	{[]string{"OPENROUTER"}, ProviderOpenRouter},
	{[]string{"ANTHROPIC", "CLAUDE"}, ProviderAnthropic},
	{[]string{"OPENAI"}, ProviderOpenAI},
	{[]string{"GEMINI", "GOOGLE_AI", "GOOGLE_GENERATIVE"}, ProviderGemini},
	{[]string{"MISTRAL"}, ProviderMistral},
	{[]string{"GROQ"}, ProviderGroq},
	{[]string{"COHERE", "CO_API_KEY"}, ProviderCohere},
	{[]string{"TOGETHER"}, ProviderTogether},
	{[]string{"PERPLEXITY", "PPLX"}, ProviderPerplexity},
	{[]string{"DEEPSEEK"}, ProviderDeepSeek},
	{[]string{"XAI", "GROK"}, ProviderXAI},
	{[]string{"FIREWORKS"}, ProviderFireworks},
	{[]string{"CEREBRAS"}, ProviderCerebras},
	{[]string{"HUGGINGFACE", "HUGGING_FACE", "HF_TOKEN", "HF_API"}, ProviderHuggingFace},
	{[]string{"REPLICATE"}, ProviderReplicate},
	{[]string{"ELEVENLABS", "ELEVEN_API", "XI_API"}, ProviderElevenLabs},
	{[]string{"VOYAGE"}, ProviderVoyage},
	{[]string{"PINECONE"}, ProviderPinecone},
	{[]string{"LANGSMITH", "LANGCHAIN"}, ProviderLangSmith},
	{[]string{"TAVILY"}, ProviderTavily},
	{[]string{"FIRECRAWL"}, ProviderFirecrawl},
}

// hintFromName returns the provider a variable name points to. Only names
// that look like they hold a credential count, and Azure names are skipped
// because Azure OpenAI keys do not work against api.openai.com.
func hintFromName(name string) (Provider, bool) {
	n := strings.ToUpper(name)
	if strings.Contains(n, "AZURE") || !containsAny(n, "KEY", "TOKEN", "SECRET") {
		return "", false
	}
	for _, h := range nameHints {
		if containsAny(n, h.words...) {
			return h.p, true
		}
	}
	return "", false
}

func looksLikeSecret(v string) bool {
	return len(v) >= 16 && !strings.ContainsAny(v, " \t") && !strings.Contains(v, "://")
}

// resolveInput decides which providers to try for a value, or reports that
// the value should be skipped. Values are only ever sent to a provider when
// their format is distinctive, their variable name names the provider, or the
// user passed them as a bare key (trusted).
func resolveInput(name, value, source string, trusted bool) (keyInput, bool) {
	in := keyInput{Key: value, Source: source}
	candidates, strong := detect(value)
	if strong {
		in.Candidates = candidates
		return in, true
	}
	if name != "" {
		if p, ok := hintFromName(name); ok && looksLikeSecret(value) {
			in.Candidates = []Provider{p}
			return in, true
		}
		return in, false // some other variable: never send it anywhere
	}
	if !trusted {
		return in, false
	}
	in.Candidates = candidates
	if len(candidates) == 0 {
		in.Err = "could not detect the provider from the key format; pass one with --provider <name>"
	}
	return in, true
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

// splitAssignment parses "NAME=value" (with optional export, quotes and
// trailing comment). A line that is not an assignment is returned as a value.
func splitAssignment(line string) (name, value string) {
	line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
	i := strings.IndexByte(line, '=')
	// "abc==" is base64 padding on a bare key, not an assignment.
	if i <= 0 || !envName.MatchString(strings.TrimSpace(line[:i])) || strings.HasPrefix(line[i+1:], "=") {
		return "", line
	}
	name = strings.TrimSpace(line[:i])
	value = strings.TrimSpace(line[i+1:])
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') {
		if j := strings.IndexByte(value[1:], value[0]); j >= 0 {
			return name, value[1 : j+1]
		}
	}
	if j := strings.Index(value, " #"); j >= 0 {
		value = strings.TrimSpace(value[:j])
	}
	return name, value
}

// parseKeyLines reads one key or NAME=value per line. It returns the keys to
// check and how many values were skipped as not looking like AI keys.
func parseKeyLines(r io.Reader, sourceName string, trusted bool) ([]keyInput, int, error) {
	var inputs []keyInput
	skipped := 0
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for n := 1; sc.Scan(); n++ {
		raw := strings.TrimSpace(sc.Text())
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}
		name, value := splitAssignment(raw)
		if value == "" {
			continue
		}
		if isPlaceholder(value) {
			skipped++
			continue
		}
		in, ok := resolveInput(name, value, fmt.Sprintf("%s:%d", sourceName, n), trusted)
		if !ok {
			skipped++
			continue
		}
		inputs = append(inputs, in)
	}
	return inputs, skipped, sc.Err()
}

// placeholderMarks appear in template values such as "your-api-key-here",
// "sk-...." or "${OPENAI_API_KEY}", never in real keys. Each is long or
// unusual enough not to turn up by chance in a random key.
var placeholderMarks = []string{
	"your", "here", "xxxx", "change", "placeholder", "example", "sample",
	"replace", "dummy", "insert", "redacted", "fake", "todo",
	"...", "<", ">", "${", "{{",
}

// isPlaceholder reports whether a value found in a file is a stand-in for a
// key rather than a key, so it is never sent to a provider.
func isPlaceholder(v string) bool {
	return containsAny(strings.ToLower(v), placeholderMarks...)
}

var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, ".venv": true, "venv": true,
	"dist": true, "build": true, "target": true, ".next": true, "__pycache__": true,
}

// isEnvFile matches .env, .env.local, prod.env and the like, but not
// templates, whose placeholder values are not real keys.
func isEnvFile(name string) bool {
	if !strings.HasPrefix(name, ".env") && !strings.HasSuffix(name, ".env") {
		return false
	}
	return !containsAny(strings.ToLower(name), "example", "sample", "template", ".dist")
}

// scanPath finds keys in a file, or in every env file under a directory.
func scanPath(root string) ([]keyInput, int, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, 0, err
	}
	if !info.IsDir() {
		return scanFile(root)
	}
	var inputs []keyInput
	skipped := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entry: skip it
		}
		if d.IsDir() {
			if path != root && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !isEnvFile(d.Name()) {
			return nil
		}
		in, sk, err := scanFile(path)
		if err != nil {
			return nil
		}
		inputs = append(inputs, in...)
		skipped += sk
		return nil
	})
	return inputs, skipped, err
}

func scanFile(path string) ([]keyInput, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	return parseKeyLines(f, path, false)
}

// dedupe drops repeated keys, keeping the first place each was found.
func dedupe(inputs []keyInput) []keyInput {
	seen := map[string]bool{}
	out := inputs[:0]
	for _, in := range inputs {
		if !seen[in.Key] {
			seen[in.Key] = true
			out = append(out, in)
		}
	}
	return out
}
