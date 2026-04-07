package openiris

import (
	"database/sql"
	"fmt"
	"html"
	"io"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	_ "github.com/mattn/go-sqlite3"
	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

type namedReader struct {
	io.Reader
	name string
}

func (r namedReader) Name() string { return r.name }

const (
	defaultVIPAdminID    int64 = 0
	defaultAllowedChatID int64 = 0
)

type Gift struct {
	Price int
	Emoji string
}

var ranks = map[int]string{}
var rpCommands = map[string]string{}
var gifts = map[string]Gift{}

var db *sql.DB
var meUser *telego.User
var botToken string
var vipAdminID int64 = defaultVIPAdminID
var allowedChatID int64 = defaultAllowedChatID

func initConfig() {
	if err := initConfigFromFile(); err != nil {
		log.Fatal(err)
	}
}

func initDB() {
	var err error
	db, err = sql.Open("sqlite3", "bot_base.db")
	if err != nil {
		log.Fatal(err)
	}

	queries := []string{
		`CREATE TABLE IF NOT EXISTS users (user_id INTEGER, chat_id INTEGER, username TEXT, rank INTEGER DEFAULT 0, join_date TEXT, nickname TEXT, description TEXT, is_vip BOOLEAN DEFAULT 0, reputation INTEGER DEFAULT 0, balance INTEGER DEFAULT 0, last_farm_time TEXT, vip_emoji TEXT, PRIMARY KEY (user_id, chat_id))`,
		`CREATE TABLE IF NOT EXISTS chats (chat_id INTEGER PRIMARY KEY, rules TEXT, welcome_msg TEXT, warn_limit INTEGER DEFAULT 3, warn_action TEXT DEFAULT 'mute', warn_action_time TEXT DEFAULT '1д', warn_default_time TEXT DEFAULT '1д', invite_link TEXT, bot_msg_ttl INTEGER DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS custom_rp (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER, chat_id INTEGER, trigger_name TEXT, action_text TEXT, emoji TEXT)`,
		`CREATE TABLE IF NOT EXISTS clans (id INTEGER PRIMARY KEY AUTOINCREMENT, chat_id INTEGER, owner_id INTEGER, name TEXT, description TEXT, is_open BOOLEAN DEFAULT 1)`,
		`CREATE TABLE IF NOT EXISTS clan_members (clan_id INTEGER, user_id INTEGER, PRIMARY KEY (clan_id, user_id))`,
		`CREATE TABLE IF NOT EXISTS clan_bans (clan_id INTEGER, user_id INTEGER, PRIMARY KEY (clan_id, user_id))`,
		`CREATE TABLE IF NOT EXISTS clubs (id INTEGER PRIMARY KEY AUTOINCREMENT, chat_id INTEGER, owner_id INTEGER, name TEXT, description TEXT)`,
		`CREATE TABLE IF NOT EXISTS club_members (club_id INTEGER, user_id INTEGER, PRIMARY KEY (club_id, user_id))`,
		`CREATE TABLE IF NOT EXISTS rep_history (sender_id INTEGER, receiver_id INTEGER, chat_id INTEGER, timestamp TEXT)`,
		`CREATE TABLE IF NOT EXISTS bans (id INTEGER PRIMARY KEY AUTOINCREMENT, chat_id INTEGER, user_id INTEGER, username TEXT, reason TEXT, admin_id INTEGER, timestamp TEXT)`,
		`CREATE TABLE IF NOT EXISTS moderation_actions (id INTEGER PRIMARY KEY AUTOINCREMENT, chat_id INTEGER NOT NULL, user_id INTEGER DEFAULT 0, username TEXT, display_name TEXT, action_type TEXT NOT NULL, status TEXT NOT NULL, reason TEXT, admin_id INTEGER DEFAULT 0, created_at TEXT NOT NULL, updated_at TEXT NOT NULL, until_at TEXT, last_error TEXT)`,
		`CREATE TABLE IF NOT EXISTS marriages (chat_id INTEGER, user1_id INTEGER, user2_id INTEGER, date TEXT)`,
		`CREATE TABLE IF NOT EXISTS warns (id INTEGER PRIMARY KEY AUTOINCREMENT, chat_id INTEGER, user_id INTEGER, admin_id INTEGER, reason TEXT, expires_at TEXT)`,
		`CREATE TABLE IF NOT EXISTS user_activity_history (user_id INTEGER, chat_id INTEGER, date TEXT, count INTEGER DEFAULT 0, PRIMARY KEY (user_id, chat_id, date))`,
		`CREATE TABLE IF NOT EXISTS command_settings (chat_id INTEGER, command_key TEXT, enabled BOOLEAN DEFAULT 1, min_rank INTEGER DEFAULT 0, PRIMARY KEY (chat_id, command_key))`,
		`CREATE INDEX IF NOT EXISTS idx_users_chat_user ON users(chat_id, user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_users_username ON users(chat_id, username)`,
		`CREATE INDEX IF NOT EXISTS idx_warns_chat_user ON warns(chat_id, user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_moderation_actions_chat_status ON moderation_actions(chat_id, status, action_type)`,
		`CREATE INDEX IF NOT EXISTS idx_moderation_actions_chat_user ON moderation_actions(chat_id, user_id, action_type, status)`,
		`CREATE INDEX IF NOT EXISTS idx_moderation_actions_chat_username ON moderation_actions(chat_id, username, action_type, status)`,
		`CREATE INDEX IF NOT EXISTS idx_command_settings_chat_enabled ON command_settings(chat_id, enabled)`,
	}
	for _, q := range queries {
		db.Exec(q)
	}

	alters := []string{
		"ALTER TABLE users ADD COLUMN nickname TEXT", "ALTER TABLE users ADD COLUMN description TEXT",
		"ALTER TABLE users ADD COLUMN is_vip BOOLEAN DEFAULT 0", "ALTER TABLE users ADD COLUMN reputation INTEGER DEFAULT 0",
		"ALTER TABLE users ADD COLUMN username TEXT", "ALTER TABLE chats ADD COLUMN welcome_msg TEXT",
		"ALTER TABLE users ADD COLUMN balance INTEGER DEFAULT 0", "ALTER TABLE users ADD COLUMN last_farm_time TEXT",
		"ALTER TABLE users ADD COLUMN vip_granted_date TEXT",
		"ALTER TABLE users ADD COLUMN first_name TEXT",
		"ALTER TABLE users ADD COLUMN vip_emoji TEXT",
		"ALTER TABLE moderation_actions ADD COLUMN display_name TEXT",
		"ALTER TABLE chats ADD COLUMN warn_limit INTEGER DEFAULT 3", "ALTER TABLE chats ADD COLUMN warn_action TEXT DEFAULT 'mute'",
		"ALTER TABLE chats ADD COLUMN warn_action_time TEXT DEFAULT '1д'", "ALTER TABLE chats ADD COLUMN warn_default_time TEXT DEFAULT '1д'",
		"ALTER TABLE chats ADD COLUMN invite_link TEXT",
		"ALTER TABLE chats ADD COLUMN bot_msg_ttl INTEGER DEFAULT 0",
	}
	for _, q := range alters {
		db.Exec(q)
	}

}

func resolveTarget(bot *telego.Bot, msg *telego.Message, parts []string) int64 {
	var tID int64
	if msg.ReplyToMessage != nil {
		tID = msg.ReplyToMessage.From.ID
	} else if len(parts) >= 2 {
		tID = resolveUser(msg.Chat.ID, parts[1])
		if tID == 0 && regexp.MustCompile(`^\d+$`).MatchString(parts[1]) {
			tID, _ = strconv.ParseInt(parts[1], 10, 64)
		}
	}
	return tID
}

func getMention(userID int64, name string) string {
	return fmt.Sprintf("<a href='tg://user?id=%d'>%s</a>", userID, html.EscapeString(name))
}

func buildDisplayName(firstName string, lastName string, username string) string {
	fullName := strings.TrimSpace(strings.TrimSpace(firstName) + " " + strings.TrimSpace(lastName))
	if fullName != "" {
		return fullName
	}
	username = normalizeUsername(username)
	if username != "" {
		return username
	}
	return ""
}

func getDisplayName(userID int64, chatID int64, fallbackName string) string {
	var nick, fname, uname sql.NullString
	db.QueryRow("SELECT nickname, first_name, username FROM users WHERE user_id = ? AND chat_id = ?", userID, chatID).Scan(&nick, &fname, &uname)
	if nick.Valid && nick.String != "" {
		return displayNameWithVIP(userID, chatID, nick.String)
	}
	if fname.Valid && fname.String != "" {
		return displayNameWithVIP(userID, chatID, fname.String)
	}
	if uname.Valid && uname.String != "" {
		return displayNameWithVIP(userID, chatID, uname.String)
	}
	return displayNameWithVIP(userID, chatID, fallbackName)
}

func getDisplayNames(chatID int64, fallbacks map[int64]string) map[int64]string {
	names := make(map[int64]string, len(fallbacks))
	if len(fallbacks) == 0 {
		return names
	}

	placeholders := make([]string, 0, len(fallbacks))
	args := make([]any, 0, len(fallbacks)+1)
	args = append(args, chatID)
	for id, fallback := range fallbacks {
		names[id] = fallback
		placeholders = append(placeholders, "?")
		args = append(args, id)
	}

	rows, err := db.Query(
		fmt.Sprintf(
			"SELECT user_id, nickname, first_name, username FROM users WHERE chat_id = ? AND user_id IN (%s)",
			strings.Join(placeholders, ", "),
		),
		args...,
	)
	if err != nil {
		return names
	}
	defer rows.Close()

	for rows.Next() {
		var userID int64
		var nick, firstName, username sql.NullString
		if rows.Scan(&userID, &nick, &firstName, &username) != nil {
			continue
		}
		switch {
		case nick.Valid && nick.String != "":
			names[userID] = displayNameWithVIP(userID, chatID, nick.String)
		case firstName.Valid && firstName.String != "":
			names[userID] = displayNameWithVIP(userID, chatID, firstName.String)
		case username.Valid && username.String != "":
			names[userID] = displayNameWithVIP(userID, chatID, username.String)
		}
	}

	return names
}

func ensureUserRecord(userID int64, chatID int64, username string, firstName string) {
	nowStr := time.Now().Format("2006-01-02")
	if username != "" {
		username = normalizeUsername(username)
	}

	db.Exec(
		`INSERT INTO users (user_id, chat_id, join_date, username, first_name)
		VALUES (?, ?, ?, NULLIF(?, ''), NULLIF(?, ''))
		ON CONFLICT(user_id, chat_id) DO UPDATE SET
			username = COALESCE(NULLIF(excluded.username, ''), users.username),
			first_name = COALESCE(NULLIF(excluded.first_name, ''), users.first_name)`,
		userID, chatID, nowStr, username, firstName,
	)
}

func updateUserActivity(userID int64, chatID int64, username string, firstName string) {
	now := time.Now()
	nowStr := now.Format("2006-01-02")
	ensureUserRecord(userID, chatID, username, firstName)
	db.Exec(
		`INSERT INTO user_activity_history (user_id, chat_id, date, count)
		VALUES (?, ?, ?, 1)
		ON CONFLICT(user_id, chat_id, date) DO UPDATE SET count = count + 1`,
		userID, chatID, nowStr,
	)
	db.Exec(
		`UPDATE users
		SET username = COALESCE(NULLIF(?, ''), username),
			first_name = COALESCE(NULLIF(?, ''), first_name)
		WHERE user_id = ? AND chat_id = ?`,
		normalizeUsername(username), firstName, userID, chatID,
	)
}

func getUserRank(userID int64, chatID int64, bot *telego.Bot) int {
	var rank int
	if err := db.QueryRow("SELECT rank FROM users WHERE user_id = ? AND chat_id = ?", userID, chatID).Scan(&rank); err == nil && rank > 0 {
		return rank
	}
	if member, err := bot.GetChatMember(&telego.GetChatMemberParams{ChatID: tu.ID(chatID), UserID: userID}); err == nil && member.MemberStatus() == telego.MemberStatusCreator {
		ensureUserRecord(userID, chatID, "", "")
		db.Exec("UPDATE users SET rank = 5 WHERE user_id = ? AND chat_id = ?", userID, chatID)
		return 5
	}
	return 0
}

func isVip(userID int64, chatID int64) bool {
	var vip bool
	db.QueryRow("SELECT is_vip FROM users WHERE user_id = ? AND chat_id = ?", userID, chatID).Scan(&vip)
	return vip
}

func getAdminChats(userID int64, bot *telego.Bot) []int64 {
	var chats []int64
	rows, _ := db.Query("SELECT DISTINCT chat_id FROM users WHERE user_id = ? AND rank > 0", userID)
	defer rows.Close()
	for rows.Next() {
		var cid int64
		if rows.Scan(&cid) == nil {
			if canUserAccessCommand(cid, userID, "panel", bot) {
				chats = append(chats, cid)
			}
		}
	}
	return chats
}

func getSpouse(userID int64, chatID int64) int64 {
	var u1, u2 int64
	if err := db.QueryRow("SELECT user1_id, user2_id FROM marriages WHERE chat_id = ? AND (user1_id = ? OR user2_id = ?)", chatID, userID, userID).Scan(&u1, &u2); err == nil {
		if u1 == userID {
			return u2
		}
		return u1
	}
	return 0
}

func parseTime(timeStr string) time.Duration {
	re := regexp.MustCompile(`(\d+)\s*(нед|ден|д|час|ч|мин|м)`)
	match := re.FindStringSubmatch(strings.ToLower(timeStr))
	if match == nil {
		return 0
	}
	val, _ := strconv.Atoi(match[1])
	unit := match[2]
	if unit == "м" || unit == "мин" {
		return time.Duration(val) * time.Minute
	}
	if unit == "ч" || unit == "час" {
		return time.Duration(val) * time.Hour
	}
	if unit == "д" || unit == "ден" {
		return time.Duration(val) * 24 * time.Hour
	}
	if unit == "нед" {
		return time.Duration(val) * 7 * 24 * time.Hour
	}
	return 0
}

func resolveUser(chatID int64, identifier string) int64 {
	if val, err := strconv.ParseInt(identifier, 10, 64); err == nil {
		return val
	}
	if strings.HasPrefix(identifier, "@") {
		identifier = identifier[1:]
	}
	var uid int64
	db.QueryRow("SELECT user_id FROM users WHERE chat_id = ? AND username = ?", chatID, strings.ToLower(identifier)).Scan(&uid)
	return uid
}

func applyWarnAction(chatID int64, targetID int64, targetName string, action string, duration time.Duration, bot *telego.Bot) string {
	text := fmt.Sprintf("🚨 Достигнут лимит варнов! Применяется: <b>%s</b>.\n", action)
	var err error
	if action == "ban" {
		err = bot.BanChatMember(&telego.BanChatMemberParams{ChatID: tu.ID(chatID), UserID: targetID, UntilDate: time.Now().Add(duration).Unix()})
		text += fmt.Sprintf("Пользователь %s забанен на %s.", targetName, duration)
	} else if action == "kick" {
		bot.BanChatMember(&telego.BanChatMemberParams{ChatID: tu.ID(chatID), UserID: targetID})
		err = bot.UnbanChatMember(&telego.UnbanChatMemberParams{ChatID: tu.ID(chatID), UserID: targetID})
		text += fmt.Sprintf("Пользователь %s кикнут из беседы.", targetName)
	} else {
		falsePtr := false
		err = bot.RestrictChatMember(&telego.RestrictChatMemberParams{ChatID: tu.ID(chatID), UserID: targetID, Permissions: telego.ChatPermissions{CanSendMessages: &falsePtr}, UntilDate: time.Now().Add(duration).Unix()})
		text += fmt.Sprintf("Пользователь %s получает мут на %s.", targetName, duration)
	}
	if err != nil {
		text += fmt.Sprintf("\n❌ Ошибка применения наказания: %v", err)
	}
	return text
}

func safeSubstring(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}
	return s
}

