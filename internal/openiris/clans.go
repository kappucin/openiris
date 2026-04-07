package openiris

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"
)

func handleCreateClan(bot *telego.Bot, msg *telego.Message, text string) {
	name, desc := parseNameDescInput(safeSuffix(text, "создать клан "), 30, 300)
	if name == "" {
		sendMsgPlain(bot, msg.Chat.ID, "ℹ️ | Введите название клана: `создать клан Название`")
		return
	}
	var c int
	if db.QueryRow("SELECT clan_id FROM clan_members WHERE user_id = ? AND clan_id IN (SELECT id FROM clans WHERE chat_id = ?)", msg.From.ID, msg.Chat.ID).Scan(&c) == nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы уже состоите в клане. Сначала выйдите из него.")
		return
	}
	res, _ := db.Exec("INSERT INTO clans (chat_id, owner_id, name, description) VALUES (?, ?, ?, ?)", msg.Chat.ID, msg.From.ID, name, desc)
	cid, _ := res.LastInsertId()
	db.Exec("INSERT INTO clan_members (clan_id, user_id) VALUES (?, ?)", cid, msg.From.ID)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("🛡 | Клан <b>%s</b> (ID: %d) успешно создан!", html.EscapeString(name), cid))
}

func handleMyClan(bot *telego.Bot, msg *telego.Message) {
	var cid, owner, cnt int64
	var cname, cdesc string
	var isO bool
	if db.QueryRow("SELECT c.id, c.name, c.description, c.is_open, c.owner_id, (SELECT COUNT(*) FROM clan_members WHERE clan_id = c.id) FROM clan_members cm JOIN clans c ON cm.clan_id = c.id WHERE cm.user_id = ? AND c.chat_id = ?", msg.From.ID, msg.Chat.ID).Scan(&cid, &cname, &cdesc, &isO, &owner, &cnt) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в клане.")
		return
	}
	role := "Участник"
	if owner == msg.From.ID {
		role = "Глава"
	}
	cType := "Закрытый"
	if isO {
		cType = "Открытый"
	}
	out := fmt.Sprintf("🛡 <b>Клан:</b> %s (ID: %d)\n👑 <b>Ваша роль:</b> %s\n👥 <b>Участников:</b> %d | <b>Тип:</b> %s\n\n", html.EscapeString(cname), cid, role, cnt, cType)
	if cdesc != "" {
		out += fmt.Sprintf("📝 <b>Описание:</b>\n<i>%s</i>", html.EscapeString(cdesc))
	}
	sendMsg(bot, msg.Chat.ID, out)
}

func handleClansList(bot *telego.Bot, msg *telego.Message, textLow string) {
	page := parsePageArg(textLow)
	perPage := 10

	var total int
	db.QueryRow("SELECT COUNT(*) FROM clans WHERE chat_id = ?", msg.Chat.ID).Scan(&total)
	if total == 0 {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | В чате пока нет кланов.")
		return
	}
	page, totalPages, offset := getPageBounds(total, page, perPage)

	rows, _ := db.Query("SELECT id, name, description, is_open, owner_id, (SELECT COUNT(*) FROM clan_members WHERE clan_id = c.id) FROM clans c WHERE chat_id = ? ORDER BY id DESC LIMIT ? OFFSET ?", msg.Chat.ID, perPage, offset)
	defer rows.Close()

	out := fmt.Sprintf("🛡 <b>Кланы чата (стр. %d/%d):</b>\n\n", page, totalPages)
	has := false
	for rows.Next() {
		var id, oid, cnt int64
		var name, desc string
		var isOpen bool
		if rows.Scan(&id, &name, &desc, &isOpen, &oid, &cnt) == nil {
			has = true
			cType := "🔒 Закрытый"
			if isOpen {
				cType = "🌐 Открытый"
			}
			out += fmt.Sprintf("<b>%d.</b> %s (ID: %d) — %s | 👥 %d\n", id, html.EscapeString(name), id, cType, cnt)
		}
	}
	if !has {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | На этой странице нет кланов.")
		return
	}
	out += fmt.Sprintf("\n📋 <b>Команды:</b>\n<code>клан вступить [ID]</code> — Вступить\n<code>мой клан</code> — Инфо о вашем клане")
	sendMsg(bot, msg.Chat.ID, out)
}

