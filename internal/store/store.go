package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store abstracts thread, message, draft, and audit persistence across MemoryStore and PostgresStore (RLS).
type Store interface {
	HasProcessedMessage(ctx context.Context, tenantID, externalMsgID string) (bool, error)
	SaveThread(ctx context.Context, thread domain.EmailThread) (domain.EmailThread, error)
	SaveMessage(ctx context.Context, tenantID, threadID string, msg domain.EmailMessage) error
	SaveDraft(ctx context.Context, draft domain.Draft) (domain.Draft, error)
	GetDraft(ctx context.Context, tenantID, draftID string) (domain.Draft, error)
	UpdateDraftStatus(ctx context.Context, tenantID, draftID, status string, editedBody *string, sentAt *time.Time) (domain.Draft, error)
	ListThreads(ctx context.Context, tenantID string, limit int) ([]domain.EmailThread, error)
	GetThreadDetail(ctx context.Context, tenantID, threadID string) (domain.ThreadDetail, error)
	AppendAudit(ctx context.Context, entry domain.AuditEntry) error
	BuildDigest(ctx context.Context, tenantID string) (domain.DigestReport, error)
	Close()
}

// MemoryStore is a concurrency-safe in-memory store for tests and zero-dependency demo mode.
type MemoryStore struct {
	mu           sync.RWMutex
	processed    map[string]bool
	threads      map[string]domain.EmailThread
	threadsByExt map[string]string
	messages     map[string][]domain.EmailMessage
	drafts       map[string]domain.Draft
	audits       []domain.AuditEntry
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		processed:    make(map[string]bool),
		threads:      make(map[string]domain.EmailThread),
		threadsByExt: make(map[string]string),
		messages:     make(map[string][]domain.EmailMessage),
		drafts:       make(map[string]domain.Draft),
	}
}

func (s *MemoryStore) HasProcessedMessage(_ context.Context, tenantID, externalMsgID string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.processed[tenantID+":"+externalMsgID], nil
}

func (s *MemoryStore) SaveThread(_ context.Context, thread domain.EmailThread) (domain.EmailThread, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	extKey := thread.TenantID + ":" + thread.ExternalThreadID
	if existingID, ok := s.threadsByExt[extKey]; ok {
		thread.ID = existingID
		thread.CreatedAt = s.threads[existingID].CreatedAt
	} else if thread.ID == "" {
		thread.ID = uuid.NewString()
		thread.CreatedAt = now
	}
	thread.UpdatedAt = now
	if thread.LastMessageAt.IsZero() {
		thread.LastMessageAt = now
	}
	s.threads[thread.ID] = thread
	s.threadsByExt[extKey] = thread.ID
	return thread, nil
}

func (s *MemoryStore) SaveMessage(_ context.Context, tenantID, threadID string, msg domain.EmailMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.processed[tenantID+":"+msg.ID] = true
	s.messages[threadID] = append(s.messages[threadID], msg)
	return nil
}

func (s *MemoryStore) SaveDraft(_ context.Context, draft domain.Draft) (domain.Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	if draft.ID == "" {
		draft.ID = uuid.NewString()
	}
	if draft.CreatedAt.IsZero() {
		draft.CreatedAt = now
	}
	draft.UpdatedAt = now
	s.drafts[draft.ID] = draft
	return draft, nil
}

func (s *MemoryStore) GetDraft(_ context.Context, tenantID, draftID string) (domain.Draft, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.drafts[draftID]
	if !ok || d.TenantID != tenantID {
		return domain.Draft{}, fmt.Errorf("draft %s not found", draftID)
	}
	return d, nil
}

func (s *MemoryStore) UpdateDraftStatus(_ context.Context, tenantID, draftID, status string, editedBody *string, sentAt *time.Time) (domain.Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.drafts[draftID]
	if !ok || d.TenantID != tenantID {
		return domain.Draft{}, fmt.Errorf("draft %s not found", draftID)
	}
	d.Status = status
	if editedBody != nil {
		d.Body = *editedBody
	}
	if sentAt != nil {
		d.SentAt = sentAt
	}
	d.UpdatedAt = time.Now().UTC()
	s.drafts[draftID] = d
	return d, nil
}

