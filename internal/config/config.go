package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds typed runtime configuration loaded from environment variables.
type Config struct {
	// Server
	Port     int
	APIKey   string
	LogLevel string

	// Nexus-chat compatibility
	NexusMode          bool
	NexusTenantID      string
	NexusWorkspaceID   string
	NexusMailChannelID string
	NexusGatewayURL    string
	NexusRAGURL        string
	RedisURL           string
	RedisEventsChannel string

	// Provider selection
	MailProvider string // mock | gmail
	LLMProvider  string // mock | openai_compat | nexus_gateway
	RAGProvider  string // local | nexus_rag
	StoreDriver  string // memory | postgres
	DatabaseURL  string

	// LLM settings
	LLMBaseURL        string
	LLMAPIKey         string
	LLMFastModel      string
	LLMQualityModel   string
	LLMTimeoutSeconds int

	// Gmail & Calendar
	GmailCredentialsFile string
	GmailTokenFile       string
	UserEmail            string
	UserTimezone         string
	WorkStartHour        int
	WorkEndHour          int
	PollIntervalSeconds  int

	// Safety & Policy
	ActionMode        string // draft | confirm | auto
	MinAutoConfidence float64
	AutoSendAllowlist []string
	RAGMinScore       float32
	KnowledgeBasePath string
}

// Load reads configuration from environment variables with safe defaults.
// Defaults favor zero-credential standalone demo mode with draft-first safety.
func Load() (Config, error) {
	cfg := Config{
		Port:                 getEnvInt("PORT", 8090),
		APIKey:               strings.TrimSpace(os.Getenv("API_KEY")),
		LogLevel:             getEnvString("LOG_LEVEL", "info"),
		NexusMode:            getEnvBool("NEXUS_MODE", false),
		NexusTenantID:        getEnvString("NEXUS_TENANT_ID", "00000000-0000-0000-0000-000000000001"),
		NexusWorkspaceID:     getEnvString("NEXUS_WORKSPACE_ID", "00000000-0000-0000-0000-000000000001"),
		NexusMailChannelID:   getEnvString("NEXUS_MAIL_CHANNEL_ID", "mail-assistant"),
		NexusGatewayURL:      getEnvString("NEXUS_GATEWAY_URL", "http://localhost:8081"),
		NexusRAGURL:          getEnvString("NEXUS_RAG_URL", "http://localhost:8000"),
		RedisURL:             strings.TrimSpace(os.Getenv("REDIS_URL")),
		RedisEventsChannel:   getEnvString("REDIS_EVENTS_CHANNEL", "nexus:events"),
		MailProvider:         strings.ToLower(getEnvString("MAIL_PROVIDER", "mock")),
		LLMProvider:          strings.ToLower(getEnvString("LLM_PROVIDER", "mock")),
		RAGProvider:          strings.ToLower(getEnvString("RAG_PROVIDER", "local")),
		StoreDriver:          strings.ToLower(getEnvString("STORE_DRIVER", "memory")),
		DatabaseURL:          strings.TrimSpace(os.Getenv("DATABASE_URL")),
		LLMBaseURL:           getEnvString("LLM_BASE_URL", "http://localhost:11434/v1"),
		LLMAPIKey:            strings.TrimSpace(os.Getenv("LLM_API_KEY")),
		LLMFastModel:         getEnvString("LLM_FAST_MODEL", "gemma3:4b"),
		LLMQualityModel:      getEnvString("LLM_QUALITY_MODEL", "gemma3:4b"),
		LLMTimeoutSeconds:    getEnvInt("LLM_TIMEOUT_SECONDS", 30),
		GmailCredentialsFile: getEnvString("GMAIL_CREDENTIALS_FILE", "credentials.json"),
		GmailTokenFile:       getEnvString("GMAIL_TOKEN_FILE", "token.json"),
		UserEmail:            strings.ToLower(strings.TrimSpace(os.Getenv("USER_EMAIL"))),
		UserTimezone:         getEnvString("USER_TIMEZONE", "UTC"),
		WorkStartHour:        getEnvInt("WORK_START_HOUR", 9),
		WorkEndHour:          getEnvInt("WORK_END_HOUR", 17),
		PollIntervalSeconds:  getEnvInt("POLL_INTERVAL_SECONDS", 120),
		ActionMode:           strings.ToLower(getEnvString("ACTION_MODE", "draft")),
		MinAutoConfidence:    getEnvFloat("MIN_AUTO_CONFIDENCE", 0.85),
		AutoSendAllowlist:    parseCSV(os.Getenv("AUTO_SEND_ALLOWLIST")),
		RAGMinScore:          float32(getEnvFloat("RAG_MIN_SCORE", 0.25)),
		KnowledgeBasePath:    getEnvString("KNOWLEDGE_BASE_PATH", "data/my_notes.txt"),
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks configuration invariants.
func (c Config) Validate() error {
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid PORT %d", c.Port)
	}
	switch c.ActionMode {
	case "draft", "confirm", "auto":
	default:
		return fmt.Errorf("invalid ACTION_MODE %q (expected draft, confirm, or auto)", c.ActionMode)
	}
	switch c.MailProvider {
	case "mock", "gmail":
	default:
		return fmt.Errorf("invalid MAIL_PROVIDER %q (expected mock or gmail)", c.MailProvider)
	}
	switch c.LLMProvider {
	case "mock", "openai_compat", "nexus_gateway":
	default:
		return fmt.Errorf("invalid LLM_PROVIDER %q (expected mock, openai_compat, or nexus_gateway)", c.LLMProvider)
	}
	switch c.RAGProvider {
	case "local", "nexus_rag":
	default:
		return fmt.Errorf("invalid RAG_PROVIDER %q (expected local or nexus_rag)", c.RAGProvider)
	}
	switch c.StoreDriver {
	case "memory", "postgres":
	default:
		return fmt.Errorf("invalid STORE_DRIVER %q (expected memory or postgres)", c.StoreDriver)
	}
	if c.StoreDriver == "postgres" && c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required when STORE_DRIVER=postgres")
	}
	if c.WorkStartHour < 0 || c.WorkStartHour > 23 || c.WorkEndHour <= c.WorkStartHour || c.WorkEndHour > 24 {
		return fmt.Errorf("invalid working hours %d-%d", c.WorkStartHour, c.WorkEndHour)
	}
	if c.MinAutoConfidence < 0 || c.MinAutoConfidence > 1 {
		return fmt.Errorf("MIN_AUTO_CONFIDENCE must be between 0 and 1")
	}
	return nil
}

func getEnvString(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getEnvFloat(key string, fallback float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func parseCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.ToLower(strings.TrimSpace(p)); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