func handleClanJoin(bot *telego.Bot, msg *telego.Message, clanIDStr string) {
	clanID, err := strconv.ParseInt(clanIDStr, 10, 64)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите ID клана: `клан вступить [ID]`")
		return
	}
	var c int
	if db.QueryRow("SELECT clan_id FROM clan_members WHERE user_id = ? AND clan_id IN (SELECT id FROM clans WHERE chat_id = ?)", msg.From.ID, msg.Chat.ID).Scan(&c) == nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы уже состоите в клане. Сначала выйдите из него.")
		return
	}
	if isClanBanned(clanID, msg.From.ID) {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы забанены в этом клане.")
		return
	}
	var isOpen bool
	var exists int
	if db.QueryRow("SELECT is_open, 1 FROM clans WHERE id = ? AND chat_id = ?", clanID, msg.Chat.ID).Scan(&isOpen, &exists) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Клан не найден.")
		return
	}
	if !isOpen {
		sendMsg(bot, msg.Chat.ID, "❌ | Этот клан закрытый. Вступить можно только по приглашению.")
		return
	}
	db.Exec("INSERT INTO clan_members (clan_id, user_id) VALUES (?, ?)", clanID, msg.From.ID)
	var name string
	db.QueryRow("SELECT name FROM clans WHERE id = ?", clanID).Scan(&name)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | Вы вступили в клан <b>%s</b>!", html.EscapeString(name)))
}

func handleClanLeave(bot *telego.Bot, msg *telego.Message) {
	clanID, _, isOwner := getUserClanInfo(msg.From.ID, msg.Chat.ID)
	if clanID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в клане.")
		return
	}
	if isOwner {
		sendMsg(bot, msg.Chat.ID, "❌ | Глава не может покинуть клан. Используйте <code>удалить клан</code> для расформирования.")
		return
	}
	db.Exec("DELETE FROM clan_members WHERE clan_id = ? AND user_id = ?", clanID, msg.From.ID)
	sendMsg(bot, msg.Chat.ID, "✅ | Вы покинули клан.")
}

func handleClanType(bot *telego.Bot, msg *telego.Message, textLow string) {
	clanID, _, isOwner := getUserClanInfo(msg.From.ID, msg.Chat.ID)
	if clanID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в клане.")
		return
	}
	if !isOwner {
		sendMsg(bot, msg.Chat.ID, "❌ | Только глава клана может менять тип.")
		return
	}
	if strings.Contains(textLow, "открытый") {
		db.Exec("UPDATE clans SET is_open = 1 WHERE id = ?", clanID)
		sendMsg(bot, msg.Chat.ID, "✅ | Клан стал открытым.")
	} else if strings.Contains(textLow, "закрытый") {
		db.Exec("UPDATE clans SET is_open = 0 WHERE id = ?", clanID)
		sendMsg(bot, msg.Chat.ID, "✅ | Клан стал закрытым.")
	} else {
		sendMsgPlain(bot, msg.Chat.ID, "ℹ️ | Укажите тип: `клан тип открытый` или `клан тип закрытый`")
	}
}

func handleClanSummon(bot *telego.Bot, msg *telego.Message) {
	clanID, clanName, isOwner := getUserClanInfo(msg.From.ID, msg.Chat.ID)
	if clanID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в клане.")
		return
	}
	if !isOwner {
		sendMsg(bot, msg.Chat.ID, "❌ | Только глава клана может созвать всех.")
		return
	}
	rows, _ := db.Query("SELECT user_id FROM clan_members WHERE clan_id = ? AND user_id != ?", clanID, msg.From.ID)
	defer rows.Close()
	count := 0
	for rows.Next() {
		var uid int64
		if rows.Scan(&uid) == nil {
			sendMsg(bot, uid, fmt.Sprintf("📢 | <b>%s</b>: Глава клана созывает всех участников!", html.EscapeString(clanName)))
			count++
		}
	}
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("📢 | Уведомление отправлено %d участникам клана.", count))
}