func safeSuffix(text string, prefix string) string {
	runes := []rune(text)
	prefixLen := len([]rune(prefix))
	if len(runes) > prefixLen {
		return string(runes[prefixLen:])
	}
	return ""
}

var rulesSimpleTagRE = regexp.MustCompile(`(?i)</?(?:b|strong|i|em|u|ins|s|strike|del|code|pre|tg-spoiler)\s*>`)
var rulesLinkTagRE = regexp.MustCompile(`(?i)</a\s*>|<a\s+href\s*=\s*(?:"[^"]*"|'[^']*')\s*>`)

func sanitizeRulesMarkup(text string) string {
	placeholders := make(map[string]string)
	nextPlaceholder := 0

	storePlaceholder := func(tag string) string {
		key := fmt.Sprintf("RULES_TAG_%d_PLACEHOLDER", nextPlaceholder)
		nextPlaceholder++
		placeholders[key] = tag
		return key
	}

	text = rulesLinkTagRE.ReplaceAllStringFunc(text, func(match string) string {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(match)), "</a") {
			return storePlaceholder("</a>")
		}

		href := extractRulesHref(match)
		if !isAllowedRulesHref(href) {
			return match
		}
		return storePlaceholder(fmt.Sprintf(`<a href="%s">`, html.EscapeString(href)))
	})

	text = rulesSimpleTagRE.ReplaceAllStringFunc(text, func(match string) string {
		return storePlaceholder(normalizeRulesTag(match))
	})

	text = html.EscapeString(text)
	for key, value := range placeholders {
		text = strings.ReplaceAll(text, key, value)
	}
	return text
}

