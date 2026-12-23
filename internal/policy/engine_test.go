package policy

import (
	"testing"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
)

func TestPolicyEngine(t *testing.T) {
	eng := Engine{
		ActionMode:        "auto",
		MinAutoConfidence: 0.85,
		Allowlist:         []string{"trusted.io", "boss@company.com"},
	}
	goodTriage := domain.TriageResult{
		Intent:     domain.IntentInformationRequest,
		Confidence: 0.92,
		NeedsReply: true,
	}

	// Injection always forces manual review even in auto mode for allowlisted senders.
	dec := eng.Decide(domain.EmailMessage{From: "boss@company.com"}, goodTriage, true, 0)
	if dec.Action != domain.ActionNeedsReview {
		t.Fatalf("expected needs_review on injection, got %s", dec.Action)
	}

	// Redacted private RAG also forces manual review.
	dec = eng.Decide(domain.EmailMessage{From: "alice@trusted.io"}, goodTriage, false, 1)
	if dec.Action != domain.ActionNeedsReview {
		t.Fatalf("expected needs_review when private RAG redacted, got %s", dec.Action)
	}

	// Allowlisted high-confidence clean email can auto-send.
	dec = eng.Decide(domain.EmailMessage{From: "Alice <alice@trusted.io>"}, goodTriage, false, 0)
	if dec.Action != domain.ActionAutoSend {
		t.Fatalf("expected auto_send for allowlisted high-confidence mail, got %s", dec.Action)
	}

	// Non-allowlisted sender falls back to draft.
	dec = eng.Decide(domain.EmailMessage{From: "stranger@other.org"}, goodTriage, false, 0)
	if dec.Action != domain.ActionDraft {
		t.Fatalf("expected fallback draft for non-allowlisted sender, got %s", dec.Action)
	}

	// Default draft mode never auto-sends.
	draftOnly := Engine{ActionMode: "draft", MinAutoConfidence: 0.5, Allowlist: []string{"trusted.io"}}
	dec = draftOnly.Decide(domain.EmailMessage{From: "alice@trusted.io"}, goodTriage, false, 0)
	if dec.Action != domain.ActionDraft {
		t.Fatalf("expected draft in draft mode, got %s", dec.Action)
	}

	// Spam skips.
	dec = eng.Decide(domain.EmailMessage{From: "spam@spam.io"}, domain.TriageResult{Intent: domain.IntentSpam, NeedsReply: false}, false, 0)
	if dec.Action != domain.ActionSkip {
		t.Fatalf("expected skip for spam, got %s", dec.Action)
	}
}
