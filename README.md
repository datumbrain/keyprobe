# keyprobe

[![Go Report Card](https://goreportcard.com/badge/github.com/datumbrain/keyprobe)](https://goreportcard.com/report/github.com/datumbrain/keyprobe)

Validate LLM API keys and probe which capabilities are accessible — from the terminal.

Supports Anthropic, OpenAI (and OpenAI-compatible servers), Google Gemini, OpenRouter, Mistral, Groq, Cohere, Together AI, Perplexity, DeepSeek, xAI, Fireworks, Cerebras, Hugging Face, Replicate, ElevenLabs, Voyage AI, Pinecone, LangSmith, Tavily, and Firecrawl.

## Install

```sh
go install github.com/datumbrain/keyprobe@latest
```

Or build from source:

```sh
git clone https://github.com/datumbrain/keyprobe
cd keyprobe
go build -o keyprobe .
```

## Usage

```
keyprobe [flags] <api-key>...
keyprobe [flags] -                  # keys from stdin, one per line
keyprobe [flags] --env NAME         # key from an environment variable
keyprobe [flags] --scan PATH        # keys found in .env files
```

The provider is detected from the key format. To set it yourself, use `--provider <name>` or its shorthand `--<name>`.

```sh
keyprobe --env ANTHROPIC_API_KEY       # keeps the key out of shell history and ps
pbpaste | keyprobe -                   # from the clipboard
keyprobe sk-proj-...                   # works, but the key lands in shell history
keyprobe --provider mistral --env MISTRAL_API_KEY
keyprobe --output json <key>           # machine-readable output
```

Passing a key as an argument leaves it in your shell history and visible to other processes. Prefer `--env` or stdin.

| Flag | Meaning |
|------|---------|
| `--provider <name>`, `--<name>` | Force a provider |
| `--env NAME` | Read the key from `$NAME` (repeatable) |
| `--scan PATH` | Check keys in a file, or in every `.env` file under a directory (repeatable) |
| `--base-url URL` | Check a key against an OpenAI-compatible server (vLLM, LiteLLM, Ollama, ...) |
| `--concurrency N` | Keys checked at once (default 4) |
| `--output json\|cli` | Output format (default `cli`) |
| `--no-color` | Disable colors. Also off when `NO_COLOR` is set or output is not a terminal |

Provider names: `anthropic`, `openai`, `gemini`, `openrouter`, `mistral`, `groq`, `cohere`, `together`, `perplexity`, `deepseek`, `xai`, `fireworks`, `cerebras`, `huggingface`, `replicate`, `elevenlabs`, `voyage`, `pinecone`, `langsmith`, `tavily`, `firecrawl`.

Some formats are shared. A key that is `sk-` followed by 32 hex characters is tried against DeepSeek, then OpenAI; other `sk-` keys are tried against OpenAI, then DeepSeek. The first provider that accepts the key wins.

## Checking many keys

`--scan` reads `.env`, `.env.local`, `prod.env` and similar files. It skips templates (`.env.example`, `.env.sample`, ...) and folders such as `.git`, `node_modules` and `vendor`. Stdin takes the same `NAME=value` lines, or bare keys.

```sh
keyprobe --scan .
```

```
SOURCE                 KEY               PROVIDER        STATUS        NOTE
.env:1                 sk-ant-…x9Qa      Anthropic       valid         Org ID: 3f2a...
.env:3                 gsk_W…a81c        Groq            invalid       Invalid API Key
app/.env.local:1       tvly-…7d2e        Tavily          no credit     key has reached its credit limit

3 keys: 1 valid, 1 no credit, 1 invalid
```

A value is only sent to a provider when one of these holds:

- it has that provider's distinctive prefix (`sk-ant-`, `gsk_`, ...), or
- its variable name names the provider and looks like a credential (`MISTRAL_API_KEY`), or
- you passed it as a bare key yourself.

Other secrets in the file, such as `DATABASE_URL` or `SESSION_SECRET`, are skipped and never leave your machine. Keys are masked in all output, including error messages a provider echoes back.

With `--output json`, several keys come out as a JSON array, each with `key` (masked) and `source`.

## What it checks

Each provider is checked through a key-specific endpoint, and capabilities come from the models the key can actually use, grouped by kind (chat, embeddings, image, audio and so on). The full model list is in the JSON output.

Most checks are free. A few spend a negligible amount, because a real request is the only way to see whether the account has credit:

| Provider | Paid request |
|----------|--------------|
| Anthropic | one 1-token message on the cheapest Haiku model |
| OpenAI | one 1-token completion on the cheapest model available |
| Perplexity | one 1-token `sonar` request (no free endpoint exists) |
| Voyage AI | one 1-word embedding on `voyage-4-lite` (no free endpoint exists) |

DeepSeek (balance), OpenRouter (credit limit), xAI (blocked team), ElevenLabs (character quota), Tavily (credit usage) and Firecrawl (remaining credits) report credit without spending anything.

## Output

**CLI (default)**

```
Provider:     Anthropic
Key:          sk-ant-a…x9Qa
Key type:     API key
Status:       ✓ VALID
Tested:       claude-haiku-4-5-20251001 (1-token message to check credit)
Org ID:       3f2a...

Capabilities:
  ✓  Claude Opus                    4 models: claude-opus-4-5-20251101, claude-opus-4-1-20250805, +2 more
  ✓  Claude Sonnet                  3 models: claude-sonnet-4-5-20250929, claude-sonnet-4-20250514, +1 more
  ✓  Claude Haiku                   2 models: claude-haiku-4-5-20251001, claude-3-5-haiku-20241022
  ✓  Batch API                      Asynchronous bulk message processing
  ✓  Files API                      Upload files to use in messages
```

**JSON**

```sh
keyprobe --output json <key>
```

```json
{
  "provider": "Anthropic",
  "provider_id": "anthropic",
  "status": "valid",
  "valid": true,
  "key": "sk-ant-a…x9Qa",
  "key_type": "API key",
  "model": "claude-haiku-4-5-20251001 (1-token message to check credit)",
  "details": { "org_id": "3f2a..." },
  "capabilities": [
    { "name": "Claude Haiku", "available": true, "description": "2 models: ..." }
  ],
  "models": ["claude-opus-4-5-20251101", "..."]
}
```

`status` is one of:

| Status | Meaning |
|--------|---------|
| `valid` | The key works |
| `rate_limited` | The key works but was rate limited, so some checks may be incomplete |
| `no_quota` | The key is genuine but the account has no credit or quota left |
| `invalid` | The provider rejected the key |
| `error` | The key could not be checked: network error, unexpected response, or unknown format |

`valid` is `true` for `valid`, `rate_limited` and `no_quota`: the key itself is genuine.

## Exit codes

| Code | Meaning |
|------|---------|
| `0`  | Key is valid (including `rate_limited`) |
| `1`  | Key is invalid |
| `2`  | Key is genuine but has no credit or quota |
| `3`  | Could not verify: network error, unexpected response, unknown format or bad usage |

With several keys, the exit code is the highest code of any key.

## Supported providers

| Provider | Auto-detected format | Key types recognised |
|----------|----------------------|----------------------|
| Anthropic | `sk-ant-` | API key, Admin key (`sk-ant-admin01-`), OAuth token (`sk-ant-oat01-`) |
| OpenAI | `sk-proj-`, `sk-svcacct-`, `sk-admin-`, `sk-` | Project, service account, admin, legacy user key |
| Google Gemini | `AIza` | |
| OpenRouter | `sk-or-` | |
| Groq | `gsk_` | |
| Replicate | `r8_` | |
| Hugging Face | `hf_` | Read, write and fine-grained tokens |
| xAI | `xai-` | |
| Perplexity | `pplx-` | |
| Together AI | `tgp_v1_`, or 64 hex characters | |
| DeepSeek | `sk-` + 32 hex characters | |
| Fireworks AI | `fw_` | |
| Cerebras | `csk-` | |
| ElevenLabs | `sk_` + 48 hex characters | Scoped keys |
| Voyage AI | `pa-` | |
| Pinecone | `pcsk_` | |
| LangSmith | `lsv2_` | Personal access token, service key |
| Tavily | `tvly-` | |
| Firecrawl | `fc-` + 32 hex characters | |
| Cohere | 40 alphanumeric characters | |
| Mistral | 32 alphanumeric characters | |

Cohere, Mistral and legacy Together keys have no prefix, so they are only recognised by length. When scanning, they are picked up only from variables named after the provider, such as `COHERE_API_KEY`.

## License

MIT
