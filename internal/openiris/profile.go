package openiris

import (
	"bytes"
	"database/sql"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

type profileTarget struct {
	id   int64
	name string
}

type profileData struct {
	joinDate sql.NullString
	nickname sql.NullString
	desc     sql.NullString
	clanName sql.NullString
	rank     int64
	rep      int64
	balance  int64
	vip      bool
	clubs    []string
}

func handleProfile(bot *telego.Bot, msg *telego.Message, textLow string) {
	target := resolveProfileTarget(bot, msg, textLow)
	data, err := loadProfileData(msg.Chat.ID, target.id)
	if err != nil {
		sendProfileLookupError(bot, msg, textLow)
		return
	}
	sendProfileResponse(bot, msg, target, data)
}

func resolveProfileTarget(bot *telego.Bot, msg *telego.Message, textLow string) profileTarget {
	target := profileTarget{id: msg.From.ID, name: msg.From.FirstName}
	if msg.ReplyToMessage != nil && msg.ReplyToMessage.From != nil {
		target.id = msg.ReplyToMessage.From.ID
		target.name = msg.ReplyToMessage.From.FirstName
		return target
	}

	parts := strings.Fields(msg.Text)
	if len(parts) < 3 {
		return target
	}
	if resolvedID := resolveTarget(bot, msg, parts[1:]); resolvedID != 0 {
		target.id = resolvedID
		target.name = getDisplayName(resolvedID, msg.Chat.ID, fmt.Sprintf("ID:%d", resolvedID))
	}
	return target
}

func loadProfileData(chatID int64, userID int64) (profileData, error) {
	data := profileData{}
	err := db.QueryRow("SELECT join_date, nickname, description, rank, is_vip, reputation, balance FROM users WHERE user_id = ? AND chat_id = ?", userID, chatID).Scan(&data.joinDate, &data.nickname, &data.desc, &data.rank, &data.vip, &data.rep, &data.balance)
	if err != nil {
		return profileData{}, err
	}
	db.QueryRow("SELECT c.name FROM clan_members cm JOIN clans c ON cm.clan_id = c.id WHERE cm.user_id = ? AND c.chat_id = ?", userID, chatID).Scan(&data.clanName)
	data.clubs = loadProfileClubs(chatID, userID)
	return data, nil
}

func loadProfileClubs(chatID int64, userID int64) []string {
	rows, err := db.Query("SELECT c.name FROM club_members cm JOIN clubs c ON cm.club_id = c.id WHERE cm.user_id = ? AND c.chat_id = ?", userID, chatID)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var clubs []string
	for rows.Next() {
		var clubName string
		if rows.Scan(&clubName) == nil {
			clubs = append(clubs, clubName)
		}
	}
	return clubs
}

func sendProfileLookupError(bot *telego.Bot, msg *telego.Message, textLow string) {
	if msg.ReplyToMessage == nil && textLow == "кто ты" {
		sendMsg(bot, msg.Chat.ID, "🤖 | Я — модератор-бот этой группы!")
		return
	}
	sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | Участника нет в базе.")
}

func sendProfileResponse(bot *telego.Bot, msg *telego.Message, target profileTarget, data profileData) {
	output := renderProfileText(msg.Chat.ID, target, data)
	chart, err := generateActivityChart(target.id, msg.Chat.ID)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, output)
		return
	}
	bot.SendPhoto(&telego.SendPhotoParams{
		ChatID:    tu.ID(msg.Chat.ID),
		Photo:     tu.File(namedReader{Reader: bytes.NewReader(chart), name: "chart.png"}),
		Caption:   output,
		ParseMode: telego.ModeHTML,
	})
}

