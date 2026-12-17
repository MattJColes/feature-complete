package gateway

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream"
)

// EncodeModel wraps text for a supported model API, selecting the stream
// format from the request body or, for Converse, the operation path.
func EncodeModel(host, path string, request []byte, text string) (status int, headers map[string]string, body []byte, matched bool) {
	var in struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
	}
	if err := json.Unmarshal(request, &in); err != nil {
		return 0, nil, nil, false
	}
	contentType := "application/json"
	var err error
	switch {
	case host == "api.openai.com" && path == "/v1/chat/completions":
		body, err = openAIReply(in.Model, text, in.Stream)
	case host == "api.anthropic.com" && path == "/v1/messages":
		body, err = anthropicReply(in.Model, text, in.Stream)
	case bedrockHost(host) && strings.HasPrefix(path, "/model/"):
		model, op, _ := strings.Cut(strings.TrimPrefix(path, "/model/"), "/")
		if model == "" || (op != "converse" && op != "converse-stream") {
			return 0, nil, nil, false
		}
		in.Stream = false
		if op == "converse-stream" {
			contentType = "application/vnd.amazon.eventstream"
			body, err = converseStream(text)
		} else {
			body, err = converseReply(text)
		}
	default:
		return 0, nil, nil, false
	}
	if err != nil {
		return 0, nil, nil, false
	}
	if in.Stream {
		contentType = "text/event-stream"
	}
	return http.StatusOK, map[string]string{"Content-Type": contentType}, body, true
}

func bedrockHost(host string) bool {
	region, ok := strings.CutPrefix(host, "bedrock-runtime.")
	if !ok {
		return false
	}
	region, ok = strings.CutSuffix(region, ".amazonaws.com")
	return ok && region != "" && !strings.Contains(region, ".")
}

type payload map[string]any

func openAIReply(model, text string, stream bool) ([]byte, error) {
	msg := payload{"role": "assistant", "content": text}
	out := payload{"id": "chatcmpl-fc", "model": model, "created": 0}
	if !stream {
		out["object"] = "chat.completion"
		out["choices"] = []payload{{"index": 0, "message": msg, "finish_reason": "stop"}}
		return json.Marshal(out)
	}
	out["object"] = "chat.completion.chunk"
	var buf bytes.Buffer
	for _, choice := range []payload{
		{"index": 0, "delta": msg, "finish_reason": nil},
		{"index": 0, "delta": payload{}, "finish_reason": "stop"},
	} {
		out["choices"] = []payload{choice}
		raw, err := json.Marshal(out)
		if err != nil {
			return nil, fmt.Errorf("encode completion: %w", err)
		}
		fmt.Fprintf(&buf, "data: %s\n\n", raw)
	}
	buf.WriteString("data: [DONE]\n\n")
	return buf.Bytes(), nil
}

func anthropicReply(model, text string, stream bool) ([]byte, error) {
	msg := payload{"id": "msg_fc", "type": "message", "model": model, "role": "assistant", "usage": payload{"input_tokens": 0, "output_tokens": 0}, "stop_sequence": nil}
	if !stream {
		msg["content"] = []payload{{"type": "text", "text": text}}
		msg["stop_reason"] = "end_turn"
		return json.Marshal(msg)
	}
	msg["content"] = []payload{}
	msg["stop_reason"] = nil
	var buf bytes.Buffer
	for _, event := range []payload{
		{"type": "message_start", "message": msg},
		{"type": "content_block_start", "index": 0, "content_block": payload{"type": "text", "text": ""}},
		{"type": "content_block_delta", "index": 0, "delta": payload{"type": "text_delta", "text": text}},
		{"type": "content_block_stop", "index": 0},
		{"type": "message_delta", "delta": payload{"stop_reason": "end_turn", "stop_sequence": nil}, "usage": payload{"output_tokens": 0}},
		{"type": "message_stop"},
	} {
		raw, err := json.Marshal(event)
		if err != nil {
			return nil, fmt.Errorf("encode message event: %w", err)
		}
		fmt.Fprintf(&buf, "event: %s\ndata: %s\n\n", event["type"], raw)
	}
	return buf.Bytes(), nil
}

func converseMetadata() payload {
	return payload{"usage": payload{"inputTokens": 0, "outputTokens": 0, "totalTokens": 0}, "metrics": payload{"latencyMs": 0}}
}

func converseReply(text string) ([]byte, error) {
	out := converseMetadata()
	out["output"] = payload{"message": payload{"role": "assistant", "content": []payload{{"text": text}}}}
	out["stopReason"] = "end_turn"
	return json.Marshal(out)
}

func converseStream(text string) ([]byte, error) {
	var buf bytes.Buffer
	enc := eventstream.NewEncoder()
	for _, event := range []struct {
		name string
		data payload
	}{
		{"messageStart", payload{"role": "assistant"}},
		{"contentBlockDelta", payload{"contentBlockIndex": 0, "delta": payload{"text": text}}},
		{"contentBlockStop", payload{"contentBlockIndex": 0}},
		{"messageStop", payload{"stopReason": "end_turn"}},
		{"metadata", converseMetadata()},
	} {
		raw, err := json.Marshal(event.data)
		if err != nil {
			return nil, fmt.Errorf("encode Converse payload: %w", err)
		}
		var headers eventstream.Headers
		headers.Set(":message-type", eventstream.StringValue("event"))
		headers.Set(":event-type", eventstream.StringValue(event.name))
		headers.Set(":content-type", eventstream.StringValue("application/json"))
		if err := enc.Encode(&buf, eventstream.Message{Headers: headers, Payload: raw}); err != nil {
			return nil, fmt.Errorf("encode Converse event: %w", err)
		}
	}
	return buf.Bytes(), nil
}
