package openiris

import (
	"database/sql"
	"fmt"
	"html"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

type moduleMeta struct {
	Key         string
	Title       string
	Description string
}

type commandMeta struct {
	Key         string
	Module      string
	Title       string
	Description string
	DefaultRank int
}

type adminPanelAction struct {
	Kind   string
	ChatID int64
	Added  time.Time
}

var (
	nicknameAllowedChars = regexp.MustCompile(`[^0-9A-Za-zА-Яа-яЁё ]+`)
	adminPanelActions    = map[string]adminPanelAction{}
	adminPanelActionsMu  sync.Mutex

	modulesCatalog = []moduleMeta{
		{Key: "profile", Title: "Профиль", Description: "Инфо, ник, описание, VIP"},
		{Key: "economy", Title: "Экономика", Description: "Ферма и репутация"},
		{Key: "marriage", Title: "Брак", Description: "Пары и подарки"},
		{Key: "clans", Title: "Кланы", Description: "Кланы и участники"},
		{Key: "clubs", Title: "Кружки", Description: "Кружки и участники"},
		{Key: "moderation", Title: "Модерация", Description: "Баны, муты, варны"},
		{Key: "rp", Title: "РП", Description: "Стандартные и кастомные РП"},
		{Key: "panel", Title: "Панель", Description: "Панель управления"},
	}

	commandsCatalog = []commandMeta{
		{Key: "info", Module: "profile", Title: "инфо", Description: "Информация о боте", DefaultRank: 0},
		{Key: "ping", Module: "profile", Title: "пинг", Description: "Проверка ответа", DefaultRank: 0},
		{Key: "help", Module: "profile", Title: "помощь", Description: "Список команд", DefaultRank: 0},
		{Key: "chat_info", Module: "profile", Title: "чат инфо", Description: "Информация о чате", DefaultRank: 0},
		{Key: "who_admin", Module: "profile", Title: "кто админ", Description: "Список админов", DefaultRank: 0},
		{Key: "who_vip", Module: "profile", Title: "кто вип", Description: "Список VIP", DefaultRank: 0},
		{Key: "profile_view", Module: "profile", Title: "кто ты / кто я", Description: "Профиль пользователя", DefaultRank: 0},
		{Key: "nickname_view", Module: "profile", Title: "ник", Description: "Посмотреть ник", DefaultRank: 0},
		{Key: "description_view", Module: "profile", Title: "описание", Description: "Посмотреть описание", DefaultRank: 0},
		{Key: "vip_status", Module: "profile", Title: "вип", Description: "Статус VIP", DefaultRank: 0},
		{Key: "nickname_set", Module: "profile", Title: "+ник", Description: "Изменить ник", DefaultRank: 0},
		{Key: "description_set", Module: "profile", Title: "+описание", Description: "Изменить описание", DefaultRank: 0},
		{Key: "vip_emoji_set", Module: "profile", Title: "+випэмодзи", Description: "Префикс VIP-эмодзи", DefaultRank: 0},
		{Key: "rules_view", Module: "profile", Title: "правила", Description: "Посмотреть правила", DefaultRank: 0},
		{Key: "rules_set", Module: "profile", Title: "+правила", Description: "Изменить правила", DefaultRank: 5},
		{Key: "welcome_set", Module: "profile", Title: "+приветствие", Description: "Изменить приветствие", DefaultRank: 5},
		{Key: "rank_set", Module: "profile", Title: "+ранг", Description: "Выдать ранг", DefaultRank: 5},
		{Key: "vip_manage", Module: "profile", Title: "+вип / -вип", Description: "Выдать или снять VIP", DefaultRank: 5},
		{Key: "custom_rp_add", Module: "profile", Title: "+командарп", Description: "Создать кастомную РП", DefaultRank: 0},
		{Key: "custom_rp_list", Module: "profile", Title: "мои рп", Description: "Мои кастомные РП", DefaultRank: 0},
		{Key: "chat_settings", Module: "profile", Title: "Настройки чата", Description: "Лимиты варнов и ссылка", DefaultRank: 5},
		{Key: "farm", Module: "economy", Title: "ферма", Description: "Ферма", DefaultRank: 0},
		{Key: "rep_add", Module: "economy", Title: "+реп", Description: "Повысить репутацию", DefaultRank: 0},
		{Key: "rep_remove", Module: "economy", Title: "-реп", Description: "Понизить репутацию", DefaultRank: 0},
		{Key: "rep_top", Module: "economy", Title: "топ реп", Description: "Рейтинг репутации", DefaultRank: 0},
		{Key: "marry", Module: "marriage", Title: "брак", Description: "Предложение брака", DefaultRank: 0},
		{Key: "divorce", Module: "marriage", Title: "развод", Description: "Развод", DefaultRank: 0},
		{Key: "marriages", Module: "marriage", Title: "браки", Description: "Список браков", DefaultRank: 0},
		{Key: "gift", Module: "marriage", Title: "подарить", Description: "Подарок паре", DefaultRank: 0},
		{Key: "clan_commands", Module: "clans", Title: "Команды кланов", Description: "Все команды кланов", DefaultRank: 0},
		{Key: "club_commands", Module: "clubs", Title: "Команды кружков", Description: "Все команды кружков", DefaultRank: 0},
		{Key: "rp_builtin", Module: "rp", Title: "Стандартные РП", Description: "Встроенные РП-команды", DefaultRank: 0},
		{Key: "rp_custom", Module: "rp", Title: "Кастомные РП", Description: "Пользовательские РП", DefaultRank: 0},
		{Key: "ban", Module: "moderation", Title: "бан", Description: "Бан пользователя", DefaultRank: 5},
		{Key: "mute", Module: "moderation", Title: "мут", Description: "Мут пользователя", DefaultRank: 5},
		{Key: "kick", Module: "moderation", Title: "кик", Description: "Кик пользователя", DefaultRank: 5},
		{Key: "warn", Module: "moderation", Title: "варн", Description: "Предупреждение", DefaultRank: 5},
		{Key: "banlist", Module: "moderation", Title: "банлист", Description: "Список банов", DefaultRank: 5},
		{Key: "mutelist", Module: "moderation", Title: "мутлист", Description: "Список мутов", DefaultRank: 5},
		{Key: "warnlist", Module: "moderation", Title: "варнлист", Description: "Список варнов", DefaultRank: 5},
		{Key: "kicklist", Module: "moderation", Title: "киклист", Description: "Список киков", DefaultRank: 5},
		{Key: "pin", Module: "moderation", Title: "+пин / -пин", Description: "Закрепление", DefaultRank: 5},
		{Key: "delete_message", Module: "moderation", Title: "-смс", Description: "Удаление сообщения", DefaultRank: 5},
		{Key: "unban", Module: "moderation", Title: "разбан", Description: "Снять бан", DefaultRank: 5},
		{Key: "unmute", Module: "moderation", Title: "размут", Description: "Снять мут", DefaultRank: 5},
		{Key: "return", Module: "moderation", Title: "вернуть", Description: "Вернуть из ЧС", DefaultRank: 5},
		{Key: "remove_warn", Module: "moderation", Title: "снять варн", Description: "Снять варн", DefaultRank: 5},
		{Key: "clear_warns", Module: "moderation", Title: "снять все варны", Description: "Сброс всех варнов", DefaultRank: 5},
		{Key: "demote_all", Module: "moderation", Title: "снять всех", Description: "Разжаловать всех", DefaultRank: 5},
		{Key: "demote_me", Module: "moderation", Title: "разжаловать меня", Description: "Саморазжалование", DefaultRank: 5},
		{Key: "summon_mods", Module: "moderation", Title: "созвать модеров", Description: "Вызов модеров", DefaultRank: 5},
		{Key: "panel", Module: "panel", Title: "панель", Description: "Панель управления", DefaultRank: 5},
	}

	commandCatalogByKey = map[string]commandMeta{}
	moduleCatalogByKey  = map[string]moduleMeta{}
)

func init() {
	for _, module := range modulesCatalog {
		moduleCatalogByKey[module.Key] = module
	}
	for _, cmd := range commandsCatalog {
		commandCatalogByKey[cmd.Key] = cmd
	}
}

func ensureChatConfig(chatID int64) {
	_ = chatID
}

func getBotMessageTTL(chatID int64) int {
	_ = chatID
	ttl := getChatConfigSnapshot().BotMessageTTL
	if ttl < 0 {
		return 0
	}
	return ttl
}

func getCommandSetting(chatID int64, commandKey string) (enabled bool, minRank int) {
	_ = chatID
	meta, ok := commandCatalogByKey[commandKey]
	if !ok {
		return true, 0
	}
	if setting, exists := getConfiguredCommandSetting(commandKey); exists {
		return setting.Enabled, setting.MinRank
	}
	return true, meta.DefaultRank
}

func canUseCommand(bot *telego.Bot, msg *telego.Message, commandKey string) bool {
	if canUserAccessCommand(msg.Chat.ID, msg.From.ID, commandKey, bot) {
		return true
	}
	enabled, minRank := getCommandSetting(msg.Chat.ID, commandKey)
	if !enabled {
		sendMsg(bot, msg.Chat.ID, "🚫 | Эта команда отключена в настройках чата.")
		return false
	}
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("🚫 | Для этой команды нужен ранг не ниже: %s.", ranks[minRank]))
	return false
}

