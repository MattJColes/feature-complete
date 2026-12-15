---
description: How fc-runner reaches every model provider lgtmaybe supports, keyless on Bedrock, Vertex and Azure, through official Go SDKs behind one port.
---

# 0011: Model Access Through Official SDKs Behind One Port

- **Status:** accepted
- **Date:** 2026-12-14

## Context

lgtmaybe supports nine providers plus a ChatGPT subscription route, with
keyless Bedrock, Vertex and Azure as its wedge
(lgtmaybe `ARCHITECTURE.md`, "LLM providers"). The product spec asks
feature-complete to match. The agent loop needs tool calling.

No Go library covers all of them keyless on current SDKs. Checked on
2026-12-14:

| Library | Version | Gap |
|---|---|---|
| `mozilla-ai/any-llm-go` | v0.10.0 | no Bedrock, Vertex, Azure or OpenRouter |
| `cloudwego/eino` + `eino-ext` | v0.9.24 | Azure takes an API key only |
| `tmc/langchaingo` | v0.1.18 | static Azure bearer token, deprecated Vertex client |
| `firebase/genkit/go` | v1.15.0 | a whole framework, pins older SDKs |

For comparison, pi-ai 1.10.0 (the spec's plan) has keyless Bedrock and Vertex
(Gemini) but Azure by API key only, and no built-in ollama or
OpenAI-compatible provider.

## Decision

A `ModelClient` port in `internal/runner/model` with one method,
`Complete(ctx, Request) (Response, error)`, where `Request` carries messages,
tool definitions and limits, and `Response` carries text, tool calls and
usage. Three adapters cover every provider:

| Provider | Adapter | Keyless | Source |
|---|---|---|---|
| `anthropic` | `anthropic-sdk-go/v2` v2.22.0 | n/a (key) | `message.go` tool use |
| `bedrock` | `anthropic-sdk-go/v2` `bedrock.WithLoadDefaultConfig` | yes, AWS web identity | `bedrock/bedrock.go` |
| `vertex` | `anthropic-sdk-go/v2` `vertex.WithGoogleAuth` for Claude; `google.golang.org/genai` v1.82.0 for Gemini | yes, ADC and `external_account` | `vertex/vertex.go`; genai `client.go` |
| `azure` | `openai-go/v4` v4.8.0 `azure.WithEndpoint` plus `azure.WithTokenCredential` (azidentity `DefaultAzureCredential`) or `azure.WithAPIKey` | yes, workload identity | `azure/azure.go` |
| `openai` | `openai-go/v4` | n/a (key) | `chatcompletion.go` tools |
| `openrouter`, `zai`, `ollama`, `openai-compatible` | `openai-go/v4` with `option.WithBaseURL` | n/a | `option/requestoption.go` |

A fourth adapter on `aws-sdk-go-v2/service/bedrockruntime` (v1.66.0,
`Converse` with `ToolConfig`) serves non-Claude Bedrock models. It is not in
the MVP.

**Credentials.** The resolver is a port of lgtmaybe's
`providers/credentials.py` chain: explicit key, then the provider's ambient
mode, then a clear "how to authenticate this provider" error. In CI, `fcx`
mints cloud credentials with a port of `providers/federation.py` and passes
them to `fc-runner` as environment variables
([0001](0001-split-along-the-trust-boundary.md)).

**Dropped.** The `chatgpt` subscription route. No Go client supports its
OAuth flow, and lgtmaybe already limits it to local use.

**Model tiers.** The manifest's `model.model` does the main work (intent,
exercise, [verdict](../reference/glossary.md#verdict) proposals). An optional `model.triage_model` does the cheap
work (intake classification, [baseline sweep](../reference/glossary.md#baseline-sweep) summaries). Both use
`model.provider` and one credential set, as lgtmaybe's triage model does.
These keys follow the product spec's manifest example.

## Consequences

- Each SDK's tool-calling shape is mapped onto one internal shape. Adapter
  tests use recorded fixtures; no live model in CI.
- Structured output takes each provider's own route. The Anthropic adapter
  forces a tool call, which Bedrock and Vertex serve too. The OpenAI adapter
  sets a `json_schema` response format, not strict, because strict mode
  forbids keywords the schemas in `schemas/` use. Either way, `CompleteJSON` checks
  the reply against the schema, sends a failing reply back once with the
  error, and errors on a second failure.
- The adapters switch off the SDKs' own credential lookups where they can,
  so only the resolver decides which credential is used. The Bedrock adapter
  pins `anthropic_version` to `bedrock-2023-05-31`, the value Bedrock
  documents. The Vertex adapter finds Google credentials itself, because the
  SDK's helper panics when there are none.
- `openai-go` sends a key over HTTPS only, or plain HTTP to loopback. Keyless
  local servers such as ollama get no key, so plain HTTP to another host
  (`host.docker.internal`) still works.
- Two unconfirmed points stay open: whether `azure/login` leaves credentials
  `DefaultAzureCredential` can use in Actions, and whether
  `configure-aws-credentials` exports a token file or session keys (both work
  with `LoadDefaultConfig`).

## Sources

- <https://github.com/anthropics/anthropic-sdk-go> v2.22.0: `bedrock/bedrock.go`,
  `vertex/vertex.go`, `message.go`.
- <https://github.com/openai/openai-go> v4.8.0: `azure/azure.go`,
  `option/requestoption.go`, `chatcompletion.go`.
- <https://github.com/googleapis/go-genai> v1.82.0: `client.go`.
- <https://github.com/aws/aws-sdk-go-v2> `service/bedrockruntime` v1.66.0,
  `config` v1.34.0.
- Azure SDK `azidentity` v1.15.0, `default_azure_credential.go`.
- pi-ai 1.10.0, `packages/ai` in <https://github.com/earendil-works/pi> commit
  `06725ec`.
- lgtmaybe `src/lgtmaybe/providers/credentials.py` and `federation.py`
  (commit `700e63c`).