func renderProfileText(chatID int64, target profileTarget, data profileData) string {
	vipTag, clanText, clubText, spouseText := "", "", "", ""
	if data.vip {
		vipTag = " 💎 VIP"
	}
	if data.clanName.Valid {
		clanText = fmt.Sprintf("\n🛡 <b>Клан:</b> %s", html.EscapeString(data.clanName.String))
	}
	if len(data.clubs) > 0 {
		clubText = fmt.Sprintf("\n🍩 <b>Кружки:</b> %s", html.EscapeString(strings.Join(data.clubs, ", ")))
	}
	if spouseID := getSpouse(target.id, chatID); spouseID > 0 {
		spouseText = fmt.Sprintf("\n💍 <b>В браке с:</b> %s", getMention(spouseID, getDisplayName(spouseID, chatID, fmt.Sprintf("ID:%d", spouseID))))
	}

	profileName := getMention(target.id, target.name)
	if data.nickname.Valid && data.nickname.String != "" {
		profileName = getMention(target.id, data.nickname.String)
	}

	rankText := "👤 Участник"
	if value, ok := ranks[int(data.rank)]; ok {
		rankText = value
	}
	activity := getUserActivitySummary(target.id, chatID)

	output := fmt.Sprintf("👤 <b>Досье:</b> %s%s\n🎖 <b>Ранг:</b> %s%s%s%s\n", profileName, vipTag, rankText, clanText, clubText, spouseText)
	if data.joinDate.Valid {
		output += fmt.Sprintf("📅 <b>В чате с:</b> %s\n", data.joinDate.String)
	}
	output += fmt.Sprintf("🏆 <b>Репутация:</b> %d\n", data.rep)
	output += fmt.Sprintf("💰 <b>Баланс:</b> %d\n\n", data.balance)
	output += "📊 <b>Активность:</b>\n"
	output += fmt.Sprintf("• Сегодня: <b>%d</b> сообщений\n", activity.Today)
	output += fmt.Sprintf("• За 7 дней: <b>%d</b> сообщений\n", activity.Week)
	output += fmt.Sprintf("• За 30 дней: <b>%d</b> сообщений\n", activity.Month)
	output += fmt.Sprintf("• За 365 дней: <b>%d</b> сообщений\n", activity.Year)
	output += fmt.Sprintf("• За всё время: <b>%d</b> сообщений\n\n", activity.All)
	output += fmt.Sprintf("📝 <b>О себе:</b>\n<i>%s</i>", profileDescriptionText(data.desc))
	return output
}

func profileDescriptionText(desc sql.NullString) string {
	if desc.Valid && desc.String != "" {
		return html.EscapeString(desc.String)
	}
	return "Не указано"
}

func handleWhoIsVIP(bot *telego.Bot, msg *telego.Message) {
	rows, err := db.Query("SELECT user_id FROM users WHERE chat_id = ? AND is_vip = 1", msg.Chat.ID)
	if err != nil {
		return
	}
	defer rows.Close()
	var ids []int64
	fallbacks := map[int64]string{}
	for rows.Next() {
		var uid int64
		if rows.Scan(&uid) == nil {
			ids = append(ids, uid)
			fallbacks[uid] = fmt.Sprintf("ID:%d", uid)
		}
	}
	if len(ids) == 0 {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | В этом чате пока нет 💎 <b>VIP-пользователей</b>.")
		return
	}
	names := getDisplayNames(msg.Chat.ID, fallbacks)
	mentions := make([]string, 0, len(ids))
	for _, uid := range ids {
		mentions = append(mentions, getMention(uid, names[uid]))
	}
	sendMsg(bot, msg.Chat.ID, "💎 <b>VIP-пользователи чата:</b>\n\n• "+strings.Join(mentions, "\n• "))
}

func handleViewNickname(bot *telego.Bot, msg *telego.Message, parts []string) {
	tID := resolveTarget(bot, msg, parts)
	if tID == 0 {
		tID = msg.From.ID
	}
	var nick sql.NullString
	db.QueryRow("SELECT nickname FROM users WHERE user_id = ? AND chat_id = ?", tID, msg.Chat.ID).Scan(&nick)
	if !nick.Valid || nick.String == "" {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | У пользователя не установлен ник.")
	} else {
		sendMsg(bot, msg.Chat.ID, fmt.Sprintf("👤 Ник пользователя: <b>%s</b>", nick.String))
	}
}

