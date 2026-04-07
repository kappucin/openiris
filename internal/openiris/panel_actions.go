package openiris

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mymmrac/telego"
)

type panelActionTarget struct {
	id        int64
	firstName string
}

func handlePendingAdminPanelAction(bot *telego.Bot, msg *telego.Message) bool {
	action, ok := getAdminPanelAction(msg.Chat.ID, msg.From.ID)
	if !ok {
		return false
	}
	target, handled := preparePendingAdminPanelAction(bot, msg, action)
	if !handled {
		return false
	}
	if target == nil {
		return true
	}
	return executePendingAdminPanelAction(bot, msg, action, *target)
}

func preparePendingAdminPanelAction(bot *telego.Bot, msg *telego.Message, action adminPanelAction) (*panelActionTarget, bool) {
	if shouldAbortPendingAdminPanelAction(bot, msg, action) {
		return nil, true
	}
	if msg.ReplyToMessage == nil || msg.ReplyToMessage.From == nil {
		clearAdminPanelAction(msg.Chat.ID, msg.From.ID)
		sendMsg(bot, msg.Chat.ID, "❌ | Нужен reply на пользователя. Режим сброшен, запусти действие заново.")
		return nil, true
	}

	target := msg.ReplyToMessage.From
	if !canExecuteAdminPanelAction(bot, msg, action.Kind, target.ID) {
		clearAdminPanelAction(msg.Chat.ID, msg.From.ID)
		return nil, true
	}
	ensureUserRecord(target.ID, msg.Chat.ID, target.Username, buildDisplayName(target.FirstName, target.LastName, target.Username))
	return &panelActionTarget{id: target.ID, firstName: target.FirstName}, true
}

func shouldAbortPendingAdminPanelAction(bot *telego.Bot, msg *telego.Message, action adminPanelAction) bool {
	switch {
	case msg.Text == "отмена":
		clearAdminPanelAction(msg.Chat.ID, msg.From.ID)
		sendMsg(bot, msg.Chat.ID, "✅ | Режим правки через панель отменен.")
		return true
	case time.Since(action.Added) > 5*time.Minute:
		clearAdminPanelAction(msg.Chat.ID, msg.From.ID)
		sendMsg(bot, msg.Chat.ID, "⌛ | Режим правки через панель устарел. Запусти действие заново.")
		return true
	default:
		return false
	}
}

func executePendingAdminPanelAction(bot *telego.Bot, msg *telego.Message, action adminPanelAction, target panelActionTarget) bool {
	switch action.Kind {
	case "add_balance":
		return executeValuePanelAction(bot, msg, "❌ | Отправь положительное число.", func(value int64) string {
			db.Exec("UPDATE users SET balance = balance + ? WHERE user_id = ? AND chat_id = ?", value, target.id, msg.Chat.ID)
			return fmt.Sprintf("✅ | %s начислено %d монет.", panelActionMention(target, msg.Chat.ID), value)
		})
	case "sub_balance":
		return executeValuePanelAction(bot, msg, "❌ | Пришли положительное число.", func(value int64) string {
			db.Exec("UPDATE users SET balance = CASE WHEN balance >= ? THEN balance - ? ELSE 0 END WHERE user_id = ? AND chat_id = ?", value, value, target.id, msg.Chat.ID)
			return fmt.Sprintf("✅ | У %s списано %d монет.", panelActionMention(target, msg.Chat.ID), value)
		})
	case "add_reputation":
		return executeValuePanelAction(bot, msg, "❌ | Пришли положительное число.", func(value int64) string {
			db.Exec("UPDATE users SET reputation = reputation + ? WHERE user_id = ? AND chat_id = ?", value, target.id, msg.Chat.ID)
			return fmt.Sprintf("✅ | %s добавлено %d репутации.", panelActionMention(target, msg.Chat.ID), value)
		})
	case "sub_reputation":
		return executeValuePanelAction(bot, msg, "❌ | Пришли положительное число.", func(value int64) string {
			db.Exec("UPDATE users SET reputation = reputation - ? WHERE user_id = ? AND chat_id = ?", value, target.id, msg.Chat.ID)
			return fmt.Sprintf("✅ | У %s снято %d репутации.", panelActionMention(target, msg.Chat.ID), value)
		})
	case "grant_vip":
		db.Exec("UPDATE users SET is_vip = 1, vip_granted_date = ? WHERE user_id = ? AND chat_id = ?", time.Now().Format("2006-01-02 15:04"), target.id, msg.Chat.ID)
		finishPendingAdminPanelAction(bot, msg, fmt.Sprintf("✅ | %s теперь с VIP-статусом.", panelActionMention(target, msg.Chat.ID)))
	case "remove_vip":
		db.Exec("UPDATE users SET is_vip = 0, vip_granted_date = NULL, vip_emoji = NULL WHERE user_id = ? AND chat_id = ?", target.id, msg.Chat.ID)
		db.Exec("DELETE FROM custom_rp WHERE user_id = ? AND chat_id = ?", target.id, msg.Chat.ID)
		finishPendingAdminPanelAction(bot, msg, fmt.Sprintf("✅ | У %s снят VIP-статус.", panelActionMention(target, msg.Chat.ID)))
	case "set_rank":
		return executeRankPanelAction(bot, msg, target)
	case "clear_rank":
		db.Exec("UPDATE users SET rank = 0 WHERE user_id = ? AND chat_id = ?", target.id, msg.Chat.ID)
		finishPendingAdminPanelAction(bot, msg, fmt.Sprintf("✅ | У %s сброшен ранг.", panelActionMention(target, msg.Chat.ID)))
	default:
		return false
	}
	return true
}

