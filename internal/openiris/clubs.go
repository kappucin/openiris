package openiris

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/mymmrac/telego"
)

func handleCreateClub(bot *telego.Bot, msg *telego.Message, text string) {
	name, desc := parseNameDescInput(safeSuffix(text, "создать кружок "), 30, 300)
	if name == "" {
		sendMsgPlain(bot, msg.Chat.ID, "ℹ️ | Введите название кружка: `создать кружок Название`")
		return
	}
	res, _ := db.Exec("INSERT INTO clubs (chat_id, owner_id, name, description) VALUES (?, ?, ?, ?)", msg.Chat.ID, msg.From.ID, name, desc)
	cid, _ := res.LastInsertId()
	db.Exec("INSERT INTO club_members (club_id, user_id) VALUES (?, ?)", cid, msg.From.ID)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("🍩 | Кружок <b>%s</b> (ID: %d) успешно создан!", html.EscapeString(name), cid))
}

func handleClubsList(bot *telego.Bot, msg *telego.Message, textLow string) {
	page := parsePageArg(textLow)
	perPage := 10

	var total int
	db.QueryRow("SELECT COUNT(*) FROM clubs WHERE chat_id = ?", msg.Chat.ID).Scan(&total)
	if total == 0 {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | В чате пока нет кружков.")
		return
	}
	page, totalPages, offset := getPageBounds(total, page, perPage)

	rows, _ := db.Query("SELECT id, name, description, owner_id, (SELECT COUNT(*) FROM club_members WHERE club_id = c.id) FROM clubs c WHERE chat_id = ? ORDER BY id DESC LIMIT ? OFFSET ?", msg.Chat.ID, perPage, offset)
	defer rows.Close()

	out := fmt.Sprintf("🍩 <b>Кружки чата (стр. %d/%d):</b>\n\n", page, totalPages)
	has := false
	for rows.Next() {
		var id, oid, cnt int64
		var name, desc string
		if rows.Scan(&id, &name, &desc, &oid, &cnt) == nil {
			has = true
			out += fmt.Sprintf("<b>%d.</b> %s (ID: %d) — 👥 %d\n", id, html.EscapeString(name), id, cnt)
		}
	}
	if !has {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | На этой странице нет кружков.")
		return
	}
	out += fmt.Sprintf("\n📋 <b>Команды:</b>\n<code>кружок вступить [ID]</code> — Вступить\n<code>кружки</code> — Список кружков")
	sendMsg(bot, msg.Chat.ID, out)
}

func handleClubJoin(bot *telego.Bot, msg *telego.Message, clubIDStr string) {
	clubID, err := strconv.ParseInt(clubIDStr, 10, 64)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите ID кружка: `кружок вступить [ID]`")
		return
	}
	var exists int
	if db.QueryRow("SELECT 1 FROM clubs WHERE id = ? AND chat_id = ?", clubID, msg.Chat.ID).Scan(&exists) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Кружок не найден.")
		return
	}
	var inClub int
	if db.QueryRow("SELECT 1 FROM club_members WHERE club_id = ? AND user_id = ?", clubID, msg.From.ID).Scan(&inClub) == nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы уже состоите в этом кружке.")
		return
	}
	db.Exec("INSERT INTO club_members (club_id, user_id) VALUES (?, ?)", clubID, msg.From.ID)
	var name string
	db.QueryRow("SELECT name FROM clubs WHERE id = ?", clubID).Scan(&name)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | Вы вступили в кружок <b>%s</b>!", html.EscapeString(name)))
}

func handleClubLeave(bot *telego.Bot, msg *telego.Message, clubIDStr string) {
	clubID, err := strconv.ParseInt(clubIDStr, 10, 64)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите ID кружка: `выйти из кружка [ID]`")
		return
	}
	var isOwner int64
	if db.QueryRow("SELECT owner_id FROM clubs WHERE id = ? AND chat_id = ?", clubID, msg.Chat.ID).Scan(&isOwner) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Кружок не найден.")
		return
	}
	if isOwner == msg.From.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Создатель не может покинуть кружок. Используйте <code>удалить кружок [ID]</code>.")
		return
	}
	var inClub int
	if db.QueryRow("SELECT 1 FROM club_members WHERE club_id = ? AND user_id = ?", clubID, msg.From.ID).Scan(&inClub) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы не состоите в этом кружке.")
		return
	}
	db.Exec("DELETE FROM club_members WHERE club_id = ? AND user_id = ?", clubID, msg.From.ID)
	sendMsg(bot, msg.Chat.ID, "✅ | Вы покинули кружок.")
}

