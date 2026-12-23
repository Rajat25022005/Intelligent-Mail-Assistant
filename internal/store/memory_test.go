package store

import (
	"context"
	"testing"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
)

func TestMemoryStoreTenantIsolationAndDigest(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()

	th1, err := s.SaveThread(ctx, domain.EmailThread{
		TenantID:         "tenant-a",
		ExternalThreadID: "ext-1",
		Subject:          "Urgent sync",
		Priority:         5,
		Intent:           domain.IntentMeetingRequest,
		NeedsReply:       true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveDraft(ctx, domain.Draft{
		TenantID: "tenant-a",
		ThreadID: th1.ID,
		Body:     "Sure!",
		Status:   domain.DraftStatusPendingApproval,
	}); err != nil {
		t.Fatal(err)
	}

	bThreads, err := s.ListThreads(ctx, "tenant-b", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(bThreads) != 0 {
		t.Fatalf("expected tenant isolation, tenant-b saw %d threads", len(bThreads))
	}

	digest, err := s.BuildDigest(ctx, "tenant-a")
	if err != nil {
		t.Fatal(err)
	}
	if digest.TotalProcessed != 1 || digest.HighPriorityCount != 1 || digest.AwaitingApproval != 1 {
		t.Fatalf("unexpected digest: %+v", digest)
	}
}