func canUserAccessCommand(chatID int64, userID int64, commandKey string, bot *telego.Bot) bool {
	if _, ok := commandCatalogByKey[commandKey]; !ok {
		return true
	}
	enabled, minRank := getCommandSetting(chatID, commandKey)
	if !enabled {
		return false
	}
	if minRank <= 0 {
		return true
	}
	return getUserRank(userID, chatID, bot) >= minRank
}

func setCommandEnabled(chatID int64, commandKey string, enabled bool) {
	_ = chatID
	meta, ok := commandCatalogByKey[commandKey]
	if !ok {
		return
	}
	_ = updateConfig(func(cfg *appConfig) {
		current := cfg.CommandSettings[commandKey]
		current.Enabled = enabled
		if current.MinRank < 0 || current.MinRank > 5 {
			current.MinRank = meta.DefaultRank
		}
		cfg.CommandSettings[commandKey] = current
	})
}

func setCommandMinRank(chatID int64, commandKey string, minRank int) {
	_ = chatID
	if minRank < 0 {
		minRank = 0
	}
	if minRank > 5 {
		minRank = 5
	}
	enabled, _ := getCommandSetting(chatID, commandKey)
	_ = updateConfig(func(cfg *appConfig) {
		cfg.CommandSettings[commandKey] = commandSettingConfig{Enabled: enabled, MinRank: minRank}
	})
}

