package model

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/bedrock"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
	"github.com/anthropics/anthropic-sdk-go/v2/vertex"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"golang.org/x/oauth2/google"
)

// anthropicClient serves Claude through the Anthropic API, Bedrock or
// Vertex: all three take the Messages API body.
type anthropicClient struct {
	provider Provider
	client   anthropic.Client
}

// NewAnthropic is the Anthropic API with a key. An empty baseURL means the
// SDK's default. The SDK's own environment lookup is switched off: fc-runner
// resolves credentials itself.
func NewAnthropic(apiKey, baseURL string) Client {
	return newAnthropic(apiKey, baseURL)
}

func newAnthropic(apiKey, baseURL string, extra ...option.RequestOption) Client {
	opts := []option.RequestOption{option.WithoutEnvironmentDefaults(), option.WithAPIKey(apiKey)}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	opts = append(opts, extra...)
	return &anthropicClient{provider: ProviderAnthropic, client: anthropic.NewClient(opts...)}
}

// NewBedrock is Claude on Bedrock through the AWS credential chain, keyless
// in CI with web identity.
func NewBedrock(ctx context.Context) (Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("bedrock: load the AWS configuration: %w", err)
	}
	if cfg.Region == "" {
		return nil, errors.New("bedrock needs a region: set AWS_REGION")
	}
	return newBedrock(cfg, ""), nil
}

// bedrockVersion is the anthropic_version the Bedrock runtime documents.
// The SDK would otherwise copy its own API version header into the body.
const bedrockVersion = "bedrock-2023-05-31"

func newBedrock(cfg aws.Config, baseURL string, extra ...option.RequestOption) Client {
	opts := []option.RequestOption{bedrock.WithConfig(cfg), option.WithJSONSet("anthropic_version", bedrockVersion)}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	opts = append(opts, extra...)
	return &anthropicClient{provider: ProviderBedrock, client: anthropic.NewClient(opts...)}
}

// NewVertex is Claude on Vertex AI through Google application default
// credentials, keyless in CI with workload identity federation. It finds
// the credentials itself: the SDK's WithGoogleAuth panics when there are
// none, and a missing credential must be an error that says what to do.
func NewVertex(ctx context.Context, region, project string) (Client, error) {
	creds, err := google.FindDefaultCredentials(ctx, cloudPlatformScope)
	if err != nil {
		return nil, fmt.Errorf("vertex found no Google credentials: set GOOGLE_APPLICATION_CREDENTIALS, use workload identity federation, or run gcloud auth application-default login: %w", err)
	}
	return &anthropicClient{provider: ProviderVertex, client: anthropic.NewClient(vertex.WithCredentials(ctx, region, project, creds))}, nil
}

const cloudPlatformScope = "https://www.googleapis.com/auth/cloud-platform"

// structuredToolDescription tells the model the forced tool is its reply.
const structuredToolDescription = "Give your reply as this tool's input. It must match the input schema."