type rulesEntityTag struct {
	startRune int
	endRune   int
	startTag  string
	endTag    string
}

func renderRulesInput(msg *telego.Message, raw string) string {
	if msg != nil && msg.Text != "" && len(msg.Entities) > 0 {
		if rendered := renderRulesTextFromEntities(msg.Text, msg.Entities, "+правила"); rendered != "" {
			return rendered
		}
	}
	return sanitizeRulesMarkup(raw)
}

func renderRulesTextFromEntities(text string, entities []telego.MessageEntity, commandPrefix string) string {
	contentRunes, startUnits := splitRulesCommandContent(text, commandPrefix)
	if len(contentRunes) == 0 {
		return ""
	}

	contentUnits := utf16Len(string(contentRunes))
	filtered := make([]rulesEntityTag, 0, len(entities))
	for _, entity := range entities {
		start := entity.Offset - startUnits
		if start < 0 {
			start = 0
		}
		end := entity.Offset + entity.Length - startUnits
		if end > contentUnits {
			end = contentUnits
		}
		if start >= end {
			continue
		}
		startRune := utf16OffsetToRuneIndex(contentRunes, start)
		endRune := utf16OffsetToRuneIndex(contentRunes, end)
		if startRune >= endRune {
			continue
		}
		startTag, endTag := rulesEntityHTML(entity, string(contentRunes[startRune:endRune]))
		if startTag == "" && endTag == "" {
			continue
		}
		filtered = append(filtered, rulesEntityTag{
			startRune: startRune,
			endRune:   endRune,
			startTag:  startTag,
			endTag:    endTag,
		})
	}

	return renderRulesHTML(contentRunes, filtered)
}

