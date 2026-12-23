package rag

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
)

func TestLocalKnowledgeRetrieverThresholdAndSensitivity(t *testing.T) {
	dir := t.TempDir()
	notes := filepath.Join(dir, "notes.txt")
	content := "[public] Project Phoenix deadline is July 31st 2026.\n[private] Staging server IP is 192.168.1.100.\n"
	if err := os.WriteFile(notes, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	r, err := NewLocalKnowledgeRetriever(notes)
	if err != nil {
		t.Fatal(err)
	}

	hits, err := r.Retrieve(context.Background(), RetrieveRequest{
		Query:    "What is the Project Phoenix deadline?",
		TopK:     3,
		MinScore: 0.25,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].Sensitivity != domain.SensitivityPublic {
		t.Fatalf("expected 1 public hit for Phoenix, got %+v", hits)
	}

	// Unrelated query must return zero chunks thanks to MinScore filtering.
	irrelevant, err := r.Retrieve(context.Background(), RetrieveRequest{
		Query:    "quantum baking recipes sourdough",
		TopK:     3,
		MinScore: 0.25,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(irrelevant) != 0 {
		t.Fatalf("expected 0 hits for unrelated query, got %+v", irrelevant)
	}
}