func (c *anthropicClient) Complete(ctx context.Context, req Request) (Response, error) {
	params, err := anthropicParams(req)
	if err != nil {
		return Response{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, completionTimeout)
	defer cancel()
	// A timed-out generation can already have been billed.
	msg, err := c.client.Messages.New(ctx, params, option.WithMaxRetries(0))
	if err != nil {
		return Response{}, apiError(c.provider, err)
	}
	resp := Response{
		Model: msg.Model,
		Usage: Usage{
			InputTokens:      msg.Usage.InputTokens,
			OutputTokens:     msg.Usage.OutputTokens,
			CacheReadTokens:  msg.Usage.CacheReadInputTokens,
			CacheWriteTokens: msg.Usage.CacheCreationInputTokens,
		},
	}
	switch msg.StopReason {
	case anthropic.StopReasonEndTurn:
		resp.StopReason = StopEnd
	case anthropic.StopReasonToolUse:
		resp.StopReason = StopToolUse
	case anthropic.StopReasonMaxTokens:
		resp.StopReason = StopMaxTokens
	default:
		resp.StopReason = StopOther
	}
	for _, b := range msg.Content {
		switch b.Type {
		case "text":
			resp.Text += b.Text
		case "tool_use":
			call := ToolCall{ID: b.ID, Name: b.Name, Input: b.Input}
			resp.ToolCalls = append(resp.ToolCalls, call)
			// With Output set, the only tool offered is the forced one.
			if req.Output != nil {
				resp.JSON = b.Input
			}
		}
	}
	return resp, nil
}

func anthropicParams(req Request) (anthropic.MessageNewParams, error) {
	p := anthropic.MessageNewParams{Model: req.Model, MaxTokens: req.MaxTokens}
	if req.System != "" {
		p.System = []anthropic.TextBlockParam{{Text: req.System}}
	}
	for _, m := range req.Messages {
		var blocks []anthropic.ContentBlockParamUnion
		if m.Text != "" {
			blocks = append(blocks, anthropic.NewTextBlock(m.Text))
		}
		for _, tc := range m.ToolCalls {
			var input any
			if err := json.Unmarshal(tc.Input, &input); err != nil {
				return p, fmt.Errorf("tool call %s input: %w", tc.ID, err)
			}
			blocks = append(blocks, anthropic.NewToolUseBlock(tc.ID, input, tc.Name))
		}
		for _, tr := range m.ToolResults {
			blocks = append(blocks, anthropic.NewToolResultBlock(tr.CallID, tr.Content, tr.IsError))
		}
		for _, img := range m.Images {
			if err := checkImage(img); err != nil {
				return p, err
			}
			blocks = append(blocks, anthropic.NewImageBlockBase64(img.MediaType, base64.StdEncoding.EncodeToString(img.Data)))
		}
		switch m.Role {
		case RoleUser:
			p.Messages = append(p.Messages, anthropic.NewUserMessage(blocks...))
		case RoleAssistant:
			p.Messages = append(p.Messages, anthropic.NewAssistantMessage(blocks...))
		default:
			return p, fmt.Errorf("message role %q is not user or assistant", m.Role)
		}
	}
	tools := req.Tools
	if req.Output != nil {
		// A forced tool call is the structured-output route Bedrock and
		// Vertex serve as well as the Anthropic API.
		tools = []Tool{{Name: req.Output.Name, Description: structuredToolDescription, InputSchema: req.Output.Schema}}
		p.ToolChoice = anthropic.ToolChoiceParamOfTool(req.Output.Name)
	}
	for _, t := range tools {
		schema, err := inputSchema(t.InputSchema)
		if err != nil {
			return p, fmt.Errorf("tool %s: %w", t.Name, err)
		}
		tp := anthropic.ToolParam{Name: t.Name, InputSchema: schema}
		if t.Description != "" {
			tp.Description = anthropic.String(t.Description)
		}
		p.Tools = append(p.Tools, anthropic.ToolUnionParam{OfTool: &tp})
	}
	return p, nil
}

// inputSchema splits a JSON Schema object into the SDK's typed fields and
// its extra fields, so it reaches the API unchanged.
func inputSchema(raw json.RawMessage) (anthropic.ToolInputSchemaParam, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return anthropic.ToolInputSchemaParam{}, fmt.Errorf("input schema: %w", err)
	}
	if t, ok := m["type"]; ok && t != "object" {
		return anthropic.ToolInputSchemaParam{}, fmt.Errorf("input schema type is %v, want object", t)
	}
	s := anthropic.ToolInputSchemaParam{Properties: m["properties"]}
	if req, ok := m["required"].([]any); ok {
		for _, r := range req {
			name, ok := r.(string)
			if !ok {
				return s, fmt.Errorf("input schema required entry %v is not a string", r)
			}
			s.Required = append(s.Required, name)
		}
	}
	extra := map[string]any{}
	for k, v := range m {
		if k != "type" && k != "properties" && k != "required" {
			extra[k] = v
		}
	}
	if len(extra) > 0 {
		s.ExtraFields = extra
	}
	return s, nil
}

// apiError turns a rejected credential into an error that says what to
// check, and wraps everything else.
func apiError(p Provider, err error) error {
	var ae *anthropic.Error
	if errors.As(err, &ae) && (ae.StatusCode == 401 || ae.StatusCode == 403) {
		return &CredentialError{Provider: p, Status: ae.StatusCode, Err: err}
	}
	return fmt.Errorf("%s: %w", p, err)
}