func splitRulesCommandContent(text string, commandPrefix string) ([]rune, int) {
	runes := []rune(text)
	prefixRunes := []rune(commandPrefix)
	startRune := len(prefixRunes)
	if len(runes) < startRune {
		startRune = len(runes)
	}
	for startRune < len(runes) && unicode.IsSpace(runes[startRune]) {
		startRune++
	}
	return runes[startRune:], utf16Len(string(runes[:startRune]))
}

func utf16Len(text string) int {
	total := 0
	for _, r := range text {
		total += runeUTF16Len(r)
	}
	return total
}

func runeUTF16Len(r rune) int {
	if r <= 0xFFFF {
		return 1
	}
	if utf16.RuneLen(r) == 2 {
		return 2
	}
	return 1
}

func utf16OffsetToRuneIndex(runes []rune, target int) int {
	if target <= 0 {
		return 0
	}
	offset := 0
	for idx, r := range runes {
		offset += runeUTF16Len(r)
		if offset >= target {
			return idx + 1
		}
	}
	return len(runes)
}

func rulesEntityHTML(entity telego.MessageEntity, visibleText string) (string, string) {
	switch entity.Type {
	case telego.EntityTypeBold:
		return "<b>", "</b>"
	case telego.EntityTypeItalic:
		return "<i>", "</i>"
	case telego.EntityTypeUnderline:
		return "<u>", "</u>"
	case telego.EntityTypeStrikethrough:
		return "<s>", "</s>"
	case telego.EntityTypeSpoiler:
		return "<tg-spoiler>", "</tg-spoiler>"
	case telego.EntityTypeCode:
		return "<code>", "</code>"
	case telego.EntityTypePre:
		return "<pre>", "</pre>"
	case telego.EntityTypeTextLink:
		if !isAllowedRulesHref(entity.URL) {
			return "", ""
		}
		return fmt.Sprintf(`<a href="%s">`, html.EscapeString(entity.URL)), "</a>"
	case telego.EntityTypeURL:
		if !isAllowedRulesHref(visibleText) {
			return "", ""
		}
		return fmt.Sprintf(`<a href="%s">`, html.EscapeString(visibleText)), "</a>"
	case telego.EntityTypeEmail:
		href := "mailto:" + strings.TrimSpace(visibleText)
		if !isAllowedRulesHref(href) {
			return "", ""
		}
		return fmt.Sprintf(`<a href="%s">`, html.EscapeString(href)), "</a>"
	case telego.EntityTypeTextMention:
		if entity.User == nil {
			return "", ""
		}
		return fmt.Sprintf(`<a href="tg://user?id=%d">`, entity.User.ID), "</a>"
	case telego.EntityTypeBlockquote:
		return "", ""
	default:
		return "", ""
	}
}

