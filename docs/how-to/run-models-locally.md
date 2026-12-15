---
description: Drive feature-complete with a model on your own hardware through ollama or another local server, so no request leaves your machine.
---

# Run Models Locally

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** you want to verify changes without sending anything to a hosted
model provider, and with no API key. At the end, `fcx verify` runs on your
machine against a model served by ollama, or by another local server that
speaks the OpenAI API.

## Before You Start

- `fcx` and `fc-runner` installed, and a
  [manifest](../reference/glossary.md#manifest) that boots your app. See
  [Write a manifest](write-a-manifest.md).
- [ollama](https://ollama.com/), or a server such as llama.cpp or vLLM that
  serves the OpenAI `/v1` API.
- Enough memory to run a model that supports tool calling.

## Steps

1. **Pick a model that can drive tools.** The agent loop works through tools,
   and every reply must match a JSON schema. A small model that cannot follow
   a plan over many tool calls will leave
   [criteria](../reference/glossary.md#criterion) `unverified`. See
   [Choose a model](choose-a-model.md). The adapter's ollama fixture uses
   `qwen3:8b`, which supports tools. That fixture checks the wire format
   only. Which local models drive a run well has not been measured yet.
2. **Start the server and pull the model.** With ollama,
   `ollama pull <model>` fetches it. The server listens on
   `http://localhost:11434` by default.
3. **Point the manifest at it.** No key is needed, and none is sent.
   Without `model.api_base`, `fc-runner` uses `OLLAMA_HOST` if it is set,
   and `http://localhost:11434` if not. Give ollama's own address; the
   `/v1` path is added for you.

    ```yaml
    model:
      provider: ollama
      model: qwen3:8b
      api_base: http://localhost:11434
    ```

    For llama.cpp, vLLM or another `/v1` server, use
    `provider: openai-compatible` instead. See
    [Use a custom OpenAI-compatible endpoint](use-a-custom-openai-compatible-endpoint.md).

4. **Know which process calls the model.** `fc-runner` calls the model. The
   [sandbox](../reference/glossary.md#sandbox) cannot, because its network
   has no route out. On Linux, `fc-runner` may run on the host, so
   `localhost` works. On macOS and Windows it runs inside the release image
   ([open question 10](../decisions/open-questions.md)). From inside the
   image, the host is `host.docker.internal`, so set
   `api_base: http://host.docker.internal:11434`. Plain HTTP works because
   no key is sent. An `openai-compatible` server that needs a key must use
   HTTPS unless it is on `localhost`: the SDK refuses to send a key over
   plain HTTP to another host.
5. **Run the intent stage, then a full run.** `fcx criteria` prints the
   criteria without booting anything, which is a quick test of the model.
   Then run `fcx verify`.
6. **Expect slower runs.** A local model may take longer per turn. Budgets
   still apply: `budget.max_minutes` stops new work when it is reached. See
   [Set budgets and triggers](set-budgets-and-triggers.md).
7. **Decide about CI.** A hosted CI runner has no local model. You can point
   `openai-compatible` at a server you run, if the verify job can reach it.
   TODO(later): document a self-hosted model server for CI.

## Check It Worked

- `report.md` ends with a `Model:` line naming your local model.
- `run-result.json` has `"provider": "ollama"` in its `model` object.
- Your ollama server log shows the requests, and no hosted provider was
  called.

## Related

- [Choose a model](choose-a-model.md)
- [Use a custom OpenAI-compatible endpoint](use-a-custom-openai-compatible-endpoint.md)
- [Verify before you push](verify-before-you-push.md)
- [Data and privacy](../explanation/data-and-privacy.md)
- [ADR 0011: model access](../decisions/0011-model-access.md)