func handleClubSummon(bot *telego.Bot, msg *telego.Message, clubIDStr string) {
	clubID, err := strconv.ParseInt(clubIDStr, 10, 64)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите ID кружка: `кружок [ID] созвать всех`")
		return
	}
	var name string
	var ownerID int64
	if db.QueryRow("SELECT name, owner_id FROM clubs WHERE id = ? AND chat_id = ?", clubID, msg.Chat.ID).Scan(&name, &ownerID) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Кружок не найден.")
		return
	}
	if ownerID != msg.From.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Только создатель кружка может созвать всех.")
		return
	}
	rows, _ := db.Query("SELECT user_id FROM club_members WHERE club_id = ? AND user_id != ?", clubID, msg.From.ID)
	defer rows.Close()
	count := 0
	for rows.Next() {
		var uid int64
		if rows.Scan(&uid) == nil {
			sendMsg(bot, uid, fmt.Sprintf("📢 | <b>%s</b>: Создатель кружка созывает всех участников!", html.EscapeString(name)))
			count++
		}
	}
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("📢 | Уведомление отправлено %d участникам кружка.", count))
}

func handleClubMembers(bot *telego.Bot, msg *telego.Message, clubIDStr string) {
	clubID, err := strconv.ParseInt(clubIDStr, 10, 64)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Укажите ID кружка: `участники кружка [ID]`")
		return
	}
	var name string
	if db.QueryRow("SELECT name FROM clubs WHERE id = ? AND chat_id = ?", clubID, msg.Chat.ID).Scan(&name) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Кружок не найден.")
		return
	}
	members := getClubMembers(clubID)
	out := fmt.Sprintf("👥 <b>Участники кружка %s:</b>\n\n", html.EscapeString(name))
	for i, m := range members {
		out += fmt.Sprintf("%d. %s\n", i+1, getMention(m.ID, m.Name))
	}
	sendMsg(bot, msg.Chat.ID, out)
}

func handleClubKick(bot *telego.Bot, msg *telego.Message, clubIDStr string) {
	if msg.ReplyToMessage == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Сделайте реплай на участника для исключения.")
		return
	}
	clubID, err := strconv.ParseInt(clubIDStr, 10, 64)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Укажите ID кружка: `кружок [ID] исключить`")
		return
	}
	var ownerID int64
	if db.QueryRow("SELECT owner_id FROM clubs WHERE id = ? AND chat_id = ?", clubID, msg.Chat.ID).Scan(&ownerID) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Кружок не найден.")
		return
	}
	if ownerID != msg.From.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Только создатель кружка может исключать участников.")
		return
	}
	tID := msg.ReplyToMessage.From.ID
	if tID == msg.From.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Нельзя исключить самого себя.")
		return
	}
	var inClub int
	if db.QueryRow("SELECT 1 FROM club_members WHERE club_id = ? AND user_id = ?", clubID, tID).Scan(&inClub) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Этот пользователь не состоит в кружке.")
		return
	}
	db.Exec("DELETE FROM club_members WHERE club_id = ? AND user_id = ?", clubID, tID)
	tName := getDisplayName(tID, msg.Chat.ID, msg.ReplyToMessage.From.FirstName)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | %s исключён из кружка.", getMention(tID, tName)))
}

func handleClubEdit(bot *telego.Bot, msg *telego.Message, text string, clubIDStr string) {
	clubID, err := strconv.ParseInt(clubIDStr, 10, 64)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Укажите ID кружка: `кружок [ID] изменить [название]`")
		return
	}
	var ownerID int64
	if db.QueryRow("SELECT owner_id FROM clubs WHERE id = ? AND chat_id = ?", clubID, msg.Chat.ID).Scan(&ownerID) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Кружок не найден.")
		return
	}
	if ownerID != msg.From.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Только создатель кружка может его изменять.")
		return
	}
	if strings.Index(strings.ToLower(text), "изменить") == -1 {
		return
	}
	name, desc := parseNameDescInput(strings.TrimSpace(safeSuffix(text, "изменить")), 30, 300)
	if name == "" {
		sendMsgPlain(bot, msg.Chat.ID, "ℹ️ | Укажите новое название: `кружок [ID] изменить НовоеНазвание`")
		return
	}
	if desc != "" {
		db.Exec("UPDATE clubs SET name = ?, description = ? WHERE id = ?", name, desc, clubID)
	} else {
		db.Exec("UPDATE clubs SET name = ? WHERE id = ?", name, clubID)
	}
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | Кружок переименован в <b>%s</b>!", html.EscapeString(name)))
}

