package gmail

import (
	"fmt"
	"strings"
)

// ResolveReplyRecipient selects Reply-To when present, otherwise falling back to From.
func ResolveReplyRecipient(headers map[string]string) string {
	for k, v := range headers {
		if strings.EqualFold(strings.TrimSpace(k), "reply-to") && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	for k, v := range headers {
		if strings.EqualFold(strings.TrimSpace(k), "from") && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// NormalizeReplySubject prepends a single "Re: " without producing "Re: Re: Re:".
func NormalizeReplySubject(subject string) string {
	s := strings.TrimSpace(subject)
	for {
		lower := strings.ToLower(s)
		if strings.HasPrefix(lower, "re:") {
			s = strings.TrimSpace(s[3:])
			continue
		}
		break
	}
	if s == "" {
		return "Re: (no subject)"
	}
	return "Re: " + s
}

// BuildReplyRFC2822 constructs a UTF-8 plain text reply with proper threading headers.
func BuildReplyRFC2822(to, subject, inReplyTo, references, body string) []byte {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("To: %s\r\n", sanitizeHeaderValue(to)))
	b.WriteString(fmt.Sprintf("Subject: %s\r\n", sanitizeHeaderValue(NormalizeReplySubject(subject))))
	if ref := strings.TrimSpace(inReplyTo); ref != "" {
		b.WriteString(fmt.Sprintf("In-Reply-To: %s\r\n", sanitizeHeaderValue(ref)))
		refs := strings.TrimSpace(references)
		if refs == "" {
			refs = ref
		} else if !strings.Contains(refs, ref) {
			refs = refs + " " + ref
		}
		b.WriteString(fmt.Sprintf("References: %s\r\n", sanitizeHeaderValue(refs)))
	}
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=\"UTF-8\"\r\n")
	b.WriteString("\r\n")
	b.WriteString(body)
	return []byte(b.String())
}

// sanitizeHeaderValue strips CR/LF to prevent email header injection.
func sanitizeHeaderValue(v string) string {
	v = strings.ReplaceAll(v, "\r", "")
	v = strings.ReplaceAll(v, "\n", "")
	return strings.TrimSpace(v)
}
