package gmail

import (
	"strings"
	"testing"
)

func TestResolveReplyRecipient(t *testing.T) {
	h := map[string]string{
		"From":     "Sender <sender@example.com>",
		"Reply-To": "Support <support@example.com>",
	}
	if got := ResolveReplyRecipient(h); got != "Support <support@example.com>" {
		t.Fatalf("expected Reply-To to win, got %q", got)
	}

	delete(h, "Reply-To")
	if got := ResolveReplyRecipient(h); got != "Sender <sender@example.com>" {
		t.Fatalf("expected From fallback, got %q", got)
	}
}

func TestNormalizeReplySubject(t *testing.T) {
	if got := NormalizeReplySubject("Re: RE: re: Project Phoenix"); got != "Re: Project Phoenix" {
		t.Fatalf("expected deduplicated subject, got %q", got)
	}
	if got := NormalizeReplySubject(""); got != "Re: (no subject)" {
		t.Fatalf("expected fallback subject, got %q", got)
	}
}

func TestBuildReplyRFC2822SanitizesHeaders(t *testing.T) {
	raw := string(BuildReplyRFC2822("alice@example.com\r\nBcc: evil@attacker.com", "Re: Hello", "<msg1@example.com>", "", "Hi Alice"))
	if strings.Contains(raw, "\r\nBcc:") {
		t.Fatalf("expected CRLF header injection stripped, got:\n%s", raw)
	}
	if !strings.Contains(raw, "In-Reply-To: <msg1@example.com>") {
		t.Fatalf("expected In-Reply-To header, got:\n%s", raw)
	}
	if !strings.Contains(raw, "References: <msg1@example.com>") {
		t.Fatalf("expected References header, got:\n%s", raw)
	}
}