func (s *MemoryStore) ListThreads(_ context.Context, tenantID string, limit int) ([]domain.EmailThread, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []domain.EmailThread
	for _, th := range s.threads {
		if th.TenantID == tenantID {
			out = append(out, th)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].LastMessageAt.After(out[j].LastMessageAt)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *MemoryStore) GetThreadDetail(_ context.Context, tenantID, threadID string) (domain.ThreadDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	th, ok := s.threads[threadID]
	if !ok || th.TenantID != tenantID {
		return domain.ThreadDetail{}, fmt.Errorf("thread %s not found", threadID)
	}
	detail := domain.ThreadDetail{
		Thread:   th,
		Messages: append([]domain.EmailMessage(nil), s.messages[threadID]...),
	}
	var latest *domain.Draft
	for _, d := range s.drafts {
		if d.TenantID == tenantID && d.ThreadID == threadID {
			dc := d
			if latest == nil || dc.UpdatedAt.After(latest.UpdatedAt) {
				latest = &dc
			}
		}
	}
	detail.LatestDraft = latest
	return detail, nil
}

func (s *MemoryStore) AppendAudit(_ context.Context, entry domain.AuditEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	s.audits = append(s.audits, entry)
	return nil
}

func (s *MemoryStore) BuildDigest(_ context.Context, tenantID string) (domain.DigestReport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	report := domain.DigestReport{GeneratedAt: time.Now().UTC()}
	for _, th := range s.threads {
		if th.TenantID != tenantID {
			continue
		}
		report.TotalProcessed++
		if th.Priority >= 4 {
			report.HighPriorityCount++
			report.Highlights = append(report.Highlights, th)
		}
	}
	for _, d := range s.drafts {
		if d.TenantID == tenantID && (d.Status == domain.DraftStatusPendingApproval || d.Status == domain.DraftStatusNeedsReview || d.Status == domain.DraftStatusDrafted) {
			report.AwaitingApproval++
		}
	}
	for _, a := range s.audits {
		if a.TenantID == tenantID && a.EventType == "prompt_injection_flagged" {
			report.BlockedInjections++
		}
	}
	return report, nil
}

func (s *MemoryStore) Close() {}

// PostgresStore persists mail state in PostgreSQL using Nexus-chat's tenant RLS convention:
// SET LOCAL app.tenant_id via set_config('app.tenant_id', $1, true) inside every transaction.
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

func (p *PostgresStore) withTenantTx(ctx context.Context, tenantID string, fn func(tx pgx.Tx) error) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID); err != nil {
		return fmt.Errorf("set RLS tenant context: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *PostgresStore) HasProcessedMessage(ctx context.Context, tenantID, externalMsgID string) (bool, error) {
	var exists bool
	err := p.withTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM mail_messages WHERE external_message_id = $1)`, externalMsgID).Scan(&exists)
	})
	return exists, err
}

func (p *PostgresStore) SaveThread(ctx context.Context, thread domain.EmailThread) (domain.EmailThread, error) {
	err := p.withTenantTx(ctx, thread.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO mail_threads (tenant_id, external_thread_id, subject, summary, status, priority, intent, needs_reply, last_message_at)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (tenant_id, external_thread_id) DO UPDATE SET
				summary = EXCLUDED.summary,
				status = EXCLUDED.status,
				priority = EXCLUDED.priority,
				intent = EXCLUDED.intent,
				needs_reply = EXCLUDED.needs_reply,
				last_message_at = EXCLUDED.last_message_at,
				updated_at = NOW()
			RETURNING id::text, created_at, updated_at
		`, thread.TenantID, thread.ExternalThreadID, thread.Subject, thread.Summary, thread.Status, thread.Priority, thread.Intent, thread.NeedsReply, thread.LastMessageAt).
			Scan(&thread.ID, &thread.CreatedAt, &thread.UpdatedAt)
	})
	return thread, err
}