func executeValuePanelAction(bot *telego.Bot, msg *telego.Message, invalidText string, apply func(int64) string) bool {
	value, err := strconv.ParseInt(strings.TrimSpace(msg.Text), 10, 64)
	if err != nil || value <= 0 {
		sendMsg(bot, msg.Chat.ID, invalidText)
		return true
	}
	finishPendingAdminPanelAction(bot, msg, apply(value))
	return true
}

func executeRankPanelAction(bot *telego.Bot, msg *telego.Message, target panelActionTarget) bool {
	value, err := strconv.Atoi(strings.TrimSpace(msg.Text))
	if err != nil || value < 0 || value > 4 {
		sendMsg(bot, msg.Chat.ID, "❌ | Отправь число от 0 до 4.")
		return true
	}
	db.Exec("UPDATE users SET rank = ? WHERE user_id = ? AND chat_id = ?", value, target.id, msg.Chat.ID)
	finishPendingAdminPanelAction(bot, msg, fmt.Sprintf("✅ | %s установлен ранг %s.", panelActionMention(target, msg.Chat.ID), ranks[value]))
	return true
}

func panelActionMention(target panelActionTarget, chatID int64) string {
	return getMention(target.id, getDisplayName(target.id, chatID, target.firstName))
}

func finishPendingAdminPanelAction(bot *telego.Bot, msg *telego.Message, text string) {
	clearAdminPanelAction(msg.Chat.ID, msg.From.ID)
	sendMsg(bot, msg.Chat.ID, text)
}

func canExecuteAdminPanelAction(bot *telego.Bot, msg *telego.Message, kind string, targetID int64) bool {
	adminRank := getUserRank(msg.From.ID, msg.Chat.ID, bot)
	targetRank := getUserRank(targetID, msg.Chat.ID, bot)
	if targetID == meUser.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Нельзя менять параметры самого бота.")
		return false
	}
	switch kind {
	case "grant_vip", "remove_vip":
		if msg.From.ID != vipAdminID {
			sendMsg(bot, msg.Chat.ID, "🚫 | VIP через панель может менять только специальный администратор.")
			return false
		}
	case "set_rank", "clear_rank":
		if targetID == msg.From.ID {
			sendMsg(bot, msg.Chat.ID, "❌ | Нельзя менять собственный ранг через панель.")
			return false
		}
		if adminRank != 5 && targetRank >= adminRank {
			sendMsg(bot, msg.Chat.ID, "❌ | Нельзя менять ранг пользователю с равным или более высоким рангом.")
			return false
		}
	default:
		if adminRank < 4 && msg.From.ID != vipAdminID {
			sendMsg(bot, msg.Chat.ID, "🚫 | Для этой правки нужен высокий ранг доступа.")
			return false
		}
		if adminRank != 5 && targetRank >= adminRank && targetRank > 0 {
			sendMsg(bot, msg.Chat.ID, "❌ | Нельзя менять данные пользователя с равным или более высоким рангом.")
			return false
		}
	}
	return true
}
