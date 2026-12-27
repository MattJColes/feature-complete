package model

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/azure"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/shared"
)

// openaiClient serves the Chat Completions API: OpenAI, Azure OpenAI and
// every OpenAI-compatible server (OpenRouter, Z.ai, ollama, vLLM).
type openaiClient struct {
	provider Provider
	client   openai.Client
}

// NewOpenAI is an OpenAI-compatible provider with a key and base URL. An
// empty base URL means OpenAI's own. Use NewAzure for Azure.
//
// With a key, the SDK sends it over HTTPS only (or plain HTTP to loopback
// for ollama and openai-compatible). With no key, as for a local ollama,
// nothing is sent, so a plain HTTP server on another host works. The key is
// always set, even when empty, so an OPENAI_API_KEY the SDK would read from
// the environment can never reach another provider.
func NewOpenAI(p Provider, apiKey, baseURL string) (Client, error) {
	return newOpenAI(p, apiKey, baseURL)
}

func newOpenAI(p Provider, apiKey, baseURL string, extra ...option.RequestOption) (Client, error) {
	switch p {
	case ProviderOpenAI, ProviderOpenRouter, ProviderZAI, ProviderOllama, ProviderOpenAICompatible:
	default:
		return nil, fmt.Errorf("%s is not an OpenAI-compatible provider", p)
	}
	opts := []option.RequestOption{option.WithAPIKey(apiKey)}
	if p == ProviderOllama || p == ProviderOpenAICompatible {
		opts = append(opts, option.WithUnsafeAllowHTTP())
	}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	opts = append(opts, extra...)
	return &openaiClient{provider: p, client: openai.NewClient(opts...)}, nil
}

// NewAzure is Azure OpenAI with a key, or keyless through
// DefaultAzureCredential: workload identity in CI, az login locally.
func NewAzure(a Auth) (Client, error) {
	opts := []option.RequestOption{azure.WithEndpoint(a.APIBase, a.APIVersion)}
	if a.APIKey != "" {
		opts = append(opts, azure.WithAPIKey(a.APIKey))
	} else {
		cred, err := azidentity.NewDefaultAzureCredential(nil)
		if err != nil {
			return nil, fmt.Errorf("azure: no key and no Azure identity: set AZURE_API_KEY, or sign in with azure/login or az login: %w", err)
		}
		opts = append(opts, azure.WithTokenCredential(cred))
	}
	return &openaiClient{provider: ProviderAzure, client: openai.NewClient(opts...)}, nil
}

// errorPrefix marks a failed tool result: Chat Completions has no error flag.
const errorPrefix = "error: "

