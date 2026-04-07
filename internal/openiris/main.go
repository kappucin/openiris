package openiris

import (
	"fmt"
	"log"
	"strings"

	"github.com/mymmrac/telego"
	th "github.com/mymmrac/telego/telegohandler"
	tu "github.com/mymmrac/telego/telegoutil"
)

func Run() {
	initDB()
	initConfig()
	bot, err := telego.NewBot(botToken, telego.WithDefaultDebugLogger())
	if err != nil {
		log.Fatal(err)
	}

	meUser, err = bot.GetMe()
	if err != nil {
		log.Fatal(err)
	}

	updates, err := bot.UpdatesViaLongPolling(nil)
	if err != nil {
		log.Fatal(err)
	}
	bh, err := th.NewBotHandler(bot, updates)
	if err != nil {
		log.Fatal(err)
	}
	defer bh.Stop()
	defer bot.StopLongPolling()

	bh.Handle(func(bot *telego.Bot, update telego.Update) {
		link := fmt.Sprintf("https://t.me/%s?startgroup=true&admin=restrict_members+ban_users+delete_messages+invite_users+pin_messages", meUser.Username)
		kb := tu.InlineKeyboard(tu.InlineKeyboardRow(tu.InlineKeyboardButton("➕ Добавить в группу").WithURL(link)))
		_, _ = bot.SendMessage(
			tu.Message(
				tu.ID(update.Message.Chat.ID),
				"Привет! Для продолжения добавь меня в свою группу.\n\n<b>Мне понадобятся права на:</b>\n- Удаление сообщений\n- Блокировку и ограничение пользователей\n- Закрепление сообщений\n- Управление администраторами",
			).WithReplyMarkup(kb).WithParseMode(telego.ModeHTML),
		)
	}, func(u telego.Update) bool {
		return u.Message != nil && u.Message.Chat.Type == telego.ChatTypePrivate && strings.HasPrefix(u.Message.Text, "/start")
	})

	bh.Handle(func(bot *telego.Bot, update telego.Update) {
		event := update.MyChatMember
		if event.Chat.ID != allowedChatID {
			sendMsgPlain(bot, event.Chat.ID, "❌ | Этот бот может работать только в Линуксоидальне.")
			bot.LeaveChat(&telego.LeaveChatParams{ChatID: tu.ID(event.Chat.ID)})
			return
		}
		sendMsgPlain(bot, event.Chat.ID, "👋 | Привет! Я успешно добавлен")
	}, th.AnyMyChatMember())

	bh.Handle(func(bot *telego.Bot, update telego.Update) {
		msg := update.Message
		if msg.Chat.ID != allowedChatID {
			return
		}
		welcomeMsg := getConfiguredWelcomeMessage()

		for _, member := range msg.NewChatMembers {
			if member.IsBot {
				continue
			}
			uname := normalizeUsername(member.Username)
			ensureUserRecord(member.ID, msg.Chat.ID, uname, buildDisplayName(member.FirstName, member.LastName, member.Username))
			if welcomeMsg != "" {
				sendMsg(bot, msg.Chat.ID, strings.ReplaceAll(welcomeMsg, "{user}", getMention(member.ID, member.FirstName)))
			}
		}
	}, func(u telego.Update) bool { return u.Message != nil && len(u.Message.NewChatMembers) > 0 })

	bh.Handle(handleMessage, func(u telego.Update) bool { return u.Message != nil && u.Message.Text != "" })

	bh.Handle(handleCallbacks, func(u telego.Update) bool { return u.CallbackQuery != nil })

	log.Println("Бот успешно запущен и работает!")
	bh.Start()
}
