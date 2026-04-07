package openiris

import (
	"fmt"
	"strings"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

func handleMessage(bot *telego.Bot, update telego.Update) {
	msg := update.Message
	if msg == nil || msg.Chat.ID != allowedChatID {
		return
	}

	if handlePendingAdminPanelAction(bot, msg) {
		return
	}

	updateUserActivity(msg.From.ID, msg.Chat.ID, msg.From.Username, buildDisplayName(msg.From.FirstName, msg.From.LastName, msg.From.Username))
	text := strings.TrimSpace(msg.Text)
	textLow := strings.ToLower(text)
	parts := strings.Fields(text)
	if len(parts) == 0 {
		return
	}
	cmd := strings.ToLower(parts[0])
	commandKey := identifyCommandKey(textLow, cmd)

	if handleBuiltinRPCommand(bot, msg, cmd) {
		return
	}

	if handleCustomRPCommand(bot, msg, cmd) {
		return
	}

	dispatchPrimaryCommand(bot, msg, text, textLow, cmd, parts, commandKey)
}

func handleBuiltinRPCommand(bot *telego.Bot, msg *telego.Message, cmd string) bool {
	rpAction, ok := rpCommands[cmd]
	if !ok || msg.ReplyToMessage == nil || msg.ReplyToMessage.From == nil {
		return false
	}
	if !canUseCommand(bot, msg, "rp_builtin") {
		return true
	}
	sName := getDisplayName(msg.From.ID, msg.Chat.ID, msg.From.FirstName)
	tName := getDisplayName(msg.ReplyToMessage.From.ID, msg.Chat.ID, msg.ReplyToMessage.From.FirstName)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("🎭 | %s %s %s", getMention(msg.From.ID, sName), rpAction, getMention(msg.ReplyToMessage.From.ID, tName)))
	return true
}

func handleCustomRPCommand(bot *telego.Bot, msg *telego.Message, cmd string) bool {
	if msg.ReplyToMessage == nil || msg.ReplyToMessage.From == nil {
		return false
	}
	if !canUseCommand(bot, msg, "rp_custom") {
		return false
	}

	rows, err := db.Query("SELECT trigger_name, action_text, emoji FROM custom_rp WHERE chat_id = ? AND (user_id = ? OR user_id = ?)", msg.Chat.ID, msg.From.ID, getSpouse(msg.From.ID, msg.Chat.ID))
	if err != nil {
		return false
	}
	defer rows.Close()

	for rows.Next() {
		var triggerName, actionText, emoji string
		if rows.Scan(&triggerName, &actionText, &emoji) != nil || strings.ToLower(triggerName) != cmd {
			continue
		}
		sName := getDisplayName(msg.From.ID, msg.Chat.ID, msg.From.FirstName)
		tName := getDisplayName(msg.ReplyToMessage.From.ID, msg.Chat.ID, msg.ReplyToMessage.From.FirstName)
		safeText := strings.ReplaceAll(strings.ReplaceAll(actionText, "<", "&lt;"), ">", "&gt;")
		sendMsg(bot, msg.Chat.ID, fmt.Sprintf("%s | %s %s %s", emoji, getMention(msg.From.ID, sName), safeText, getMention(msg.ReplyToMessage.From.ID, tName)))
		return true
	}
	return false
}

func handlePanel(bot *telego.Bot, msg *telego.Message, parts []string) {
	sendToPrivate := len(parts) > 1 && strings.EqualFold(parts[1], "лс")

	if msg.Chat.Type == telego.ChatTypePrivate {
		if !canUserAccessCommand(allowedChatID, msg.From.ID, "panel", bot) {
			sendMsg(bot, msg.Chat.ID, "❌ | Вы не администратор.")
			return
		}
		rank := getUserRank(msg.From.ID, allowedChatID, bot)
		kb := panelMainKeyboard(allowedChatID, true, rank == 5 || msg.From.ID == vipAdminID)
		bot.SendMessage(tu.Message(tu.ID(msg.Chat.ID), "⚙️ <b>Панель управления</b>").WithReplyMarkup(kb).WithParseMode(telego.ModeHTML))
		return
	}

	rank := getUserRank(msg.From.ID, msg.Chat.ID, bot)
	if !canUserAccessCommand(msg.Chat.ID, msg.From.ID, "panel", bot) {
		sendMsg(bot, msg.Chat.ID, "🚫 | Нет доступа.")
		return
	}

	if sendToPrivate {
		kb := panelMainKeyboard(msg.Chat.ID, true, rank == 5 || msg.From.ID == vipAdminID)
		if _, err := bot.SendMessage(tu.Message(tu.ID(msg.From.ID), "⚙️ <b>Панель управления</b>").WithReplyMarkup(kb).WithParseMode(telego.ModeHTML)); err != nil {
			sendMsg(bot, msg.Chat.ID, "❌ | Не удалось отправить панель в ЛС. Напишите боту в личку и попробуйте снова.")
			return
		}
		_ = bot.DeleteMessage(&telego.DeleteMessageParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.MessageID})
		return
	}

	kb := panelMainKeyboard(msg.Chat.ID, false, rank == 5 || msg.From.ID == vipAdminID)
	bot.SendMessage(tu.Message(tu.ID(msg.Chat.ID), "⚙️ <b>Панель управления</b>").WithReplyMarkup(kb).WithParseMode(telego.ModeHTML))
}
