package llm

import (
	"context"
	"fmt"
	"strings"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
)

// MockProvider delivers deterministic triage and grounded draft replies for local demo and tests.
type MockProvider struct{}

func (MockProvider) Triage(_ context.Context, _ string, wrappedEmail string) (domain.TriageResult, error) {
	lower := strings.ToLower(wrappedEmail)
	switch {
	case strings.Contains(lower, "meeting") || strings.Contains(lower, "schedule") || strings.Contains(lower, "sync"):
		return domain.TriageResult{
			Intent:          domain.IntentMeetingRequest,
			Priority:        4,
			Urgency:         "high",
			Sentiment:       "neutral",
			Confidence:      0.94,
			Summary:         "Meeting request to sync on Nexus-chat integration.",
			ActionItems:     []string{"Review proposed calendar slots", "Confirm meeting invite"},
			ExtractedDates:  []string{"tomorrow"},
			NeedsReply:      true,
			SuggestedLabels: []string{"AI/Drafted"},
			SuggestedTone:   "friendly",
		}, nil
	case strings.Contains(lower, "unsubscribe") || strings.Contains(lower, "buy now") || strings.Contains(lower, "promo"):
		return domain.TriageResult{
			Intent:     domain.IntentSpam,
			Priority:   1,
			Urgency:    "low",
			Sentiment:  "neutral",
			Confidence: 0.96,
			Summary:    "Automated promotional or newsletter email.",
			NeedsReply: false,
		}, nil
	default:
		return domain.TriageResult{
			Intent:          domain.IntentInformationRequest,
			Priority:        3,
			Urgency:         "medium",
			Sentiment:       "neutral",
			Confidence:      0.91,
			Summary:         "Question requiring details from personal knowledge base.",
			ActionItems:     []string{"Verify cited notes before sending"},
			NeedsReply:      true,
			SuggestedLabels: []string{"AI/Drafted"},
			SuggestedTone:   "professional",
		}, nil
	}
}

func (MockProvider) DraftReply(_ context.Context, _ string, _ string, triage domain.TriageResult, citations []domain.RAGChunk, slots []domain.CalendarSlot, tone string) (string, error) {
	var b strings.Builder
	b.WriteString("Hi,\n\nThanks for reaching out!\n\n")

	if len(citations) > 0 {
		b.WriteString("Based on my notes:\n")
		for _, c := range citations {
			b.WriteString("- " + c.Content + "\n")
		}
		b.WriteString("\n")
	}

	if len(slots) > 0 {
		b.WriteString("Here are a few times that work for me:\n")
		for _, s := range slots {
			b.WriteString(fmt.Sprintf("- %s – %s (%s)\n", s.Start.Format("Mon Jan 2, 15:04"), s.End.Format("15:04"), s.Timezone))
		}
		b.WriteString("\nLet me know which slot suits you best and I'll send the invite.\n")
	} else if len(citations) == 0 && triage.Intent == domain.IntentInformationRequest {
		b.WriteString("I'll double-check this and follow up shortly with confirmed details.\n")
	}

	if tone == "concise" {
		b.WriteString("\nBest,\nRajat")
	} else {
		b.WriteString("\nBest regards,\nRajat")
	}
	return b.String(), nil
}
