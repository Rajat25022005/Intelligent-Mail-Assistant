package mime

import (
	"bytes"
	"encoding/base64"
	"strings"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
	"golang.org/x/net/html"
)

// Part mirrors Gmail API MessagePart fields needed for recursive parsing.
type Part struct {
	MimeType     string
	Filename     string
	BodyData     string
	BodySize     int64
	AttachmentID string
	Parts        []Part
}

// ParsedContent is the normalized body and attachment list extracted from a MIME tree.
type ParsedContent struct {
	Text        string
	Attachments []domain.Attachment
}

// ParseGmailPayload walks nested multipart Gmail payloads, preferring text/plain
// and falling back to sanitized text/html while extracting attachment metadata.
func ParseGmailPayload(root Part) ParsedContent {
	var plainParts []string
	var htmlParts []string
	var attachments []domain.Attachment

	var walk func(p Part)
	walk = func(p Part) {
		mimeType := strings.ToLower(strings.TrimSpace(p.MimeType))
		if p.Filename != "" || p.AttachmentID != "" {
			attachments = append(attachments, domain.Attachment{
				Filename:     p.Filename,
				MimeType:     mimeType,
				Size:         p.BodySize,
				AttachmentID: p.AttachmentID,
			})
			// Still descend if a container part somehow wraps children.
			if len(p.Parts) == 0 {
				return
			}
		}

		if len(p.Parts) > 0 {
			for _, child := range p.Parts {
				walk(child)
			}
			return
		}

		if p.BodyData == "" {
			return
		}
		decoded := DecodeBase64URLSafe(p.BodyData)
		switch {
		case strings.HasPrefix(mimeType, "text/plain"):
			plainParts = append(plainParts, decoded)
		case strings.HasPrefix(mimeType, "text/html"):
			htmlParts = append(htmlParts, HTMLToText(decoded))
		case mimeType == "":
			plainParts = append(plainParts, decoded)
		}
	}

	walk(root)

	rawText := ""
	if len(plainParts) > 0 {
		rawText = strings.Join(plainParts, "\n")
	} else if len(htmlParts) > 0 {
		rawText = strings.Join(htmlParts, "\n")
	}

	return ParsedContent{
		Text:        StripQuotedReplies(rawText),
		Attachments: attachments,
	}
}

// DecodeBase64URLSafe decodes Gmail base64url strings (padded or raw) safely.
func DecodeBase64URLSafe(data string) string {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" {
		return ""
	}
	if out, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(trimmed, "=")); err == nil {
		return string(bytes.ToValidUTF8(out, []byte("?")))
	}
	if out, err := base64.URLEncoding.DecodeString(trimmed); err == nil {
		return string(bytes.ToValidUTF8(out, []byte("?")))
	}
	return trimmed
}

// HTMLToText converts HTML to readable plain text, skipping script and style tags.
func HTMLToText(rawHTML string) string {
	doc, err := html.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return strings.TrimSpace(rawHTML)
	}

	var b strings.Builder
	var visit func(n *html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "script", "style", "head", "noscript":
				return
			case "br", "p", "div", "li", "tr", "h1", "h2", "h3", "h4":
				b.WriteByte('\n')
			}
		}
		if n.Type == html.TextNode {
			txt := strings.TrimSpace(n.Data)
			if txt != "" {
				if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") && !strings.HasSuffix(b.String(), " ") {
					b.WriteByte(' ')
				}
				b.WriteString(txt)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c)
		}
	}
	visit(doc)

	lines := strings.Split(b.String(), "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	return strings.Join(cleaned, "\n")
}

// StripQuotedReplies removes trailing quoted reply chains ("On ... wrote:" and "> ..." lines).
func StripQuotedReplies(text string) string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	out := make([]string, 0, len(lines))

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "on ") && strings.HasSuffix(lower, "wrote:") {
			break
		}
		if trimmed == "-----Original Message-----" {
			break
		}
		if strings.HasPrefix(trimmed, ">") {
			continue
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
