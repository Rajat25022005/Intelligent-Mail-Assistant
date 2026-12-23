package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("ACTION_MODE", "")
	t.Setenv("STORE_DRIVER", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected valid defaults, got error: %v", err)
	}
	if cfg.Port != 8090 {
		t.Fatalf("expected default port 8090, got %d", cfg.Port)
	}
	if cfg.ActionMode != "draft" {
		t.Fatalf("expected safe default ACTION_MODE=draft, got %q", cfg.ActionMode)
	}
	if cfg.RedisEventsChannel != "nexus:events" {
		t.Fatalf("expected default redis channel nexus:events, got %q", cfg.RedisEventsChannel)
	}
}

func TestValidateRejectsInvalidConfigs(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cfg.ActionMode = "yolo"
	if err := cfg.Validate(); err == nil {
		t.Fatalf("expected error for invalid ACTION_MODE")
	}

	cfg.ActionMode = "draft"
	cfg.StoreDriver = "postgres"
	cfg.DatabaseURL = ""
	if err := cfg.Validate(); err == nil {
		t.Fatalf("expected error when STORE_DRIVER=postgres without DATABASE_URL")
	}
}
