package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/calendar"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/config"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/gmail"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/llm"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/nexus"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/policy"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/processor"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/store"
)

func TestAPIKeyAuthAndSyncFlow(t *testing.T) {
	cfg := config.Config{
		NexusTenantID:      "00000000-0000-0000-0000-000000000001",
		NexusMailChannelID: "mail-assistant",
		UserEmail:          "rajat@company.example",
		UserTimezone:       "UTC",
		WorkStartHour:      9,
		WorkEndHour:        17,
		ActionMode:         "draft",
		MailProvider:       "mock",
		LLMProvider:        "mock",
		RAGProvider:        "local",
	}
	srv := &Server{
		APIKey: "secret-key",
		Proc: &processor.Processor{
			Cfg:       cfg,
			Mail:      gmail.NewMockMailClient(),
			Calendar:  calendar.MockCalendarClient{},
			LLM:       llm.MockProvider{},
			Store:     store.NewMemoryStore(),
			Publisher: nexus.NoopPublisher{},
			Policy:    policy.Engine{ActionMode: "draft"},
		},
	}
	h := srv.Handler()

	// Health stays open.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected /health 200, got %d", rec.Code)
	}

	// Sync without API key must be rejected.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/sync", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without key, got %d", rec.Code)
	}

	// Sync with API key succeeds.
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sync", nil)
	req.Header.Set("X-API-Key", "secret-key")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with key, got %d: %s", rec.Code, rec.Body.String())
	}

	var body struct {
		ProcessedCount int `json:"processed_count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.ProcessedCount != 4 {
		t.Fatalf("expected 4 processed messages, got %d", body.ProcessedCount)
	}
}
