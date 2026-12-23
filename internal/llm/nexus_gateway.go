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

// NexusGatewayProvider targets Nexus-chat's nexus-ai-gateway service using the same
// GenerateRequest contract as proto/gateway/gateway.proto (model_hint, tenant_id, prompt, context).
// Swap in generated gRPC stubs once buf/protoc is wired in CI.
type NexusGatewayProvider struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewNexusGatewayProvider(baseURL string, timeout time.Duration) *NexusGatewayProvider {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &NexusGatewayProvider{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{Timeout: timeout},
	}
}

type nexusGenerateRequest struct {
	Prompt    string `json:"prompt"`
	Context   string `json:"context"`
	ModelHint string `json:"model_hint"`
	TenantID  string `json:"tenant_id"`
}

type nexusGenerateResponse struct {
	Content   string `json:"content"`
	ModelUsed string `json:"model_used"`
}

func (p *NexusGatewayProvider) Triage(ctx context.Context, tenantID, wrappedEmail string) (domain.TriageResult, error) {
	raw, err := p.generate(ctx, nexusGenerateRequest{
		Prompt:    wrappedEmail,
		Context:   TriageSystemPrompt,
		ModelHint: "fast",
		TenantID:  tenantID,
	})
	if err != nil {
		return domain.TriageResult{}, err
	}
	return ParseAndValidateTriage(raw)
}

func (p *NexusGatewayProvider) DraftReply(ctx context.Context, tenantID, wrappedEmail string, triage domain.TriageResult, citations []domain.RAGChunk, slots []domain.CalendarSlot, tone string) (string, error) {
	raw, err := p.generate(ctx, nexusGenerateRequest{
		Prompt:    wrappedEmail,
		Context:   BuildDraftSystemPrompt(triage, citations, slots, tone),
		ModelHint: "quality",
		TenantID:  tenantID,
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(raw), nil
}

func (p *NexusGatewayProvider) generate(ctx context.Context, reqBody nexusGenerateRequest) (string, error) {
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/v1/generate", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if reqBody.TenantID != "" {
		req.Header.Set("X-Tenant-ID", reqBody.TenantID)
	}

	resp, err := p.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("call nexus-ai-gateway: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("nexus-ai-gateway error (%d): %s", resp.StatusCode, string(body))
	}

	var parsed nexusGenerateResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode nexus-ai-gateway response: %w", err)
	}
	return parsed.Content, nil
}
