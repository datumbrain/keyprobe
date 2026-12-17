package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"sync"
)

// version is stamped at release time with -ldflags "-X main.version=...".
// A go install build has none, so it falls back to the module version.
var version = ""

func init() {
	if version != "" {
		return
	}
	version = "dev"
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = strings.TrimPrefix(info.Main.Version, "v")
	}
}

// Exit codes
const (
	exitValid   = 0 // key works (also when only rate limited)
	exitInvalid = 1 // provider rejected the key
	exitNoQuota = 2 // key is genuine but has no credit or quota
	exitError   = 3 // could not verify: network error, unexpected response, bad usage
)

func exitCode(s Status) int {
	switch s {
	case StatusValid, StatusRateLimited:
		return exitValid
	case StatusInvalid:
		return exitInvalid
	case StatusNoQuota:
		return exitNoQuota
	default:
		return exitError
	}
}

// ─── Usage ────────────────────────────────────────────────────────────────────

func providerIDs() []string {
	ids := make([]string, len(registry))
	for i, p := range registry {
		ids[i] = string(p.ID)
	}
	return ids
}

func usage(w io.Writer) {
	fmt.Fprintf(w, "%s — LLM API key validator %s\n\n", bold("keyprobe"), dim("v"+version))
	fmt.Fprintf(w, "%s\n", bold("Usage:"))
	fmt.Fprintf(w, "  keyprobe [flags] <api-key>...\n")
	fmt.Fprintf(w, "  keyprobe [flags] -                  # keys from stdin, one per line\n")
	fmt.Fprintf(w, "  keyprobe [flags] --env NAME         # key from an environment variable\n")
	fmt.Fprintf(w, "  keyprobe [flags] --scan PATH        # keys found in .env files\n\n")
	fmt.Fprintf(w, "%s\n", bold("Flags:"))
	fmt.Fprintf(w, "  --provider <name>    force a provider (shorthand: --<name>, e.g. --openai)\n")
	fmt.Fprintf(w, "  --env NAME           read the key from $NAME (repeatable)\n")
	fmt.Fprintf(w, "  --scan PATH          check keys in a file, or in .env files under a directory (repeatable)\n")
	fmt.Fprintf(w, "  --base-url URL       check a key against an OpenAI-compatible server\n")
	fmt.Fprintf(w, "  --concurrency N      keys checked at once (default 4)\n")
	fmt.Fprintf(w, "  --output json|cli    output format (default cli)\n")
	fmt.Fprintf(w, "  --no-color           disable colors (also NO_COLOR, or when not a terminal)\n")
	fmt.Fprintf(w, "  --version            print the version\n\n")
	fmt.Fprintf(w, "%s\n  %s\n\n", bold("Providers:"), strings.Join(providerIDs(), ", "))
	fmt.Fprintf(w, "%s\n", bold("Examples:"))
	fmt.Fprintf(w, "  keyprobe --env ANTHROPIC_API_KEY     # keeps the key out of shell history\n")
	fmt.Fprintf(w, "  pbpaste | keyprobe -\n")
	fmt.Fprintf(w, "  keyprobe --scan .                    # every .env file in this project\n")
	fmt.Fprintf(w, "  keyprobe --base-url http://localhost:8000/v1 --env VLLM_API_KEY\n")
	fmt.Fprintf(w, "  keyprobe --output json --scan .env\n\n")
	fmt.Fprintf(w, "%s\n", bold("Exit codes:"))
	fmt.Fprintf(w, "  0 valid   1 invalid   2 valid but no credit/quota   3 could not verify\n")
	fmt.Fprintf(w, "  With several keys, the highest code of any key.\n\n")
}

// multiFlag collects a repeatable string flag.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

// ─── Main ─────────────────────────────────────────────────────────────────────

func main() {
	os.Exit(run(os.Args[1:]))
}

func fail(msg string) int {
	fmt.Fprintln(os.Stderr, red("error: "+msg))
	return exitError
}