func applyCommandTemplate(chatID int64, template string) {
	_ = chatID
	_ = updateConfig(func(cfg *appConfig) {
		for _, cmd := range commandsCatalog {
			minRank := cmd.DefaultRank
			enabled := true
			switch template {
			case "safe":
				minRank = cmd.DefaultRank
				switch cmd.Key {
				case "panel", "rules_set", "welcome_set", "rank_set", "chat_settings":
					minRank = 4
				case "vip_manage", "demote_all":
					minRank = 5
				case "ban", "mute", "kick", "warn", "unban", "unmute", "return", "clear_warns":
					minRank = 2
				case "banlist", "mutelist", "warnlist", "kicklist", "pin", "delete_message", "remove_warn", "summon_mods", "demote_me":
					minRank = 1
				}
			case "simple":
				switch cmd.Module {
				case "moderation", "panel":
					minRank = 1
				default:
					minRank = cmd.DefaultRank
				}
				switch cmd.Key {
				case "rules_set", "welcome_set", "rank_set", "chat_settings":
					minRank = 3
				case "vip_manage":
					minRank = 4
				case "demote_all":
					minRank = 5
				}
				enabled = true
			}
			cfg.CommandSettings[cmd.Key] = commandSettingConfig{Enabled: enabled, MinRank: minRank}
		}
	})
}