func (c *openaiClient) Complete(ctx context.Context, req Request) (Response, error) {
	params, err := c.params(req)
	if err != nil {
		return Response{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, completionTimeout)
	defer cancel()
	// A timed-out generation can already have been billed.
	cc, err := c.client.Chat.Completions.New(ctx, params, option.WithMaxRetries(0))
	if err != nil {
		return Response{}, openaiError(c.provider, err)
	}
	if len(cc.Choices) == 0 {
		return Response{}, fmt.Errorf("%s returned no choices", c.provider)
	}
	ch := cc.Choices[0]
	resp := Response{
		Model: cc.Model,
		Text:  ch.Message.Content,
		Usage: Usage{
			InputTokens:     cc.Usage.PromptTokens,
			OutputTokens:    cc.Usage.CompletionTokens,
			CacheReadTokens: cc.Usage.PromptTokensDetails.CachedTokens,
		},
	}
	switch c.provider {
	case ProviderOpenRouter:
		resp.Usage.CostUSD, resp.Usage.CostReported = reportedCost(cc.Usage)
	case ProviderOllama:
		// A local model costs nothing per call, so ollama reports that.
		resp.Usage.CostReported = true
	}
	switch ch.FinishReason {
	case "stop":
		resp.StopReason = StopEnd
	case "tool_calls":
		resp.StopReason = StopToolUse
	case "length":
		resp.StopReason = StopMaxTokens
	default:
		resp.StopReason = StopOther
	}
	for _, tc := range ch.Message.ToolCalls {
		if tc.Type != "function" {
			continue
		}
		resp.ToolCalls = append(resp.ToolCalls, ToolCall{ID: tc.ID, Name: tc.Function.Name, Input: json.RawMessage(tc.Function.Arguments)})
	}
	if req.Output != nil {
		resp.JSON = json.RawMessage(ch.Message.Content)
	}
	return resp, nil
}

// reportedCost reads OpenRouter's usage.cost: what the call cost, in US
// dollars. The SDK keeps an undeclared field as raw JSON. Anything but a
// finite number of zero or more is no report.
func reportedCost(u openai.CompletionUsage) (float64, bool) {
	var cost *float64
	if err := json.Unmarshal([]byte(u.JSON.ExtraFields["cost"].Raw()), &cost); err != nil || cost == nil {
		return 0, false
	}
	if *cost < 0 || math.IsInf(*cost, 0) || math.IsNaN(*cost) {
		return 0, false
	}
	return *cost, true
}

func (c *openaiClient) params(req Request) (openai.ChatCompletionNewParams, error) {
	p := openai.ChatCompletionNewParams{Model: req.Model}
	// OpenRouter's usage accounting puts the call's cost in usage.cost,
	// which the budget counts instead of a list price.
	if c.provider == ProviderOpenRouter {
		p.SetExtraFields(map[string]any{"usage": map[string]any{"include": true}})
	}
	// OpenAI wants max_completion_tokens; other servers read max_tokens.
	if c.provider == ProviderOpenAI || c.provider == ProviderAzure {
		p.MaxCompletionTokens = openai.Int(req.MaxTokens)
	} else {
		p.MaxTokens = openai.Int(req.MaxTokens)
	}
	if req.System != "" {
		p.Messages = append(p.Messages, openai.SystemMessage(req.System))
	}
	for _, m := range req.Messages {
		switch m.Role {
		case RoleUser:
			if len(m.Images) > 0 {
				parts := []openai.ChatCompletionContentPartUnionParam{}
				if m.Text != "" {
					parts = append(parts, openai.TextContentPart(m.Text))
				}
				for _, img := range m.Images {
					if err := checkImage(img); err != nil {
						return p, err
					}
					parts = append(parts, openai.ImageContentPart(openai.ChatCompletionContentPartImageImageURLParam{
						URL: "data:" + img.MediaType + ";base64," + base64.StdEncoding.EncodeToString(img.Data),
					}))
				}
				p.Messages = append(p.Messages, openai.UserMessage(parts))
			} else if m.Text != "" {
				p.Messages = append(p.Messages, openai.UserMessage(m.Text))
			}
			for _, tr := range m.ToolResults {
				content := tr.Content
				if tr.IsError {
					content = errorPrefix + content
				}
				p.Messages = append(p.Messages, openai.ToolMessage(content, tr.CallID))
			}
		case RoleAssistant:
			var am openai.ChatCompletionAssistantMessageParam
			if m.Text != "" {
				am.Content.OfString = openai.String(m.Text)
			}
			for _, tc := range m.ToolCalls {
				am.ToolCalls = append(am.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{
					OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
						ID:       tc.ID,
						Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: tc.Name, Arguments: string(tc.Input)},
					},
				})
			}
			p.Messages = append(p.Messages, openai.ChatCompletionMessageParamUnion{OfAssistant: &am})
		default:
			return p, fmt.Errorf("message role %q is not user or assistant", m.Role)
		}
	}
	if req.Output != nil {
		var schema map[string]any
		if err := json.Unmarshal(req.Output.Schema, &schema); err != nil {
			return p, fmt.Errorf("output schema: %w", err)
		}
		// Not strict: strict mode forbids keywords the schemas in schemas/
		// use. CompleteJSON checks the reply instead.
		p.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{
				JSONSchema: shared.ResponseFormatJSONSchemaJSONSchemaParam{
					Name: req.Output.Name, Schema: schema, Strict: openai.Bool(false),
				},
			},
		}
		return p, nil
	}
	for _, t := range req.Tools {
		var params map[string]any
		if err := json.Unmarshal(t.InputSchema, &params); err != nil {
			return p, fmt.Errorf("tool %s input schema: %w", t.Name, err)
		}
		fd := shared.FunctionDefinitionParam{Name: t.Name, Parameters: params}
		if t.Description != "" {
			fd.Description = openai.String(t.Description)
		}
		p.Tools = append(p.Tools, openai.ChatCompletionFunctionTool(fd))
	}
	return p, nil
}

func openaiError(p Provider, err error) error {
	var ae *openai.Error
	if errors.As(err, &ae) && (ae.StatusCode == 401 || ae.StatusCode == 403) {
		return &CredentialError{Provider: p, Status: ae.StatusCode, Err: err}
	}
	return fmt.Errorf("%s: %w", p, err)
}
