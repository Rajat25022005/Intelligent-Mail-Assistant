package a2ui

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
)

// BasicCatalogID matches client/src/lib/a2ui.ts in Rajat25022005/Nexus-chat.
const BasicCatalogID = "https://a2ui.org/specification/v1_0/catalogs/basic/catalog.json"

// BuildMailCardBlock formats an email triage + draft card as a fenced ```a2ui``` JSONL
// block compatible with Nexus-chat's A2UI v1.0 renderer (A2uiMessageBlock.tsx).
func BuildMailCardBlock(surfaceID string, msg domain.EmailMessage, triage domain.TriageResult, draft domain.Draft, decision domain.PolicyDecision) string {
	createSurface := map[string]any{
		"version": "1.0",
		"createSurface": map[string]any{
			"surfaceId": surfaceID,
			"catalogId": BasicCatalogID,
		},
	}

	components := []map[string]any{
		{
			"id":        "root",
			"component": "Card",
			"props": map[string]any{
				"title":    msg.Subject,
				"subtitle": fmt.Sprintf("From: %s | Priority P%d | %s", msg.From, triage.Priority, triage.Intent),
				"badge":    decision.Action,
			},
			"children": []string{"summary", "draft_preview", "actions"},
		},
		{
			"id":        "summary",
			"component": "Text",
			"props": map[string]any{
				"text": triage.Summary,
			},
		},
		{
			"id":        "draft_preview",
			"component": "Text",
			"props": map[string]any{
				"text": draft.Body,
			},
		},
		{
			"id":        "actions",
			"component": "Row",
			"children":  []string{"btn_approve", "btn_save", "btn_regen", "btn_dismiss"},
		},
		{"id": "btn_approve", "component": "Button", "props": map[string]any{"label": "Approve & Send", "action": "mail.approve_send", "draftId": draft.ID}},
		{"id": "btn_save", "component": "Button", "props": map[string]any{"label": "Save Draft", "action": "mail.save_draft", "draftId": draft.ID}},
		{"id": "btn_regen", "component": "Button", "props": map[string]any{"label": "Regenerate", "action": "mail.regenerate", "draftId": draft.ID}},
		{"id": "btn_dismiss", "component": "Button", "props": map[string]any{"label": "Dismiss", "action": "mail.dismiss", "draftId": draft.ID}},
	}

	updateComponents := map[string]any{
		"version": "1.0",
		"updateComponents": map[string]any{
			"surfaceId":  surfaceID,
			"components": components,
		},
	}

	updateDataModel := map[string]any{
		"version": "1.0",
		"updateDataModel": map[string]any{
			"surfaceId": surfaceID,
			"data": map[string]any{
				"draftId":       draft.ID,
				"threadId":      draft.ThreadID,
				"intent":        triage.Intent,
				"priority":      triage.Priority,
				"confidence":    triage.Confidence,
				"policyAction":  decision.Action,
				"policyReason":  decision.Reason,
				"citationCount": len(draft.Citations),
				"slotCount":     len(draft.CalendarSlots),
			},
		},
	}

	lines := []string{
		mustJSON(createSurface),
		mustJSON(updateComponents),
		mustJSON(updateDataModel),
	}
	return "```a2ui\n" + strings.Join(lines, "\n") + "\n```"
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