func handleViewDescription(bot *telego.Bot, msg *telego.Message, parts []string) {
	tID := resolveTarget(bot, msg, parts)
	if tID == 0 {
		tID = msg.From.ID
	}
	var desc sql.NullString
	db.QueryRow("SELECT description FROM users WHERE user_id = ? AND chat_id = ?", tID, msg.Chat.ID).Scan(&desc)
	if !desc.Valid || desc.String == "" {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | У пользователя не установлено описание.")
	} else {
		sendMsg(bot, msg.Chat.ID, fmt.Sprintf("📝 Описание пользователя:\n\n%s", desc.String))
	}
}

func handleAdminList(bot *telego.Bot, msg *telego.Message) {
	rows, _ := db.Query("SELECT user_id, rank FROM users WHERE chat_id = ? AND rank > 0 ORDER BY rank DESC", msg.Chat.ID)
	defer rows.Close()
	gAdmins, has := make(map[int][]string), false
	fallbacks := map[int64]string{}
	adminRanks := make([]struct {
		uid  int64
		rank int
	}, 0)
	for rows.Next() {
		var uid int64
		var r int
		if rows.Scan(&uid, &r) == nil {
			has = true
			n := fmt.Sprintf("ID:%d", uid)
			if m, err := bot.GetChatMember(&telego.GetChatMemberParams{ChatID: tu.ID(msg.Chat.ID), UserID: uid}); err == nil {
				n = m.MemberUser().FirstName
			}
			fallbacks[uid] = n
			adminRanks = append(adminRanks, struct {
				uid  int64
				rank int
			}{uid: uid, rank: r})
		}
	}
	if !has {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | Админов в базе пока нет.")
		return
	}
	names := getDisplayNames(msg.Chat.ID, fallbacks)
	for _, admin := range adminRanks {
		gAdmins[admin.rank] = append(gAdmins[admin.rank], renderAdminListEntry(admin.uid, msg.Chat.ID, names[admin.uid]))
	}
	keys := []int{}
	for k := range gAdmins {
		keys = append(keys, k)
	}
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] > keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	out := "🛡 <b>Администрация группы:</b>\n\n"
	for _, r := range keys {
		out += fmt.Sprintf("<b>%s:</b>\n", ranks[r])
		for _, n := range gAdmins[r] {
			out += fmt.Sprintf("• %s\n", n)
		}
		out += "\n"
	}
	bot.SendMessage(&telego.SendMessageParams{
		ChatID:    tu.ID(msg.Chat.ID),
		Text:      out,
		ParseMode: telego.ModeHTML,
		LinkPreviewOptions: &telego.LinkPreviewOptions{
			IsDisabled: true,
		},
	})
}

func renderAdminListEntry(userID int64, chatID int64, displayName string) string {
	var username sql.NullString
	db.QueryRow("SELECT username FROM users WHERE user_id = ? AND chat_id = ?", userID, chatID).Scan(&username)
	if username.Valid && username.String != "" {
		return fmt.Sprintf(`<a href="https://t.me/%s">%s</a>`, html.EscapeString(username.String), html.EscapeString(displayName))
	}
	return html.EscapeString(displayName)
}

