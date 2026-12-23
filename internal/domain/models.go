package domain

import "time"

// Intent values returned by email triage.
const (
	IntentMeetingRequest     = "meeting_request"
	IntentInformationRequest = "information_request"
	IntentProjectUpdate      = "project_update"
	IntentSpam               = "spam"
	IntentOther              = "other"
)

// Policy actions chosen by the policy engine.
const (
	ActionSkip        = "skip"
	ActionDraft       = "draft"
	ActionNeedsReview = "needs_review"
	ActionAutoSend    = "auto_send"
)

// Draft statuses persisted in the store.
const (
	DraftStatusPendingApproval = "pending_approval"
	DraftStatusDrafted         = "drafted"
	DraftStatusNeedsReview     = "needs_review"
	DraftStatusSent            = "sent"
	DraftStatusDismissed       = "dismissed"
)

// RAG sensitivity levels.
const (
	SensitivityPublic   = "public"
	SensitivityInternal = "internal"
	SensitivityPrivate  = "private"
)

// Attachment captures metadata for an email attachment without loading full binary blobs into LLM prompts.
type Attachment struct {
	Filename     string `json:"filename"`
	MimeType     string `json:"mime_type"`
	Size         int64  `json:"size"`
	AttachmentID string `json:"attachment_id,omitempty"`
}

// EmailMessage represents a normalized inbound or outbound email message.
type EmailMessage struct {
	ID           string            `json:"id"`
	ThreadID     string            `json:"thread_id"`
	RFCMessageID string            `json:"rfc_message_id,omitempty"`
	From         string            `json:"from"`
	ReplyTo      string            `json:"reply_to,omitempty"`
	To           string            `json:"to,omitempty"`
	Subject      string            `json:"subject"`
	BodyText     string            `json:"body_text"`
	Snippet      string            `json:"snippet,omitempty"`
	Headers      map[string]string `json:"headers,omitempty"`
	Attachments  []Attachment      `json:"attachments,omitempty"`
	Direction    string            `json:"direction"`
	ReceivedAt   time.Time         `json:"received_at"`
}

// EmailThread tracks the high-level triage state of an email conversation.
type EmailThread struct {
	ID               string    `json:"id"`
	TenantID         string    `json:"tenant_id"`
	ExternalThreadID string    `json:"external_thread_id"`
	Subject          string    `json:"subject"`
	Summary          string    `json:"summary"`
	Status           string    `json:"status"`
	Priority         int       `json:"priority"`
	Intent           string    `json:"intent"`
	NeedsReply       bool      `json:"needs_reply"`
	LastMessageAt    time.Time `json:"last_message_at"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// TriageResult is the validated structured classification output from an LLM provider.
type TriageResult struct {
	Intent          string   `json:"intent"`
	Priority        int      `json:"priority"` // 1 (lowest) .. 5 (highest)
	Urgency         string   `json:"urgency"`  // low, medium, high, critical
	Sentiment       string   `json:"sentiment"`
	Confidence      float64  `json:"confidence"` // 0.0 .. 1.0
	Summary         string   `json:"summary"`
	ActionItems     []string `json:"action_items,omitempty"`
	ExtractedDates  []string `json:"extracted_dates,omitempty"`
	NeedsReply      bool     `json:"needs_reply"`
	SuggestedLabels []string `json:"suggested_labels,omitempty"`
	SuggestedTone   string   `json:"suggested_tone,omitempty"`
}

// RAGChunk represents a retrieved knowledge-base or historical-thread snippet.
type RAGChunk struct {
	Content     string  `json:"content"`
	Score       float32 `json:"score"`
	Source      string  `json:"source"`
	Sensitivity string  `json:"sensitivity"` // public, internal, private
}

// CalendarSlot describes a free time window suitable for proposing a meeting.
type CalendarSlot struct {
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Timezone string    `json:"timezone"`
}

// Draft holds an AI-generated reply awaiting approval, saved in Gmail, or sent.
type Draft struct {
	ID            string         `json:"id"`
	TenantID      string         `json:"tenant_id"`
	ThreadID      string         `json:"thread_id"`
	GmailDraftID  string         `json:"gmail_draft_id,omitempty"`
	Recipient     string         `json:"recipient"`
	Subject       string         `json:"subject"`
	InReplyTo     string         `json:"in_reply_to,omitempty"`
	References    string         `json:"references,omitempty"`
	Body          string         `json:"body"`
	Tone          string         `json:"tone"`
	Confidence    float64        `json:"confidence"`
	Status        string         `json:"status"`
	Citations     []RAGChunk     `json:"citations,omitempty"`
	CalendarSlots []CalendarSlot `json:"calendar_slots,omitempty"`
	A2UICard      string         `json:"a2ui_card,omitempty"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	SentAt        *time.Time     `json:"sent_at,omitempty"`
}

// PolicyDecision is the outcome of applying safety and automation policy rules.
type PolicyDecision struct {
	Action string `json:"action"` // skip, draft, needs_review, auto_send
	Reason string `json:"reason"`
	Label  string `json:"label"`
}

// ThreadDetail combines a thread summary with its messages and latest draft.
type ThreadDetail struct {
	Thread      EmailThread    `json:"thread"`
	Messages    []EmailMessage `json:"messages"`
	LatestDraft *Draft         `json:"latest_draft,omitempty"`
}

// ProcessOutcome summarizes the result of processing a single email.
type ProcessOutcome struct {
	ExternalMessageID string   `json:"external_message_id"`
	ThreadID          string   `json:"thread_id,omitempty"`
	DraftID           string   `json:"draft_id,omitempty"`
	Subject           string   `json:"subject"`
	From              string   `json:"from"`
	Intent            string   `json:"intent,omitempty"`
	Priority          int      `json:"priority,omitempty"`
	Action            string   `json:"action"`
	Reason            string   `json:"reason"`
	InjectionFlagged  bool     `json:"injection_flagged"`
	InjectionMatches  []string `json:"injection_matches,omitempty"`
	RedactedRAGCount  int      `json:"redacted_rag_count,omitempty"`
	CitationCount     int      `json:"citation_count,omitempty"`
	CalendarSlotCount int      `json:"calendar_slot_count,omitempty"`
	Skipped           bool     `json:"skipped"`
}

// AuditEntry records every decision and action taken for compliance and debugging.
type AuditEntry struct {
	ID                string         `json:"id"`
	TenantID          string         `json:"tenant_id"`
	ThreadID          string         `json:"thread_id,omitempty"`
	ExternalMessageID string         `json:"external_message_id,omitempty"`
	EventType         string         `json:"event_type"`
	Action            string         `json:"action"`
	Reason            string         `json:"reason"`
	Metadata          map[string]any `json:"metadata,omitempty"`
	CreatedAt         time.Time      `json:"created_at"`
}

// DigestReport summarizes recent email triage activity for a tenant.
type DigestReport struct {
	GeneratedAt       time.Time     `json:"generated_at"`
	TotalProcessed    int           `json:"total_processed"`
	AwaitingApproval  int           `json:"awaiting_approval"`
	HighPriorityCount int           `json:"high_priority_count"`
	BlockedInjections int           `json:"blocked_injections"`
	Highlights        []EmailThread `json:"highlights"`
}
