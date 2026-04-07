package openiris

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/sblinch/kdl-go"
	"github.com/sblinch/kdl-go/document"
)

const (
	cfgPath        = "cfg.kdl"
	cfgExamplePath = "cfg.kdl.ex"
)

type botConfig struct {
	Token         string
	AllowedChatID int64
	VIPAdminID    int64
}

type chatConfig struct {
	Rules           string
	WelcomeMessage  string
	WarnLimit       int
	WarnAction      string
	WarnActionTime  string
	WarnDefaultTime string
	InviteLink      string
	BotMessageTTL   int
}

type commandSettingConfig struct {
	Enabled bool
	MinRank int
}

type appConfig struct {
	Bot             botConfig
	Chat            chatConfig
	Ranks           map[int]string
	RPCommands      map[string]string
	Gifts           map[string]Gift
	CommandSettings map[string]commandSettingConfig
}

var (
	appCfg   appConfig
	appCfgMu sync.RWMutex
)

func initConfigFromFile() error {
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return err
	}

	appCfgMu.Lock()
	appCfg = cfg
	applyRuntimeConfigLocked()
	appCfgMu.Unlock()
	return nil
}

func loadConfig(path string) (appConfig, error) {
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return appConfig{}, fmt.Errorf("cfg.kdl not found; create it from cfg.kdl.example")
		}
		return appConfig{}, err
	}

	cfg, err := parseConfigFile(path)
	if err != nil {
		return appConfig{}, err
	}
	fillConfigDefaults(&cfg)
	if err := validateAppConfig(cfg); err != nil {
		return appConfig{}, err
	}
	return cfg, nil
}

func defaultAppConfig() appConfig {
	return appConfig{
		Bot: botConfig{
			AllowedChatID: defaultAllowedChatID,
			VIPAdminID:    defaultVIPAdminID,
		},
		Chat: chatConfig{
			WarnLimit:       3,
			WarnAction:      moderationActionMute,
			WarnActionTime:  "1д",
			WarnDefaultTime: "1д",
			InviteLink:      "",
			BotMessageTTL:   0,
		},
		Ranks:           defaultRanks(),
		RPCommands:      defaultRPCommands(),
		Gifts:           defaultGifts(),
		CommandSettings: defaultCommandSettings(),
	}
}

func defaultRanks() map[int]string {
	return map[int]string{
		5: "👑 Создатель",
		4: "🌟 Старший админ",
		3: "⭐ Младший админ",
		2: "🛡 Старший модератор",
		1: "🗡 Младший модератор",
		0: "👤 Участник",
	}
}

func defaultRPCommands() map[string]string {
	return map[string]string{
		"обнять":     "обнял",
		"поцеловать": "поцеловал",
		"казнить":    "казнил",
		"убить":      "убил",
		"погладить":  "погладил",
		"ударить":    "ударил",
	}
}

func defaultGifts() map[string]Gift {
	return map[string]Gift{
		"конфеты": {Price: 50, Emoji: "🍬"},
		"цветы":   {Price: 100, Emoji: "💐"},
		"кольцо":  {Price: 200, Emoji: "💍"},
		"айфон":   {Price: 500, Emoji: "📱"},
	}
}

func defaultCommandSettings() map[string]commandSettingConfig {
	out := make(map[string]commandSettingConfig, len(commandsCatalog))
	for _, cmd := range commandsCatalog {
		out[cmd.Key] = commandSettingConfig{Enabled: true, MinRank: cmd.DefaultRank}
	}
	return out
}

func fillConfigDefaults(cfg *appConfig) {
	defaults := defaultAppConfig()
	fillBotConfigDefaults(&cfg.Bot, defaults.Bot)
	fillChatConfigDefaults(&cfg.Chat, defaults.Chat)
	fillRankDefaults(&cfg.Ranks, defaults.Ranks)
	fillRPCommandDefaults(&cfg.RPCommands, defaults.RPCommands)
	fillGiftDefaults(&cfg.Gifts, defaults.Gifts)
	fillCommandSettingDefaults(&cfg.CommandSettings, defaults.CommandSettings)
}