func handleChatInfo(bot *telego.Bot, msg *telego.Message) {
	ownerText := "Неизвестно"
	if admins, err := bot.GetChatAdministrators(&telego.GetChatAdministratorsParams{ChatID: tu.ID(msg.Chat.ID)}); err == nil {
		for _, a := range admins {
			if a.MemberStatus() == telego.MemberStatusCreator {
				ownerText = getMention(a.MemberUser().ID, a.MemberUser().FirstName)
				break
			}
		}
	}
	activity := getChatActivitySummary(msg.Chat.ID)
	out := fmt.Sprintf("📊 <b>Информация о чате:</b> %s\n👑 <b>Владелец:</b> %s\n\n📈 <b>Общая активность:</b>\n• Сегодня: <b>%d</b>\n• За 7 дней: <b>%d</b>\n• За 30 дней: <b>%d</b>\n• За 365 дней: <b>%d</b>\n• За всё время: <b>%d</b>\n\n", html.EscapeString(msg.Chat.Title), ownerText, activity.Today, activity.Week, activity.Month, activity.Year, activity.All)
	rows, _ := db.Query(`
		SELECT user_id, SUM(count) AS total
		FROM user_activity_history
		WHERE chat_id = ?
		GROUP BY user_id
		HAVING total > 0
		ORDER BY total DESC
		LIMIT 5
	`, msg.Chat.ID)
	defer rows.Close()
	type topUser struct {
		uid   int64
		count int64
	}
	var topUsers []topUser
	fallbacks := map[int64]string{}
	for rows.Next() {
		var uid, c int64
		if rows.Scan(&uid, &c) == nil {
			topUsers = append(topUsers, topUser{uid: uid, count: c})
			fallbacks[uid] = fmt.Sprintf("ID:%d", uid)
		}
	}
	if len(topUsers) > 0 {
		names := getDisplayNames(msg.Chat.ID, fallbacks)
		top := ""
		for i, user := range topUsers {
			top += fmt.Sprintf("%d. %s — %d сообщ.\n", i+1, getMention(user.uid, names[user.uid]), user.count)
		}
		out += "🏆 <b>Топ-5 самых активных:</b>\n" + top
	}
	sendMsg(bot, msg.Chat.ID, out)
}

func handleInfo(bot *telego.Bot, msg *telego.Message) {
	sendMsg(bot, msg.Chat.ID, "ℹ️ <b>OpenИрис</b>\n\nВерсия: Аллах 2.0\nСоздатель: @trusteduninstaller\n\n<i>golang / telego</i>")
}

func handlePing(bot *telego.Bot, msg *telego.Message) {
	sendMsgPlain(bot, msg.Chat.ID, "🏓 | Понг!")
}

func handleHelp(bot *telego.Bot, msg *telego.Message) {
	keys := []string{}
	for k := range rpCommands {
		keys = append(keys, k)
	}
	bot.SendMessage(&telego.SendMessageParams{
		ChatID:    tu.ID(msg.Chat.ID),
		Text:      fmt.Sprintf("📚 <b>Команды:</b>\n\nhttps://teletype.in/@trusteduninstaller/bot-documentation\n\n🎭 <b>РП:</b> <i>%s</i>", strings.Join(keys, ", ")),
		ParseMode: telego.ModeHTML,
		LinkPreviewOptions: &telego.LinkPreviewOptions{
			IsDisabled: true,
		},
	})
}

func handleNickname(bot *telego.Bot, msg *telego.Message, text string) {
	n := strings.TrimSpace(safeSuffix(text, "+ник"))
	if n == "" {
		sendMsgMD(bot, msg.Chat.ID, "ℹ️ | `+ник [ник]`")
		return
	}
	ensureUserRecord(msg.From.ID, msg.Chat.ID, msg.From.Username, buildDisplayName(msg.From.FirstName, msg.From.LastName, msg.From.Username))
	if n == "-" {
		db.Exec("UPDATE users SET nickname = NULL WHERE user_id = ? AND chat_id = ?", msg.From.ID, msg.Chat.ID)
		sendMsg(bot, msg.Chat.ID, "✅ | Ник удален!")
		return
	}
	n = sanitizeNickname(n)
	if n == "" {
		sendMsg(bot, msg.Chat.ID, "❌ | В нике разрешены только русские и английские буквы, а также цифры.")
		return
	}
	db.Exec("UPDATE users SET nickname = ? WHERE user_id = ? AND chat_id = ?", html.EscapeString(n), msg.From.ID, msg.Chat.ID)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | Новый ник: <b>%s</b>", html.EscapeString(n)))
}