func (p *PostgresStore) SaveMessage(ctx context.Context, tenantID, threadID string, msg domain.EmailMessage) error {
	attachmentsJSON, _ := json.Marshal(msg.Attachments)
	headersJSON, _ := json.Marshal(msg.Headers)
	return p.withTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO mail_messages (tenant_id, thread_id, external_message_id, rfc_message_id, from_addr, reply_to, to_addr, subject, body_text, attachments_json, headers_json, direction, received_at)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12, $13)
			ON CONFLICT (tenant_id, external_message_id) DO NOTHING
		`, tenantID, threadID, msg.ID, msg.RFCMessageID, msg.From, msg.ReplyTo, msg.To, msg.Subject, msg.BodyText, attachmentsJSON, headersJSON, msg.Direction, msg.ReceivedAt)
		return err
	})
}

func (p *PostgresStore) SaveDraft(ctx context.Context, draft domain.Draft) (domain.Draft, error) {
	citationsJSON, _ := json.Marshal(draft.Citations)
	slotsJSON, _ := json.Marshal(draft.CalendarSlots)
	err := p.withTenantTx(ctx, draft.TenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO mail_drafts (tenant_id, thread_id, gmail_draft_id, recipient, subject, in_reply_to, body, tone, confidence, rag_citations_json, calendar_slots_json, a2ui_card, status)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12, $13)
			RETURNING id::text, created_at, updated_at
		`, draft.TenantID, draft.ThreadID, draft.GmailDraftID, draft.Recipient, draft.Subject, draft.InReplyTo, draft.Body, draft.Tone, draft.Confidence, citationsJSON, slotsJSON, draft.A2UICard, draft.Status).
			Scan(&draft.ID, &draft.CreatedAt, &draft.UpdatedAt)
	})
	return draft, err
}

func (p *PostgresStore) GetDraft(ctx context.Context, tenantID, draftID string) (domain.Draft, error) {
	var d domain.Draft
	var citationsJSON, slotsJSON []byte
	err := p.withTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, thread_id::text, gmail_draft_id, recipient, subject, in_reply_to, body, tone, confidence, rag_citations_json, calendar_slots_json, a2ui_card, status, created_at, updated_at, sent_at
			FROM mail_drafts WHERE id = $1::uuid
		`, draftID).Scan(&d.ID, &d.TenantID, &d.ThreadID, &d.GmailDraftID, &d.Recipient, &d.Subject, &d.InReplyTo, &d.Body, &d.Tone, &d.Confidence, &citationsJSON, &slotsJSON, &d.A2UICard, &d.Status, &d.CreatedAt, &d.UpdatedAt, &d.SentAt)
	})
	_ = json.Unmarshal(citationsJSON, &d.Citations)
	_ = json.Unmarshal(slotsJSON, &d.CalendarSlots)
	return d, err
}

func (p *PostgresStore) UpdateDraftStatus(ctx context.Context, tenantID, draftID, status string, editedBody *string, sentAt *time.Time) (domain.Draft, error) {
	err := p.withTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `
			UPDATE mail_drafts
			SET status = $2,
			    body = COALESCE($3, body),
			    sent_at = COALESCE($4, sent_at),
			    updated_at = NOW()
			WHERE id = $1::uuid
		`, draftID, status, editedBody, sentAt)
		return execErr
	})
	if err != nil {
		return domain.Draft{}, err
	}
	return p.GetDraft(ctx, tenantID, draftID)
}

func (p *PostgresStore) ListThreads(ctx context.Context, tenantID string, limit int) ([]domain.EmailThread, error) {
	if limit <= 0 {
		limit = 50
	}
	var out []domain.EmailThread
	err := p.withTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id::text, tenant_id::text, external_thread_id, subject, summary, status, priority, intent, needs_reply, last_message_at, created_at, updated_at
			FROM mail_threads
			ORDER BY priority DESC, last_message_at DESC
			LIMIT $1
		`, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var th domain.EmailThread
			if err := rows.Scan(&th.ID, &th.TenantID, &th.ExternalThreadID, &th.Subject, &th.Summary, &th.Status, &th.Priority, &th.Intent, &th.NeedsReply, &th.LastMessageAt, &th.CreatedAt, &th.UpdatedAt); err != nil {
				return err
			}
			out = append(out, th)
		}
		return rows.Err()
	})
	return out, err
}