func fillBotConfigDefaults(cfg *botConfig, defaults botConfig) {
	if cfg.AllowedChatID == 0 {
		cfg.AllowedChatID = defaults.AllowedChatID
	}
	if cfg.VIPAdminID == 0 {
		cfg.VIPAdminID = defaults.VIPAdminID
	}
}

func fillChatConfigDefaults(cfg *chatConfig, defaults chatConfig) {
	if cfg.WarnLimit <= 0 {
		cfg.WarnLimit = defaults.WarnLimit
	}
	if cfg.WarnAction == "" {
		cfg.WarnAction = defaults.WarnAction
	}
	if cfg.WarnActionTime == "" {
		cfg.WarnActionTime = defaults.WarnActionTime
	}
	if cfg.WarnDefaultTime == "" {
		cfg.WarnDefaultTime = defaults.WarnDefaultTime
	}
	if cfg.BotMessageTTL < 0 {
		cfg.BotMessageTTL = 0
	}
}

func fillRankDefaults(cfg *map[int]string, defaults map[int]string) {
	if *cfg == nil {
		*cfg = map[int]string{}
	}
	for key, value := range defaults {
		if (*cfg)[key] == "" {
			(*cfg)[key] = value
		}
	}
}

func fillRPCommandDefaults(cfg *map[string]string, defaults map[string]string) {
	if *cfg == nil {
		*cfg = map[string]string{}
	}
	for key, value := range defaults {
		if (*cfg)[key] == "" {
			(*cfg)[key] = value
		}
	}
}

func fillGiftDefaults(cfg *map[string]Gift, defaults map[string]Gift) {
	if *cfg == nil {
		*cfg = map[string]Gift{}
	}
	for key, value := range defaults {
		if _, ok := (*cfg)[key]; !ok {
			(*cfg)[key] = value
		}
	}
}

func fillCommandSettingDefaults(cfg *map[string]commandSettingConfig, defaults map[string]commandSettingConfig) {
	if *cfg == nil {
		*cfg = map[string]commandSettingConfig{}
	}
	for key, value := range defaults {
		if _, ok := (*cfg)[key]; !ok {
			(*cfg)[key] = value
			continue
		}
		(*cfg)[key] = normalizeCommandSetting((*cfg)[key])
	}
}

func normalizeCommandSetting(setting commandSettingConfig) commandSettingConfig {
	if setting.MinRank < 0 {
		setting.MinRank = 0
	}
	if setting.MinRank > 5 {
		setting.MinRank = 5
	}
	return setting
}

func parseConfigFile(path string) (appConfig, error) {
	cfg := appConfig{
		Ranks:           map[int]string{},
		RPCommands:      map[string]string{},
		Gifts:           map[string]Gift{},
		CommandSettings: map[string]commandSettingConfig{},
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return appConfig{}, err
	}
	doc, err := kdl.Parse(strings.NewReader(string(data)))
	if err != nil {
		return appConfig{}, fmt.Errorf("parse cfg.kdl: %w", err)
	}

	seenSections := map[string]bool{}
	for _, node := range doc.Nodes {
		name := nodeName(node)
		if seenSections[name] {
			return appConfig{}, fmt.Errorf("cfg.kdl: duplicate top-level section %q", name)
		}
		seenSections[name] = true

		switch name {
		case "bot":
			if err := parseBotSection(node, &cfg); err != nil {
				return appConfig{}, err
			}
		case "chat":
			if err := parseChatSection(node, &cfg); err != nil {
				return appConfig{}, err
			}
		case "ranks":
			if err := parseRanksSection(node, &cfg); err != nil {
				return appConfig{}, err
			}
		case "rp-commands":
			if err := parseRPCommandsSection(node, &cfg); err != nil {
				return appConfig{}, err
			}
		case "gifts":
			if err := parseGiftsSection(node, &cfg); err != nil {
				return appConfig{}, err
			}
		case "command-settings":
			if err := parseCommandSettingsSection(node, &cfg); err != nil {
				return appConfig{}, err
			}
		default:
			return appConfig{}, fmt.Errorf("cfg.kdl: unknown top-level section %q", name)
		}
	}

	if cfg.Bot.Token == "" {
		return appConfig{}, fmt.Errorf("cfg.kdl: bot.token is required")
	}
	return cfg, nil
}

