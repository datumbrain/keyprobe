package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSplitAssignment(t *testing.T) {
	tests := []struct{ line, name, value string }{
		{"OPENAI_API_KEY=sk-abc", "OPENAI_API_KEY", "sk-abc"},
		{"export OPENAI_API_KEY=sk-abc", "OPENAI_API_KEY", "sk-abc"},
		{`KEY="quoted value"`, "KEY", "quoted value"},
		{`KEY='single' # comment`, "KEY", "single"},
		{"KEY=bare # comment", "KEY", "bare"},
		{"sk-ant-api03-plainkey", "", "sk-ant-api03-plainkey"},
		{"abc==", "", "abc=="}, // base64 padding, not an assignment
	}
	for _, tt := range tests {
		name, value := splitAssignment(tt.line)
		if name != tt.name || value != tt.value {
			t.Errorf("splitAssignment(%q) = %q, %q; want %q, %q", tt.line, name, value, tt.name, tt.value)
		}
	}
}

func TestResolveInput(t *testing.T) {
	mistral := strings.Repeat("aB3d", 8)
	tests := []struct {
		desc    string
		name    string
		value   string
		trusted bool
		ok      bool
		want    []Provider
	}{
		{"strong prefix wins over name", "OPENAI_API_KEY", "sk-or-v1-abc", false, true, []Provider{ProviderOpenRouter}},
		{"name hint for weak format", "MISTRAL_API_KEY", mistral, false, true, []Provider{ProviderMistral}},
		{"weak format, unrelated name, skipped", "SESSION_SECRET", mistral, false, false, nil},
		{"weak format, unrelated name, skipped even when trusted", "DB_PASSWORD", mistral, true, false, nil},
		{"name must look like a credential", "MISTRAL_MODEL", "mistral-large-latest-x", false, false, nil},
		{"azure keys are not openai keys", "AZURE_OPENAI_API_KEY", strings.Repeat("f", 32), false, false, nil},
		{"urls are never keys", "OPENAI_API_KEY", "https://example.com/v1/x", false, false, nil},
		{"bare weak value, untrusted, skipped", "", mistral, false, false, nil},
		{"bare weak value, trusted", "", mistral, true, true, []Provider{ProviderMistral}},
		{"stripe keys are never sent to elevenlabs", "STRIPE_SECRET_KEY", "sk_live_" + strings.Repeat("a", 40), false, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			in, ok := resolveInput(tt.name, tt.value, "src", tt.trusted)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if ok && !reflect.DeepEqual(in.Candidates, tt.want) {
				t.Errorf("candidates = %v, want %v", in.Candidates, tt.want)
			}
		})
	}
}

func TestScanPath(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".env", "# comment\nANTHROPIC_API_KEY=sk-ant-api03-one\nDATABASE_URL=postgres://u:p@h/db\nSESSION_SECRET="+strings.Repeat("aB3d", 8)+"\n")
	write("app/.env.local", "export GROQ_API_KEY=\"gsk_two\"\nANTHROPIC_API_KEY=sk-ant-api03-one\n")
	write(".env.example", "OPENAI_API_KEY=sk-proj-your-key-here\n")
	write("node_modules/pkg/.env", "OPENAI_API_KEY=sk-proj-ignored\n")
	write("README.md", "sk-ant-api03-not-an-env-file\n")

	inputs, skipped, err := scanPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	inputs = dedupe(inputs)
	var keys []string
	for _, in := range inputs {
		keys = append(keys, in.Key)
	}
	want := []string{"sk-ant-api03-one", "gsk_two"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %v, want %v", keys, want)
	}
	if skipped != 2 {
		t.Errorf("skipped = %d, want 2 (DATABASE_URL, SESSION_SECRET)", skipped)
	}
	if !strings.HasSuffix(inputs[0].Source, ".env:2") {
		t.Errorf("source = %q, want it to end in .env:2", inputs[0].Source)
	}
}

func TestMaskKey(t *testing.T) {
	key := "sk-ant-api03-abcdefghijklmnopqrstuvwxyz1234"
	m := maskKey(key)
	if m != "sk-ant-a…1234" {
		t.Errorf("maskKey = %q", m)
	}
	if maskKey("short") != "*****" {
		t.Errorf("short keys must be fully masked, got %q", maskKey("short"))
	}
}

func TestScrubKey(t *testing.T) {
	key := "sk-proj-abcdefghijklmnop"
	r := scrubKey(ValidationResult{Error: "Incorrect API key provided: " + key}, key)
	if strings.Contains(r.Error, key) {
		t.Fatalf("key not scrubbed: %s", r.Error)
	}
}

func TestPlaceholdersAreSkipped(t *testing.T) {
	env := strings.Join([]string{
		"GEMINI_API_KEY=your-gemini-api-key-here",
		"OPENAI_API_KEY=sk-....",
		"ANTHROPIC_API_KEY=sk-ant-xxxxxxxxxxxxxxxx",
		"OPENAI_API_KEY=${OPENAI_KEY}",
		"GROQ_API_KEY=<your groq key>",
		"MISTRAL_API_KEY=changeme-changeme-changeme",
		"ANTHROPIC_API_KEY=sk-ant-api03-Q7wAbC9dEf1Gh2Ij3Kl4Mn5Op6Qr7St8",
	}, "\n")
	inputs, skipped, err := parseKeyLines(strings.NewReader(env), "test.env", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(inputs) != 1 || !strings.HasPrefix(inputs[0].Key, "sk-ant-api03-Q7wA") {
		t.Fatalf("inputs = %+v, want only the real-looking Anthropic key", inputs)
	}
	if skipped != 6 {
		t.Errorf("skipped = %d, want 6", skipped)
	}
}

func TestSourceColumnKeepsFileName(t *testing.T) {
	src := "/Users/someone/Projects/datumbrain/cortex-platform/backend/.env:12"
	got := truncateLeft(src, 40)
	if len([]rune(got)) != 40 || !strings.HasSuffix(got, "backend/.env:12") || !strings.HasPrefix(got, "…") {
		t.Errorf("truncateLeft = %q", got)
	}
	if home, err := os.UserHomeDir(); err == nil {
		if got := displayPath(filepath.Join(home, "code", ".env") + ":3"); got != "~/code/.env:3" {
			t.Errorf("displayPath = %q, want ~/code/.env:3", got)
		}
	}
}