func renderRulesHTML(runes []rune, entities []rulesEntityTag) string {
	startTags := make(map[int][]rulesEntityTag)
	endTags := make(map[int][]rulesEntityTag)
	for _, entity := range entities {
		startTags[entity.startRune] = append(startTags[entity.startRune], entity)
		endTags[entity.endRune] = append(endTags[entity.endRune], entity)
	}

	for pos := range startTags {
		sort.Slice(startTags[pos], func(i, j int) bool {
			lenI := startTags[pos][i].endRune - startTags[pos][i].startRune
			lenJ := startTags[pos][j].endRune - startTags[pos][j].startRune
			if lenI == lenJ {
				return startTags[pos][i].startTag < startTags[pos][j].startTag
			}
			return lenI > lenJ
		})
	}
	for pos := range endTags {
		sort.Slice(endTags[pos], func(i, j int) bool {
			lenI := endTags[pos][i].endRune - endTags[pos][i].startRune
			lenJ := endTags[pos][j].endRune - endTags[pos][j].startRune
			if lenI == lenJ {
				return endTags[pos][i].endTag < endTags[pos][j].endTag
			}
			return lenI < lenJ
		})
	}

	var b strings.Builder
	for i := 0; i <= len(runes); i++ {
		if tags := endTags[i]; len(tags) > 0 {
			for _, tag := range tags {
				b.WriteString(tag.endTag)
			}
		}
		if i == len(runes) {
			break
		}
		if tags := startTags[i]; len(tags) > 0 {
			for _, tag := range tags {
				b.WriteString(tag.startTag)
			}
		}
		b.WriteString(html.EscapeString(string(runes[i])))
	}
	return b.String()
}