func handleVIPEMoji(bot *telego.Bot, msg *telego.Message, text string) {
	if !isVip(msg.From.ID, msg.Chat.ID) {
		sendMsg(bot, msg.Chat.ID, "💎 | Только VIP.")
		return
	}
	value := parseVIPEmojiInput(text)
	if value == "" {
		sendMsgMD(bot, msg.Chat.ID, "ℹ️ | `+випэмодзи [эмодзи]` или `+випэмодзи -`")
		return
	}
	ensureUserRecord(msg.From.ID, msg.Chat.ID, msg.From.Username, buildDisplayName(msg.From.FirstName, msg.From.LastName, msg.From.Username))
	if value == "-" {
		db.Exec("UPDATE users SET vip_emoji = NULL WHERE user_id = ? AND chat_id = ?", msg.From.ID, msg.Chat.ID)
		sendMsg(bot, msg.Chat.ID, "✅ | VIP-эмодзи удален.")
		return
	}
	db.Exec("UPDATE users SET vip_emoji = ? WHERE user_id = ? AND chat_id = ?", html.EscapeString(value), msg.From.ID, msg.Chat.ID)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | VIP-эмодзи установлен: <b>%s</b>", html.EscapeString(value)))
}

func handleDescription(bot *telego.Bot, msg *telego.Message, text string) {
	d := strings.TrimSpace(safeSuffix(text, "+описание"))
	if d == "" {
		sendMsgMD(bot, msg.Chat.ID, "ℹ️ | `+описание [текст]`")
		return
	}
	ensureUserRecord(msg.From.ID, msg.Chat.ID, msg.From.Username, buildDisplayName(msg.From.FirstName, msg.From.LastName, msg.From.Username))
	if d == "-" {
		db.Exec("UPDATE users SET description = NULL WHERE user_id = ? AND chat_id = ?", msg.From.ID, msg.Chat.ID)
		sendMsg(bot, msg.Chat.ID, "✅ | Описание удалено!")
		return
	}
	d = safeSubstring(d, 300)
	db.Exec("UPDATE users SET description = ? WHERE user_id = ? AND chat_id = ?", html.EscapeString(d), msg.From.ID, msg.Chat.ID)
	sendMsg(bot, msg.Chat.ID, "✅ | Описание обновлено!")
}

func handleRules(bot *telego.Bot, msg *telego.Message, text string, textLow string) {
	if strings.HasPrefix(textLow, "+правила") {
		if !canUseCommand(bot, msg, "rules_set") {
			return
		}
		r := strings.TrimSpace(safeSuffix(text, "+правила"))
		if r == "" {
			sendMsgMD(bot, msg.Chat.ID, "ℹ️ | `+правила [текст]`")
			return
		}
		if err := setConfiguredRules(renderRulesInput(msg, r)); err != nil {
			sendMsg(bot, msg.Chat.ID, "❌ | Не удалось сохранить правила.")
			return
		}
		sendMsg(bot, msg.Chat.ID, "✅ | Правила обновлены!")
	} else if textLow == "правила" {
		rules := getConfiguredRules()
		if rules != "" {
			sendMsg(bot, msg.Chat.ID, fmt.Sprintf("📜 <b>Правила:</b>\n\n%s", rules))
		} else {
			sendMsg(bot, msg.Chat.ID, "ℹ️ | Правил пока нет.")
		}
	}
}

func handleWelcome(bot *telego.Bot, msg *telego.Message, text string) {
	if !canUseCommand(bot, msg, "welcome_set") {
		return
	}
	wParts := strings.SplitN(text, " ", 2)
	if len(wParts) < 2 || wParts[1] == "-" {
		if err := setConfiguredWelcomeMessage(""); err != nil {
			sendMsg(bot, msg.Chat.ID, "❌ | Не удалось сохранить приветствие.")
			return
		}
		sendMsg(bot, msg.Chat.ID, "✅ | Приветствие отключено!")
		return
	}
	if err := setConfiguredWelcomeMessage(html.EscapeString(wParts[1])); err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Не удалось сохранить приветствие.")
		return
	}
	sendMsg(bot, msg.Chat.ID, "✅ | Приветствие установлено!")
}

