package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseAndValidateTriage(t *testing.T) {
	raw := "```json\n{\"intent\":\"unknown_x\",\"priority\":9,\"confidence\":1.5,\"summary\":\"Test\",\"needs_reply\":true}\n```"
	res, err := ParseAndValidateTriage(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Intent != "other" {
		t.Fatalf("expected invalid intent clamped to other, got %q", res.Intent)
	}
	if res.Priority != 5 || res.Confidence != 1.0 {
		t.Fatalf("expected clamped priority=5 confidence=1.0, got %d %f", res.Priority, res.Confidence)
	}
}

func TestOpenAICompatProviderTriage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		resp := chatCompletionResp{}
		resp.Choices = append(resp.Choices, struct {
			Message chatMessage `json:"message"`
		}{
			Message: chatMessage{Role: "assistant", Content: `{"intent":"meeting_request","priority":4,"urgency":"high","confidence":0.88,"summary":"Sync call","needs_reply":true}`},
		})
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	p := NewOpenAICompatProvider(srv.URL, "test-key", "gemma3:4b", "gemma3:4b", 5*time.Second)
	res, err := p.Triage(context.Background(), "t1", "can we meet tomorrow?")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Intent != "meeting_request" || res.Priority != 4 {
		t.Fatalf("unexpected triage result: %+v", res)
	}
}