func handleClanMembers(bot *telego.Bot, msg *telego.Message, clanIDStr string) {
	var clanID int64
	var err error
	if clanIDStr != "" {
		clanID, err = strconv.ParseInt(clanIDStr, 10, 64)
		if err != nil {
			sendMsg(bot, msg.Chat.ID, "❌ | Неверный ID клана.")
			return
		}
	} else {
		clanID, _, _ = getUserClanInfo(msg.From.ID, msg.Chat.ID)
		if clanID == 0 {
			sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в клане. Укажите ID: `участники клана [ID]`")
			return
		}
	}
	var name string
	if db.QueryRow("SELECT name FROM clans WHERE id = ? AND chat_id = ?", clanID, msg.Chat.ID).Scan(&name) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Клан не найден.")
		return
	}
	members := getClanMembers(clanID)
	out := fmt.Sprintf("👥 <b>Участники клана %s:</b>\n\n", html.EscapeString(name))
	for i, m := range members {
		out += fmt.Sprintf("%d. %s\n", i+1, getMention(m.ID, m.Name))
	}
	sendMsg(bot, msg.Chat.ID, out)
}

func handleClanKick(bot *telego.Bot, msg *telego.Message) {
	if msg.ReplyToMessage == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Сделайте реплай на участника для исключения.")
		return
	}
	clanID, _, isOwner := getUserClanInfo(msg.From.ID, msg.Chat.ID)
	if clanID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в клане.")
		return
	}
	if !isOwner {
		sendMsg(bot, msg.Chat.ID, "❌ | Только глава клана может исключать участников.")
		return
	}
	tID := msg.ReplyToMessage.From.ID
	if tID == msg.From.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Нельзя исключить самого себя.")
		return
	}
	var inClan int
	if db.QueryRow("SELECT 1 FROM clan_members WHERE clan_id = ? AND user_id = ?", clanID, tID).Scan(&inClan) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Этот пользователь не состоит в вашем клане.")
		return
	}
	db.Exec("DELETE FROM clan_members WHERE clan_id = ? AND user_id = ?", clanID, tID)
	tName := getDisplayName(tID, msg.Chat.ID, msg.ReplyToMessage.From.FirstName)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | %s исключён из клана.", getMention(tID, tName)))
}

func handleClanBan(bot *telego.Bot, msg *telego.Message) {
	if msg.ReplyToMessage == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Сделайте реплай на участника для бана в клане.")
		return
	}
	clanID, _, isOwner := getUserClanInfo(msg.From.ID, msg.Chat.ID)
	if clanID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в клане.")
		return
	}
	if !isOwner {
		sendMsg(bot, msg.Chat.ID, "❌ | Только глава клана может банить участников.")
		return
	}
	tID := msg.ReplyToMessage.From.ID
	if tID == msg.From.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Нельзя забанить самого себя.")
		return
	}
	db.Exec("INSERT OR IGNORE INTO clan_bans (clan_id, user_id) VALUES (?, ?)", clanID, tID)
	db.Exec("DELETE FROM clan_members WHERE clan_id = ? AND user_id = ?", clanID, tID)
	tName := getDisplayName(tID, msg.Chat.ID, msg.ReplyToMessage.From.FirstName)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("🚫 | %s забанен в клане.", getMention(tID, tName)))
}

func handleClanInvite(bot *telego.Bot, msg *telego.Message) {
	if msg.ReplyToMessage == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Сделайте реплай на пользователя для приглашения.")
		return
	}
	clanID, clanName, isOwner := getUserClanInfo(msg.From.ID, msg.Chat.ID)
	if clanID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в клане.")
		return
	}
	if !isOwner {
		sendMsg(bot, msg.Chat.ID, "❌ | Только глава клана может приглашать участников.")
		return
	}
	tID := msg.ReplyToMessage.From.ID
	var inClan int
	if db.QueryRow("SELECT 1 FROM clan_members WHERE clan_id = ? AND user_id = ?", clanID, tID).Scan(&inClan) == nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Этот пользователь уже состоит в клане.")
		return
	}
	if isClanBanned(clanID, tID) {
		sendMsg(bot, msg.Chat.ID, "❌ | Этот пользователь забанен в клане. Снимите бан сначала.")
		return
	}
	db.Exec("INSERT INTO clan_members (clan_id, user_id) VALUES (?, ?)", clanID, tID)
	tName := getDisplayName(tID, msg.Chat.ID, msg.ReplyToMessage.From.FirstName)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | %s принудительно вступил в клан <b>%s</b>!", getMention(tID, tName), html.EscapeString(clanName)))
}

