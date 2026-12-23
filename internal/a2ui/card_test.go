package a2ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
)

func TestBuildMailCardBlockValidV1JSONL(t *testing.T) {
	block := BuildMailCardBlock(
		"mail-draft-1",
		domain.EmailMessage{From: "sarah@partner.example", Subject: "Project Phoenix"},
		domain.TriageResult{Intent: domain.IntentInformationRequest, Priority: 4, Confidence: 0.91, Summary: "Asked about deadline."},
		domain.Draft{ID: "draft-1", ThreadID: "thread-1", Body: "Deadline is July 31st."},
		domain.PolicyDecision{Action: domain.ActionDraft, Reason: "draft_first_safety_policy"},
	)

	if !strings.HasPrefix(block, "```a2ui\n") || !strings.HasSuffix(block, "\n```") {
		t.Fatalf("expected fenced a2ui block, got:\n%s", block)
	}

	inner := strings.TrimSuffix(strings.TrimPrefix(block, "```a2ui\n"), "\n```")
	lines := strings.Split(inner, "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 JSONL envelopes, got %d", len(lines))
	}
	for i, line := range lines {
		var env map[string]any
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			t.Fatalf("line %d is invalid JSON: %v", i, err)
		}
		if env["version"] != "1.0" {
			t.Fatalf("line %d expected version 1.0, got %v", i, env["version"])
		}
	}
}
