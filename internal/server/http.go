package server

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/domain"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/processor"
)

// Server exposes REST endpoints for standalone use, Nexus-chat proxy calls, and Gmail webhooks.
type Server struct {
	Proc   *processor.Processor
	APIKey string
}

// Handler builds the HTTP mux with API-key middleware (leaving /health public).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("POST /api/v1/sync", s.handleSync)
	mux.HandleFunc("GET /api/v1/threads", s.handleListThreads)
	mux.HandleFunc("GET /api/v1/threads/{id}", s.handleGetThread)
	mux.HandleFunc("POST /api/v1/drafts/{id}/approve", s.handleApproveDraft)
	mux.HandleFunc("POST /api/v1/drafts/{id}/dismiss", s.handleDismissDraft)
	mux.HandleFunc("GET /api/v1/digest", s.handleDigest)
	mux.HandleFunc("POST /api/v1/webhooks/gmail", s.handleGmailWebhook)

	return s.authMiddleware(mux)
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" || s.APIKey == "" {
			next.ServeHTTP(w, r)
			return
		}
		provided := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if provided == "" {
			auth := r.Header.Get("Authorization")
			if strings.HasPrefix(auth, "Bearer ") {
				provided = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
			}
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(s.APIKey)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) tenantID(r *http.Request) string {
	if t := strings.TrimSpace(r.Header.Get("X-Tenant-ID")); t != "" {
		return t
	}
	return s.Proc.Cfg.NexusTenantID
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"service":       "nexus-mail",
		"action_mode":   s.Proc.Cfg.ActionMode,
		"mail_provider": s.Proc.Cfg.MailProvider,
		"llm_provider":  s.Proc.Cfg.LLMProvider,
		"rag_provider":  s.Proc.Cfg.RAGProvider,
		"nexus_mode":    s.Proc.Cfg.NexusMode,
	})
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	outcomes, err := s.Proc.SyncOnce(r.Context(), s.tenantID(r), 25)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":          "success",
		"processed_count": len(outcomes),
		"outcomes":        outcomes,
	})
}

func (s *Server) handleListThreads(w http.ResponseWriter, r *http.Request) {
	threads, err := s.Proc.Store.ListThreads(r.Context(), s.tenantID(r), 50)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if threads == nil {
		threads = []domain.EmailThread{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"threads": threads})
}

func (s *Server) handleGetThread(w http.ResponseWriter, r *http.Request) {
	detail, err := s.Proc.Store.GetThreadDetail(r.Context(), s.tenantID(r), r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleApproveDraft(w http.ResponseWriter, r *http.Request) {
	var body struct {
		EditedBody string `json:"edited_body"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	draft, err := s.Proc.ApproveDraft(r.Context(), s.tenantID(r), r.PathValue("id"), body.EditedBody)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "sent", "draft": draft})
}

func (s *Server) handleDismissDraft(w http.ResponseWriter, r *http.Request) {
	draft, err := s.Proc.Store.UpdateDraftStatus(r.Context(), s.tenantID(r), r.PathValue("id"), domain.DraftStatusDismissed, nil, nil)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "dismissed", "draft": draft})
}

func (s *Server) handleDigest(w http.ResponseWriter, r *http.Request) {
	digest, err := s.Proc.Store.BuildDigest(r.Context(), s.tenantID(r))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, digest)
}

func (s *Server) handleGmailWebhook(w http.ResponseWriter, r *http.Request) {
	outcomes, err := s.Proc.SyncOnce(r.Context(), s.tenantID(r), 10)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":          "accepted",
		"processed_count": len(outcomes),
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
