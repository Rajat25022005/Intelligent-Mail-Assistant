package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
)

// OpenAICompatProvider works with local Ollama (http://localhost:11434/v1) and
// any OpenAI-compatible chat completions endpoint.
type OpenAICompatProvider struct {
	BaseURL      string
	APIKey       string
	FastModel    string
	QualityModel string
	HTTPClient   *http.Client
	MaxRetries   int
}

func NewOpenAICompatProvider(baseURL, apiKey, fastModel, qualityModel string, timeout time.Duration) *OpenAICompatProvider {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &OpenAICompatProvider{
		BaseURL:      strings.TrimRight(baseURL, "/"),
		APIKey:       apiKey,
		FastModel:    fastModel,
		QualityModel: qualityModel,
		HTTPClient:   &http.Client{Timeout: timeout},
		MaxRetries:   2,
	}
}

type chatCompletionReq struct {
	Model          string            `json:"model"`
	Messages       []chatMessage     `json:"messages"`
	ResponseFormat map[string]string `json:"response_format,omitempty"`
	Temperature    float64           `json:"temperature"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionResp struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

func (p *OpenAICompatProvider) Triage(ctx context.Context, _ string, wrappedEmail string) (domain.TriageResult, error) {
	reqBody := chatCompletionReq{
		Model: p.FastModel,
		Messages: []chatMessage{
			{Role: "system", Content: TriageSystemPrompt},
			{Role: "user", Content: wrappedEmail},
		},
		ResponseFormat: map[string]string{"type": "json_object"},
		Temperature:    0.1,
	}
	raw, err := p.callWithRetry(ctx, reqBody)
	if err != nil {
		return domain.TriageResult{}, err
	}
	return ParseAndValidateTriage(raw)
}

func (p *OpenAICompatProvider) DraftReply(ctx context.Context, _ string, wrappedEmail string, triage domain.TriageResult, citations []domain.RAGChunk, slots []domain.CalendarSlot, tone string) (string, error) {
	reqBody := chatCompletionReq{
		Model: p.QualityModel,
		Messages: []chatMessage{
			{Role: "system", Content: BuildDraftSystemPrompt(triage, citations, slots, tone)},
			{Role: "user", Content: wrappedEmail},
		},
		Temperature: 0.3,
	}
	raw, err := p.callWithRetry(ctx, reqBody)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(raw), nil
}

func (p *OpenAICompatProvider) callWithRetry(ctx context.Context, body chatCompletionReq) (string, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("marshal llm request: %w", err)
	}
	endpoint := p.BaseURL + "/chat/completions"

	var lastErr error
	for attempt := 0; attempt <= p.MaxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt*attempt) * 200 * time.Millisecond
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(backoff):
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		if p.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+p.APIKey)
		}

		resp, err := p.HTTPClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("llm http call failed: %w", err)
			continue
		}
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
			lastErr = fmt.Errorf("llm transient status %d: %s", resp.StatusCode, string(respBytes))
			continue
		}
		if resp.StatusCode >= 400 {
			return "", fmt.Errorf("llm request rejected (%d): %s", resp.StatusCode, string(respBytes))
		}

		var parsed chatCompletionResp
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return "", fmt.Errorf("decode llm response: %w", err)
		}
		if len(parsed.Choices) == 0 {
			return "", fmt.Errorf("llm response returned zero choices")
		}
		return parsed.Choices[0].Message.Content, nil
	}
	return "", lastErr
}