func renderCommandSettingsText(chatID int64, page int) string {
	const perPage = 8
	total := len(commandsCatalog)
	curPage, totalPages, offset := getPageBounds(total, page, perPage)
	if totalPages == 0 {
		totalPages = 1
		curPage = 1
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("🎛 <b>Права команд</b>\n\nСтраница %d/%d\n\n", curPage, totalPages))
	for _, cmd := range commandsCatalog[offset:min(offset+perPage, total)] {
		enabled, minRank := getCommandSetting(chatID, cmd.Key)
		state := "✅"
		if !enabled {
			state = "❌"
		}
		b.WriteString(fmt.Sprintf("%s <b>%s</b>\n", state, cmd.Title))
		b.WriteString(fmt.Sprintf("Модуль: %s | Мин. ранг: %s\n", moduleCatalogByKey[cmd.Module].Title, ranks[minRank]))
		b.WriteString(fmt.Sprintf("<i>%s</i>\n\n", cmd.Description))
	}
	return strings.TrimSpace(b.String())
}

func renderCommandDetailText(chatID int64, commandKey string) string {
	cmd := commandCatalogByKey[commandKey]
	enabled, minRank := getCommandSetting(chatID, commandKey)
	state := "включена"
	if !enabled {
		state = "выключена"
	}
	return fmt.Sprintf("🎚 <b>%s</b>\n\nМодуль: %s\nСостояние: %s\nМин. ранг: %s\n\n<i>%s</i>", cmd.Title, moduleCatalogByKey[cmd.Module].Title, state, ranks[minRank], cmd.Description)
}

func renderMiscSettingsText(chatID int64) string {
	_ = chatID
	chatCfg := getChatConfigSnapshot()
	inviteLink := chatCfg.InviteLink
	if inviteLink == "" {
		inviteLink = "не установлена"
	}
	return fmt.Sprintf(
		"⚙️ <b>Настройки чата</b>\n\n🔹 Автоудаление ответов бота: <b>%d сек</b>\n🔹 Лимит варнов: <b>%d</b>\n🔹 Наказание за лимит: <b>%s</b>\n🔹 Срок наказания: <b>%s</b>\n🔹 Срок варна: <b>%s</b>\n🔹 Ссылка возврата: <b>%s</b>\n\nКоманды:\n<code>+автоудаление [сек]</code>\n<code>+лимитварнов [ч]</code>\n<code>+наказаниеварн [ban/kick/mute]</code>\n<code>+времянаказания [1д]</code>\n<code>+времяварна [1д]</code>\n<code>+ссылка [т.ме]</code>",
		getBotMessageTTL(chatID),
		chatCfg.WarnLimit,
		chatCfg.WarnAction,
		chatCfg.WarnActionTime,
		chatCfg.WarnDefaultTime,
		inviteLink,
	)
}

func renderWarnSettingsText(chatID int64) string {
	_ = chatID
	chatCfg := getChatConfigSnapshot()
	return fmt.Sprintf(
		"🚨 <b>Варны</b>\n\nЛимит: <b>%d</b>\nНаказание: <b>%s</b>\nСрок наказания: <b>%s</b>\nСрок варна: <b>%s</b>\n\nКоманды:\n<code>+лимитварнов [число]</code>\n<code>+наказаниеварн [ban/kick/mute]</code>\n<code>+времянаказания [1д]</code>\n<code>+времяварна [1д]</code>",
		chatCfg.WarnLimit,
		chatCfg.WarnAction,
		chatCfg.WarnActionTime,
		chatCfg.WarnDefaultTime,
	)
}

func renderLinkSettingsText(chatID int64) string {
	_ = chatID
	value := getConfiguredInviteLink()
	if value == "" {
		value = "не установлена"
	}
	return fmt.Sprintf("🔗 <b>Ссылка возврата</b>\n\nТекущее значение:\n<code>%s</code>\n\nКоманда:\n<code>+ссылка [ссылка]</code>", value)
}

func renderAutoDeleteSettingsText(chatID int64) string {
	return fmt.Sprintf("🧹 <b>Автоудаление</b>\n\nОтветы бота удаляются через: <b>%d сек</b>\n\nКоманда:\n<code>+автоудаление [секунды]</code>", getBotMessageTTL(chatID))
}

func renderRulesSettingsText(chatID int64) string {
	_ = chatID
	rulesText := "<i>не установлены</i>"
	if rules := getConfiguredRules(); rules != "" {
		rulesText = rules
	}
	return fmt.Sprintf("📜 <b>Правила</b>\n\nТекущие правила:\n%s\n\nКоманды:\n<code>правила</code>\n<code>+правила [текст]</code>", rulesText)
}