func extractRulesHref(tag string) string {
	firstQuote := strings.IndexAny(tag, `"'`)
	if firstQuote == -1 {
		return ""
	}
	quote := tag[firstQuote]
	rest := tag[firstQuote+1:]
	endQuote := strings.IndexByte(rest, quote)
	if endQuote == -1 {
		return ""
	}
	return strings.TrimSpace(rest[:endQuote])
}

func isAllowedRulesHref(href string) bool {
	if href == "" {
		return false
	}
	lowerHref := strings.ToLower(href)
	return strings.HasPrefix(lowerHref, "http://") ||
		strings.HasPrefix(lowerHref, "https://") ||
		strings.HasPrefix(lowerHref, "tg://") ||
		strings.HasPrefix(lowerHref, "mailto:")
}

func normalizeRulesTag(tag string) string {
	trimmed := strings.TrimSpace(tag)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "</") {
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(lower, "</"), ">"))
		return fmt.Sprintf("</%s>", name)
	}
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(lower, "<"), ">"))
	return fmt.Sprintf("<%s>", name)
}

func normalizeUsername(username string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(username)), "@")
}

func sqlPlaceholders(count int) string {
	if count <= 0 {
		return ""
	}
	parts := make([]string, count)
	for i := range parts {
		parts[i] = "?"
	}
	return strings.Join(parts, ", ")
}

