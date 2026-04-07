package openiris

import (
	"fmt"
	"html"
	"os"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

func handleCallbacks(bot *telego.Bot, update telego.Update) {
	call := update.CallbackQuery
	if call == nil {
		return
	}
	msg, ok := call.Message.(*telego.Message)
	if !ok {
		return
	}

	parts := strings.Split(call.Data, "_")

	if strings.HasPrefix(call.Data, "marry_") {
		handleMarriageCallbacks(bot, call, msg, parts)
		return
	}

	if strings.HasPrefix(call.Data, "vip_") {
		if len(parts) < 2 {
			bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Некорректная команда.").WithShowAlert())
			return
		}
		if parts[1] == "close" {
			bot.DeleteMessage(&telego.DeleteMessageParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.MessageID})
			return
		}
		if parts[1] == "del" {
			if len(parts) < 3 {
				bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Некорректная команда.").WithShowAlert())
				return
			}
			rID, _ := strconv.Atoi(parts[2])
			db.Exec("DELETE FROM custom_rp WHERE id = ? AND user_id = ?", rID, call.From.ID)
			bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("РП команда удалена!").WithShowAlert())
			bot.DeleteMessage(&telego.DeleteMessageParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.MessageID})
		}
		return
	}

	if strings.HasPrefix(call.Data, "p_") {
		handlePanelCallbacks(bot, call, msg, parts)
		return
	}

	if strings.HasPrefix(call.Data, "ml_") {
		handleModerationListCallback(bot, call, msg, parts)
		return
	}

	bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID))
}

func handlePanelCallbacks(bot *telego.Bot, call *telego.CallbackQuery, msg *telego.Message, parts []string) {
	act, chatID, ok := parsePanelCallback(parts)
	if !ok {
		answerPanelCallbackError(bot, call, "Некорректная команда.")
		return
	}
	if act == "close" {
		bot.DeleteMessage(&telego.DeleteMessageParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.MessageID})
		return
	}
	rank, ok := requirePanelAccess(bot, call, chatID)
	if !ok {
		return
	}
	if handlePanelNavigationCallback(bot, call, msg, parts, act, chatID, rank) ||
		handlePanelCommandCallback(bot, call, msg, parts, act, chatID) ||
		handlePanelSystemCallback(bot, call, msg, act, chatID, rank) {
		bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID))
		return
	}
	if handled, answered := handlePanelAdminCallback(bot, call, msg, parts, act, chatID, rank); handled {
		if !answered {
			bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID))
		}
		return
	}
	answerPanelCallbackError(bot, call, "Некорректная команда.")
}

func parsePanelCallback(parts []string) (string, int64, bool) {
	if len(parts) < 2 {
		return "", 0, false
	}
	if parts[1] == "close" {
		return "close", 0, true
	}
	if len(parts) < 3 {
		return "", 0, false
	}
	chatID, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		return "", 0, false
	}
	return parts[1], chatID, true
}

func answerPanelCallbackError(bot *telego.Bot, call *telego.CallbackQuery, text string) {
	bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText(text).WithShowAlert())
}

func requirePanelAccess(bot *telego.Bot, call *telego.CallbackQuery, chatID int64) (int, bool) {
	rank := getUserRank(call.From.ID, chatID, bot)
	if canUserAccessCommand(chatID, call.From.ID, "panel", bot) {
		return rank, true
	}
	answerPanelCallbackError(bot, call, "Нет прав.")
	return 0, false
}