func run(args []string) int {
	useColor = isTerminal(os.Stdout) && os.Getenv("NO_COLOR") == ""

	fs := flag.NewFlagSet("keyprobe", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	providerFlags := map[Provider]*bool{}
	for _, p := range registry {
		providerFlags[p.ID] = fs.Bool(string(p.ID), false, "")
	}
	var envs, scans multiFlag
	fs.Var(&envs, "env", "")
	fs.Var(&scans, "scan", "")
	fProvider := fs.String("provider", "", "")
	fOutput := fs.String("output", "cli", "")
	fBaseURL := fs.String("base-url", "", "")
	fConcurrency := fs.Int("concurrency", 4, "")
	fNoColor := fs.Bool("no-color", false, "")
	fVersion := fs.Bool("version", false, "")

	// Separate keys from flags so flags can go anywhere. Flags that take a
	// value given as "--flag value" consume the next token.
	valueFlags := map[string]bool{"output": true, "provider": true, "env": true, "scan": true, "base-url": true, "concurrency": true}
	var keys, flagArgs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flagArgs = append(flagArgs, arg)
			name := strings.TrimLeft(arg, "-")
			if !strings.Contains(name, "=") && valueFlags[name] && i+1 < len(args) {
				flagArgs = append(flagArgs, args[i+1])
				i++
			}
			continue
		}
		keys = append(keys, arg)
	}
	if err := fs.Parse(flagArgs); err != nil {
		if err == flag.ErrHelp {
			usage(os.Stdout)
			return exitValid
		}
		fmt.Fprintln(os.Stderr, red("error: "+err.Error()))
		usage(os.Stderr)
		return exitError
	}
	if *fNoColor {
		useColor = false
	}
	if *fVersion {
		fmt.Println("keyprobe v" + version)
		return exitValid
	}

	outputFormat := *fOutput
	if outputFormat != "json" && outputFormat != "cli" {
		return fail(fmt.Sprintf("unknown output format %q (use 'json' or 'cli')", outputFormat))
	}
	jsonOut := outputFormat == "json"
	if *fConcurrency < 1 {
		return fail("--concurrency must be at least 1")
	}

	// Resolve a forced provider.
	var forced []Provider
	for _, p := range registry {
		if *providerFlags[p.ID] {
			forced = append(forced, p.ID)
		}
	}
	if *fProvider != "" {
		id := Provider(strings.ToLower(*fProvider))
		if _, ok := lookupProvider(id); !ok {
			return fail(fmt.Sprintf("unknown provider %q (one of: %s)", *fProvider, strings.Join(providerIDs(), ", ")))
		}
		if len(forced) == 0 || forced[0] != id {
			forced = append(forced, id)
		}
	}
	if *fBaseURL != "" {
		if len(forced) > 0 && forced[0] != ProviderOpenAI {
			return fail("--base-url only works with OpenAI-compatible servers (provider openai)")
		}
		base := strings.TrimRight(*fBaseURL, "/")
		base = strings.TrimSuffix(base, "/v1")
		if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
			return fail("--base-url must start with http:// or https://")
		}
		openaiBase = base
		if len(forced) == 0 {
			forced = []Provider{ProviderOpenAI}
		}
	}
	if len(forced) > 1 {
		return fail("more than one provider given; pick one")
	}

	// Collect the keys.
	var inputs []keyInput
	skipped := 0
	readStdin := false
	batchMode := len(scans) > 0
	for _, k := range keys {
		if k == "-" {
			readStdin = true
			continue
		}
		in, _ := resolveInput("", strings.TrimSpace(k), "", true)
		inputs = append(inputs, in)
	}
	for _, name := range envs {
		v := strings.TrimSpace(os.Getenv(name))
		if v == "" {
			return fail(fmt.Sprintf("environment variable %s is not set or empty", name))
		}
		in, ok := resolveInput(name, v, "$"+name, true)
		if !ok { // the name gave no hint; the user still asked for this value
			in, _ = resolveInput("", v, "$"+name, true)
		}
		inputs = append(inputs, in)
	}
	if !readStdin && len(inputs) == 0 && len(scans) == 0 && !isTerminal(os.Stdin) {
		readStdin = true
	}
	if readStdin {
		batchMode = true
		in, sk, err := parseKeyLines(os.Stdin, "stdin", true)
		if err != nil {
			return fail("reading stdin: " + err.Error())
		}
		inputs = append(inputs, in...)
		skipped += sk
	}
	for _, path := range scans {
		in, sk, err := scanPath(path)
		if err != nil {
			return fail(fmt.Sprintf("scanning %s: %v", path, err))
		}
		inputs = append(inputs, in...)
		skipped += sk
	}
	inputs = dedupe(inputs)

	if !jsonOut && skipped > 0 {
		fmt.Fprintln(os.Stderr, dim(fmt.Sprintf("Skipped %d value(s) that are not AI API keys, or are placeholders.", skipped)))
	}
	if len(inputs) == 0 {
		if batchMode {
			if jsonOut {
				fmt.Println("[]")
			} else {
				fmt.Println("No AI API keys found.")
			}
			return exitValid
		}
		fmt.Fprintln(os.Stderr, red("error: an API key is required"))
		usage(os.Stderr)
		return exitError
	}

	// One key: detailed report.
	if len(inputs) == 1 && !batchMode {
		in := inputs[0]
		if len(forced) == 0 && len(in.Candidates) == 0 {
			if jsonOut {
				printResultJSON(os.Stdout, check(in, nil))
			} else {
				fmt.Fprintln(os.Stderr, yellow("⚠ Could not detect the provider from the key format."))
				fmt.Fprintf(os.Stderr, "  Pass one with --provider <name>: %s\n", strings.Join(providerIDs(), ", "))
			}
			return exitError
		}
		if !jsonOut && len(forced) == 0 {
			msg := string(in.Candidates[0])
			if len(in.Candidates) > 1 {
				msg += dim(" (format shared with " + joinProviders(in.Candidates[1:]) + ")")
			}
			fmt.Printf("%s %s\n", dim("Auto-detected:"), cyan(msg))
		}
		done := progress(jsonOut, "Validating...")
		res := check(in, forced)
		done()
		if jsonOut {
			printResultJSON(os.Stdout, res)
		} else {
			printResult(os.Stdout, res)
		}
		return exitCode(res.Status)
	}

	// Several keys: table, or a JSON array.
	done := progress(jsonOut, fmt.Sprintf("Validating %d keys...", len(inputs)))
	results := checkAll(inputs, forced, *fConcurrency)
	done()
	if jsonOut {
		printBatchJSON(os.Stdout, results)
	} else {
		printBatch(os.Stdout, results)
	}
	code := exitValid
	for _, r := range results {
		if c := exitCode(r.Status); c > code {
			code = c
		}
	}
	return code
}

