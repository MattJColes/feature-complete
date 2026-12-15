package model

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func imageRequest() Request {
	return Request{
		Model: "m", MaxTokens: 100,
		Messages: []Message{{Role: RoleUser, Text: "Compare these.", Images: []Image{
			{MediaType: "image/png", Data: []byte("\x89PNG base")},
			{MediaType: "image/png", Data: []byte("\x89PNG head")},
		}}},
	}
}

func TestAnthropicSendsImagesAfterTheText(t *testing.T) {
	p, err := anthropicParams(imageRequest())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Messages []struct {
			Content []struct {
				Type   string `json:"type"`
				Text   string `json:"text"`
				Source struct {
					Type      string `json:"type"`
					MediaType string `json:"media_type"`
					Data      string `json:"data"`
				} `json:"source"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	c := body.Messages[0].Content
	if len(c) != 3 || c[0].Type != "text" || c[1].Type != "image" || c[2].Type != "image" {
		t.Fatalf("content = %s", raw)
	}
	want := base64.StdEncoding.EncodeToString([]byte("\x89PNG head"))
	if c[2].Source.Type != "base64" || c[2].Source.MediaType != "image/png" || c[2].Source.Data != want {
		t.Errorf("second image = %+v", c[2].Source)
	}
}

func TestOpenAISendsImagesAsDataURLs(t *testing.T) {
	c, err := newOpenAI(ProviderOpenAI, "sk-test", "http://localhost/v1")
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.(*openaiClient).params(imageRequest())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				ImageURL struct {
					URL string `json:"url"`
				} `json:"image_url"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	parts := body.Messages[0].Content
	if len(parts) != 3 || parts[0].Type != "text" || parts[0].Text != "Compare these." || parts[1].Type != "image_url" {
		t.Fatalf("content = %s", raw)
	}
	want := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("\x89PNG base"))
	if parts[1].ImageURL.URL != want {
		t.Errorf("image url = %q", parts[1].ImageURL.URL)
	}
}

func TestATextOnlyOpenAIMessageStaysAString(t *testing.T) {
	c, err := newOpenAI(ProviderOpenAI, "sk-test", "http://localhost/v1")
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.(*openaiClient).params(Request{Model: "m", MaxTokens: 10, Messages: []Message{{Role: RoleUser, Text: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(p)
	if !strings.Contains(string(raw), `"content":"hi"`) {
		t.Errorf("a text message is sent as a plain string, as servers without image support expect: %s", raw)
	}
}

func TestAnImageNeedsAKnownMediaType(t *testing.T) {
	req := imageRequest()
	req.Messages[0].Images[0].MediaType = "image/svg+xml"
	if _, err := anthropicParams(req); err == nil {
		t.Error("anthropic: an svg image must be refused")
	}
	c, err := newOpenAI(ProviderOpenAI, "sk-test", "http://localhost/v1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.(*openaiClient).params(req); err == nil {
		t.Error("openai: an svg image must be refused")
	}
}
