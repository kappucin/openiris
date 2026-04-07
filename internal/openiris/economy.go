package openiris

import (
	"database/sql"
	"fmt"
	"math/rand"
	"time"

	"github.com/mymmrac/telego"
)

func handleFarm(bot *telego.Bot, msg *telego.Message) {
	const farmCooldown = time.Hour

	ensureUserRecord(msg.From.ID, msg.Chat.ID, msg.From.Username, buildDisplayName(msg.From.FirstName, msg.From.LastName, msg.From.Username))
	var bal int64
	var lTime sql.NullString
	var vip bool
	db.QueryRow("SELECT balance, last_farm_time, is_vip FROM users WHERE user_id = ? AND chat_id = ?", msg.From.ID, msg.Chat.ID).Scan(&bal, &lTime, &vip)
	now := time.Now()
	if lTime.Valid && lTime.String != "" {
		if lt, err := time.Parse(time.RFC3339Nano, lTime.String); err == nil && now.Sub(lt) < farmCooldown {
			wait := farmCooldown - now.Sub(lt)
			sendMsg(bot, msg.Chat.ID, fmt.Sprintf("⏳ | Ферма пока отдыхает. Возвращайтесь через <b>%dч %dм</b>.", int(wait.Hours()), int(wait.Minutes())%60))
			return
		}
	}
	base := rand.Intn(51) + 50
	rMult := 1.0 + rand.Float64()
	vMult := 1.0
	if vip {
		vMult = 1.5
	}
	earned := int64(float64(base) * rMult * vMult)
	db.Exec("UPDATE users SET balance = balance + ?, last_farm_time = ? WHERE user_id = ? AND chat_id = ?", earned, now.Format(time.RFC3339Nano), msg.From.ID, msg.Chat.ID)
	var newBal int64
	db.QueryRow("SELECT balance FROM users WHERE user_id = ? AND chat_id = ?", msg.From.ID, msg.Chat.ID).Scan(&newBal)
	out := fmt.Sprintf("🚜 | Вы поработали на ферме!\n\n🎲 <b>База:</b> %d монет\n📈 <b>Множитель:</b> x%.2f", base, rMult)
	if vip {
		out += "\n💎 <b>VIP бонус:</b> x1.5"
	}
	out += fmt.Sprintf("\n\n💰 <b>Итого заработано:</b> %d монет!\n💳 <b>Ваш баланс:</b> %d", earned, newBal)
	sendMsg(bot, msg.Chat.ID, out)
}

func handleReputation(bot *telego.Bot, msg *telego.Message, isAdd bool) {
	if msg.ReplyToMessage == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Сделай реплай на сообщение пользователя.")
		return
	}
	sID, tID := msg.From.ID, msg.ReplyToMessage.From.ID
	if sID == tID {
		sendMsg(bot, msg.Chat.ID, "❌ | Нельзя менять репутацию самому себе.")
		return
	}
	if msg.ReplyToMessage.From.IsBot {
		sendMsg(bot, msg.Chat.ID, "❌ | Ботам репутация не нужна.")
		return
	}
	val, now := 1, time.Now()
	if !isAdd {
		val = -1
	}
	db.Exec("DELETE FROM rep_history WHERE timestamp < ?", now.Add(-24*time.Hour).Format(time.RFC3339Nano))
	var c int
	db.QueryRow("SELECT COUNT(*) FROM rep_history WHERE sender_id = ? AND chat_id = ?", sID, msg.Chat.ID).Scan(&c)
	if c >= 3 {
		sendMsg(bot, msg.Chat.ID, "❌ | Лимит исчерпан: 3 изменения репутации в день.")
		return
	}
	var ts string
	if db.QueryRow("SELECT timestamp FROM rep_history WHERE sender_id = ? AND receiver_id = ? AND chat_id = ? ORDER BY timestamp DESC LIMIT 1", sID, tID, msg.Chat.ID).Scan(&ts) == nil {
		if lTime, err := time.Parse(time.RFC3339Nano, ts); err == nil && now.Sub(lTime) < 5*time.Hour {
			sendMsg(bot, msg.Chat.ID, "❌ | Этому пользователю можно менять репутацию только раз в 5 часов.")
			return
		}
	}
	db.Exec("INSERT INTO rep_history VALUES (?, ?, ?, ?)", sID, tID, msg.Chat.ID, now.Format(time.RFC3339Nano))
	ensureUserRecord(tID, msg.Chat.ID, msg.ReplyToMessage.From.Username, buildDisplayName(msg.ReplyToMessage.From.FirstName, msg.ReplyToMessage.From.LastName, msg.ReplyToMessage.From.Username))
	db.Exec("UPDATE users SET reputation = reputation + ? WHERE user_id = ? AND chat_id = ?", val, tID, msg.Chat.ID)
	var newRep int
	db.QueryRow("SELECT reputation FROM users WHERE user_id = ? AND chat_id = ?", tID, msg.Chat.ID).Scan(&newRep)
	action := "повысил(а)"
	if val < 0 {
		action = "понизил(а)"
	}
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("📈 | Вы %s репутацию. Теперь она: <b>%d</b>", action, newRep))
}

func handleRepTop(bot *telego.Bot, msg *telego.Message) {
	rows, _ := db.Query("SELECT user_id, reputation FROM users WHERE chat_id = ? AND reputation != 0 ORDER BY reputation DESC LIMIT 10", msg.Chat.ID)
	defer rows.Close()
	out, i, has := "🏆 <b>Топ чата по репутации:</b>\n\n", 1, false
	for rows.Next() {
		var uid int64
		var rep int
		if rows.Scan(&uid, &rep) == nil {
			has = true
			out += fmt.Sprintf("%d. %s — %d реп.\n", i, getMention(uid, getDisplayName(uid, msg.Chat.ID, fmt.Sprintf("ID: %d", uid))), rep)
			i++
		}
	}
	if !has {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | В чате пока ни у кого нет репутации.")
		return
	}
	sendMsg(bot, msg.Chat.ID, out)
}

func handleEconomyAndRep(bot *telego.Bot, msg *telego.Message, textLow string) {
	if textLow == "фарма" || textLow == "ферма" {
		handleFarm(bot, msg)
	} else if textLow == "+реп" {
		handleReputation(bot, msg, true)
	} else if textLow == "-реп" {
		handleReputation(bot, msg, false)
	} else if textLow == "топ реп" || textLow == "рейтинг" {
		handleRepTop(bot, msg)
	}
}
