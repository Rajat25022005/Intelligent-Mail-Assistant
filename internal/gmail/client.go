package gmail

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/mime"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/calendar/v3"
	gmailapi "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

// MailClient defines the transport contract for Gmail or mock mail backends.
type MailClient interface {
	ListUnprocessed(ctx context.Context, maxResults int64) ([]string, error)
	GetMessage(ctx context.Context, msgID string) (domain.EmailMessage, error)
	GetThread(ctx context.Context, threadID string) ([]domain.EmailMessage, error)
	CreateDraft(ctx context.Context, threadID, to, subject, inReplyTo, references, body string) (string, error)
	SendReply(ctx context.Context, threadID, to, subject, inReplyTo, references, body string) (string, error)
	EnsureLabel(ctx context.Context, labelName string) (string, error)
	ApplyLabel(ctx context.Context, msgID, labelName string) error
}

// GmailClient implements MailClient against the official Gmail REST API.
type GmailClient struct {
	service     *gmailapi.Service
	tokenSource oauth2.TokenSource
	mu          sync.RWMutex
	labelCache  map[string]string
}

// LoadOAuthTokenSource loads a saved OAuth2 token for both Gmail and Calendar APIs.
// It fails loudly on missing/invalid credentials rather than hanging on interactive stdin in server mode.
func LoadOAuthTokenSource(ctx context.Context, credentialsFile, tokenFile string) (oauth2.TokenSource, error) {
	credsBytes, err := os.ReadFile(credentialsFile)
	if err != nil {
		return nil, fmt.Errorf("read credentials file %s: %w", credentialsFile, err)
	}
	oauthCfg, err := google.ConfigFromJSON(credsBytes, gmailapi.GmailModifyScope, calendar.CalendarReadonlyScope)
	if err != nil {
		return nil, fmt.Errorf("parse oauth client config: %w", err)
	}
	tokenBytes, err := os.ReadFile(tokenFile)
	if err != nil {
		return nil, fmt.Errorf("read token file %s (generate OAuth token first): %w", tokenFile, err)
	}
	var tok oauth2.Token
	if err := jsonUnmarshalToken(tokenBytes, &tok); err != nil {
		return nil, fmt.Errorf("parse token file %s: %w", tokenFile, err)
	}
	return oauthCfg.TokenSource(ctx, &tok), nil
}

// NewGmailClient constructs a GmailClient using a shared oauth2.TokenSource.
func NewGmailClient(ctx context.Context, ts oauth2.TokenSource) (*GmailClient, error) {
	svc, err := gmailapi.NewService(ctx, option.WithTokenSource(ts))
	if err != nil {
		return nil, fmt.Errorf("create gmail service: %w", err)
	}
	return &GmailClient{
		service:     svc,
		tokenSource: ts,
		labelCache:  make(map[string]string),
	}, nil
}

// TokenSource returns the shared OAuth2 token source so Calendar shares credentials cleanly.
func (c *GmailClient) TokenSource() oauth2.TokenSource {
	return c.tokenSource
}

func (c *GmailClient) ListUnprocessed(ctx context.Context, maxResults int64) ([]string, error) {
	if maxResults <= 0 {
		maxResults = 25
	}
	resp, err := c.service.Users.Messages.List("me").
		LabelIds("INBOX").
		Q("-label:AI/Processed -label:AI/Drafted -label:AI/NeedsReview").
		MaxResults(maxResults).
		Context(ctx).
		Do()
	if err != nil {
		return nil, fmt.Errorf("list unprocessed gmail messages: %w", err)
	}
	ids := make([]string, 0, len(resp.Messages))
	for _, m := range resp.Messages {
		ids = append(ids, m.Id)
	}
	return ids, nil
}

func (c *GmailClient) GetMessage(ctx context.Context, msgID string) (domain.EmailMessage, error) {
	msg, err := c.service.Users.Messages.Get("me", msgID).Format("full").Context(ctx).Do()
	if err != nil {
		return domain.EmailMessage{}, fmt.Errorf("get gmail message %s: %w", msgID, err)
	}
	return convertGmailMessage(msg), nil
}

func (c *GmailClient) GetThread(ctx context.Context, threadID string) ([]domain.EmailMessage, error) {
	thread, err := c.service.Users.Threads.Get("me", threadID).Format("full").Context(ctx).Do()
	if err != nil {
		return nil, fmt.Errorf("get gmail thread %s: %w", threadID, err)
	}
	msgs := make([]domain.EmailMessage, 0, len(thread.Messages))
	for _, m := range thread.Messages {
		msgs = append(msgs, convertGmailMessage(m))
	}
	return msgs, nil
}