func parseNameDescInput(input string, maxName int, maxDesc int) (string, string) {
	partsRaw := strings.SplitN(input, "\n", 2)
	name := safeSubstring(strings.TrimSpace(partsRaw[0]), maxName)
	desc := ""
	if len(partsRaw) > 1 {
		desc = safeSubstring(strings.TrimSpace(partsRaw[1]), maxDesc)
	}
	return name, desc
}

func parsePageArg(text string) int {
	page := 1
	parts := strings.Fields(text)
	if len(parts) >= 2 {
		if p, err := strconv.Atoi(parts[1]); err == nil && p > 0 {
			page = p
		}
	}
	return page
}

type activitySummary struct {
	Today int64
	Week  int64
	Month int64
	Year  int64
	All   int64
}

func getUserActivitySummary(userID int64, chatID int64) activitySummary {
	return activitySummary{
		Today: sumActivityHistoryForUser(userID, chatID, 0),
		Week:  sumActivityHistoryForUser(userID, chatID, 6),
		Month: sumActivityHistoryForUser(userID, chatID, 29),
		Year:  sumActivityHistoryForUser(userID, chatID, 364),
		All:   getUserTotalMessages(userID, chatID),
	}
}

func getChatActivitySummary(chatID int64) activitySummary {
	return activitySummary{
		Today: sumActivityHistoryForChat(chatID, 0),
		Week:  sumActivityHistoryForChat(chatID, 6),
		Month: sumActivityHistoryForChat(chatID, 29),
		Year:  sumActivityHistoryForChat(chatID, 364),
		All:   getChatTotalMessages(chatID),
	}
}

func sumActivityHistoryForUser(userID int64, chatID int64, daysBack int) int64 {
	since := time.Now().AddDate(0, 0, -daysBack).Format("2006-01-02")
	var total sql.NullInt64
	db.QueryRow("SELECT COALESCE(SUM(count), 0) FROM user_activity_history WHERE user_id = ? AND chat_id = ? AND date >= ?", userID, chatID, since).Scan(&total)
	if total.Valid {
		return total.Int64
	}
	return 0
}

func sumActivityHistoryForChat(chatID int64, daysBack int) int64 {
	since := time.Now().AddDate(0, 0, -daysBack).Format("2006-01-02")
	var total sql.NullInt64
	db.QueryRow("SELECT COALESCE(SUM(count), 0) FROM user_activity_history WHERE chat_id = ? AND date >= ?", chatID, since).Scan(&total)
	if total.Valid {
		return total.Int64
	}
	return 0
}

func getUserTotalMessages(userID int64, chatID int64) int64 {
	var total sql.NullInt64
	db.QueryRow("SELECT COALESCE(SUM(count), 0) FROM user_activity_history WHERE user_id = ? AND chat_id = ?", userID, chatID).Scan(&total)
	if total.Valid {
		return total.Int64
	}
	return 0
}

func getChatTotalMessages(chatID int64) int64 {
	var total sql.NullInt64
	db.QueryRow("SELECT COALESCE(SUM(count), 0) FROM user_activity_history WHERE chat_id = ?", chatID).Scan(&total)
	if total.Valid {
		return total.Int64
	}
	return 0
}