// progress shows a status line on an interactive stderr and returns a func
// that clears it.
func progress(jsonOut bool, msg string) func() {
	if jsonOut || !isTerminal(os.Stderr) {
		return func() {}
	}
	fmt.Fprint(os.Stderr, dim(msg))
	return func() { fmt.Fprint(os.Stderr, "\r"+strings.Repeat(" ", len(msg))+"\r") }
}

// check validates one key against its candidate providers (or the forced one).
func check(in keyInput, forced []Provider) ValidationResult {
	candidates := in.Candidates
	if len(forced) > 0 {
		candidates = forced
	}
	var res ValidationResult
	if len(candidates) == 0 {
		res = ValidationResult{
			Provider: ProviderUnknown,
			Status:   StatusError,
			Error:    orDefault(in.Err, "could not detect the provider from the key format"),
		}
	} else {
		res = probe(in.Key, candidates)
	}
	res.Key = maskKey(in.Key)
	res.Source = in.Source
	return res
}

// checkAll validates keys concurrently and returns results in input order.
func checkAll(inputs []keyInput, forced []Provider, concurrency int) []ValidationResult {
	results := make([]ValidationResult, len(inputs))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for i, in := range inputs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = check(in, forced)
		}()
	}
	wg.Wait()
	return results
}

func joinProviders(ps []Provider) string {
	s := make([]string, len(ps))
	for i, p := range ps {
		s[i] = string(p)
	}
	return strings.Join(s, ", ")
}