func (c *GmailClient) CreateDraft(ctx context.Context, threadID, to, subject, inReplyTo, references, body string) (string, error) {
	raw := BuildReplyRFC2822(to, subject, inReplyTo, references, body)
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	draft, err := c.service.Users.Drafts.Create("me", &gmailapi.Draft{
		Message: &gmailapi.Message{
			Raw:      encoded,
			ThreadId: threadID,
		},
	}).Context(ctx).Do()
	if err != nil {
		return "", fmt.Errorf("create gmail draft: %w", err)
	}
	return draft.Id, nil
}

func (c *GmailClient) SendReply(ctx context.Context, threadID, to, subject, inReplyTo, references, body string) (string, error) {
	raw := BuildReplyRFC2822(to, subject, inReplyTo, references, body)
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	sent, err := c.service.Users.Messages.Send("me", &gmailapi.Message{
		Raw:      encoded,
		ThreadId: threadID,
	}).Context(ctx).Do()
	if err != nil {
		return "", fmt.Errorf("send gmail reply: %w", err)
	}
	return sent.Id, nil
}

func (c *GmailClient) EnsureLabel(ctx context.Context, labelName string) (string, error) {
	c.mu.RLock()
	if id, ok := c.labelCache[labelName]; ok {
		c.mu.RUnlock()
		return id, nil
	}
	c.mu.RUnlock()

	listResp, err := c.service.Users.Labels.List("me").Context(ctx).Do()
	if err != nil {
		return "", fmt.Errorf("list gmail labels: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, lbl := range listResp.Labels {
		c.labelCache[lbl.Name] = lbl.Id
	}
	if id, ok := c.labelCache[labelName]; ok {
		return id, nil
	}

	created, err := c.service.Users.Labels.Create("me", &gmailapi.Label{
		Name:                  labelName,
		LabelListVisibility:   "labelShow",
		MessageListVisibility: "show",
	}).Context(ctx).Do()
	if err != nil {
		return "", fmt.Errorf("create gmail label %q: %w", labelName, err)
	}
	c.labelCache[created.Name] = created.Id
	return created.Id, nil
}

func (c *GmailClient) ApplyLabel(ctx context.Context, msgID, labelName string) error {
	labelID, err := c.EnsureLabel(ctx, labelName)
	if err != nil {
		return err
	}
	_, err = c.service.Users.Messages.Modify("me", msgID, &gmailapi.ModifyMessageRequest{
		AddLabelIds: []string{labelID},
	}).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("apply label %q to %s: %w", labelName, msgID, err)
	}
	return nil
}

func convertGmailMessage(m *gmailapi.Message) domain.EmailMessage {
	headers := make(map[string]string)
	var subject, from, to, replyTo, rfcMsgID string
	if m.Payload != nil {
		for _, h := range m.Payload.Headers {
			headers[h.Name] = h.Value
			switch strings.ToLower(h.Name) {
			case "subject":
				subject = h.Value
			case "from":
				from = h.Value
			case "to":
				to = h.Value
			case "reply-to":
				replyTo = h.Value
			case "message-id":
				rfcMsgID = h.Value
			}
		}
	}
	if replyTo == "" {
		replyTo = ResolveReplyRecipient(headers)
	}

	var parsed mime.ParsedContent
	if m.Payload != nil {
		parsed = mime.ParseGmailPayload(convertPart(m.Payload))
	}

	received := time.Now().UTC()
	if m.InternalDate > 0 {
		received = time.UnixMilli(m.InternalDate).UTC()
	}

	return domain.EmailMessage{
		ID:           m.Id,
		ThreadID:     m.ThreadId,
		RFCMessageID: rfcMsgID,
		From:         from,
		ReplyTo:      replyTo,
		To:           to,
		Subject:      subject,
		BodyText:     parsed.Text,
		Snippet:      m.Snippet,
		Headers:      headers,
		Attachments:  parsed.Attachments,
		Direction:    "inbound",
		ReceivedAt:   received,
	}
}

func convertPart(p *gmailapi.MessagePart) mime.Part {
	out := mime.Part{
		MimeType: p.MimeType,
		Filename: p.Filename,
	}
	if p.Body != nil {
		out.BodyData = p.Body.Data
		out.BodySize = p.Body.Size
		out.AttachmentID = p.Body.AttachmentId
	}
	if len(p.Parts) > 0 {
		out.Parts = make([]mime.Part, 0, len(p.Parts))
		for _, child := range p.Parts {
			out.Parts = append(out.Parts, convertPart(child))
		}
	}
	return out
}