func handlePanelNavigationCallback(bot *telego.Bot, call *telego.CallbackQuery, msg *telego.Message, parts []string, act string, chatID int64, rank int) bool {
	switch act {
	case "main":
		kb := panelMainKeyboard(chatID, msg.Chat.Type == telego.ChatTypePrivate, rank == 5 || call.From.ID == vipAdminID)
		editPanelMessage(bot, msg, "⚙️ <b>Панель управления</b>", kb)
	case "commands":
		page := parsePage(parts, 3)
		editPanelMessage(bot, msg, renderCommandSettingsText(chatID, page), commandPageKeyboard(chatID, page))
	case "templates":
		editPanelMessage(bot, msg, "🧠 <b>Шаблоны прав</b>\n\n🛡 <b>Безопасный</b> дает рабочие права модерации, оставляет чувствительные настройки старшим админам, а управление VIP и массовое разжалование только создателю.\n⚡ <b>Простой</b> открывает базовые админские команды младшим рангам.", templateKeyboard(chatID))
	case "misc":
		editPanelMessage(bot, msg, renderMiscSettingsText(chatID), panelBackKeyboard(chatID))
	case "warns":
		editPanelMessage(bot, msg, renderWarnSettingsText(chatID), panelBackKeyboard(chatID))
	case "link":
		editPanelMessage(bot, msg, renderLinkSettingsText(chatID), panelBackKeyboard(chatID))
	case "autodel":
		editPanelMessage(bot, msg, renderAutoDeleteSettingsText(chatID), panelBackKeyboard(chatID))
	case "rules":
		editPanelMessage(bot, msg, renderRulesSettingsText(chatID), panelBackKeyboard(chatID))
	case "welcome":
		editPanelMessage(bot, msg, renderWelcomeSettingsText(chatID), panelBackKeyboard(chatID))
	default:
		return false
	}
	return true
}

func handlePanelCommandCallback(bot *telego.Bot, call *telego.CallbackQuery, msg *telego.Message, parts []string, act string, chatID int64) bool {
	switch act {
	case "cmd":
		page, commandKey, ok := parsePanelCommandAction(parts)
		if !ok {
			answerPanelCallbackError(bot, call, "Некорректная команда.")
			return true
		}
		editPanelMessage(bot, msg, renderCommandDetailText(chatID, commandKey), commandDetailKeyboard(chatID, page, commandKey))
	case "cmdtoggle":
		page, commandKey, ok := parsePanelCommandAction(parts)
		if !ok {
			answerPanelCallbackError(bot, call, "Некорректная команда.")
			return true
		}
		enabled, _ := getCommandSetting(chatID, commandKey)
		setCommandEnabled(chatID, commandKey, !enabled)
		editPanelMessage(bot, msg, renderCommandDetailText(chatID, commandKey), commandDetailKeyboard(chatID, page, commandKey))
	case "cmdrank":
		page, commandKey, newRank, ok := parsePanelCommandRankAction(parts)
		if !ok {
			answerPanelCallbackError(bot, call, "Некорректная команда.")
			return true
		}
		setCommandMinRank(chatID, commandKey, newRank)
		editPanelMessage(bot, msg, renderCommandDetailText(chatID, commandKey), commandDetailKeyboard(chatID, page, commandKey))
	case "tpl":
		if len(parts) < 4 {
			answerPanelCallbackError(bot, call, "Некорректная команда.")
			return true
		}
		template := parts[3]
		applyCommandTemplate(chatID, template)
		editPanelMessage(bot, msg, fmt.Sprintf("✅ | Шаблон <b>%s</b> применен.", html.EscapeString(template)), templateKeyboard(chatID))
	default:
		return false
	}
	return true
}

func handlePanelAdminCallback(bot *telego.Bot, call *telego.CallbackQuery, msg *telego.Message, parts []string, act string, chatID int64, rank int) (bool, bool) {
	switch act {
	case "database":
		if !requirePanelRank(bot, call, rank, 4, false, "Нет прав.") {
			return true, true
		}
		editPanelMessage(bot, msg, renderDatabaseSettingsText(), databaseKeyboard(chatID))
	case "dbact":
		if !requirePanelRank(bot, call, rank, 4, false, "Нет прав.") {
			return true, true
		}
		if len(parts) < 4 {
			answerPanelCallbackError(bot, call, "Некорректная команда.")
			return true, true
		}
		kind := strings.Join(parts[3:], "_")
		clearAdminPanelAction(chatID, call.From.ID)
		setAdminPanelAction(chatID, call.From.ID, kind)
		answerPanelCallbackError(bot, call, adminActionPrompt(kind))
		return true, true
	default:
		return false, false
	}
	return true, false
}