func renderDatabaseSettingsText() string {
	return "🗃 <b>БД</b>\n\nЗдесь доступны ручные правки пользователей через панель.\n\nКак это работает:\n1. Нажми нужное действие.\n2. Сделай reply на пользователя.\n3. Отправь значение, если оно нужно.\n\nПримеры:\n<code>2500</code> для монет\n<code>15</code> для репутации\n<code>3</code> для ранга"
}

func renderSystemSettingsText() string {
	return "💻 <b>Система</b>\n\nСервисные операции бота.\n\nДоступно:\n• показать /etc/os-release\n• перезапуск"
}

func readOSRelease() string {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return fmt.Sprintf("❌ | Не удалось прочитать /etc/os-release: %v", err)
	}
	return "🖥 <b>/etc/os-release</b>\n\n<pre>" + html.EscapeString(string(data)) + "</pre>"
}

func adminActionKey(chatID int64, adminID int64) string {
	return fmt.Sprintf("%d:%d", chatID, adminID)
}

func setAdminPanelAction(chatID int64, adminID int64, kind string) {
	adminPanelActionsMu.Lock()
	defer adminPanelActionsMu.Unlock()
	adminPanelActions[adminActionKey(chatID, adminID)] = adminPanelAction{Kind: kind, ChatID: chatID, Added: time.Now()}
}

func getAdminPanelAction(chatID int64, adminID int64) (adminPanelAction, bool) {
	adminPanelActionsMu.Lock()
	defer adminPanelActionsMu.Unlock()
	key := adminActionKey(chatID, adminID)
	action, ok := adminPanelActions[key]
	return action, ok
}

func clearAdminPanelAction(chatID int64, adminID int64) {
	adminPanelActionsMu.Lock()
	defer adminPanelActionsMu.Unlock()
	delete(adminPanelActions, adminActionKey(chatID, adminID))
}

func databaseKeyboard(chatID int64) *telego.InlineKeyboardMarkup {
	return tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("💰 Выдать монеты").WithCallbackData(fmt.Sprintf("p_dbact_%d_add_balance", chatID)),
			tu.InlineKeyboardButton("💸 Списать монеты").WithCallbackData(fmt.Sprintf("p_dbact_%d_sub_balance", chatID)),
		),
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("📈 Выдать реп").WithCallbackData(fmt.Sprintf("p_dbact_%d_add_reputation", chatID)),
			tu.InlineKeyboardButton("📉 Списать реп").WithCallbackData(fmt.Sprintf("p_dbact_%d_sub_reputation", chatID)),
		),
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("💎 Выдать VIP").WithCallbackData(fmt.Sprintf("p_dbact_%d_grant_vip", chatID)),
			tu.InlineKeyboardButton("💎 Снять VIP").WithCallbackData(fmt.Sprintf("p_dbact_%d_remove_vip", chatID)),
		),
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("🎖 Выдать ранг").WithCallbackData(fmt.Sprintf("p_dbact_%d_set_rank", chatID)),
			tu.InlineKeyboardButton("🎖 Сбросить ранг").WithCallbackData(fmt.Sprintf("p_dbact_%d_clear_rank", chatID)),
		),
		tu.InlineKeyboardRow(tu.InlineKeyboardButton("🗑 Обнулить БД").WithCallbackData(fmt.Sprintf("p_resetdb_%d", chatID))),
		tu.InlineKeyboardRow(tu.InlineKeyboardButton("⬅️ Назад").WithCallbackData(fmt.Sprintf("p_main_%d", chatID))),
	)
}

func systemKeyboard(chatID int64, showOSRelease bool) *telego.InlineKeyboardMarkup {
	kb := tu.InlineKeyboard()
	if showOSRelease {
		kb.InlineKeyboard = append(kb.InlineKeyboard, tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("🖥 OS Release").WithCallbackData(fmt.Sprintf("p_osrelease_%d", chatID)),
		))
	}
	kb.InlineKeyboard = append(kb.InlineKeyboard,
		tu.InlineKeyboardRow(tu.InlineKeyboardButton("🔄 Рестарт").WithCallbackData(fmt.Sprintf("p_restart_%d", chatID))),
		tu.InlineKeyboardRow(tu.InlineKeyboardButton("⬅️ Назад").WithCallbackData(fmt.Sprintf("p_main_%d", chatID))),
	)
	return kb
}

