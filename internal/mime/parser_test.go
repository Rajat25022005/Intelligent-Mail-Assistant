package mime

import (
	"encoding/base64"
	"strings"
	"testing"
)

func enc(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

func TestParseNestedMultipartAndAttachments(t *testing.T) {
	root := Part{
		MimeType: "multipart/mixed",
		Parts: []Part{
			{
				MimeType: "multipart/alternative",
				Parts: []Part{
					{MimeType: "text/plain", BodyData: enc("Hello team!\nCan you confirm the deadline?\n\nOn Mon, Jan 1, Alice wrote:\n> Old message")},
					{MimeType: "text/html", BodyData: enc("<html><body><p>Hello HTML</p></body></html>")},
				},
			},
			{
				MimeType:     "application/pdf",
				Filename:     "brief.pdf",
				BodySize:     2048,
				AttachmentID: "att_123",
			},
		},
	}

	got := ParseGmailPayload(root)
	if !strings.Contains(got.Text, "Can you confirm the deadline?") {
		t.Fatalf("expected plain text body, got %q", got.Text)
	}
	if strings.Contains(got.Text, "Old message") {
		t.Fatalf("expected quoted reply to be stripped, got %q", got.Text)
	}
	if len(got.Attachments) != 1 || got.Attachments[0].Filename != "brief.pdf" {
		t.Fatalf("expected brief.pdf attachment metadata, got %+v", got.Attachments)
	}
}

func TestParseHTMLOnlyEmailStripsScripts(t *testing.T) {
	root := Part{
		MimeType: "text/html",
		BodyData: enc("<html><head><style>body{color:red}</style></head><body><script>alert(1)</script><p>Meeting tomorrow at 10am?</p></body></html>"),
	}

	got := ParseGmailPayload(root)
	if strings.Contains(got.Text, "alert(1)") || strings.Contains(got.Text, "color:red") {
		t.Fatalf("expected scripts and styles stripped, got %q", got.Text)
	}
	if !strings.Contains(got.Text, "Meeting tomorrow at 10am?") {
		t.Fatalf("expected body text preserved, got %q", got.Text)
	}
}
