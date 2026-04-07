package openiris

import (
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

func handleMarriage(bot *telego.Bot, msg *telego.Message) {
	if msg.ReplyToMessage == nil {
		sendMsg(bot, msg.Chat.ID, "💍 | Сделай реплай на того, с кем хочешь заключить брак.")
		return
	}
	sID, tID := msg.From.ID, msg.ReplyToMessage.From.ID
	if sID == tID {
		sendMsg(bot, msg.Chat.ID, "❌ | На себе жениться нельзя.")
		return
	}
	if msg.ReplyToMessage.From.IsBot {
		sendMsg(bot, msg.Chat.ID, "❌ | Боты не способны на чувства.")
		return
	}
	var c int
	if db.QueryRow("SELECT 1 FROM marriages WHERE chat_id = ? AND (user1_id = ? OR user2_id = ?)", msg.Chat.ID, sID, sID).Scan(&c) == nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы уже состоите в браке.")
		return
	}
	if db.QueryRow("SELECT 1 FROM marriages WHERE chat_id = ? AND (user1_id = ? OR user2_id = ?)", msg.Chat.ID, tID, tID).Scan(&c) == nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Этот пользователь уже состоит в браке.")
		return
	}
	kb := tu.InlineKeyboard(tu.InlineKeyboardRow(tu.InlineKeyboardButton("Да").WithCallbackData(fmt.Sprintf("marry_yes_%d_%d", sID, tID)), tu.InlineKeyboardButton("Нет").WithCallbackData(fmt.Sprintf("marry_no_%d_%d", sID, tID))))
	bot.SendMessage(tu.Message(tu.ID(msg.Chat.ID), fmt.Sprintf("💍 | %s, пользователь <b>%s</b> предлагает вам вступить в брак! Согласны?", getMention(tID, getDisplayName(tID, msg.Chat.ID, msg.ReplyToMessage.From.FirstName)), html.EscapeString(getDisplayName(sID, msg.Chat.ID, msg.From.FirstName)))).WithReplyMarkup(kb).WithParseMode(telego.ModeHTML))
}

func handleDivorce(bot *telego.Bot, msg *telego.Message) {
	var c int
	if db.QueryRow("SELECT 1 FROM marriages WHERE chat_id = ? AND (user1_id = ? OR user2_id = ?)", msg.Chat.ID, msg.From.ID, msg.From.ID).Scan(&c) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в браке.")
		return
	}
	db.Exec("DELETE FROM marriages WHERE chat_id = ? AND (user1_id = ? OR user2_id = ?)", msg.Chat.ID, msg.From.ID, msg.From.ID)
	sendMsg(bot, msg.Chat.ID, "💔 | Ваш брак был официально расторгнут.")
}

func handleMarriagesList(bot *telego.Bot, msg *telego.Message) {
	rows, _ := db.Query("SELECT user1_id, user2_id, date FROM marriages WHERE chat_id = ?", msg.Chat.ID)
	defer rows.Close()
	out, i, has := "💍 <b>Счастливые пары чата:</b>\n\n", 1, false
	for rows.Next() {
		var u1, u2 int64
		var d string
		if rows.Scan(&u1, &u2, &d) == nil {
			has = true
			out += fmt.Sprintf("%d. %s 💕 %s (с %s)\n", i, getMention(u1, getDisplayName(u1, msg.Chat.ID, fmt.Sprintf("ID:%d", u1))), getMention(u2, getDisplayName(u2, msg.Chat.ID, fmt.Sprintf("ID:%d", u2))), d)
			i++
		}
	}
	if !has {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | В чате пока нет ни одной пары.")
		return
	}
	sendMsg(bot, msg.Chat.ID, out)
}

func handleGift(bot *telego.Bot, msg *telego.Message, textLow string) {
	gName := ""
	for name := range gifts {
		if stringsHasSuffix(textLow, " "+name) || textLow == "подарить "+name {
			gName = name
			break
		}
	}
	if gName == "" {
		gName = strings.TrimSpace(textLow[len("подарить "):])
	}
	gift, ok := gifts[gName]
	if !ok {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Такого подарка нет.")
		return
	}
	sID := getSpouse(msg.From.ID, msg.Chat.ID)
	if sID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | У вас нет половинки.")
		return
	}
	var bal int64
	db.QueryRow("SELECT balance FROM users WHERE user_id = ? AND chat_id = ?", msg.From.ID, msg.Chat.ID).Scan(&bal)
	if bal < int64(gift.Price) {
		sendMsg(bot, msg.Chat.ID, fmt.Sprintf("❌ | У вас недостаточно монет! Подарок стоит %d, а у вас %d.", gift.Price, bal))
		return
	}
	db.Exec("UPDATE users SET balance = balance - ? WHERE user_id = ? AND chat_id = ?", gift.Price, msg.From.ID, msg.Chat.ID)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("%s | %s купил(а) и подарил(а) <b>%s</b> своей половинке — %s!\n<i>(Потрачено: %d монет)</i>", gift.Emoji, getMention(msg.From.ID, getDisplayName(msg.From.ID, msg.Chat.ID, msg.From.FirstName)), gName, getMention(sID, getDisplayName(sID, msg.Chat.ID, "любимому человеку")), gift.Price))
}

func stringsHasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func handleMarriageCommands(bot *telego.Bot, msg *telego.Message, textLow string) {
	if textLow == "брак" {
		handleMarriage(bot, msg)
	} else if textLow == "развод" {
		handleDivorce(bot, msg)
	} else if textLow == "браки" {
		handleMarriagesList(bot, msg)
	} else if strings.HasPrefix(textLow, "подарить ") {
		handleGift(bot, msg, textLow)
	}
}

func handleMarriageCallbacks(bot *telego.Bot, call *telego.CallbackQuery, msg *telego.Message, parts []string) {
	if len(parts) < 4 {
		bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Некорректная команда.").WithShowAlert())
		return
	}
	sID, _ := strconv.ParseInt(parts[2], 10, 64)
	tID, _ := strconv.ParseInt(parts[3], 10, 64)
	if call.From.ID != tID {
		bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Это не для вас!").WithShowAlert())
		return
	}
	if parts[1] == "no" {
		bot.EditMessageText(&telego.EditMessageTextParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.MessageID, Text: "💔 | Предложение отклонено."})
		return
	}
	var c int
	if db.QueryRow("SELECT 1 FROM marriages WHERE chat_id = ? AND (user1_id = ? OR user2_id = ? OR user1_id = ? OR user2_id = ?)", msg.Chat.ID, sID, sID, tID, tID).Scan(&c) == nil {
		bot.EditMessageText(&telego.EditMessageTextParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.MessageID, Text: "❌ | Один из вас уже состоит в браке."})
		return
	}
	db.Exec("INSERT INTO marriages (chat_id, user1_id, user2_id, date) VALUES (?, ?, ?, ?)", msg.Chat.ID, sID, tID, time.Now().Format("2006-01-02"))
	sendMsg(bot, msg.Chat.ID, "🎉 <b>Ура! В чате образовалась новая пара!</b> 💍\nЖелаем счастья и долгих лет вместе!")
	bot.DeleteMessage(&telego.DeleteMessageParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.MessageID})
}
