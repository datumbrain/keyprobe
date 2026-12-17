# keyprobe

[![Go Reference](https://pkg.go.dev/badge/github.com/datumbrain/keyprobe.svg)](https://pkg.go.dev/github.com/datumbrain/keyprobe)
[![Go Report Card](https://goreportcard.com/badge/github.com/datumbrain/keyprobe)](https://goreportcard.com/report/github.com/datumbrain/keyprobe)
[![Release](https://img.shields.io/github/v/release/datumbrain/keyprobe)](https://github.com/datumbrain/keyprobe/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**Check whether an LLM API key works, and what it can do, from the terminal.**

keyprobe detects the provider from the key's format and asks that provider's API whether the key is genuine. It also checks whether the account still has credit and which models the key can reach. Point it at a project and it finds and checks every AI key in your `.env` files.

<p align="center">
  <img src="docs/scan.svg" alt="keyprobe --scan . checking nine keys found in .env files: five valid, two with no credit, two invalid" width="900">
</p>

## Features

- **21 providers**, detected from the key format: Anthropic, OpenAI, Gemini, OpenRouter, Mistral, Groq, Cohere, Together, Perplexity, DeepSeek, xAI, Fireworks, Cerebras, Hugging Face, Replicate, ElevenLabs, Voyage, Pinecone, LangSmith, Tavily and Firecrawl. Any OpenAI-compatible server (vLLM, LiteLLM, Ollama) works too.
- **Distinguishes keys that are wrong from keys that are out of credit.** A revoked key, an empty account, a rate limit and a provider outage each get their own status and exit code.
- **Shows what the key can reach**: the models available to it, grouped by kind (chat, embeddings, image, audio), plus key type, organization, balance and usage where the provider exposes them.
- **Checks a whole project at once.** `--scan` walks your `.env` files and checks every AI key it finds, several at a time.
- **Handles keys carefully.** Keys can come from an environment variable or stdin, so they stay out of shell history. Keys are masked in all output. Values that aren't AI keys are never sent anywhere.
- **Built for scripts.** It has JSON output and meaningful exit codes, and it's a single static binary with no dependencies, on macOS, Linux and Windows.

## Install

With [Homebrew](https://brew.sh), on macOS or Linux:

```sh
brew install datumbrain/tap/keyprobe
```

With Go 1.26 or later:

```sh
go install github.com/datumbrain/keyprobe@latest
```

Or download a binary for macOS, Linux or Windows from the [releases page](https://github.com/datumbrain/keyprobe/releases), unpack it and put `keyprobe` on your `PATH`. Each release has a `SHA256SUMS` file to verify the download.

To build from source:

```sh
git clone https://github.com/datumbrain/keyprobe
cd keyprobe
make build        # or: go build -o keyprobe .
```

## Quick start

```sh
# Check the key in an environment variable (keeps it out of shell history)
keyprobe --env OPENAI_API_KEY

# Check a key from the clipboard
pbpaste | keyprobe -

# Check every AI key in this project's .env files
keyprobe --scan .
```

<p align="center">
  <img src="docs/single.svg" alt="keyprobe --env OPENAI_API_KEY reporting a valid project key and the model families it can use" width="820">
</p>

## Usage

```
keyprobe [flags] <api-key>...
keyprobe [flags] -                  # keys from stdin, one per line
keyprobe [flags] --env NAME         # key from an environment variable
keyprobe [flags] --scan PATH        # keys found in .env files
```

| Flag | Description |
|------|-------------|
| `--provider <name>`, `--<name>` | Skip detection and use this provider, e.g. `--provider mistral` or `--mistral` |
| `--env NAME` | Read the key from `$NAME`. Can be repeated |
| `--scan PATH` | Check keys in a file, or in every `.env` file under a directory. Can be repeated |
| `--base-url URL` | Check the key against an OpenAI-compatible server |
| `--concurrency N` | How many keys to check at once (default 4) |
| `--output json\|cli` | Output format (default `cli`) |
| `--no-color` | Disable colors. They are also off when `NO_COLOR` is set or output is not a terminal |
| `--version` | Print the version |

Passing a key as an argument (`keyprobe sk-...`) works, but leaves the key in your shell history and lets other processes see it. Prefer `--env` or stdin.

### Shared key formats

A few providers use the same format. keyprobe tries each one in turn and reports the first that accepts the key:

- `sk-` followed by 32 hex characters: DeepSeek, then OpenAI
- any other `sk-` key: OpenAI, then DeepSeek

Cohere, Mistral and older Together keys have no prefix and are recognised by length only. When you pass one of them directly, keyprobe still detects it. When scanning, it only picks them up from variables named after the provider, such as `COHERE_API_KEY`.

### OpenAI-compatible servers

```sh
keyprobe --base-url http://localhost:8000/v1 --env VLLM_API_KEY
```

The key is checked against the server's `/v1/models`. The server's own models are used for the quota check.

## Checking many keys

`--scan` reads `.env`, `.env.local`, `prod.env` and similar files. It skips templates (`.env.example`, `.env.sample`, `.env.template`) and folders such as `.git`, `node_modules`, `vendor` and `dist`. Stdin accepts the same `NAME=value` lines, or bare keys.

A value is sent to a provider only when one of these is true:

1. It has that provider's own prefix (`sk-ant-`, `gsk_`, `tvly-`, ...).
2. Its variable name names the provider and looks like a credential (`MISTRAL_API_KEY`).
3. You passed it as a bare key yourself.

Everything else, such as `DATABASE_URL`, `SESSION_SECRET` or a Stripe `sk_live_` key, is skipped and never leaves your machine. `AZURE_OPENAI_*` keys are skipped too, because they don't work against api.openai.com. So are placeholders such as `your-api-key-here`, `sk-....`, `<your key>` or `${OPENAI_KEY}`. The skipped values are counted, never printed.

In the table, long paths are shortened from the left, so the file name and line number always show, and your home directory is shown as `~`.

With several keys, the output is a table, or a JSON array with `--output json`. The exit code is the highest code of any key.

## Statuses and exit codes

| Status | Exit code | Meaning |
|--------|-----------|---------|
| `valid` | `0` | The key works |
| `rate_limited` | `0` | The key works, but the provider rate limited the check, so some results may be missing |
| `no_quota` | `2` | The key is genuine, but the account has no credit or quota left |
| `invalid` | `1` | The provider rejected the key: wrong, revoked, expired or disabled |
| `error` | `3` | The key could not be checked: network error, provider outage, unknown format or bad usage |

## JSON output

```sh
keyprobe --output json --env ANTHROPIC_API_KEY
```

```json
{
  "provider": "Anthropic",
  "provider_id": "anthropic",
  "status": "valid",
  "valid": true,
  "key": "sk-ant-a…Q7wA",
  "source": "$ANTHROPIC_API_KEY",
  "key_type": "API key",
  "model": "claude-haiku-4-5-20251001 (1-token message to check credit)",
  "details": { "org_id": "8c1d42e0-5b7a-4f19-9e2c-0d3b6a7f1e54" },
  "capabilities": [
    { "name": "Claude Opus", "available": true, "description": "3 models: claude-opus-4-5-20251101, ..." },
    { "name": "Batch API", "available": true, "description": "Asynchronous bulk message processing" }
  ],
  "models": ["claude-opus-4-5-20251101", "claude-sonnet-4-5-20250929", "claude-haiku-4-5-20251001"]
}
```

`valid` is `true` for `valid`, `rate_limited` and `no_quota`, because in all three the key itself is genuine. Use `status` to tell them apart. `tried` lists providers that rejected the key before one accepted it.

### In CI

Fail a pipeline early when a deployment secret has been revoked or has run out of credit:

```yaml
- name: Check API keys
  run: go run github.com/datumbrain/keyprobe@latest --env OPENAI_API_KEY --env ANTHROPIC_API_KEY
  env:
    OPENAI_API_KEY: ${{ secrets.OPENAI_API_KEY }}
    ANTHROPIC_API_KEY: ${{ secrets.ANTHROPIC_API_KEY }}
```

## Supported providers

| Provider | Detected format | What it reports |
|----------|-----------------|-----------------|
| Anthropic | `sk-ant-` | Models, credit, Batch and Files API. Recognises admin keys (`sk-ant-admin01-`) and OAuth tokens (`sk-ant-oat01-`) |
| OpenAI | `sk-proj-`, `sk-svcacct-`, `sk-admin-`, `sk-` | Models, quota, org and project, Assistants and fine-tuning. Recognises restricted and admin keys |
| Google Gemini | `AIza` | Models (Gemini, Imagen, Veo, embeddings, Gemma) |
| OpenRouter | `sk-or-` | Usage, credit limit and remaining credit |
| Mistral | 32 alphanumeric characters | Models |
| Groq | `gsk_` | Models |
| Cohere | 40 alphanumeric characters | Models by endpoint (chat, embed, rerank) |
| Together AI | `tgp_v1_`, or 64 hex characters | Models by type |
| Perplexity | `pplx-` | Access to Sonar |
| DeepSeek | `sk-` + 32 hex characters | Models and balance |
| xAI | `xai-` | Models, key name, blocked or disabled status |
| Fireworks AI | `fw_` | Models |
| Cerebras | `csk-` | Models |
| Hugging Face | `hf_` | User, orgs and token role (read, write, fine-grained) |
| Replicate | `r8_` | Account |
| ElevenLabs | `sk_` + 48 hex characters | Tier and character quota. Recognises scoped keys |
| Voyage AI | `pa-` | Embeddings access |
| Pinecone | `pcsk_` | Indexes |
| LangSmith | `lsv2_` | Workspaces. Recognises personal access tokens and service keys |
| Tavily | `tvly-` | Plan, key and plan usage |
| Firecrawl | `fc-` + 32 hex characters | Remaining credits |

### What each check costs

Most checks use free endpoints that only read data. Four providers have no free way to see whether the account has credit, so keyprobe makes one minimal request to each:

| Provider | Request |
|----------|---------|
| Anthropic | One 1-token message on the cheapest Haiku model |
| OpenAI | One 1-token completion on the cheapest model available |
| Perplexity | One 1-token `sonar` request |
| Voyage AI | One 1-word embedding on `voyage-4-lite` |

## Security and privacy

- Keys are sent only to the provider's official API, or to the `--base-url` you give, and always in a request header, never in a URL.
- Network errors are stripped of the request URL. Keys are masked in all output, including error messages that echo them back.
- When scanning, values that don't look like AI keys are never sent anywhere (see [Checking many keys](#checking-many-keys)).
- keyprobe has no telemetry. It makes no requests other than the checks described above.

## Contributing

Issues and pull requests are welcome. To add a provider:

1. Add a validator, usually 20 to 40 lines. The helpers in `result.go` turn a model list into grouped capabilities, and `classify` in `http.go` turns HTTP responses into statuses.
2. Register it in `providers.go`: one entry in `registry`, and a rule in `detectRules` if the key has a recognisable format.
3. Add a name hint in `input.go` so `--scan` finds it in `.env` files.
4. Add tests in `validators_test.go`. `fakeAPI` serves canned responses, so no real key is needed.

```sh
make check        # gofmt, go vet, and tests with the race detector
make help         # every target
```

The terminal images in `docs/` are generated by `scripts/gen-readme-svgs.py` (`make svgs`). Edit the sample output there and rerun it after changing the output format. `make site` serves the project site in `docs/` locally.

### Releasing

`make release` cuts a release. It asks whether this is a patch, minor or major bump, then runs `make check` on the committed source. Next it builds static binaries for macOS, Linux and Windows on amd64 and arm64, and publishes a GitHub release tagged `vX.Y.Z.YYMMDD` with the archives and checksums. It also pushes a plain `vX.Y.Z` tag on the same commit, which is the one `go install` uses, and updates the Homebrew formula in [datumbrain/homebrew-tap](https://github.com/datumbrain/homebrew-tap). It needs an authenticated `gh`.

## License

[MIT](LICENSE) © Datum Brain