func handleGiveRank(bot *telego.Bot, msg *telego.Message, parts []string) {
	if msg.ReplyToMessage == nil {
		sendMsgMD(bot, msg.Chat.ID, "ℹ️ | Реплай: `+ранг [0-4]`")
		return
	}
	mRank := getUserRank(msg.From.ID, msg.Chat.ID, bot)
	if !canUseCommand(bot, msg, "rank_set") {
		return
	}
	if len(parts) < 2 {
		sendMsg(bot, msg.Chat.ID, "❌ | Ранг от 0 до 4.")
		return
	}
	nRank, err := strconv.Atoi(parts[1])
	if err != nil || nRank < 0 || nRank >= 5 {
		sendMsg(bot, msg.Chat.ID, "❌ | Ранг от 0 до 4.")
		return
	}
	tID := msg.ReplyToMessage.From.ID
	if tID == msg.From.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Нельзя выдать себе.")
		return
	}
	tRank := getUserRank(tID, msg.Chat.ID, bot)
	if mRank != 5 && (nRank >= mRank || tRank >= mRank) {
		sendMsg(bot, msg.Chat.ID, "❌ | Ограничение иерархии.")
		return
	}
	ensureUserRecord(tID, msg.Chat.ID, msg.ReplyToMessage.From.Username, buildDisplayName(msg.ReplyToMessage.From.FirstName, msg.ReplyToMessage.From.LastName, msg.ReplyToMessage.From.Username))
	db.Exec("UPDATE users SET rank = ? WHERE user_id = ? AND chat_id = ?", nRank, tID, msg.Chat.ID)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | Выдан ранг: <b>%s</b>", ranks[nRank]))
}

func handleVIP(bot *telego.Bot, msg *telego.Message, textLow string) {
	if msg.From.ID != vipAdminID {
		sendMsg(bot, msg.Chat.ID, "🚫 | Только админ.")
		return
	}
	if msg.ReplyToMessage == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Реплай.")
		return
	}
	tID, isAdd := msg.ReplyToMessage.From.ID, textLow[0] == '+'
	ensureUserRecord(tID, msg.Chat.ID, msg.ReplyToMessage.From.Username, buildDisplayName(msg.ReplyToMessage.From.FirstName, msg.ReplyToMessage.From.LastName, msg.ReplyToMessage.From.Username))
	v := 0
	var date sql.NullString
	if isAdd {
		v = 1
		date = sql.NullString{String: time.Now().Format("2006-01-02 15:04"), Valid: true}
	}
	db.Exec("UPDATE users SET is_vip = ?, vip_granted_date = ?, vip_emoji = CASE WHEN ? = 0 THEN NULL ELSE vip_emoji END WHERE user_id = ? AND chat_id = ?", v, date, v, tID, msg.Chat.ID)
	if !isAdd {
		db.Exec("DELETE FROM custom_rp WHERE user_id = ? AND chat_id = ?", tID, msg.Chat.ID)
	}
	act := "потерял"
	if isAdd {
		act = "получил"
	}
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("💎 | Пользователь %s VIP!", act))
}

func handleVIPStatus(bot *telego.Bot, msg *telego.Message, parts []string) {
	tID := resolveTarget(bot, msg, parts)
	if tID == 0 {
		tID = msg.From.ID
	}
	var isVip bool
	var grantedDate sql.NullString
	db.QueryRow("SELECT is_vip, vip_granted_date FROM users WHERE user_id = ? AND chat_id = ?", tID, msg.Chat.ID).Scan(&isVip, &grantedDate)

	tName := getDisplayName(tID, msg.Chat.ID, "Пользователь")
	if !isVip {
		sendMsg(bot, msg.Chat.ID, fmt.Sprintf("👤 %s не является 💎 <b>VIP-пользователем</b>.", getMention(tID, tName)))
		return
	}

	dateStr := "неизвестно"
	if grantedDate.Valid && grantedDate.String != "" {
		dateStr = grantedDate.String
	}

	out := fmt.Sprintf("💎 <b>VIP-статус: %s</b>\n", getMention(tID, tName))
	out += fmt.Sprintf("📅 <b>Статус выдан:</b> %s\n\n", dateStr)
	out += "🚀 <b>Привилегии:</b>\n"
	out += "• Доступ к личным РП-командам (<code>+командарп</code>)\n"
	out += "• Увеличенный доход на ферме (множитель <b>x1.5</b>)\n"
	out += "• Особый статус в профиле\n"
	out += "• Собственный префикс через <code>+випэмодзи</code>"

	sendMsg(bot, msg.Chat.ID, out)
}