func getPageBounds(total int, requestedPage int, perPage int) (page int, totalPages int, offset int) {
	if perPage <= 0 {
		perPage = 10
	}
	if total <= 0 {
		return 1, 0, 0
	}
	page = requestedPage
	if page < 1 {
		page = 1
	}
	totalPages = (total + perPage - 1) / perPage
	if page > totalPages {
		page = totalPages
	}
	offset = (page - 1) * perPage
	return page, totalPages, offset
}

func getUserClanInfo(userID int64, chatID int64) (clanID int64, clanName string, isOwner bool) {
	var cid int64
	var name string
	var ownerID int64
	if err := db.QueryRow(`SELECT c.id, c.name, c.owner_id FROM clan_members cm JOIN clans c ON cm.clan_id = c.id WHERE cm.user_id = ? AND c.chat_id = ?`, userID, chatID).Scan(&cid, &name, &ownerID); err == nil {
		return cid, name, ownerID == userID
	}
	return 0, "", false
}

func isClanBanned(clanID int64, userID int64) bool {
	var c int
	if err := db.QueryRow("SELECT 1 FROM clan_bans WHERE clan_id = ? AND user_id = ?", clanID, userID).Scan(&c); err == nil {
		return true
	}
	return false
}

func sendMsg(bot *telego.Bot, chatID int64, text string, parseMode ...string) {
	pm := telego.ModeHTML
	if len(parseMode) > 0 {
		pm = parseMode[0]
	}
	msg, err := bot.SendMessage(tu.Message(tu.ID(chatID), text).WithParseMode(pm))
	if err != nil || msg == nil || chatID > 0 {
		return
	}
	ttl := getBotMessageTTL(chatID)
	if ttl <= 0 {
		return
	}
	go func(messageID int, delay int) {
		time.Sleep(time.Duration(delay) * time.Second)
		bot.DeleteMessage(&telego.DeleteMessageParams{ChatID: tu.ID(chatID), MessageID: messageID})
	}(msg.MessageID, ttl)
}

func sendMsgMD(bot *telego.Bot, chatID int64, text string) {
	sendMsg(bot, chatID, text, telego.ModeMarkdown)
}

func sendMsgPlain(bot *telego.Bot, chatID int64, text string) {
	sendMsg(bot, chatID, text, "")
}

type ClanMember struct {
	ID   int64
	Name string
}

func getClanMembers(clanID int64) []ClanMember {
	var members []ClanMember
	rows, _ := db.Query("SELECT cm.user_id, u.nickname, u.first_name, u.username FROM clan_members cm LEFT JOIN users u ON cm.user_id = u.user_id AND u.chat_id = (SELECT chat_id FROM clans WHERE id = ?) WHERE cm.clan_id = ?", clanID, clanID)
	defer rows.Close()
	for rows.Next() {
		var uid int64
		var nick, fname, uname sql.NullString
		if rows.Scan(&uid, &nick, &fname, &uname) == nil {
			name := fmt.Sprintf("ID:%d", uid)
			if nick.Valid && nick.String != "" {
				name = nick.String
			} else if fname.Valid && fname.String != "" {
				name = fname.String
			} else if uname.Valid && uname.String != "" {
				name = "@" + uname.String
			}
			members = append(members, ClanMember{ID: uid, Name: name})
		}
	}
	return members
}

type ClubMember struct {
	ID   int64
	Name string
}

func getClubMembers(clubID int64) []ClubMember {
	var members []ClubMember
	rows, _ := db.Query("SELECT cm.user_id, u.nickname, u.first_name, u.username FROM club_members cm LEFT JOIN users u ON cm.user_id = u.user_id AND u.chat_id = (SELECT chat_id FROM clubs WHERE id = ?) WHERE cm.club_id = ?", clubID, clubID)
	defer rows.Close()
	for rows.Next() {
		var uid int64
		var nick, fname, uname sql.NullString
		if rows.Scan(&uid, &nick, &fname, &uname) == nil {
			name := fmt.Sprintf("ID:%d", uid)
			if nick.Valid && nick.String != "" {
				name = nick.String
			} else if fname.Valid && fname.String != "" {
				name = fname.String
			} else if uname.Valid && uname.String != "" {
				name = "@" + uname.String
			}
			members = append(members, ClubMember{ID: uid, Name: name})
		}
	}
	return members
}
