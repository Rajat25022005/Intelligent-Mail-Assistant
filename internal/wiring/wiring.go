package wiring

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/calendar"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/config"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/gmail"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/llm"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/nexus"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/policy"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/processor"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/rag"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/store"
)

// BuildProcessor wires all configured adapters for both server and worker entrypoints.
func BuildProcessor(ctx context.Context, cfg config.Config, logger *slog.Logger) (*processor.Processor, func(), error) {
	var cleanups []func()
	cleanup := func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}

	// Store
	var st store.Store
	if cfg.StoreDriver == "postgres" {
		pg, err := store.NewPostgresStore(ctx, cfg.DatabaseURL)
		if err != nil {
			return nil, cleanup, err
		}
		st = pg
		cleanups = append(cleanups, st.Close)
		logger.Info("using postgres store with RLS")
	} else {
		st = store.NewMemoryStore()
		logger.Info("using in-memory store (standalone mode)")
	}

	// Mail & Calendar
	var mailClient gmail.MailClient
	var calClient calendar.Client
	if cfg.MailProvider == "gmail" {
		ts, err := gmail.LoadOAuthTokenSource(ctx, cfg.GmailCredentialsFile, cfg.GmailTokenFile)
		if err != nil {
			cleanup()
			return nil, func() {}, err
		}
		gc, err := gmail.NewGmailClient(ctx, ts)
		if err != nil {
			cleanup()
			return nil, func() {}, err
		}
		cc, err := calendar.NewGoogleCalendarClient(ctx, ts)
		if err != nil {
			cleanup()
			return nil, func() {}, err
		}
		mailClient = gc
		calClient = cc
		logger.Info("connected to Gmail & Google Calendar APIs")
	} else {
		mailClient = gmail.NewMockMailClient()
		calClient = calendar.MockCalendarClient{}
		logger.Info("using mock Gmail & Calendar providers")
	}

	// LLM
	timeout := time.Duration(cfg.LLMTimeoutSeconds) * time.Second
	var llmProvider llm.Provider
	switch cfg.LLMProvider {
	case "openai_compat":
		llmProvider = llm.NewOpenAICompatProvider(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMFastModel, cfg.LLMQualityModel, timeout)
		logger.Info("using OpenAI-compatible LLM provider", "base_url", cfg.LLMBaseURL, "fast_model", cfg.LLMFastModel)
	case "nexus_gateway":
		llmProvider = llm.NewNexusGatewayProvider(cfg.NexusGatewayURL, timeout)
		logger.Info("using Nexus AI Gateway provider", "url", cfg.NexusGatewayURL)
	default:
		llmProvider = llm.MockProvider{}
		logger.Info("using mock LLM provider")
	}

	// RAG
	var retriever rag.Retriever
	switch cfg.RAGProvider {
	case "nexus_rag":
		retriever = rag.NewNexusRAGRetriever(cfg.NexusRAGURL, timeout)
		logger.Info("using Nexus RAG provider (Qdrant + BGE-M3)", "url", cfg.NexusRAGURL)
	default:
		lr, err := rag.NewLocalKnowledgeRetriever(cfg.KnowledgeBasePath)
		if err != nil {
			logger.Warn("local knowledge base not loaded; continuing without RAG", "path", cfg.KnowledgeBasePath, "error", err)
		} else {
			retriever = lr
			logger.Info("loaded local ACL-tagged knowledge base", "path", cfg.KnowledgeBasePath)
		}
	}

	// Nexus Redis publisher
	var pub nexus.EventPublisher = nexus.NoopPublisher{}
	if cfg.RedisURL != "" {
		rp, err := nexus.NewRedisPublisher(cfg.RedisURL, cfg.RedisEventsChannel)
		if err != nil {
			cleanup()
			return nil, func() {}, fmt.Errorf("init redis publisher: %w", err)
		}
		pub = rp
		cleanups = append(cleanups, func() { _ = rp.Close() })
		logger.Info("publishing events to Nexus Redis", "channel", cfg.RedisEventsChannel)
	}

	proc := &processor.Processor{
		Cfg:       cfg,
		Mail:      mailClient,
		Calendar:  calClient,
		LLM:       llmProvider,
		RAG:       retriever,
		Store:     st,
		Publisher: pub,
		Policy: policy.Engine{
			ActionMode:        cfg.ActionMode,
			MinAutoConfidence: cfg.MinAutoConfidence,
			Allowlist:         cfg.AutoSendAllowlist,
		},
	}
	return proc, cleanup, nil
}
