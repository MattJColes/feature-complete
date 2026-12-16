---
description: Connect fcx to a model through Anthropic, OpenAI, OpenRouter, Z.ai, Bedrock, Vertex, Azure, ollama or any OpenAI-compatible server, and check the connection works.
---

# Connect a Model

feature-complete needs a model to turn your change into
[criteria](../reference/glossary.md#criterion) and to drive the browser,
HTTP and shell tools that test them. You name the provider and model in your
[manifest](../reference/glossary.md#manifest). The credential stays in your
shell or your cloud sign-in, never in a file.

This page has one section per provider. Each shows the `model:` block, what
`fc-runner` reads from your environment, and how to check it worked. To
decide which model to use, see [Choose a model](choose-a-model.md).

## Before You Start

- `fcx` and `fc-runner` installed. See [Install the CLI](install-the-cli.md).
- A manifest that boots your app. See [Write a manifest](write-a-manifest.md).
- A branch with a code change, so `fcx criteria` has something to read.

## Where the Settings Go

The `model:` block names the provider and the model. It never holds a key.
`fcx config set` refuses any setting that looks like a key or token, and
exits 3:

```console
$ fcx config set model.api_key sk-...
fcx: model.api_key looks like a secret; secrets are never stored in config, set them in the environment instead
```

`fcx` reads the manifest from your base branch, not from your working copy.
If the manifest has no `model:` block, you can set your own in your user
config file at `~/.config/feature-complete/config.yml`:

```bash
fcx config set model.provider anthropic
fcx config set model.model claude-sonnet-5-5
```

`fcx config set` checks each value against the manifest schema before it
writes it. A value the schema does not allow exits 3, and stderr lists the
values it allows:

```console
$ fcx config set model.provider nope
fcx: invalid value for model.provider: at /model/provider: value must be one of 'anthropic', 'openai', 'openrouter', 'zai', 'bedrock', 'vertex', 'azure', 'ollama', 'openai-compatible'
```

Settings resolve in this order, the later winning: defaults, your user config
file, the manifest, then flags such as `--model`. `fcx config get` shows the
value in use and where it came from:

```console
$ fcx config get model.model
claude-sonnet-5-5	(manifest)
```

## How the Credential Reaches the Model

`fcx` starts `fc-runner` with a short list of environment variables. It keeps
the variables for the provider you named, plus basics such as `PATH`, `HOME`
and the proxy settings (`HTTPS_PROXY`, `NO_PROXY`). It drops everything else,
including code host tokens.

`fc-runner` runs on your machine and calls the model from there. Because
`HOME` passes through, credential files in your home folder work: AWS
profiles, Google sign-in and the Azure CLI. The
[sandbox](../reference/glossary.md#sandbox) that runs your app never sees a
key, and its network cannot reach the model.

## Anthropic

```yaml
model:
  provider: anthropic
  model: claude-sonnet-5-5
  triage_model: claude-haiku-5-5
```

```bash
export ANTHROPIC_API_KEY=...
```

| Variable | Needed | What it does |
|---|---|---|
| `ANTHROPIC_API_KEY` | yes | Your key from the [Anthropic Console](https://console.anthropic.com/). |
| `ANTHROPIC_BASE_URL` | no | Sends calls to another address, such as a gateway your company runs. `model.api_base` wins over it. |

Your key needs access to both models. A missing key stops the run with
`anthropic needs an API key: set ANTHROPIC_API_KEY`. A key Anthropic refuses
stops it with `anthropic rejected the credential (HTTP 401): check
ANTHROPIC_API_KEY`. The key itself is never printed.

## OpenAI

```yaml
model:
  provider: openai
  model: gpt-5
```

```bash
export OPENAI_API_KEY=...
```

| Variable | Needed | What it does |
|---|---|---|
| `OPENAI_API_KEY` | yes | Your key from the [OpenAI platform](https://platform.openai.com/). |
| `OPENAI_BASE_URL` | no | Sends calls to another address. `model.api_base` wins over it. |
| `OPENAI_ORG_ID`, `OPENAI_PROJECT_ID` | no | Bills the calls to an organisation or project. |

Use the model name as OpenAI spells it. The model must support tool calling
and JSON schema output. A missing key stops the run with `openai needs an API
key: set OPENAI_API_KEY`.

## OpenRouter

One OpenRouter key reaches models from many providers, which makes it an easy
way to try several.

```yaml
model:
  provider: openrouter
  model: anthropic/claude-sonnet-5.5
```

```bash
export OPENROUTER_API_KEY=...
```

| Variable | Needed | What it does |
|---|---|---|
| `OPENROUTER_API_KEY` | yes | Your key from [OpenRouter](https://openrouter.ai/). |

Use the model slug OpenRouter lists, such as `deepseek/deepseek-v4.1-flash`
or `anthropic/claude-sonnet-5.5`. Pick one whose model page lists tool
support. Calls go to `https://openrouter.ai/api/v1`; you do not set an
address.

OpenRouter reports what each call cost, and the run's spend limit counts that
figure. See [Set a budget](set-a-budget.md). A missing key stops the run with
`openrouter needs an API key: set OPENROUTER_API_KEY`.

## Z.ai

```yaml
model:
  provider: zai
  model: <GLM model name, as Z.ai spells it>
```

```bash
export ZAI_API_KEY=...
```

| Variable | Needed | What it does |
|---|---|---|
| `ZAI_API_KEY` | yes | Your key from the Z.ai developer console. See the [Z.ai API docs](https://docs.z.ai/). |
| `ZAI_API_BASE` | no | Another Z.ai endpoint. The default is `https://api.z.ai/api/paas/v4`. `model.api_base` wins over it. |

Pick a GLM model that supports tool calling. A missing key stops the run with
`zai needs an API key: set ZAI_API_KEY`.

## AWS Bedrock

Bedrock serves Claude models only in this release. You need no key:
`fc-runner` uses the standard AWS credential chain.

```yaml
model:
  provider: bedrock
  model: us.anthropic.claude-sonnet-5-5-v1:0
```

Use the inference profile ID Bedrock lists for your region. Then sign in the
way you already do for the AWS CLI. For example, with an SSO profile:

```bash
aws sso login --profile my-profile
export AWS_PROFILE=my-profile
export AWS_REGION=us-east-1
```

Every variable that starts with `AWS_` passes through to `fc-runner`. That
covers access keys, `AWS_PROFILE`, `AWS_REGION` and session tokens. Profiles
in `~/.aws` work too.

Your identity needs `bedrock:InvokeModel` on the model. An inference profile
needs both its `inference-profile/*` and the `foundation-model/*` resource
ARNs. The model must also be enabled for your region in the Bedrock console.

A missing region stops the run with `bedrock needs a region: set AWS_REGION`.
An invalid model identifier usually means the ID does not match your region,
or the model is not enabled there.

## Google Vertex AI

Vertex serves Claude models only in this release. You need no key:
`fc-runner` uses Google's Application Default Credentials.

```yaml
model:
  provider: vertex
  model: claude-sonnet-5-5  # as Model Garden lists it for your region
```

```bash
gcloud auth application-default login
export GOOGLE_CLOUD_PROJECT=my-project
export CLOUD_ML_REGION=us-east5
```

| Variable | Needed | What it does |
|---|---|---|
| `GOOGLE_CLOUD_PROJECT` | yes | Your project. `GCLOUD_PROJECT`, `CLOUDSDK_CORE_PROJECT` and `VERTEXAI_PROJECT` also work. |
| `CLOUD_ML_REGION` | yes | Your region. `GOOGLE_CLOUD_LOCATION`, `GOOGLE_CLOUD_REGION` and `VERTEXAI_LOCATION` also work. |
| `GOOGLE_APPLICATION_CREDENTIALS` | no | A credential file to use instead of your `gcloud` sign-in. |
| `CLOUDSDK_CONFIG` | no | Where `gcloud` keeps its files, if you moved them. |

`fc-runner` does not read the project from your `gcloud` settings, so set the
variable even if `gcloud` already has a default project. Enable the Vertex AI
API in the project, and enable the Claude model in Model Garden for your
region. Your account needs permission to call Vertex models, such as the
`roles/aiplatform.user` role.

A missing project or region stops the run with a message that names the
variable. A missing sign-in stops it with `vertex found no Google
credentials: set GOOGLE_APPLICATION_CREDENTIALS, use workload identity
federation, or run gcloud auth application-default login`.

## Azure OpenAI

For Azure, `model.model` is your deployment name and `model.api_base` is your
resource endpoint. Neither is a secret.

```yaml
model:
  provider: azure
  model: <deployment name>
  api_base: https://<resource>.openai.azure.com
```

Sign in with the Azure CLI, or set a key:

```bash
az login
# or
export AZURE_API_KEY=...
```

| Variable | Needed | What it does |
|---|---|---|
| `AZURE_API_KEY` | no | A key for the resource. `AZURE_OPENAI_API_KEY` also works. A key wins over a sign-in. |
| `AZURE_API_BASE` | if no `api_base` | The resource endpoint. `AZURE_OPENAI_ENDPOINT` also works. |
| `AZURE_API_VERSION` | no | The API version. The default is `2024-10-21`, a default to tune. |
| `AZURE_CLIENT_ID`, `AZURE_TENANT_ID`, `AZURE_CLIENT_SECRET` | no | Sign in as a service principal instead of yourself. `AZURE_CLIENT_CERTIFICATE_PATH` replaces the secret. |
| `AZURE_CONFIG_DIR` | no | Where the Azure CLI keeps its files, if you moved them. |

With no key, `fc-runner` tries a service principal from the environment, a
managed identity, then your `az login`. Your identity needs a role that can
call deployments, such as Cognitive Services OpenAI User.

A missing endpoint stops the run with `azure needs the resource endpoint: set
AZURE_API_BASE, such as https://<resource>.openai.azure.com, or
model.api_base`.

## ollama (Local Models)

ollama runs a model on your own machine, so no request leaves it and no key
is needed.

```bash
ollama pull qwen3:8b
```

```yaml
model:
  provider: ollama
  model: qwen3:8b
  api_base: http://localhost:11434
```

Give ollama's own address; `fc-runner` adds the `/v1` path. Without
`model.api_base`, it uses `OLLAMA_API_BASE`, then `OLLAMA_HOST`, then
`http://localhost:11434`. Set `model.api_base` in the manifest to be sure.
`fc-runner` needs an address with `http://` in front, and many ollama setups
set `OLLAMA_HOST` without it.

`fc-runner` runs on your machine, so `localhost` means your machine. Plain
HTTP works because no key is sent.

`qwen3:8b` is the model in fc-runner's recorded ollama test, which checks the
message format only. How well local models drive a run has not been measured.
A small model may leave many criteria unverified. Local runs are also priced
at the highest rate in the spend limit, so raise `budget.max_usd`. See
[Choose a model](choose-a-model.md#the-spend-limit).

If ollama is not running, the run stops with:

```text
ollama: Post "http://localhost:11434/v1/chat/completions": dial tcp 127.0.0.1:11434: connect: connection refused
```

## Any Other OpenAI-Compatible Server

Use `openai-compatible` for any server that speaks the OpenAI chat
completions API, such as vLLM, llama.cpp, LM Studio or a company gateway.
Check a built-in provider does not fit first.

```yaml
model:
  provider: openai-compatible
  model: <model name, as the server spells it>
  api_base: http://localhost:8000/v1
```

| Variable | Needed | What it does |
|---|---|---|
| `OPENAI_COMPATIBLE_API_BASE` | if no `api_base` | The server's base URL, usually ending in `/v1`. |
| `OPENAI_COMPATIBLE_API_KEY` | no | A key, if the server wants one. With no key, none is sent. |

The server must accept tool definitions and return tool calls. It must also
accept a JSON schema `response_format`. A server that drops either cannot
drive a run.

A key goes over HTTPS only, unless the server is on `localhost`. A key sent
to a plain HTTP address on another host stops the run with `openai: authenticated
requests require HTTPS`.

## Check It Worked

1. **Run the intent stage.** `fcx criteria` sends your change to the model
   and prints the criteria. It boots nothing, so it is a fast, cheap check:

    ```bash
    fcx criteria
    ```

    A working connection prints numbered criteria, each in the form
    `1. Given ..., when ..., then ...`. A broken one exits 3, and its last
    lines name what to fix:

    ```text
    fcx: fc-runner criteria failed (exit status 3): fc-runner: the model client: anthropic needs an API key: set ANTHROPIC_API_KEY
    fc-runner's log is in /home/me/app/.fc/criteria/224aa58f5243-e3b0c44298fc1c14/runner.log
    ```

2. **Run the whole pipeline.** `fcx verify` writes its result under
   `.fc/runs/<run id>/`. `report.md` ends with a line that names the model:

    ```text
    Model: `claude-sonnet-5-5`. Rules v2, rule V4.
    ```

    `run-result.json` names the provider and both models:

    ```json
    "model": {
      "provider": "anthropic",
      "model": "claude-sonnet-5-5",
      "triage_model": "claude-haiku-5-5"
    }
    ```

If `fcx verify` cannot reach the model, the run ends `not_runnable` with
reason `no_model_credentials` and exits 2. The reason from the provider is in
`runner.log` in the run folder. See
[Troubleshoot a run](troubleshoot-a-run.md).

## Related

- [Choose a model](choose-a-model.md)
- [Set a budget](set-a-budget.md)
- [Data and privacy](../explanation/data-and-privacy.md), for what a model request holds
- [Manifest reference](../reference/manifest.md)
