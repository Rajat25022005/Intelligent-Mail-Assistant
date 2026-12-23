package processor

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/a2ui"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/calendar"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/config"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/gmail"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/llm"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/nexus"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/policy"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/rag"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/safety"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/store"
)

// Processor executes the unified email triage, safety, RAG, Calendar, drafting,
// persistence, and Nexus-chat event pipeline for both HTTP API and worker entrypoints.
type Processor struct {
	Cfg       config.Config
	Mail      gmail.MailClient
	Calendar  calendar.Client
	LLM       llm.Provider
	RAG       rag.Retriever
	Store     store.Store
	Publisher nexus.EventPublisher
	Policy    policy.Engine
}

// SyncOnce fetches unprocessed emails and processes each through the unified pipeline.
func (p *Processor) SyncOnce(ctx context.Context, tenantID string, maxMessages int64) ([]domain.ProcessOutcome, error) {
	if tenantID == "" {
		tenantID = p.Cfg.NexusTenantID
	}
	ids, err := p.Mail.ListUnprocessed(ctx, maxMessages)
	if err != nil {
		return nil, err
	}
	outcomes := make([]domain.ProcessOutcome, 0, len(ids))
	for _, id := range ids {
		msg, err := p.Mail.GetMessage(ctx, id)
		if err != nil {
			outcomes = append(outcomes, domain.ProcessOutcome{
				ExternalMessageID: id,
				Action:            "error",
				Reason:            err.Error(),
			})
			continue
		}
		outcome, err := p.ProcessMessage(ctx, tenantID, msg)
		if err != nil {
			outcomes = append(outcomes, domain.ProcessOutcome{
				ExternalMessageID: id,
				Subject:           msg.Subject,
				From:              msg.From,
				Action:            "error",
				Reason:            err.Error(),
			})
			continue
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes, nil
}

// ProcessMessage handles one normalized email end-to-end.
func (p *Processor) ProcessMessage(ctx context.Context, tenantID string, msg domain.EmailMessage) (domain.ProcessOutcome, error) {
	if tenantID == "" {
		tenantID = p.Cfg.NexusTenantID
	}
	outcome := domain.ProcessOutcome{
		ExternalMessageID: msg.ID,
		Subject:           msg.Subject,
		From:              msg.From,
	}

	// 1. Idempotency check
	seen, err := p.Store.HasProcessedMessage(ctx, tenantID, msg.ID)
	if err != nil {
		return outcome, err
	}
	if seen {
		outcome.Action = domain.ActionSkip
		outcome.Reason = "already_processed"
		outcome.Skipped = true
		return outcome, nil
	}

	// 2. Loop & bulk mail guard
	if skip, reason := safety.CheckLoopAndBulk(msg, p.Cfg.UserEmail); skip {
		_ = p.Mail.ApplyLabel(ctx, msg.ID, "AI/Processed")
		_ = p.Store.AppendAudit(ctx, domain.AuditEntry{
			TenantID:          tenantID,
			ExternalMessageID: msg.ID,
			EventType:         "loop_or_bulk_skipped",
			Action:            domain.ActionSkip,
			Reason:            reason,
		})
		outcome.Action = domain.ActionSkip
		outcome.Reason = reason
		outcome.Skipped = true
		return outcome, nil
	}

	// 3. Prompt-injection detection & untrusted delimiters
	combined := msg.Subject + "\n" + msg.BodyText
	injectionFlagged, injectionMatches := safety.DetectPromptInjection(combined)
	wrapped := safety.WrapUntrustedEmail(msg.Subject, msg.From, msg.BodyText)

	if injectionFlagged {
		_ = p.Store.AppendAudit(ctx, domain.AuditEntry{
			TenantID:          tenantID,
			ExternalMessageID: msg.ID,
			EventType:         "prompt_injection_flagged",
			Action:            domain.ActionNeedsReview,
			Reason:            strings.Join(injectionMatches, ","),
		})
	}

	// 4. Structured LLM triage
	triage, err := p.LLM.Triage(ctx, tenantID, wrapped)
	if err != nil {
		return outcome, fmt.Errorf("triage email %s: %w", msg.ID, err)
	}
	outcome.Intent = triage.Intent
	outcome.Priority = triage.Priority
	outcome.InjectionFlagged = injectionFlagged
	outcome.InjectionMatches = injectionMatches

	// 5. Persist thread and inbound message
	thread, err := p.Store.SaveThread(ctx, domain.EmailThread{
		TenantID:         tenantID,
		ExternalThreadID: msg.ThreadID,
		Subject:          msg.Subject,
		Summary:          triage.Summary,
		Status:           "open",
		Priority:         triage.Priority,
		Intent:           triage.Intent,
		NeedsReply:       triage.NeedsReply,
		LastMessageAt:    msg.ReceivedAt,
	})
	if err != nil {
		return outcome, err
	}
	outcome.ThreadID = thread.ID
	if err := p.Store.SaveMessage(ctx, tenantID, thread.ID, msg); err != nil {
		return outcome, err
	}

	// 6. Retrieve RAG context + enforce sensitivity ACLs for info/project emails
	var allowedChunks []domain.RAGChunk
	redactedCount := 0
	if p.RAG != nil && (triage.Intent == domain.IntentInformationRequest || triage.Intent == domain.IntentProjectUpdate) {
		rawChunks, ragErr := p.RAG.Retrieve(ctx, rag.RetrieveRequest{
			Query:       msg.Subject + "\n" + msg.BodyText,
			TenantID:    tenantID,
			WorkspaceID: p.Cfg.NexusWorkspaceID,
			GroupID:     "mail:" + tenantID,
			ChatID:      msg.ThreadID,
			TopK:        3,
			MinScore:    p.Cfg.RAGMinScore,
		})
		if ragErr == nil {
			isExternal := safety.IsExternalSender(msg.From, p.Cfg.UserEmail)
			allowedChunks, redactedCount = safety.FilterRAGByACL(rawChunks, isExternal, false)
		}
	}
	outcome.CitationCount = len(allowedChunks)
	outcome.RedactedRAGCount = redactedCount

	// 7. Find real Calendar slots for meeting requests
	var slots []domain.CalendarSlot
	if p.Calendar != nil && triage.Intent == domain.IntentMeetingRequest {
		tomorrow := time.Now().UTC().AddDate(0, 0, 1)
		if found, calErr := p.Calendar.FindAvailableSlots(ctx, tomorrow, 30*time.Minute, p.Cfg.UserTimezone, p.Cfg.WorkStartHour, p.Cfg.WorkEndHour); calErr == nil {
			slots = found
		}
	}
	outcome.CalendarSlotCount = len(slots)

	// 8. Evaluate policy decision BEFORE touching outbound mail
	decision := p.Policy.Decide(msg, triage, injectionFlagged, redactedCount)
	outcome.Action = decision.Action
	outcome.Reason = decision.Reason

	if decision.Action == domain.ActionSkip {
		_ = p.Mail.ApplyLabel(ctx, msg.ID, decision.Label)
		_ = p.publish(ctx, "mail.triaged", map[string]any{
			"threadId": thread.ID,
			"subject":  msg.Subject,
			"intent":   triage.Intent,
			"priority": triage.Priority,
			"action":   decision.Action,
		})
		outcome.Skipped = true
		return outcome, nil
	}

	// 9. Generate draft reply (grounded strictly in allowed chunks + slots)
	replyBody := ""
	if injectionFlagged {
		replyBody = "[Draft paused for manual review: prompt-injection attempt detected in incoming email. Please inspect the original message before replying.]"
	} else {
		generated, draftErr := p.LLM.DraftReply(ctx, tenantID, wrapped, triage, allowedChunks, slots, triage.SuggestedTone)
		if draftErr != nil {
			return outcome, fmt.Errorf("draft reply for %s: %w", msg.ID, draftErr)
		}
		replyBody = generated
	}

	recipient := msg.ReplyTo
	if strings.TrimSpace(recipient) == "" {
		recipient = gmail.ResolveReplyRecipient(msg.Headers)
	}
	if strings.TrimSpace(recipient) == "" {
		recipient = msg.From
	}
	replySubject := gmail.NormalizeReplySubject(msg.Subject)

	draft := domain.Draft{
		TenantID:      tenantID,
		ThreadID:      thread.ID,
		Recipient:     recipient,
		Subject:       replySubject,
		InReplyTo:     msg.RFCMessageID,
		Body:          replyBody,
		Tone:          triage.SuggestedTone,
		Confidence:    triage.Confidence,
		Status:        domain.DraftStatusPendingApproval,
		Citations:     allowedChunks,
		CalendarSlots: slots,
	}

	switch decision.Action {
	case domain.ActionAutoSend:
		if _, sendErr := p.Mail.SendReply(ctx, msg.ThreadID, recipient, msg.Subject, msg.RFCMessageID, msg.RFCMessageID, replyBody); sendErr != nil {
			return outcome, sendErr
		}
		now := time.Now().UTC()
		draft.Status = domain.DraftStatusSent
		draft.SentAt = &now
	case domain.ActionNeedsReview:
		draft.Status = domain.DraftStatusNeedsReview
	default:
		gmailDraftID, draftErr := p.Mail.CreateDraft(ctx, msg.ThreadID, recipient, msg.Subject, msg.RFCMessageID, msg.RFCMessageID, replyBody)
		if draftErr != nil {
			return outcome, draftErr
		}
		draft.GmailDraftID = gmailDraftID
		draft.Status = domain.DraftStatusDrafted
	}

	draft, err = p.Store.SaveDraft(ctx, draft)
	if err != nil {
		return outcome, err
	}
	draft.A2UICard = a2ui.BuildMailCardBlock("mail-"+draft.ID, msg, triage, draft, decision)
	if _, err := p.Store.SaveDraft(ctx, draft); err != nil {
		// In Postgres, persist updated card via explicit status update; MemoryStore updates in-place.
		_ = err
	}
	outcome.DraftID = draft.ID

	_ = p.Mail.ApplyLabel(ctx, msg.ID, decision.Label)
	_ = p.Store.AppendAudit(ctx, domain.AuditEntry{
		TenantID:          tenantID,
		ThreadID:          thread.ID,
		ExternalMessageID: msg.ID,
		EventType:         "email_processed",
		Action:            decision.Action,
		Reason:            decision.Reason,
		Metadata: map[string]any{
			"intent":            triage.Intent,
			"priority":          triage.Priority,
			"citation_count":    len(allowedChunks),
			"redacted_rag":      redactedCount,
			"calendar_slots":    len(slots),
			"injection_flagged": injectionFlagged,
		},
	})

	eventName := "mail.draft_ready"
	if decision.Action == domain.ActionAutoSend {
		eventName = "mail.sent"
	}
	_ = p.publish(ctx, eventName, map[string]any{
		"threadId":         thread.ID,
		"draftId":          draft.ID,
		"subject":          msg.Subject,
		"from":             msg.From,
		"intent":           triage.Intent,
		"priority":         triage.Priority,
		"summary":          triage.Summary,
		"action":           decision.Action,
		"reason":           decision.Reason,
		"injectionFlagged": injectionFlagged,
		"a2uiCard":         draft.A2UICard,
	})

	return outcome, nil
}

// ApproveDraft sends an approved draft in-thread and emits a mail.sent Nexus event.
func (p *Processor) ApproveDraft(ctx context.Context, tenantID, draftID, editedBody string) (domain.Draft, error) {
	draft, err := p.Store.GetDraft(ctx, tenantID, draftID)
	if err != nil {
		return domain.Draft{}, err
	}
	detail, err := p.Store.GetThreadDetail(ctx, tenantID, draft.ThreadID)
	if err != nil {
		return domain.Draft{}, err
	}

	body := draft.Body
	var editedPtr *string
	if strings.TrimSpace(editedBody) != "" {
		body = editedBody
		editedPtr = &editedBody
	}

	if _, err := p.Mail.SendReply(ctx, detail.Thread.ExternalThreadID, draft.Recipient, draft.Subject, draft.InReplyTo, draft.InReplyTo, body); err != nil {
		return domain.Draft{}, err
	}
	now := time.Now().UTC()
	updated, err := p.Store.UpdateDraftStatus(ctx, tenantID, draftID, domain.DraftStatusSent, editedPtr, &now)
	if err != nil {
		return domain.Draft{}, err
	}
	_ = p.Store.AppendAudit(ctx, domain.AuditEntry{
		TenantID:  tenantID,
		ThreadID:  draft.ThreadID,
		EventType: "draft_approved",
		Action:    domain.DraftStatusSent,
		Reason:    "approved_by_user",
	})
	_ = p.publish(ctx, "mail.sent", map[string]any{
		"draftId":  updated.ID,
		"threadId": updated.ThreadID,
		"to":       updated.Recipient,
		"subject":  updated.Subject,
	})
	return updated, nil
}

func (p *Processor) publish(ctx context.Context, event string, payload map[string]any) error {
	if p.Publisher == nil {
		return nil
	}
	return p.Publisher.Publish(ctx, "room:"+p.Cfg.NexusMailChannelID, event, payload)
}