func handleCustomRP(bot *telego.Bot, msg *telego.Message, text string) {
	if !isVip(msg.From.ID, msg.Chat.ID) {
		sendMsg(bot, msg.Chat.ID, "💎 | Только VIP.")
		return
	}
	pRP := strings.Split(safeSuffix(text, "+командарп"), "|")
	if len(pRP) != 3 {
		sendMsgMD(bot, msg.Chat.ID, "ℹ️ | Формат: `+командарп название | действие | эмодзи`")
		return
	}
	tN := strings.TrimSpace(pRP[0])
	tN = safeSubstring(tN, 30)
	aT := strings.TrimSpace(pRP[1])
	aT = safeSubstring(aT, 50)
	eM := strings.TrimSpace(pRP[2])
	eM = safeSubstring(eM, 10)
	db.Exec("INSERT INTO custom_rp (user_id, chat_id, trigger_name, action_text, emoji) VALUES (?, ?, ?, ?, ?)", msg.From.ID, msg.Chat.ID, tN, aT, eM)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | Кастомная РП <b>%s</b> создана!", html.EscapeString(tN)))
}

func handleMyRP(bot *telego.Bot, msg *telego.Message) {
	if !isVip(msg.From.ID, msg.Chat.ID) {
		sendMsg(bot, msg.Chat.ID, "💎 | Только VIP.")
		return
	}
	rows, _ := db.Query("SELECT id, trigger_name FROM custom_rp WHERE user_id = ? AND chat_id = ?", msg.From.ID, msg.Chat.ID)
	defer rows.Close()
	kb, has := tu.InlineKeyboard(), false
	for rows.Next() {
		var id int
		var tN string
		if rows.Scan(&id, &tN) == nil {
			has = true
			kb.InlineKeyboard = append(kb.InlineKeyboard, tu.InlineKeyboardRow(tu.InlineKeyboardButton(fmt.Sprintf("Удалить: %s", tN)).WithCallbackData(fmt.Sprintf("vip_del_%d", id))))
		}
	}
	if !has {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | У тебя пока нет своих РП.")
		return
	}
	kb.InlineKeyboard = append(kb.InlineKeyboard, tu.InlineKeyboardRow(tu.InlineKeyboardButton("Закрыть").WithCallbackData("vip_close")))
	bot.SendMessage(tu.Message(tu.ID(msg.Chat.ID), "💎 <b>Твои кастомные РП:</b>").WithReplyMarkup(kb).WithParseMode(telego.ModeHTML))
}

func handleChatSettings(bot *telego.Bot, msg *telego.Message, cmd string, text string) {
	if !canUseCommand(bot, msg, "chat_settings") {
		return
	}
	val := strings.TrimSpace(safeSuffix(text, cmd))
	switch cmd {
	case "+автоудаление":
		handleBotTTLSetting(bot, msg, val)
	case "+лимитварнов":
		handleWarnLimitSetting(bot, msg, val)
	case "+наказаниеварн":
		handleWarnActionSetting(bot, msg, val)
	case "+времянаказания":
		handleWarnActionTimeSetting(bot, msg, val)
	case "+времяварна":
		handleWarnDefaultTimeSetting(bot, msg, val)
	case "+ссылка":
		handleInviteLinkSetting(bot, msg, val)
	}
}

func handleBotTTLSetting(bot *telego.Bot, msg *telego.Message, value string) {
	ttl, err := strconv.Atoi(value)
	if err != nil || ttl < 0 || ttl > 86400 {
		sendMsg(bot, msg.Chat.ID, "❌ | Укажите секунды от 0 до 86400.")
		return
	}
	if err := updateConfig(func(cfg *appConfig) {
		cfg.Chat.BotMessageTTL = ttl
	}); err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Не удалось обновить конфиг.")
		return
	}
	sendMsg(bot, msg.Chat.ID, "✅ | Автоудаление ответов бота обновлено.")
}

