package policy

import (
	"strings"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/safety"
)

// Engine enforces safe-by-default routing between skip, draft, review, and auto-send.
type Engine struct {
	ActionMode        string
	MinAutoConfidence float64
	Allowlist         []string
}

// Decide evaluates triage results and safety signals into an enforceable policy decision.
func (e Engine) Decide(msg domain.EmailMessage, triage domain.TriageResult, injectionFlagged bool, redactedPrivateCount int) domain.PolicyDecision {
	if injectionFlagged {
		return domain.PolicyDecision{
			Action: domain.ActionNeedsReview,
			Reason: "prompt_injection_detected",
			Label:  "AI/NeedsReview",
		}
	}

	if triage.Intent == domain.IntentSpam || !triage.NeedsReply {
		return domain.PolicyDecision{
			Action: domain.ActionSkip,
			Reason: "spam_or_no_reply_needed",
			Label:  "AI/Processed",
		}
	}

	if redactedPrivateCount > 0 {
		return domain.PolicyDecision{
			Action: domain.ActionNeedsReview,
			Reason: "private_rag_redacted_for_external_sender",
			Label:  "AI/NeedsReview",
		}
	}

	if strings.EqualFold(e.ActionMode, "auto") {
		if e.isAllowlisted(msg.From) && triage.Confidence >= e.MinAutoConfidence {
			return domain.PolicyDecision{
				Action: domain.ActionAutoSend,
				Reason: "allowlisted_high_confidence_auto_send",
				Label:  "AI/Processed",
			}
		}
		return domain.PolicyDecision{
			Action: domain.ActionDraft,
			Reason: "auto_send_gate_not_met_fallback_to_draft",
			Label:  "AI/Drafted",
		}
	}

	return domain.PolicyDecision{
		Action: domain.ActionDraft,
		Reason: "draft_first_safety_policy",
		Label:  "AI/Drafted",
	}
}

func (e Engine) isAllowlisted(from string) bool {
	if len(e.Allowlist) == 0 {
		return false
	}
	addr := safety.ExtractEmailAddress(from)
	if addr == "" {
		return false
	}
	parts := strings.Split(addr, "@")
	domainPart := ""
	if len(parts) == 2 {
		domainPart = parts[1]
	}

	for _, entry := range e.Allowlist {
		rule := strings.ToLower(strings.TrimSpace(entry))
		if rule == "" {
			continue
		}
		if rule == addr {
			return true
		}
		if strings.HasPrefix(rule, "@") && domainPart == strings.TrimPrefix(rule, "@") {
			return true
		}
		if domainPart == rule {
			return true
		}
	}
	return false
}