func handleClanEdit(bot *telego.Bot, msg *telego.Message, text string) {
	clanID, _, isOwner := getUserClanInfo(msg.From.ID, msg.Chat.ID)
	if clanID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в клане.")
		return
	}
	if !isOwner {
		sendMsg(bot, msg.Chat.ID, "❌ | Только глава клана может изменять клан.")
		return
	}
	if strings.Index(strings.ToLower(text), "изменить") == -1 {
		return
	}
	name, desc := parseNameDescInput(strings.TrimSpace(safeSuffix(text, "изменить")), 30, 300)
	if name == "" {
		sendMsgPlain(bot, msg.Chat.ID, "ℹ️ | Укажите новое название: `клан изменить НовоеНазвание`")
		return
	}
	if desc != "" {
		db.Exec("UPDATE clans SET name = ?, description = ? WHERE id = ?", name, desc, clanID)
	} else {
		db.Exec("UPDATE clans SET name = ? WHERE id = ?", name, clanID)
	}
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | Клан переименован в <b>%s</b>!", html.EscapeString(name)))
}

func handleDeleteClan(bot *telego.Bot, msg *telego.Message) {
	clanID, _, isOwner := getUserClanInfo(msg.From.ID, msg.Chat.ID)
	if clanID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в клане.")
		return
	}
	if !isOwner {
		sendMsg(bot, msg.Chat.ID, "❌ | Только глава клана может его расформировать.")
		return
	}
	var name string
	db.QueryRow("SELECT name FROM clans WHERE id = ?", clanID).Scan(&name)
	db.Exec("DELETE FROM clan_members WHERE clan_id = ?", clanID)
	db.Exec("DELETE FROM clan_bans WHERE clan_id = ?", clanID)
	db.Exec("DELETE FROM clans WHERE id = ?", clanID)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("🗑 | Клан <b>%s</b> расформирован.", html.EscapeString(name)))
}

func handleForceDeleteClan(bot *telego.Bot, msg *telego.Message, clanIDStr string) {
	rank := getUserRank(msg.From.ID, msg.Chat.ID, bot)
	if rank < 4 {
		sendMsg(bot, msg.Chat.ID, "🚫 | Нужны права старшего админа или выше.")
		return
	}
	clanID, err := strconv.ParseInt(clanIDStr, 10, 64)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите ID клана: `!удалить клан [ID]`")
		return
	}
	var name string
	if db.QueryRow("SELECT name FROM clans WHERE id = ? AND chat_id = ?", clanID, msg.Chat.ID).Scan(&name) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Клан не найден.")
		return
	}
	db.Exec("DELETE FROM clan_members WHERE clan_id = ?", clanID)
	db.Exec("DELETE FROM clan_bans WHERE clan_id = ?", clanID)
	db.Exec("DELETE FROM clans WHERE id = ?", clanID)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("🗑 | Клан <b>%s</b> (ID: %d) удалён модератором.", html.EscapeString(name), clanID))
}

func handleClanCommands(bot *telego.Bot, msg *telego.Message, text string, textLow string, parts []string) {
	switch identifyClanAction(textLow) {
	case "create":
		handleCreateClan(bot, msg, text)
	case "mine":
		handleMyClan(bot, msg)
	case "delete_self":
		handleDeleteClan(bot, msg)
	case "force_delete":
		clanIDStr := strings.TrimSpace(safeSuffix(text, "удалить клан "))
		handleForceDeleteClan(bot, msg, clanIDStr)
	case "force_delete_bang":
		clanIDStr := strings.TrimSpace(safeSuffix(text, "!удалить клан "))
		handleForceDeleteClan(bot, msg, clanIDStr)
	case "list":
		handleClansList(bot, msg, textLow)
	case "join":
		var clanIDStr string
		if strings.HasPrefix(textLow, "+клан") {
			clanIDStr = strings.TrimSpace(safeSuffix(text, "+клан"))
		} else {
			clanIDStr = strings.TrimSpace(safeSuffix(text, "клан вступить"))
		}
		handleClanJoin(bot, msg, clanIDStr)
	case "leave":
		handleClanLeave(bot, msg)
	case "type":
		handleClanType(bot, msg, textLow)
	case "summon":
		handleClanSummon(bot, msg)
	case "members":
		clanIDStr := strings.TrimSpace(textLow[len("участники клана"):])
		handleClanMembers(bot, msg, clanIDStr)
	case "kick":
		handleClanKick(bot, msg)
	case "ban":
		handleClanBan(bot, msg)
	case "invite":
		handleClanInvite(bot, msg)
	case "edit":
		handleClanEdit(bot, msg, text)
	}
}