func handlePanelSystemCallback(bot *telego.Bot, call *telego.CallbackQuery, msg *telego.Message, act string, chatID int64, rank int) bool {
	switch act {
	case "system":
		if !requirePanelRank(bot, call, rank, 4, false, "Нет прав.") {
			return true
		}
		editPanelMessage(bot, msg, renderSystemSettingsText(), systemKeyboard(chatID, rank == 5))
	case "osrelease":
		if !requirePanelRank(bot, call, rank, 5, true, "Доступно только владельцу чата.") {
			return true
		}
		editPanelMessage(bot, msg, readOSRelease(), systemKeyboard(chatID, true))
	case "resetdb":
		if !requirePanelRank(bot, call, rank, 5, false, "Нет прав.") {
			return true
		}
		editPanelMessage(bot, msg, "⚠️ <b>Подтверждение</b>\n\nЭто действие полностью обнулит базу данных бота в этом окружении.", resetDatabaseConfirmKeyboard(chatID))
	case "resetdbdo":
		if !requirePanelRank(bot, call, rank, 5, false, "Нет прав.") {
			return true
		}
		resetDatabase()
		bot.EditMessageText(&telego.EditMessageTextParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.MessageID, Text: "✅ | База данных успешно обнулена."})
	case "restart":
		if !requirePanelRank(bot, call, rank, 5, false, "Нет прав.") {
			return true
		}
		bot.EditMessageText(&telego.EditMessageTextParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.MessageID, Text: "🔄 | Перезапуск..."})
		os.Exit(0)
	default:
		return false
	}
	return true
}

func editPanelMessage(bot *telego.Bot, msg *telego.Message, text string, markup *telego.InlineKeyboardMarkup) {
	bot.EditMessageText(&telego.EditMessageTextParams{
		ChatID:      tu.ID(msg.Chat.ID),
		MessageID:   msg.MessageID,
		Text:        text,
		ParseMode:   telego.ModeHTML,
		ReplyMarkup: markup,
	})
}

func panelBackKeyboard(chatID int64) *telego.InlineKeyboardMarkup {
	return tu.InlineKeyboard(tu.InlineKeyboardRow(tu.InlineKeyboardButton("⬅️ Назад").WithCallbackData(fmt.Sprintf("p_main_%d", chatID))))
}

func parsePanelCommandAction(parts []string) (int, string, bool) {
	if len(parts) < 5 {
		return 0, "", false
	}
	return parsePage(parts, 3), strings.Join(parts[4:], "_"), true
}

func parsePanelCommandRankAction(parts []string) (int, string, int, bool) {
	if len(parts) < 6 {
		return 0, "", 0, false
	}
	newRank, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return 0, "", 0, false
	}
	return parsePage(parts, 3), strings.Join(parts[4:len(parts)-1], "_"), newRank, true
}

func requirePanelRank(bot *telego.Bot, call *telego.CallbackQuery, rank int, minRank int, ownerOnly bool, failureText string) bool {
	allowed := rank >= minRank || call.From.ID == vipAdminID
	if ownerOnly {
		allowed = rank == minRank
	}
	if allowed {
		return true
	}
	answerPanelCallbackError(bot, call, failureText)
	return false
}

func renderWelcomeSettingsText(chatID int64) string {
	value := "Не установлено"
	if current := getConfiguredWelcomeMessage(); current != "" {
		value = current
	}
	return fmt.Sprintf("👋 <b>Приветствие</b>\n\n<b>Текущее:</b>\n<i>%s</i>\n\nИзменить: <code>+приветствие [т]</code>\nУдалить: <code>+приветствие -</code>", html.EscapeString(value))
}

func resetDatabase() {
	tables := []string{"users", "chats", "custom_rp", "clans", "clan_members", "clan_bans", "clubs", "club_members", "rep_history", "bans", "moderation_actions", "marriages", "warns", "command_settings", "user_activity_history"}
	for _, table := range tables {
		db.Exec("DROP TABLE IF EXISTS " + table)
	}
	initDB()
}
