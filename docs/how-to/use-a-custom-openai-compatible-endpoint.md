---
description: Point feature-complete at any server that speaks the OpenAI API, such as vLLM, llama.cpp, a gateway or a hosted API, with an optional key.
---

# Use a Custom OpenAI-Compatible Endpoint

!!! note "Outline"
    This page is an outline. Each step marked TODO is written by the task it names, once the feature exists. Until then, nothing here runs.

**Goal:** the model you want is not one of the built-in providers, but its
server speaks the OpenAI `/v1` API. At the end, `fc-runner` sends its model
calls to that server's base URL, with a key if the server wants one.

## Before You Start

- `fcx` and `fc-runner` installed, and a
  [manifest](../reference/glossary.md#manifest) that boots your app. See
  [Write a manifest](write-a-manifest.md).
- The server's base URL, ending in `/v1` where the server expects it.
- A model on that server that supports tool calling.

## Steps

1. **Check a built-in provider does not fit first.** OpenRouter, Z.ai and
   ollama have their own providers and need less setup. See
   [Choose a model](choose-a-model.md).
2. **Check the server supports what a run needs.** The agent loop sends tool
   definitions and expects tool calls back. Every reply must match a JSON
   schema. A server that drops tools from the request cannot drive a run.
   TODO(later): list the request fields the adapter sends, so you can check
   a gateway.
3. **Set the provider, model and base URL in the manifest.** The base URL and
   model name are not secrets, so they belong in the manifest.

    ```yaml
    model:
      provider: openai-compatible
      model: <model name as the server spells it>
      api_base: https://models.example.com/v1
    ```

    `fc-runner` uses the `openai-go` SDK with `option.WithBaseURL` set to
    `api_base` ([ADR 0011](../decisions/0011-model-access.md)).

4. **Supply a key if the server wants one.** Put it in the environment, never
   in the manifest. `fcx config set` refuses any key or token. lgtmaybe's
   credential chain, which `fc-runner` ports, reads
   `OPENAI_COMPATIBLE_API_KEY`. TODO(later): confirm the variable name, and
   what is sent when the server needs no key.
5. **Check what leaves your machine.** Every request is
   [redacted](../reference/glossary.md#redaction) before it is sent, but the
   server still sees page content and pull request text. Use a server you
   trust. See [Data and privacy](../explanation/data-and-privacy.md).
6. **Run the intent stage, then a full run.** `fcx criteria` is a quick test
   that the server answers with valid JSON. Then run `fcx verify`.
7. **Add it to CI.** The verify job must reach the server, and gets the key
   as its only secret. TODO(phase-2): confirm the composite Action's inputs.

## Check It Worked

- `report.md` ends with a `Model:` line naming your model.
- `run-result.json` has `"provider": "openai-compatible"` in its `model`
  object.
- The server's own log shows requests that carry tool definitions.

## Related

- [Run models locally](run-models-locally.md)
- [Verify with OpenAI](verify-with-openai.md)
- [Verify with OpenRouter](verify-with-openrouter.md)
- [Manifest reference](../reference/manifest.md)
- [ADR 0011: model access](../decisions/0011-model-access.md)
