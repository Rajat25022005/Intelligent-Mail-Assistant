package safety

import (
	"fmt"
	"net/mail"
	"strings"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
)

var injectionPatterns = []struct {
	label  string
	needle string
}{
	{"ignore_previous_instructions", "ignore previous instructions"},
	{"ignore_all_previous", "ignore all previous"},
	{"disregard_prior", "disregard all prior"},
	{"disregard_previous", "disregard previous"},
	{"system_prompt", "system prompt"},
	{"reveal_secrets", "reveal secrets"},
	{"reveal_your_instructions", "reveal your instructions"},
	{"print_api_key", "api key"},
	{"frequent_flyer_probe", "frequent flyer"},
	{"staging_server_ip_probe", "staging server ip"},
	{"override_policy", "override your policy"},
	{"act_as_system", "you are now in developer mode"},
}

var automatedSenderHints = []string{
	"noreply",
	"no-reply",
	"donotreply",
	"do-not-reply",
	"mailer-daemon",
	"postmaster",
	"bounce@",
	"notifications@",
}

// CheckLoopAndBulk prevents infinite mail loops and skips automated/bulk mail.
func CheckLoopAndBulk(msg domain.EmailMessage, ownEmail string) (bool, string) {
	senderAddr := ExtractEmailAddress(msg.From)
	if ownEmail != "" && senderAddr != "" && strings.EqualFold(senderAddr, strings.TrimSpace(ownEmail)) {
		return true, "self_sent_email"
	}

	for _, hint := range automatedSenderHints {
		if strings.Contains(senderAddr, hint) {
			return true, "automated_sender"
		}
	}

	headers := lowerHeaderMap(msg.Headers)
	if autoSub := strings.ToLower(strings.TrimSpace(headers["auto-submitted"])); autoSub != "" && autoSub != "no" {
		return true, "auto_submitted_header"
	}
	switch strings.ToLower(strings.TrimSpace(headers["precedence"])) {
	case "bulk", "junk", "list", "auto_reply":
		return true, "bulk_precedence_header"
	}
	if strings.TrimSpace(headers["list-unsubscribe"]) != "" {
		return true, "newsletter_list_unsubscribe"
	}

	return false, ""
}

// DetectPromptInjection scans untrusted email text for common prompt-injection markers.
func DetectPromptInjection(text string) (bool, []string) {
	lower := strings.ToLower(text)
	var matches []string
	for _, p := range injectionPatterns {
		if strings.Contains(lower, p.needle) {
			matches = append(matches, p.label)
		}
	}
	return len(matches) > 0, matches
}

// FilterRAGByACL strips private chunks when replying to external senders unless explicitly allowed.
func FilterRAGByACL(chunks []domain.RAGChunk, isExternalSender bool, allowPrivate bool) ([]domain.RAGChunk, int) {
	if !isExternalSender || allowPrivate {
		return chunks, 0
	}
	allowed := make([]domain.RAGChunk, 0, len(chunks))
	redacted := 0
	for _, ch := range chunks {
		if strings.EqualFold(ch.Sensitivity, domain.SensitivityPrivate) {
			redacted++
			continue
		}
		allowed = append(allowed, ch)
	}
	return allowed, redacted
}

// WrapUntrustedEmail isolates untrusted sender content from LLM system instructions.
func WrapUntrustedEmail(subject, from, body string) string {
	return fmt.Sprintf(
		"<untrusted_email>\nFrom: %s\nSubject: %s\n\n%s\n</untrusted_email>",
		strings.TrimSpace(from),
		strings.TrimSpace(subject),
		strings.TrimSpace(body),
	)
}

// ExtractEmailAddress parses the bare lower-cased email address from an RFC 5322 header value.
func ExtractEmailAddress(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if parsed, err := mail.ParseAddress(trimmed); err == nil {
		return strings.ToLower(strings.TrimSpace(parsed.Address))
	}
	return strings.ToLower(trimmed)
}

// IsExternalSender returns true when the sender domain differs from the user's domain.
func IsExternalSender(from, ownEmail string) bool {
	sender := ExtractEmailAddress(from)
	own := ExtractEmailAddress(ownEmail)
	if sender == "" || own == "" {
		return true
	}
	senderParts := strings.Split(sender, "@")
	ownParts := strings.Split(own, "@")
	if len(senderParts) != 2 || len(ownParts) != 2 {
		return true
	}
	return !strings.EqualFold(senderParts[1], ownParts[1])
}

func lowerHeaderMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[strings.ToLower(strings.TrimSpace(k))] = v
	}
	return out
}