func resetDatabaseConfirmKeyboard(chatID int64) *telego.InlineKeyboardMarkup {
	return tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("🗑 Да, обнулить").WithCallbackData(fmt.Sprintf("p_resetdbdo_%d", chatID)),
			tu.InlineKeyboardButton("↩️ Отмена").WithCallbackData(fmt.Sprintf("p_database_%d", chatID)),
		),
	)
}

func adminActionPrompt(kind string) string {
	switch kind {
	case "add_balance":
		return "Режим выдачи монет. Сделай reply на пользователя и отправь число."
	case "sub_balance":
		return "Режим списания монет. Сделай reply на пользователя и отправь число."
	case "add_reputation":
		return "Режим выдачи репутации. Сделай reply на пользователя и отправь число."
	case "sub_reputation":
		return "Режим списания репутации. Сделай reply на пользователя и отправь число."
	case "grant_vip":
		return "Режим выдачи VIP. Сделай reply на пользователя и отправь любое сообщение."
	case "remove_vip":
		return "Режим снятия VIP. Сделай reply на пользователя и отправь любое сообщение."
	case "set_rank":
		return "Режим выдачи ранга. Сделай reply на пользователя и отправь число от 0 до 4."
	case "clear_rank":
		return "Режим сброса ранга. Сделай reply на пользователя и отправь любое сообщение."
	default:
		return "Режим панели активирован."
	}
}

func panelMainKeyboard(chatID int64, isPrivate bool, canManageSystem bool) *telego.InlineKeyboardMarkup {
	kb := tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("🎛 Команды").WithCallbackData(fmt.Sprintf("p_commands_%d_1", chatID)),
			tu.InlineKeyboardButton("🧠 Шаблоны").WithCallbackData(fmt.Sprintf("p_templates_%d", chatID)),
		),
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("🚨 Варны").WithCallbackData(fmt.Sprintf("p_warns_%d", chatID)),
			tu.InlineKeyboardButton("🔗 Ссылка").WithCallbackData(fmt.Sprintf("p_link_%d", chatID)),
		),
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("🧹 Автоудаление").WithCallbackData(fmt.Sprintf("p_autodel_%d", chatID)),
			tu.InlineKeyboardButton("👋 Приветствие").WithCallbackData(fmt.Sprintf("p_welcome_%d", chatID)),
		),
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("📜 Правила").WithCallbackData(fmt.Sprintf("p_rules_%d", chatID)),
			tu.InlineKeyboardButton("🗃 База").WithCallbackData(fmt.Sprintf("p_database_%d", chatID)),
		),
	)
	if canManageSystem {
		kb.InlineKeyboard = append(kb.InlineKeyboard, tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("💻 Система").WithCallbackData(fmt.Sprintf("p_system_%d", chatID)),
		))
	}
	if isPrivate {
		kb.InlineKeyboard = append(kb.InlineKeyboard, tu.InlineKeyboardRow(tu.InlineKeyboardButton("❌ Закрыть").WithCallbackData("p_close")))
	}
	return kb
}

func commandPageKeyboard(chatID int64, page int) *telego.InlineKeyboardMarkup {
	const perPage = 8
	total := len(commandsCatalog)
	curPage, totalPages, offset := getPageBounds(total, page, perPage)
	kb := tu.InlineKeyboard()
	if total > 0 {
		for _, cmd := range commandsCatalog[offset:min(offset+perPage, total)] {
			enabled, minRank := getCommandSetting(chatID, cmd.Key)
			state := "✅"
			if !enabled {
				state = "❌"
			}
			kb.InlineKeyboard = append(kb.InlineKeyboard, tu.InlineKeyboardRow(
				tu.InlineKeyboardButton(fmt.Sprintf("%s %s [%d]", state, cmd.Title, minRank)).WithCallbackData(fmt.Sprintf("p_cmd_%d_%d_%s", chatID, curPage, cmd.Key)),
			))
		}
	}
	nav := make([]telego.InlineKeyboardButton, 0, 2)
	if curPage > 1 {
		nav = append(nav, tu.InlineKeyboardButton("◀️").WithCallbackData(fmt.Sprintf("p_commands_%d_%d", chatID, curPage-1)))
	}
	if curPage < totalPages {
		nav = append(nav, tu.InlineKeyboardButton("▶️").WithCallbackData(fmt.Sprintf("p_commands_%d_%d", chatID, curPage+1)))
	}
	if len(nav) > 0 {
		kb.InlineKeyboard = append(kb.InlineKeyboard, nav)
	}
	kb.InlineKeyboard = append(kb.InlineKeyboard, tu.InlineKeyboardRow(tu.InlineKeyboardButton("⬅️ Назад").WithCallbackData(fmt.Sprintf("p_main_%d", chatID))))
	return kb
}