func parseBotSection(node *document.Node, cfg *appConfig) error {
	seen := map[string]bool{}
	for _, child := range node.Children {
		childName := nodeName(child)
		if len(child.Arguments) != 1 {
			return fmt.Errorf("cfg.kdl bot.%s: expected exactly 1 argument", childName)
		}
		if seen[childName] {
			return fmt.Errorf("cfg.kdl bot: duplicate node %q", childName)
		}
		seen[childName] = true
		switch childName {
		case "token":
			value, err := valueString(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl bot.token: %w", err)
			}
			cfg.Bot.Token = value
		case "allowed-chat-id":
			value, err := valueInt64(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl bot.allowed-chat-id: %w", err)
			}
			cfg.Bot.AllowedChatID = value
		case "vip-admin-id":
			value, err := valueInt64(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl bot.vip-admin-id: %w", err)
			}
			cfg.Bot.VIPAdminID = value
		default:
			return fmt.Errorf("cfg.kdl bot: unknown node %q", nodeName(child))
		}
	}
	return nil
}

func parseChatSection(node *document.Node, cfg *appConfig) error {
	seen := map[string]bool{}
	for _, child := range node.Children {
		childName := nodeName(child)
		if len(child.Arguments) != 1 {
			return fmt.Errorf("cfg.kdl chat.%s: expected exactly 1 argument", childName)
		}
		if seen[childName] {
			return fmt.Errorf("cfg.kdl chat: duplicate node %q", childName)
		}
		seen[childName] = true
		switch childName {
		case "rules":
			value, err := valueString(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl chat.rules: %w", err)
			}
			cfg.Chat.Rules = value
		case "welcome-msg":
			value, err := valueString(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl chat.welcome-msg: %w", err)
			}
			cfg.Chat.WelcomeMessage = value
		case "warn-limit":
			value, err := valueInt64(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl chat.warn-limit: %w", err)
			}
			cfg.Chat.WarnLimit = int(value)
		case "warn-action":
			value, err := valueString(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl chat.warn-action: %w", err)
			}
			cfg.Chat.WarnAction = value
		case "warn-action-time":
			value, err := valueString(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl chat.warn-action-time: %w", err)
			}
			cfg.Chat.WarnActionTime = value
		case "warn-default-time":
			value, err := valueString(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl chat.warn-default-time: %w", err)
			}
			cfg.Chat.WarnDefaultTime = value
		case "invite-link":
			value, err := valueString(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl chat.invite-link: %w", err)
			}
			cfg.Chat.InviteLink = value
		case "bot-msg-ttl":
			value, err := valueInt64(child.Arguments[0])
			if err != nil {
				return fmt.Errorf("cfg.kdl chat.bot-msg-ttl: %w", err)
			}
			cfg.Chat.BotMessageTTL = int(value)
		default:
			return fmt.Errorf("cfg.kdl chat: unknown node %q", nodeName(child))
		}
	}
	return nil
}

