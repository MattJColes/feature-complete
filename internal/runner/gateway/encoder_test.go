package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	anthropicsse "github.com/anthropics/anthropic-sdk-go/v2/packages/ssestream"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
	"github.com/openai/openai-go/v4"
	openaisse "github.com/openai/openai-go/v4/packages/ssestream"
)

const answerText = "line one\n\nerror: \"quoted\" ☀"

func modelReply(t *testing.T, host, path string, stream bool) *http.Response {
	t.Helper()
	raw := []byte(`{"model":"test-model"}`)
	if stream {
		raw = []byte(`{"model":"test-model","stream":true}`)
	}
	status, headers, body, ok := EncodeModel(host, path, raw, answerText)
	if !ok || status != 200 {
		t.Fatalf("unhandled %s %s, status %d", host, path, status)
	}
	res := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}
	for k, v := range headers {
		res.Header.Set(k, v)
	}
	return res
}

func TestEncodeModelOpenAI(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		res := modelReply(t, "api.openai.com", "/v1/chat/completions", streaming)
		t.Cleanup(func() { _ = res.Body.Close() })
		var acc openai.ChatCompletionAccumulator
		if streaming {
			stream := openaisse.NewStream[openai.ChatCompletionChunk](openaisse.NewDecoder(res), nil)
			for stream.Next() {
				if !acc.AddChunk(stream.Current()) {
					t.Fatal("invalid chunk")
				}
			}
			if err := stream.Err(); err != nil {
				t.Fatal(err)
			}
		} else if err := json.NewDecoder(res.Body).Decode(&acc.ChatCompletion); err != nil {
			t.Fatal(err)
		}
		if acc.Model != "test-model" || len(acc.Choices) != 1 || acc.Choices[0].Message.Content != answerText || acc.Choices[0].FinishReason != "stop" {
			t.Fatalf("stream=%t, completion %+v", streaming, acc.ChatCompletion)
		}
	}
}

func TestEncodeModelAnthropic(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		res := modelReply(t, "api.anthropic.com", "/v1/messages", streaming)
		t.Cleanup(func() { _ = res.Body.Close() })
		var msg anthropic.Message
		if streaming {
			stream := anthropicsse.NewStream[anthropic.MessageStreamEventUnion](anthropicsse.NewDecoder(res), nil)
			for stream.Next() {
				if err := msg.Accumulate(stream.Current()); err != nil {
					t.Fatal(err)
				}
			}
			if err := stream.Err(); err != nil {
				t.Fatal(err)
			}
		} else if err := json.NewDecoder(res.Body).Decode(&msg); err != nil {
			t.Fatal(err)
		}
		if msg.Model != "test-model" || len(msg.Content) != 1 || msg.Content[0].Text != answerText || msg.StopReason != "end_turn" {
			t.Fatalf("stream=%t, message %+v", streaming, msg)
		}
	}
}

func TestEncodeModelBedrock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, headers, body, ok := EncodeModel("bedrock-runtime.us-east-1.amazonaws.com", r.URL.Path, []byte("{}"), answerText)
		if !ok {
			http.NotFound(w, r)
			return
		}
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	client := bedrockruntime.New(bedrockruntime.Options{Region: "us-east-1", BaseEndpoint: aws.String(srv.URL), Credentials: credentials.NewStaticCredentialsProvider("fc-test-only", "fc-test-only", ""), HTTPClient: &http.Client{Timeout: 5 * time.Second}})
	id := aws.String("test-model")
	out, err := client.Converse(t.Context(), &bedrockruntime.ConverseInput{ModelId: id, Messages: []types.Message{}})
	if err != nil {
		t.Fatal(err)
	}
	msg, ok := out.Output.(*types.ConverseOutputMemberMessage)
	if !ok || len(msg.Value.Content) != 1 || out.StopReason != "end_turn" {
		t.Fatalf("result %+v", out)
	}
	if v, ok := msg.Value.Content[0].(*types.ContentBlockMemberText); !ok || v.Value != answerText {
		t.Fatalf("content %+v", msg.Value.Content)
	}
	resp, err := client.ConverseStream(t.Context(), &bedrockruntime.ConverseStreamInput{ModelId: id, Messages: []types.Message{}})
	if err != nil {
		t.Fatal(err)
	}
	stream := resp.GetStream()
	defer func() { _ = stream.Close() }()
	var text string
	var stopped bool
	for event := range stream.Events() {
		switch e := event.(type) {
		case *types.ConverseStreamOutputMemberContentBlockDelta:
			if v, ok := e.Value.Delta.(*types.ContentBlockDeltaMemberText); ok {
				text += v.Value
			}
		case *types.ConverseStreamOutputMemberMessageStop:
			stopped = e.Value.StopReason == "end_turn"
		}
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
	if text != answerText || !stopped {
		t.Fatalf("got %q, stopped %v", text, stopped)
	}
}

func TestEncodeModelRejectsOtherAPIs(t *testing.T) {
	for _, tc := range []struct{ host, path string }{
		{"api.openai.com.evil.test", "/v1/chat/completions"},
		{"api.anthropic.com", "/v1/messages/count_tokens"},
		{"bedrock-runtime.us-east-1.amazonaws.com", "/model/test/invoke"},
		{"bedrock-runtime.us-east-1.amazonaws.com.evil.test", "/model/test/converse"},
	} {
		if _, _, _, ok := EncodeModel(tc.host, tc.path, []byte("{}"), answerText); ok {
			t.Errorf("matched %s%s", tc.host, tc.path)
		}
	}
}
