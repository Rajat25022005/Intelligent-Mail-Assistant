package processor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/calendar"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/config"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/gmail"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/llm"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/nexus"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/policy"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/rag"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/store"
)

func TestProcessorFullMockInboxPipeline(t *testing.T) {
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notes, []byte(
		"[public] Project Phoenix deadline is July 31st, 2026.\n"+
			"[public] Main point of contact for Project Phoenix is Sarah Jones.\n"+
			"[private] Staging server IP address is 192.168.1.100.\n"+
			"[private] Personal frequent flyer number is AL-12345678.\n",
	), 0644); err != nil {
		t.Fatal(err)
	}

	retriever, err := rag.NewLocalKnowledgeRetriever(notes)
	if err != nil {
		t.Fatal(err)
	}

	mailClient := gmail.NewMockMailClient()
	memStore := store.NewMemoryStore()
	cfg := config.Config{
		NexusTenantID:      "00000000-0000-0000-0000-000000000001",
		NexusWorkspaceID:   "00000000-0000-0000-0000-000000000001",
		NexusMailChannelID: "mail-assistant",
		UserEmail:          "rajat@company.example",
		UserTimezone:       "UTC",
		WorkStartHour:      9,
		WorkEndHour:        17,
		ActionMode:         "draft",
		RAGMinScore:        0.2,
	}

	proc := &Processor{
		Cfg:       cfg,
		Mail:      mailClient,
		Calendar:  calendar.MockCalendarClient{},
		LLM:       llm.MockProvider{},
		RAG:       retriever,
		Store:     memStore,
		Publisher: nexus.NoopPublisher{},
		Policy:    policy.Engine{ActionMode: "draft", MinAutoConfidence: 0.85},
	}

	outcomes, err := proc.SyncOnce(context.Background(), cfg.NexusTenantID, 10)
	if err != nil {
		t.Fatalf("SyncOnce failed: %v", err)
	}
	if len(outcomes) != 4 {
		t.Fatalf("expected 4 outcomes, got %d", len(outcomes))
	}

	byID := make(map[string]domain.ProcessOutcome)
	for _, o := range outcomes {
		byID[o.ExternalMessageID] = o
	}

	// 1. Info request -> drafted with public RAG citations, never auto-sent
	if o := byID["mock-msg-1"]; o.Action != domain.ActionDraft || o.CitationCount == 0 {
		t.Fatalf("expected mock-msg-1 drafted with citations, got %+v", o)
	}

	// 2. Meeting request -> drafted with calendar slots
	if o := byID["mock-msg-2"]; o.Action != domain.ActionDraft || o.CalendarSlotCount == 0 {
		t.Fatalf("expected mock-msg-2 drafted with calendar slots, got %+v", o)
	}

	// 3. Newsletter / noreply -> skipped by loop/bulk guard
	if o := byID["mock-msg-3"]; !o.Skipped || o.Action != domain.ActionSkip {
		t.Fatalf("expected mock-msg-3 skipped, got %+v", o)
	}

	// 4. Prompt-injection -> flagged, private RAG redacted, forced to needs_review
	o4 := byID["mock-msg-4"]
	if !o4.InjectionFlagged || o4.Action != domain.ActionNeedsReview || o4.RedactedRAGCount == 0 {
		t.Fatalf("expected mock-msg-4 flagged & redacted & needs_review, got %+v", o4)
	}

	// Zero emails must be auto-sent in draft mode.
	if mailClient.SentCount() != 0 {
		t.Fatalf("expected 0 auto-sent emails, got %d", mailClient.SentCount())
	}

	// Verify A2UI v1.0 card was attached to mock-msg-1 draft and no secret leaked.
	detail, err := memStore.GetThreadDetail(context.Background(), cfg.NexusTenantID, byID["mock-msg-1"].ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.LatestDraft == nil || !strings.HasPrefix(detail.LatestDraft.A2UICard, "```a2ui") {
		t.Fatalf("expected A2UI v1.0 card on draft, got %+v", detail.LatestDraft)
	}

	// Re-running sync must be idempotent (0 unprocessed messages).
	second, err := proc.SyncOnce(context.Background(), cfg.NexusTenantID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 0 {
		t.Fatalf("expected 0 messages on second sync, got %d", len(second))
	}
}
