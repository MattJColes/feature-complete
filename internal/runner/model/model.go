package model

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// A default to tune. A shorter caller deadline still wins.
const completionTimeout = 2 * time.Minute

// Client is the port every model provider sits behind. One call is one
// request and one reply; the agent loop lives above it.
type Client interface {
	Complete(ctx context.Context, req Request) (Response, error)
}

// Role is who said a message.
type Role string

// The roles. Tool results travel in a user message, as both APIs allow.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one turn. A user message carries text, images or tool
// results; an assistant message carries text and the tool calls it made.
type Message struct {
	Role        Role
	Text        string
	ToolCalls   []ToolCall
	ToolResults []ToolResult
	// Images follow the text. Only a user message carries them.
	Images []Image
}

// Image is a picture sent to the model: PNG, JPEG, GIF or WebP.
type Image struct {
	MediaType string
	Data      []byte
}

// checkImage refuses a media type the providers do not all take.
func checkImage(img Image) error {
	switch img.MediaType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return nil
	}
	return fmt.Errorf("image media type %q is not png, jpeg, gif or webp", img.MediaType)
}

// Tool is a function the model may call. InputSchema is a JSON Schema.
type Tool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
}

// ToolCall is one call the model asked for. Input is a JSON object.
type ToolCall struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// ToolResult answers one tool call.
type ToolResult struct {
	CallID  string
	Content string
	IsError bool
}

// Output asks for a reply that is JSON matching Schema. Each adapter uses
// its provider's way of asking; CompleteJSON checks the answer.
type Output struct {
	Name   string
	Schema json.RawMessage
}

// Request is one model call.
type Request struct {
	Model     string
	System    string
	Messages  []Message
	Tools     []Tool
	MaxTokens int64
	// Output, when set, asks for structured JSON. Tools are not offered
	// with it.
	Output *Output
}

// StopReason says why the model stopped.
type StopReason string

// The stop reasons, mapped from each provider's own.
const (
	StopEnd       StopReason = "end"
	StopToolUse   StopReason = "tool_use"
	StopMaxTokens StopReason = "max_tokens"
	StopOther     StopReason = "other"
)

// Usage counts tokens, and holds what the calls cost when the provider
// reported it. The cost only feeds the run's budget: posted output names the
// model, never a cost.
type Usage struct {
	// Calls counts attempts, including errors and schema corrections.
	Calls int
	// Missing counts failed requests without a cost report. The provider may still have billed them.
	Missing          int
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	// CostUSD is what the provider said the calls cost, in US dollars. It
	// counts only when CostReported is set.
	CostUSD float64
	// CostReported is set when the provider reported the cost of every reply
	// summed here. OpenRouter does, and ollama reports a cost of nothing;
	// the other providers do not.
	CostReported bool
}

// AddAttempt counts one call to Complete, including failed attempts that
// may have reached the provider without returning a usage report.
func (u Usage) AddAttempt(reply Usage, err error) Usage {
	reply.Calls = 0
	total := u.Add(reply)
	total.Calls++
	if err != nil && !reply.CostReported {
		total.Missing++
	}
	return total
}

// Add sums usage across calls. The sum carries a reported cost only when
// every reply it adds up reported one. Usage of nothing, where a sum starts,
// leaves the other side as it is.
func (u Usage) Add(o Usage) Usage {
	switch {
	case u == Usage{}:
		return o
	case o == Usage{}:
		return u
	}
	return Usage{
		Calls:            u.Calls + o.Calls,
		Missing:          u.Missing + o.Missing,
		InputTokens:      u.InputTokens + o.InputTokens,
		OutputTokens:     u.OutputTokens + o.OutputTokens,
		CacheReadTokens:  u.CacheReadTokens + o.CacheReadTokens,
		CacheWriteTokens: u.CacheWriteTokens + o.CacheWriteTokens,
		CostUSD:          u.CostUSD + o.CostUSD,
		CostReported:     u.CostReported && o.CostReported,
	}
}

// Response is one reply.
type Response struct {
	// Model is the model that answered, as the provider names it.
	Model      string
	Text       string
	ToolCalls  []ToolCall
	StopReason StopReason
	Usage      Usage
	// JSON is the structured reply when the request set Output. It is not
	// checked here; CompleteJSON checks it.
	JSON json.RawMessage
}