func handleDeleteClub(bot *telego.Bot, msg *telego.Message, clubIDStr string) {
	clubID, err := strconv.ParseInt(clubIDStr, 10, 64)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите ID кружка: `удалить кружок [ID]`")
		return
	}
	var ownerID int64
	var name string
	if db.QueryRow("SELECT owner_id, name FROM clubs WHERE id = ? AND chat_id = ?", clubID, msg.Chat.ID).Scan(&ownerID, &name) != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Кружок не найден.")
		return
	}
	if ownerID != msg.From.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Только создатель кружка может его удалить.")
		return
	}
	db.Exec("DELETE FROM club_members WHERE club_id = ?", clubID)
	db.Exec("DELETE FROM clubs WHERE id = ?", clubID)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("🗑 | Кружок <b>%s</b> удалён.", html.EscapeString(name)))
}

func handleMyClubs(bot *telego.Bot, msg *telego.Message) {
	rows, err := db.Query("SELECT c.id, c.name FROM club_members cm JOIN clubs c ON cm.club_id = c.id WHERE cm.user_id = ? AND c.chat_id = ?", msg.From.ID, msg.Chat.ID)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Ошибка БД.")
		return
	}
	defer rows.Close()
	out := "🍩 <b>Ваши кружки:</b>\n\n"
	has := false
	for rows.Next() {
		var id int64
		var name string
		if rows.Scan(&id, &name) == nil {
			has = true
			out += fmt.Sprintf("• %s (ID: %d)\n", html.EscapeString(name), id)
		}
	}
	if !has {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | Вы не состоите ни в одном кружке.")
		return
	}
	sendMsg(bot, msg.Chat.ID, out)
}

func handleClubCommands(bot *telego.Bot, msg *telego.Message, text string, textLow string, parts []string) {
	switch identifyClubAction(textLow) {
	case "create":
		handleCreateClub(bot, msg, text)
	case "mine":
		handleMyClubs(bot, msg)
	case "list":
		handleClubsList(bot, msg, textLow)
	case "join":
		var clubIDStr string
		if strings.HasPrefix(textLow, "+кружок") {
			clubIDStr = strings.TrimSpace(safeSuffix(text, "+кружок"))
		} else {
			clubIDStr = strings.TrimSpace(safeSuffix(text, "кружок вступить"))
		}
		handleClubJoin(bot, msg, clubIDStr)
	case "leave":
		var clubIDStr string
		if strings.HasPrefix(textLow, "-кружок") {
			clubIDStr = strings.TrimSpace(safeSuffix(text, "-кружок"))
		} else {
			clubIDStr = strings.TrimSpace(safeSuffix(text, "выйти из кружка"))
		}
		handleClubLeave(bot, msg, clubIDStr)
	case "delete":
		clubIDStr := strings.TrimSpace(safeSuffix(text, "удалить кружок"))
		handleDeleteClub(bot, msg, clubIDStr)
	case "members":
		clubIDStr := strings.TrimSpace(safeSuffix(text, "участники кружка"))
		handleClubMembers(bot, msg, clubIDStr)
	case "club_with_id":
		handleClubIDCommand(bot, msg, text, textLow)
	}
}

func handleClubIDCommand(bot *telego.Bot, msg *telego.Message, text string, textLow string) {
	rest := strings.TrimSpace(safeSuffix(textLow, "кружок "))
	partsRest := strings.Fields(rest)
	if len(partsRest) == 0 {
		return
	}

	clubIDStr := partsRest[0]
	restAfterID := strings.TrimSpace(strings.Join(partsRest[1:], " "))
	switch {
	case restAfterID == "исключить":
		handleClubKick(bot, msg, clubIDStr)
	case restAfterID == "созвать всех":
		handleClubSummon(bot, msg, clubIDStr)
	case strings.HasPrefix(restAfterID, "изменить"):
		handleClubEdit(bot, msg, text, clubIDStr)
	}
}