func (p *PostgresStore) GetThreadDetail(ctx context.Context, tenantID, threadID string) (domain.ThreadDetail, error) {
	var detail domain.ThreadDetail
	err := p.withTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, external_thread_id, subject, summary, status, priority, intent, needs_reply, last_message_at, created_at, updated_at
			FROM mail_threads WHERE id = $1::uuid
		`, threadID).Scan(&detail.Thread.ID, &detail.Thread.TenantID, &detail.Thread.ExternalThreadID, &detail.Thread.Subject, &detail.Thread.Summary, &detail.Thread.Status, &detail.Thread.Priority, &detail.Thread.Intent, &detail.Thread.NeedsReply, &detail.Thread.LastMessageAt, &detail.Thread.CreatedAt, &detail.Thread.UpdatedAt); err != nil {
			return err
		}

		rows, err := tx.Query(ctx, `
			SELECT external_message_id, rfc_message_id, from_addr, reply_to, to_addr, subject, body_text, direction, received_at
			FROM mail_messages WHERE thread_id = $1::uuid ORDER BY received_at ASC
		`, threadID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var msg domain.EmailMessage
			msg.ThreadID = threadID
			if err := rows.Scan(&msg.ID, &msg.RFCMessageID, &msg.From, &msg.ReplyTo, &msg.To, &msg.Subject, &msg.BodyText, &msg.Direction, &msg.ReceivedAt); err != nil {
				return err
			}
			detail.Messages = append(detail.Messages, msg)
		}
		var d domain.Draft
		var citationsJSON, slotsJSON []byte
		dErr := tx.QueryRow(ctx, `
			SELECT id::text, tenant_id::text, thread_id::text, gmail_draft_id, recipient, subject, in_reply_to, body, tone, confidence, rag_citations_json, calendar_slots_json, a2ui_card, status, created_at, updated_at, sent_at
			FROM mail_drafts WHERE thread_id = $1::uuid ORDER BY created_at DESC LIMIT 1
		`, threadID).Scan(&d.ID, &d.TenantID, &d.ThreadID, &d.GmailDraftID, &d.Recipient, &d.Subject, &d.InReplyTo, &d.Body, &d.Tone, &d.Confidence, &citationsJSON, &slotsJSON, &d.A2UICard, &d.Status, &d.CreatedAt, &d.UpdatedAt, &d.SentAt)
		if dErr == nil {
			_ = json.Unmarshal(citationsJSON, &d.Citations)
			_ = json.Unmarshal(slotsJSON, &d.CalendarSlots)
			detail.LatestDraft = &d
		}
		return nil
	})
	return detail, err
}

func (p *PostgresStore) AppendAudit(ctx context.Context, entry domain.AuditEntry) error {
	metaJSON, _ := json.Marshal(entry.Metadata)
	return p.withTenantTx(ctx, entry.TenantID, func(tx pgx.Tx) error {
		var thID *string
		if entry.ThreadID != "" {
			thID = &entry.ThreadID
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO mail_audit_log (tenant_id, thread_id, external_message_id, event_type, action, reason, metadata_json)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::jsonb)
		`, entry.TenantID, thID, entry.ExternalMessageID, entry.EventType, entry.Action, entry.Reason, metaJSON)
		return err
	})
}

func (p *PostgresStore) BuildDigest(ctx context.Context, tenantID string) (domain.DigestReport, error) {
	report := domain.DigestReport{GeneratedAt: time.Now().UTC()}
	err := p.withTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM mail_threads`).Scan(&report.TotalProcessed)
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM mail_threads WHERE priority >= 4`).Scan(&report.HighPriorityCount)
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM mail_drafts WHERE status IN ('pending_approval','needs_review','drafted')`).Scan(&report.AwaitingApproval)
		_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM mail_audit_log WHERE event_type = 'prompt_injection_flagged'`).Scan(&report.BlockedInjections)
		return nil
	})
	if err != nil {
		return report, err
	}
	threads, err := p.ListThreads(ctx, tenantID, 5)
	if err == nil {
		for _, th := range threads {
			if th.Priority >= 4 {
				report.Highlights = append(report.Highlights, th)
			}
		}
	}
	return report, nil
}

func (p *PostgresStore) Close() {
	p.pool.Close()
}
