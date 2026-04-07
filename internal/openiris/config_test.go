package openiris

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfigRejectsMissingConfig(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "cfg.kdl")

	_, err := loadConfig(cfgPath)
	if err == nil {
		t.Fatal("expected missing config error")
	}
	if !strings.Contains(err.Error(), "cfg.kdl not found") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfg.kdl")
	cfg := defaultAppConfig()
	cfg.Bot.Token = "token"
	cfg.Chat.WarnAction = moderationActionBan
	cfg.Chat.BotMessageTTL = 10
	cfg.RPCommands["тест"] = "сделал"
	cfg.Gifts["тест"] = Gift{Price: 42, Emoji: "🎁"}
	cfg.CommandSettings["help"] = commandSettingConfig{Enabled: false, MinRank: 2}

	if err := saveConfigFile(path, cfg); err != nil {
		t.Fatalf("saveConfigFile failed: %v", err)
	}

	got, err := parseConfigFile(path)
	if err != nil {
		t.Fatalf("parseConfigFile failed: %v", err)
	}
	fillConfigDefaults(&got)
	if err := validateAppConfig(got); err != nil {
		t.Fatalf("validateAppConfig failed: %v", err)
	}

	if got.Bot.Token != cfg.Bot.Token {
		t.Fatalf("token mismatch: got %q want %q", got.Bot.Token, cfg.Bot.Token)
	}
	if got.Chat.WarnAction != cfg.Chat.WarnAction {
		t.Fatalf("warn action mismatch: got %q want %q", got.Chat.WarnAction, cfg.Chat.WarnAction)
	}
	if got.Chat.BotMessageTTL != cfg.Chat.BotMessageTTL {
		t.Fatalf("ttl mismatch: got %d want %d", got.Chat.BotMessageTTL, cfg.Chat.BotMessageTTL)
	}
	if got.RPCommands["тест"] != "сделал" {
		t.Fatalf("rp command mismatch: %#v", got.RPCommands["тест"])
	}
	if got.Gifts["тест"] != (Gift{Price: 42, Emoji: "🎁"}) {
		t.Fatalf("gift mismatch: %#v", got.Gifts["тест"])
	}
	if got.CommandSettings["help"] != (commandSettingConfig{Enabled: false, MinRank: 2}) {
		t.Fatalf("command setting mismatch: %#v", got.CommandSettings["help"])
	}
}

func TestParseConfigRejectsDuplicateEntries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfg.kdl")
	content := `bot {
	token "token"
	allowed-chat-id -1001
	vip-admin-id 1
}

command-settings {
	command "help" true 0
	command "help" false 1
}
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	_, err := parseConfigFile(path)
	if err == nil {
		t.Fatal("expected duplicate command error")
	}
	if !strings.Contains(err.Error(), `duplicate command "help"`) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateAppConfigRejectsInvalidValues(t *testing.T) {
	cfg := defaultAppConfig()
	cfg.Bot.Token = "token"
	cfg.Chat.WarnAction = "kick"

	if err := validateAppConfig(cfg); err == nil {
		t.Fatal("expected validation error for invalid warn action")
	}

	cfg = defaultAppConfig()
	cfg.Bot.Token = "token"
	cfg.CommandSettings["nope"] = commandSettingConfig{Enabled: true, MinRank: 0}

	if err := validateAppConfig(cfg); err == nil {
		t.Fatal("expected validation error for unknown command key")
	}
}