func commandDetailKeyboard(chatID int64, page int, commandKey string) *telego.InlineKeyboardMarkup {
	enabled, minRank := getCommandSetting(chatID, commandKey)
	state := "Выключить"
	if !enabled {
		state = "Включить"
	}
	kb := tu.InlineKeyboard(
		tu.InlineKeyboardRow(tu.InlineKeyboardButton(state).WithCallbackData(fmt.Sprintf("p_cmdtoggle_%d_%d_%s", chatID, page, commandKey))),
	)
	rankButtons := make([]telego.InlineKeyboardButton, 0, 6)
	for rank := 0; rank <= 5; rank++ {
		label := strconv.Itoa(rank)
		if rank == minRank {
			label = "•" + label
		}
		rankButtons = append(rankButtons, tu.InlineKeyboardButton(label).WithCallbackData(fmt.Sprintf("p_cmdrank_%d_%d_%s_%d", chatID, page, commandKey, rank)))
	}
	kb.InlineKeyboard = append(kb.InlineKeyboard, rankButtons)
	kb.InlineKeyboard = append(kb.InlineKeyboard, tu.InlineKeyboardRow(tu.InlineKeyboardButton("⬅️ Назад").WithCallbackData(fmt.Sprintf("p_commands_%d_%d", chatID, page))))
	return kb
}

func templateKeyboard(chatID int64) *telego.InlineKeyboardMarkup {
	return tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("🛡 Безопасный").WithCallbackData(fmt.Sprintf("p_tpl_%d_safe", chatID)),
			tu.InlineKeyboardButton("⚡ Простой").WithCallbackData(fmt.Sprintf("p_tpl_%d_simple", chatID)),
		),
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("⬅️ Назад").WithCallbackData(fmt.Sprintf("p_main_%d", chatID)),
		),
	)
}

func sanitizeNickname(input string) string {
	clean := nicknameAllowedChars.ReplaceAllString(strings.TrimSpace(input), "")
	return safeSubstring(clean, 30)
}

func parseVIPEmojiInput(text string) string {
	value := strings.TrimSpace(safeSuffix(text, "+випэмодзи"))
	if value == "" {
		return ""
	}
	return safeSubstring(strings.ReplaceAll(value, " ", ""), 8)
}

func getVIPEmoji(userID int64, chatID int64) string {
	var isVIP bool
	var emoji sql.NullString
	db.QueryRow("SELECT is_vip, vip_emoji FROM users WHERE user_id = ? AND chat_id = ?", userID, chatID).Scan(&isVIP, &emoji)
	if isVIP && emoji.Valid && emoji.String != "" {
		return emoji.String
	}
	return ""
}

func displayNameWithVIP(userID int64, chatID int64, base string) string {
	emoji := getVIPEmoji(userID, chatID)
	if emoji == "" || base == "" {
		return base
	}
	return emoji + " " + base
}

func hasAnyCustomRP(chatID int64, userID int64, spouseID int64) bool {
	var count int
	db.QueryRow("SELECT COUNT(*) FROM custom_rp WHERE chat_id = ? AND (user_id = ? OR user_id = ?)", chatID, userID, spouseID).Scan(&count)
	return count > 0
}

func listCommandsByModule(moduleKey string) []commandMeta {
	items := make([]commandMeta, 0)
	for _, cmd := range commandsCatalog {
		if cmd.Module == moduleKey {
			items = append(items, cmd)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].Title < items[j].Title
	})
	return items
}