func handleWarnLimitSetting(bot *telego.Bot, msg *telego.Message, value string) {
	limit, err := strconv.Atoi(value)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Укажите число.")
		return
	}
	if err := updateConfig(func(cfg *appConfig) {
		cfg.Chat.WarnLimit = limit
	}); err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Не удалось обновить конфиг.")
		return
	}
	sendMsg(bot, msg.Chat.ID, "✅ | Обновлено.")
}

func handleWarnActionSetting(bot *telego.Bot, msg *telego.Message, value string) {
	if value != "ban" && value != "kick" && value != "mute" {
		sendMsg(bot, msg.Chat.ID, "❌ | ban, kick или mute.")
		return
	}
	if err := updateConfig(func(cfg *appConfig) {
		cfg.Chat.WarnAction = value
	}); err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Не удалось обновить конфиг.")
		return
	}
	sendMsg(bot, msg.Chat.ID, "✅ | Обновлено.")
}

func handleWarnActionTimeSetting(bot *telego.Bot, msg *telego.Message, value string) {
	if parseTime(value) == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Неверный формат.")
		return
	}
	if err := updateConfig(func(cfg *appConfig) {
		cfg.Chat.WarnActionTime = value
	}); err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Не удалось обновить конфиг.")
		return
	}
	sendMsg(bot, msg.Chat.ID, "✅ | Обновлено.")
}

func handleWarnDefaultTimeSetting(bot *telego.Bot, msg *telego.Message, value string) {
	if parseTime(value) == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Неверный формат.")
		return
	}
	if err := updateConfig(func(cfg *appConfig) {
		cfg.Chat.WarnDefaultTime = value
	}); err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Не удалось обновить конфиг.")
		return
	}
	sendMsg(bot, msg.Chat.ID, "✅ | Обновлено.")
}

func handleInviteLinkSetting(bot *telego.Bot, msg *telego.Message, value string) {
	if err := updateConfig(func(cfg *appConfig) {
		cfg.Chat.InviteLink = value
	}); err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Не удалось обновить конфиг.")
		return
	}
	sendMsg(bot, msg.Chat.ID, "✅ | Ссылка обновлена.")
}

func handleProfileAndSettings(bot *telego.Bot, msg *telego.Message, text string, commandKey string, parts []string) {
	textLow := strings.ToLower(strings.TrimSpace(text))
	switch commandKey {
	case "profile_view":
		handleProfile(bot, msg, textLow)
	case "who_admin":
		handleAdminList(bot, msg)
	case "who_vip":
		handleWhoIsVIP(bot, msg)
	case "nickname_view":
		handleViewNickname(bot, msg, parts)
	case "description_view":
		handleViewDescription(bot, msg, parts)
	case "chat_info":
		handleChatInfo(bot, msg)
	case "info":
		handleInfo(bot, msg)
	case "ping":
		handlePing(bot, msg)
	case "help":
		handleHelp(bot, msg)
	case "nickname_set":
		handleNickname(bot, msg, text)
	case "description_set":
		handleDescription(bot, msg, text)
	case "vip_emoji_set":
		handleVIPEMoji(bot, msg, text)
	case "rules_set", "rules_view":
		textLow := strings.ToLower(strings.TrimSpace(text))
		handleRules(bot, msg, text, textLow)
	case "welcome_set":
		handleWelcome(bot, msg, text)
	case "rank_set":
		handleGiveRank(bot, msg, parts)
	case "vip_status":
		handleVIPStatus(bot, msg, parts)
	case "vip_manage":
		textLow := strings.ToLower(strings.TrimSpace(text))
		handleVIP(bot, msg, textLow)
	case "custom_rp_add":
		handleCustomRP(bot, msg, text)
	case "custom_rp_list":
		handleMyRP(bot, msg)
	case "chat_settings":
		cmd := firstField(text)
		handleChatSettings(bot, msg, cmd, text)
	}
}

func firstField(text string) string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}