func parseRanksSection(node *document.Node, cfg *appConfig) error {
	seenRanks := map[int]bool{}
	for _, child := range node.Children {
		if nodeName(child) != "rank" || len(child.Arguments) != 2 {
			return fmt.Errorf("cfg.kdl ranks: expected `rank <int> <string>`")
		}
		key, err := valueInt64(child.Arguments[0])
		if err != nil {
			return fmt.Errorf("cfg.kdl ranks.rank: %w", err)
		}
		title, err := valueString(child.Arguments[1])
		if err != nil {
			return fmt.Errorf("cfg.kdl ranks.rank title: %w", err)
		}
		if seenRanks[int(key)] {
			return fmt.Errorf("cfg.kdl ranks: duplicate rank %d", key)
		}
		seenRanks[int(key)] = true
		cfg.Ranks[int(key)] = title
	}
	return nil
}

func parseRPCommandsSection(node *document.Node, cfg *appConfig) error {
	seenCommands := map[string]bool{}
	for _, child := range node.Children {
		if nodeName(child) != "command" || len(child.Arguments) != 2 {
			return fmt.Errorf("cfg.kdl rp-commands: expected `command <trigger> <action>`")
		}
		trigger, err := valueString(child.Arguments[0])
		if err != nil {
			return fmt.Errorf("cfg.kdl rp-commands.command trigger: %w", err)
		}
		action, err := valueString(child.Arguments[1])
		if err != nil {
			return fmt.Errorf("cfg.kdl rp-commands.command action: %w", err)
		}
		if seenCommands[trigger] {
			return fmt.Errorf("cfg.kdl rp-commands: duplicate command %q", trigger)
		}
		seenCommands[trigger] = true
		cfg.RPCommands[trigger] = action
	}
	return nil
}

func parseGiftsSection(node *document.Node, cfg *appConfig) error {
	seenGifts := map[string]bool{}
	for _, child := range node.Children {
		if nodeName(child) != "gift" || len(child.Arguments) != 3 {
			return fmt.Errorf("cfg.kdl gifts: expected `gift <name> <price> <emoji>`")
		}
		price, err := valueInt64(child.Arguments[1])
		if err != nil {
			return fmt.Errorf("cfg.kdl gifts.gift price: %w", err)
		}
		name, err := valueString(child.Arguments[0])
		if err != nil {
			return fmt.Errorf("cfg.kdl gifts.gift name: %w", err)
		}
		emoji, err := valueString(child.Arguments[2])
		if err != nil {
			return fmt.Errorf("cfg.kdl gifts.gift emoji: %w", err)
		}
		if seenGifts[name] {
			return fmt.Errorf("cfg.kdl gifts: duplicate gift %q", name)
		}
		seenGifts[name] = true
		cfg.Gifts[name] = Gift{
			Price: int(price),
			Emoji: emoji,
		}
	}
	return nil
}

func parseCommandSettingsSection(node *document.Node, cfg *appConfig) error {
	seenCommands := map[string]bool{}
	for _, child := range node.Children {
		if nodeName(child) != "command" || len(child.Arguments) != 3 {
			return fmt.Errorf("cfg.kdl command-settings: expected `command <key> <bool> <rank>`")
		}
		enabled, err := valueBool(child.Arguments[1])
		if err != nil {
			return fmt.Errorf("cfg.kdl command-settings.command enabled: %w", err)
		}
		minRank, err := valueInt64(child.Arguments[2])
		if err != nil {
			return fmt.Errorf("cfg.kdl command-settings.command min-rank: %w", err)
		}
		key, err := valueString(child.Arguments[0])
		if err != nil {
			return fmt.Errorf("cfg.kdl command-settings.command key: %w", err)
		}
		if seenCommands[key] {
			return fmt.Errorf("cfg.kdl command-settings: duplicate command %q", key)
		}
		seenCommands[key] = true
		cfg.CommandSettings[key] = commandSettingConfig{
			Enabled: enabled,
			MinRank: int(minRank),
		}
	}
	return nil
}

