package rag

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

// NexusRAGRetriever integrates with Nexus-chat's nexus-rag service (Qdrant + BGE-M3 + reranker)
// using the exact field shape defined in proto/rag/rag.proto.
type NexusRAGRetriever struct {
	BaseURL    string
	HTTPClient *http.Client
}

func NewNexusRAGRetriever(baseURL string, timeout time.Duration) *NexusRAGRetriever {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &NexusRAGRetriever{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{Timeout: timeout},
	}
}

type nexusRetrievePayload struct {
	Query       string  `json:"query"`
	TenantID    string  `json:"tenant_id"`
	WorkspaceID string  `json:"workspace_id"`
	GroupID     string  `json:"group_id"`
	ChatID      string  `json:"chat_id"`
	TopK        int     `json:"top_k"`
	MinScore    float32 `json:"min_score"`
}

type nexusRetrieveResp struct {
	Chunks []struct {
		Content      string  `json:"content"`
		Score        float32 `json:"score"`
		SourceUserID string  `json:"source_user_id"`
		MessageID    string  `json:"message_id"`
	} `json:"chunks"`
}

func (r *NexusRAGRetriever) Retrieve(ctx context.Context, req RetrieveRequest) ([]domain.RAGChunk, error) {
	body, err := json.Marshal(nexusRetrievePayload{
		Query:       req.Query,
		TenantID:    req.TenantID,
		WorkspaceID: req.WorkspaceID,
		GroupID:     req.GroupID,
		ChatID:      req.ChatID,
		TopK:        req.TopK,
		MinScore:    req.MinScore,
	})
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, r.BaseURL+"/retrieve", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := r.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call nexus-rag retrieve: %w", err)
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("nexus-rag retrieve error (%d): %s", resp.StatusCode, string(respBytes))
	}

	var parsed nexusRetrieveResp
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return nil, fmt.Errorf("decode nexus-rag response: %w", err)
	}

	chunks := make([]domain.RAGChunk, 0, len(parsed.Chunks))
	for _, ch := range parsed.Chunks {
		sens := domain.SensitivityPublic
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(ch.Content)), "[private]") {
			sens = domain.SensitivityPrivate
		}
		chunks = append(chunks, domain.RAGChunk{
			Content:     ch.Content,
			Score:       ch.Score,
			Source:      "nexus-rag:" + ch.MessageID,
			Sensitivity: sens,
		})
	}
	return chunks, nil
}

func (r *NexusRAGRetriever) Index(ctx context.Context, req RetrieveRequest, content, source, sensitivity string) error {
	tagged := content
	if sensitivity != "" && !strings.HasPrefix(content, "[") {
		tagged = "[" + sensitivity + "] " + content
	}
	payload := map[string]any{
		"content":      tagged,
		"tenant_id":    req.TenantID,
		"workspace_id": req.WorkspaceID,
		"group_id":     req.GroupID,
		"chat_id":      req.ChatID,
		"user_id":      "nexus-mail",
		"role":         "email",
		"created_at":   time.Now().Unix(),
		"message_id":   source,
		"chunk_index":  0,
		"total_chunks": 1,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, r.BaseURL+"/embed", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := r.HTTPClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("call nexus-rag embed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("nexus-rag embed error (%d)", resp.StatusCode)
	}
	return nil
}