func saveConfigFile(path string, cfg appConfig) error {
	doc := document.New()
	doc.AddNode(buildBotNode(cfg.Bot))
	doc.AddNode(buildChatNode(cfg.Chat))
	doc.AddNode(buildRanksNode(cfg.Ranks))
	doc.AddNode(buildRPCommandsNode(cfg.RPCommands))
	doc.AddNode(buildGiftsNode(cfg.Gifts))
	doc.AddNode(buildCommandSettingsNode(cfg.CommandSettings))

	tempPath := path + ".tmp"
	file, err := os.Create(tempPath)
	if err != nil {
		return err
	}
	cleanupTemp := true
	defer func() {
		file.Close()
		if cleanupTemp {
			_ = os.Remove(tempPath)
		}
	}()

	if _, err := file.WriteString("// Managed by OpenIris\n"); err != nil {
		return err
	}
	if err := kdl.Generate(doc, file); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	if err := syncParentDir(path); err != nil {
		return err
	}
	cleanupTemp = false
	return nil
}

func syncParentDir(path string) error {
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func buildBotNode(cfg botConfig) *document.Node {
	node := namedNode("bot")
	node.AddNode(stringNode("token", cfg.Token))
	node.AddNode(intNode("allowed-chat-id", cfg.AllowedChatID))
	node.AddNode(intNode("vip-admin-id", cfg.VIPAdminID))
	return node
}

func buildChatNode(cfg chatConfig) *document.Node {
	node := namedNode("chat")
	node.AddNode(stringNode("rules", cfg.Rules))
	node.AddNode(stringNode("welcome-msg", cfg.WelcomeMessage))
	node.AddNode(intNode("warn-limit", int64(cfg.WarnLimit)))
	node.AddNode(stringNode("warn-action", cfg.WarnAction))
	node.AddNode(stringNode("warn-action-time", cfg.WarnActionTime))
	node.AddNode(stringNode("warn-default-time", cfg.WarnDefaultTime))
	node.AddNode(stringNode("invite-link", cfg.InviteLink))
	node.AddNode(intNode("bot-msg-ttl", int64(cfg.BotMessageTTL)))
	return node
}

func buildRanksNode(ranks map[int]string) *document.Node {
	keys := make([]int, 0, len(ranks))
	for key := range ranks {
		keys = append(keys, key)
	}
	sort.Ints(keys)

	node := namedNode("ranks")
	for _, key := range keys {
		child := namedNode("rank")
		child.AddArgument(int64(key), "")
		child.AddArgument(ranks[key], "")
		node.AddNode(child)
	}
	return node
}

func buildRPCommandsNode(commands map[string]string) *document.Node {
	keys := make([]string, 0, len(commands))
	for key := range commands {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	node := namedNode("rp-commands")
	for _, key := range keys {
		child := namedNode("command")
		child.AddArgument(key, "")
		child.AddArgument(commands[key], "")
		node.AddNode(child)
	}
	return node
}

func buildGiftsNode(gifts map[string]Gift) *document.Node {
	keys := make([]string, 0, len(gifts))
	for key := range gifts {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	node := namedNode("gifts")
	for _, key := range keys {
		gift := gifts[key]
		child := namedNode("gift")
		child.AddArgument(key, "")
		child.AddArgument(int64(gift.Price), "")
		child.AddArgument(gift.Emoji, "")
		node.AddNode(child)
	}
	return node
}

func buildCommandSettingsNode(settings map[string]commandSettingConfig) *document.Node {
	keys := make([]string, 0, len(settings))
	for key := range settings {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	node := namedNode("command-settings")
	for _, key := range keys {
		setting := settings[key]
		child := namedNode("command")
		child.AddArgument(key, "")
		child.AddArgument(setting.Enabled, "")
		child.AddArgument(int64(setting.MinRank), "")
		node.AddNode(child)
	}
	return node
}

func namedNode(name string) *document.Node {
	node := document.NewNode()
	node.SetName(name)
	return node
}

func stringNode(name string, value string) *document.Node {
	node := namedNode(name)
	node.AddArgument(value, "")
	return node
}

func intNode(name string, value int64) *document.Node {
	node := namedNode(name)
	node.AddArgument(value, "")
	return node
}

func nodeName(node *document.Node) string {
	if node == nil || node.Name == nil {
		return ""
	}
	if value, err := valueString(node.Name); err == nil {
		return value
	}
	return ""
}

func valueString(value *document.Value) (string, error) {
	if value == nil || value.Value == nil {
		return "", fmt.Errorf("expected string, got null")
	}
	if v, ok := value.Value.(string); ok {
		return v, nil
	}
	return "", fmt.Errorf("expected string, got %T", value.Value)
}

func valueInt64(value *document.Value) (int64, error) {
	if value == nil || value.Value == nil {
		return 0, fmt.Errorf("expected integer, got null")
	}
	switch v := value.Value.(type) {
	case int:
		return int64(v), nil
	case int8:
		return int64(v), nil
	case int16:
		return int64(v), nil
	case int32:
		return int64(v), nil
	case int64:
		return v, nil
	case uint:
		return int64(v), nil
	case uint8:
		return int64(v), nil
	case uint16:
		return int64(v), nil
	case uint32:
		return int64(v), nil
	case uint64:
		return int64(v), nil
	default:
		return 0, fmt.Errorf("expected integer, got %T", value.Value)
	}
}

func valueBool(value *document.Value) (bool, error) {
	if value == nil || value.Value == nil {
		return false, fmt.Errorf("expected bool, got null")
	}
	if v, ok := value.Value.(bool); ok {
		return v, nil
	}
	return false, fmt.Errorf("expected bool, got %T", value.Value)
}

func applyRuntimeConfigLocked() {
	botToken = appCfg.Bot.Token
	vipAdminID = appCfg.Bot.VIPAdminID
	allowedChatID = appCfg.Bot.AllowedChatID
	ranks = cloneRanks(appCfg.Ranks)
	rpCommands = cloneRPCommands(appCfg.RPCommands)
	gifts = cloneGifts(appCfg.Gifts)
}

func updateConfig(mutator func(*appConfig)) error {
	appCfgMu.Lock()
	defer appCfgMu.Unlock()

	next := cloneAppConfig(appCfg)
	mutator(&next)
	fillConfigDefaults(&next)
	if err := validateAppConfig(next); err != nil {
		return err
	}
	if err := saveConfigFile(cfgPath, next); err != nil {
		return err
	}
	appCfg = next
	applyRuntimeConfigLocked()
	return nil
}

func cloneAppConfig(src appConfig) appConfig {
	return appConfig{
		Bot:             src.Bot,
		Chat:            src.Chat,
		Ranks:           cloneRanks(src.Ranks),
		RPCommands:      cloneRPCommands(src.RPCommands),
		Gifts:           cloneGifts(src.Gifts),
		CommandSettings: cloneCommandSettings(src.CommandSettings),
	}
}

func cloneRanks(src map[int]string) map[int]string {
	out := make(map[int]string, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}

func cloneRPCommands(src map[string]string) map[string]string {
	out := make(map[string]string, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}

func cloneGifts(src map[string]Gift) map[string]Gift {
	out := make(map[string]Gift, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}

func cloneCommandSettings(src map[string]commandSettingConfig) map[string]commandSettingConfig {
	out := make(map[string]commandSettingConfig, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}

func validateAppConfig(cfg appConfig) error {
	if err := validateBotConfig(cfg.Bot); err != nil {
		return err
	}
	if err := validateChatConfig(cfg.Chat); err != nil {
		return err
	}
	if err := validateRanksConfig(cfg.Ranks); err != nil {
		return err
	}
	if err := validateRPCommandsConfig(cfg.RPCommands); err != nil {
		return err
	}
	if err := validateGiftsConfig(cfg.Gifts); err != nil {
		return err
	}
	return validateCommandSettingsConfig(cfg.CommandSettings)
}

func validateBotConfig(cfg botConfig) error {
	if strings.TrimSpace(cfg.Token) == "" {
		return fmt.Errorf("cfg.kdl: bot.token is required")
	}
	return nil
}

func validateChatConfig(cfg chatConfig) error {
	if cfg.WarnLimit <= 0 {
		return fmt.Errorf("cfg.kdl: chat.warn-limit must be greater than 0")
	}
	if cfg.BotMessageTTL < 0 {
		return fmt.Errorf("cfg.kdl: chat.bot-msg-ttl must be >= 0")
	}
	switch cfg.WarnAction {
	case moderationActionMute, moderationActionBan:
		return nil
	default:
		return fmt.Errorf("cfg.kdl: chat.warn-action must be %q or %q", moderationActionMute, moderationActionBan)
	}
}

func validateRanksConfig(ranks map[int]string) error {
	for rank := range ranks {
		if rank < 0 || rank > 5 {
			return fmt.Errorf("cfg.kdl: ranks.rank key %d out of range 0..5", rank)
		}
	}
	return nil
}

func validateRPCommandsConfig(commands map[string]string) error {
	for trigger, action := range commands {
		if strings.TrimSpace(trigger) == "" {
			return fmt.Errorf("cfg.kdl: rp-commands.command trigger must not be empty")
		}
		if strings.TrimSpace(action) == "" {
			return fmt.Errorf("cfg.kdl: rp-commands.command action must not be empty")
		}
	}
	return nil
}

func validateGiftsConfig(gifts map[string]Gift) error {
	for name, gift := range gifts {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("cfg.kdl: gifts.gift name must not be empty")
		}
		if gift.Price < 0 {
			return fmt.Errorf("cfg.kdl: gifts.gift %q price must be >= 0", name)
		}
		if strings.TrimSpace(gift.Emoji) == "" {
			return fmt.Errorf("cfg.kdl: gifts.gift %q emoji must not be empty", name)
		}
	}
	return nil
}

func validateCommandSettingsConfig(settings map[string]commandSettingConfig) error {
	validCommands := validCommandKeys()
	for key, setting := range settings {
		if !validCommands[key] {
			return fmt.Errorf("cfg.kdl: unknown command-settings command %q", key)
		}
		if setting.MinRank < 0 || setting.MinRank > 5 {
			return fmt.Errorf("cfg.kdl: command-settings command %q min-rank out of range 0..5", key)
		}
	}
	return nil
}

func validCommandKeys() map[string]bool {
	keys := make(map[string]bool, len(commandsCatalog))
	for _, cmd := range commandsCatalog {
		keys[cmd.Key] = true
	}
	return keys
}

func getChatConfigSnapshot() chatConfig {
	appCfgMu.RLock()
	defer appCfgMu.RUnlock()
	return appCfg.Chat
}

func getConfiguredRules() string {
	appCfgMu.RLock()
	defer appCfgMu.RUnlock()
	return appCfg.Chat.Rules
}

func setConfiguredRules(value string) error {
	return updateConfig(func(cfg *appConfig) {
		cfg.Chat.Rules = value
	})
}

func getConfiguredWelcomeMessage() string {
	appCfgMu.RLock()
	defer appCfgMu.RUnlock()
	return appCfg.Chat.WelcomeMessage
}

func setConfiguredWelcomeMessage(value string) error {
	return updateConfig(func(cfg *appConfig) {
		cfg.Chat.WelcomeMessage = value
	})
}

func getConfiguredInviteLink() string {
	appCfgMu.RLock()
	defer appCfgMu.RUnlock()
	return appCfg.Chat.InviteLink
}

func getConfiguredCommandSetting(commandKey string) (commandSettingConfig, bool) {
	appCfgMu.RLock()
	defer appCfgMu.RUnlock()
	value, ok := appCfg.CommandSettings[commandKey]
	return value, ok
}
