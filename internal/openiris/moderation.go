package openiris

import (
	"database/sql"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mymmrac/telego"
	tu "github.com/mymmrac/telego/telegoutil"
)

const (
	moderationActionBan  = "ban"
	moderationActionMute = "mute"
	moderationActionKick = "kick"
	moderationActionWarn = "warn"

	moderationStatusPending   = "pending"
	moderationStatusActive    = "active"
	moderationStatusCompleted = "completed"
	moderationStatusRevoked   = "revoked"
	moderationStatusExpired   = "expired"
	moderationStatusReplaced  = "replaced"
)

var reDigits = regexp.MustCompile(`^\d+$`)

type targetUser struct {
	id          int64
	uname       string
	displayName string
	html        string
	inChat      bool
}

type moderationAction struct {
	ID          int64
	ChatID      int64
	UserID      int64
	Username    string
	DisplayName string
	ActionType  string
	Status      string
	Reason      string
	AdminID     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	UntilAt     *time.Time
	LastError   string
}

type warnEntry struct {
	ID        int64
	UserID    int64
	AdminID   int64
	Reason    string
	ExpiresAt time.Time
}

func resolveTargetUser(bot *telego.Bot, chatID int64, msg *telego.Message, fParts []string) (*targetUser, []string) {
	tID, tUname, rParts, isReply, ok := parseTargetReference(chatID, msg, fParts)
	if !ok {
		return nil, rParts
	}
	if tID == 0 && tUname == "" {
		return nil, rParts
	}
	dbFallbackName, resolvedUsername := loadTargetUserFallback(chatID, tID, tUname)
	return buildResolvedTargetUser(bot, chatID, msg, tID, resolvedUsername, dbFallbackName, isReply), rParts
}

func parseTargetReference(chatID int64, msg *telego.Message, fParts []string) (int64, string, []string, bool, bool) {
	if msg.ReplyToMessage != nil {
		if msg.ReplyToMessage.From == nil {
			return 0, "", nil, false, false
		}
		return msg.ReplyToMessage.From.ID, normalizeUsername(msg.ReplyToMessage.From.Username), sliceOrEmpty(fParts, 1), true, true
	}
	if len(fParts) < 2 {
		return 0, "", nil, false, false
	}

	identifier := strings.TrimSpace(fParts[1])
	targetID, targetUsername := int64(0), ""
	if reDigits.MatchString(identifier) {
		targetID, _ = strconv.ParseInt(identifier, 10, 64)
	} else {
		targetID = resolveUser(chatID, identifier)
		targetUsername = normalizeUsername(identifier)
	}
	return targetID, targetUsername, sliceOrEmpty(fParts, 2), false, true
}

func loadTargetUserFallback(chatID int64, targetID int64, targetUsername string) (string, string) {
	if targetID <= 0 {
		return "", targetUsername
	}

	var dbUsername, dbName sql.NullString
	db.QueryRow("SELECT username, first_name FROM users WHERE user_id = ? AND chat_id = ?", targetID, chatID).Scan(&dbUsername, &dbName)
	if targetUsername == "" && dbUsername.Valid {
		targetUsername = normalizeUsername(dbUsername.String)
	}
	if dbName.Valid {
		return strings.TrimSpace(dbName.String), targetUsername
	}
	return "", targetUsername
}

func buildResolvedTargetUser(bot *telego.Bot, chatID int64, msg *telego.Message, targetID int64, targetUsername string, dbFallbackName string, isReply bool) *targetUser {
	displayName, htmlName := formatResolvedTargetIdentity(chatID, msg, targetID, targetUsername, dbFallbackName)
	return &targetUser{
		id:          targetID,
		uname:       targetUsername,
		displayName: displayName,
		html:        htmlName,
		inChat:      targetUserInChat(bot, chatID, targetID, isReply),
	}
}

func formatResolvedTargetIdentity(chatID int64, msg *telego.Message, targetID int64, targetUsername string, dbFallbackName string) (string, string) {
	if targetID > 0 {
		fallback := "Пользователь"
		if msg.ReplyToMessage != nil && msg.ReplyToMessage.From != nil {
			fallback = buildDisplayName(msg.ReplyToMessage.From.FirstName, msg.ReplyToMessage.From.LastName, msg.ReplyToMessage.From.Username)
		} else if dbFallbackName != "" {
			fallback = dbFallbackName
		} else if targetUsername != "" {
			fallback = targetUsername
		}
		displayName := getDisplayName(targetID, chatID, fallback)
		return displayName, getMention(targetID, displayName)
	}
	if targetUsername != "" {
		return targetUsername, html.EscapeString(targetUsername)
	}
	return "Пользователь", fmt.Sprintf("ID: %d", targetID)
}

func targetUserInChat(bot *telego.Bot, chatID int64, targetID int64, isReply bool) bool {
	switch {
	case isReply:
		return true
	case targetID > 0:
		return isUserCurrentlyInChat(bot, chatID, targetID)
	default:
		return false
	}
}

func sliceOrEmpty(parts []string, start int) []string {
	if len(parts) > start {
		return parts[start:]
	}
	return []string{}
}

func isUserCurrentlyInChat(bot *telego.Bot, chatID int64, userID int64) bool {
	member, err := bot.GetChatMember(&telego.GetChatMemberParams{ChatID: tu.ID(chatID), UserID: userID})
	if err != nil {
		return false
	}
	status := member.MemberStatus()
	return status != telego.MemberStatusLeft && status != telego.MemberStatusBanned
}

func parseModerationInput(text string) ([]string, string) {
	lines := strings.SplitN(text, "\n", 2)
	fParts := strings.Fields(lines[0])
	reason := "Без причины"
	if len(lines) > 1 {
		reason = strings.TrimSpace(lines[1])
	}
	return fParts, reason
}

func extractDurationAndReason(rParts []string, currentReason string) (time.Duration, string) {
	if len(rParts) == 0 {
		return 0, currentReason
	}

	if dur := parseTime(rParts[0]); dur > 0 {
		if len(rParts) > 1 && currentReason == "Без причины" {
			return dur, strings.TrimSpace(strings.Join(rParts[1:], " "))
		}
		return dur, currentReason
	}

	if currentReason == "Без причины" {
		return 0, strings.TrimSpace(strings.Join(rParts, " "))
	}

	return 0, currentReason
}

func checkTargetValid(bot *telego.Bot, msg *telego.Message, t *targetUser) bool {
	if t == nil {
		return false
	}
	if t.id == meUser.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Я не могу наказать сам себя.")
		return false
	}
	if t.id == msg.From.ID {
		sendMsg(bot, msg.Chat.ID, "❌ | Нельзя наказать самого себя.")
		return false
	}
	return true
}

func checkRankHierarchy(bot *telego.Bot, chatID int64, adminID int64, targetID int64) bool {
	if targetID == 0 {
		return true
	}
	rank := getUserRank(adminID, chatID, bot)
	tRank := getUserRank(targetID, chatID, bot)
	if tRank >= rank && rank != 5 {
		sendMsg(bot, chatID, "❌ | Отказано в доступе: ранг пользователя равен или выше вашего.")
		return false
	}
	return true
}

func getWarnSettings(chatID int64) (int, string, time.Duration, time.Duration) {
	_ = chatID
	cfg := getChatConfigSnapshot()
	wLim := cfg.WarnLimit
	wAct := cfg.WarnAction
	wActT := cfg.WarnActionTime
	wDefT := cfg.WarnDefaultTime
	wDurAct := parseTime(wActT)
	if wDurAct == 0 {
		wDurAct = 24 * time.Hour
	}
	wDurDef := parseTime(wDefT)
	if wDurDef == 0 {
		wDurDef = 24 * time.Hour
	}
	return wLim, wAct, wDurAct, wDurDef
}

func cleanupExpiredModerationActions() {
	now := time.Now().Format(time.RFC3339Nano)
	db.Exec(
		`UPDATE moderation_actions
		SET status = ?, updated_at = ?
		WHERE status IN (?, ?) AND until_at IS NOT NULL AND until_at != '' AND until_at <= ?`,
		moderationStatusExpired, now, moderationStatusPending, moderationStatusActive, now,
	)
}

func parseDBTime(value sql.NullString) *time.Time {
	if !value.Valid || strings.TrimSpace(value.String) == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, value.String)
	if err != nil {
		return nil
	}
	return &t
}

func formatUntil(untilAt *time.Time) string {
	if untilAt == nil {
		return "навсегда"
	}
	remaining := time.Until(*untilAt).Round(time.Minute)
	if remaining <= 0 {
		return "до истечения срока"
	}
	return "на " + remaining.String()
}

func findMatchingModerationActions(chatID int64, t *targetUser, statuses []string, actionType string) ([]moderationAction, error) {
	if t == nil || (t.id == 0 && t.uname == "") || len(statuses) == 0 {
		return nil, nil
	}

	clauses := []string{}
	args := []any{chatID, actionType}
	statusPlaceholders := sqlPlaceholders(len(statuses))
	for _, status := range statuses {
		args = append(args, status)
	}

	if t.id > 0 {
		clauses = append(clauses, "user_id = ?")
		args = append(args, t.id)
	}
	if t.uname != "" {
		clauses = append(clauses, "LOWER(username) = ?")
		args = append(args, t.uname)
	}

	if len(clauses) == 0 {
		return nil, nil
	}

	query := fmt.Sprintf(
		`SELECT id, chat_id, user_id, COALESCE(username, ''), COALESCE(display_name, ''), action_type, status, COALESCE(reason, ''), admin_id, created_at, updated_at, until_at, COALESCE(last_error, '')
		FROM moderation_actions
		WHERE chat_id = ? AND action_type = ? AND status IN (%s) AND (%s)
		ORDER BY created_at DESC, id DESC`,
		statusPlaceholders,
		strings.Join(clauses, " OR "),
	)

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	actions := []moderationAction{}
	for rows.Next() {
		var action moderationAction
		var createdAt, updatedAt string
		var untilAt sql.NullString
		if rows.Scan(
			&action.ID, &action.ChatID, &action.UserID, &action.Username, &action.DisplayName, &action.ActionType,
			&action.Status, &action.Reason, &action.AdminID, &createdAt, &updatedAt, &untilAt, &action.LastError,
		) != nil {
			continue
		}
		action.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
		action.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
		action.UntilAt = parseDBTime(untilAt)
		actions = append(actions, action)
	}
	return actions, nil
}

func updateModerationActionStatusByID(actionID int64, status string, userID int64, username string, displayName string, lastError string) {
	db.Exec(
		`UPDATE moderation_actions
		SET status = ?, updated_at = ?, user_id = CASE WHEN ? > 0 THEN ? ELSE user_id END,
			username = COALESCE(NULLIF(?, ''), username),
			display_name = COALESCE(NULLIF(?, ''), display_name),
			last_error = NULLIF(?, '')
		WHERE id = ?`,
		status, time.Now().Format(time.RFC3339Nano),
		userID, userID, normalizeUsername(username), strings.TrimSpace(displayName), lastError, actionID,
	)
}

func replaceModerationActions(chatID int64, t *targetUser, actionType string, newStatus string, reason string, adminID int64, untilAt *time.Time, lastError string) {
	if t == nil {
		return
	}

	existing, _ := findMatchingModerationActions(chatID, t, []string{moderationStatusPending, moderationStatusActive}, actionType)
	now := time.Now().Format(time.RFC3339Nano)
	for _, action := range existing {
		db.Exec(
			"UPDATE moderation_actions SET status = ?, updated_at = ?, last_error = NULL WHERE id = ?",
			moderationStatusReplaced, now, action.ID,
		)
	}

	var untilValue any
	if untilAt != nil {
		untilValue = untilAt.Format(time.RFC3339Nano)
	}

	db.Exec(
		`INSERT INTO moderation_actions
		(chat_id, user_id, username, display_name, action_type, status, reason, admin_id, created_at, updated_at, until_at, last_error)
		VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, NULLIF(?, ''))`,
		chatID, t.id, t.uname, t.displayName, actionType, newStatus, reason, adminID, now, now, untilValue, lastError,
	)
}

func recordModerationEvent(chatID int64, t *targetUser, actionType string, status string, reason string, adminID int64, untilAt *time.Time) {
	if t == nil {
		return
	}
	now := time.Now().Format(time.RFC3339Nano)
	var untilValue any
	if untilAt != nil {
		untilValue = untilAt.Format(time.RFC3339Nano)
	}
	db.Exec(
		`INSERT INTO moderation_actions
		(chat_id, user_id, username, display_name, action_type, status, reason, admin_id, created_at, updated_at, until_at)
		VALUES (?, ?, NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?)`,
		chatID, t.id, t.uname, t.displayName, actionType, status, reason, adminID, now, now, untilValue,
	)
}

func revokeModerationActions(chatID int64, t *targetUser, actionType string) int64 {
	actions, _ := findMatchingModerationActions(chatID, t, []string{moderationStatusPending, moderationStatusActive}, actionType)
	var affected int64
	now := time.Now().Format(time.RFC3339Nano)
	for _, action := range actions {
		if _, err := db.Exec(
			"UPDATE moderation_actions SET status = ?, updated_at = ?, last_error = NULL WHERE id = ?",
			moderationStatusRevoked, now, action.ID,
		); err == nil {
			affected++
		}
	}
	return affected
}

func canApplyImmediately(actionType string, t *targetUser) bool {
	if t == nil || t.id == 0 {
		return false
	}
	if actionType == moderationActionBan {
		return true
	}
	if actionType == moderationActionMute {
		return t.inChat
	}
	return false
}

func applyBanNow(bot *telego.Bot, chatID int64, userID int64, untilAt *time.Time) error {
	params := &telego.BanChatMemberParams{ChatID: tu.ID(chatID), UserID: userID}
	if untilAt != nil {
		params.UntilDate = untilAt.Unix()
	}
	return bot.BanChatMember(params)
}

func applyMuteNow(bot *telego.Bot, chatID int64, userID int64, untilAt *time.Time) error {
	falsePtr := false
	params := &telego.RestrictChatMemberParams{
		ChatID: tu.ID(chatID),
		UserID: userID,
		Permissions: telego.ChatPermissions{
			CanSendMessages:       &falsePtr,
			CanSendAudios:         &falsePtr,
			CanSendDocuments:      &falsePtr,
			CanSendPhotos:         &falsePtr,
			CanSendVideos:         &falsePtr,
			CanSendVideoNotes:     &falsePtr,
			CanSendVoiceNotes:     &falsePtr,
			CanSendPolls:          &falsePtr,
			CanSendOtherMessages:  &falsePtr,
			CanAddWebPagePreviews: &falsePtr,
		},
		UseIndependentChatPermissions: true,
	}
	if untilAt != nil {
		params.UntilDate = untilAt.Unix()
	} else {
		params.UntilDate = time.Now().Add(365 * 24 * time.Hour).Unix()
	}
	return bot.RestrictChatMember(params)
}

func liftMuteNow(bot *telego.Bot, chatID int64, userID int64) error {
	chat, err := bot.GetChat(&telego.GetChatParams{ChatID: tu.ID(chatID)})
	if err != nil {
		return err
	}

	var permissions telego.ChatPermissions
	if chat.Permissions != nil {
		permissions = *chat.Permissions
	}

	return bot.RestrictChatMember(&telego.RestrictChatMemberParams{
		ChatID:                        tu.ID(chatID),
		UserID:                        userID,
		Permissions:                   permissions,
		UseIndependentChatPermissions: true,
	})
}

func durationToUntil(dur time.Duration) *time.Time {
	if dur <= 0 {
		return nil
	}
	until := time.Now().Add(dur)
	return &until
}

func addBanHistory(chatID int64, t *targetUser, reason string, adminID int64) {
	db.Exec(
		"INSERT INTO bans (chat_id, user_id, username, reason, admin_id, timestamp) VALUES (?, ?, ?, ?, ?, ?)",
		chatID, t.id, t.uname, reason, adminID, time.Now().Format("2006-01-02 15:04"),
	)
}

func applyPunishment(bot *telego.Bot, msg *telego.Message, t *targetUser, actionType string, dur time.Duration, reason string) (string, bool) {
	untilAt := durationToUntil(dur)
	var err error
	if actionType == moderationActionBan {
		err = applyBanNow(bot, msg.Chat.ID, t.id, untilAt)
	} else {
		err = applyMuteNow(bot, msg.Chat.ID, t.id, untilAt)
	}
	if err != nil {
		if actionType == moderationActionBan {
			return "❌ | Не удалось забанить пользователя.", false
		}
		return "❌ | Не удалось замутить пользователя.", false
	}
	replaceModerationActions(msg.Chat.ID, t, actionType, moderationStatusActive, reason, msg.From.ID, untilAt, "")
	if actionType == moderationActionBan {
		addBanHistory(msg.Chat.ID, t, reason, msg.From.ID)
		return fmt.Sprintf("🔨 | %s забанен %s.\n📜 <b>Причина:</b> %s", t.html, formatUntil(untilAt), html.EscapeString(reason)), true
	}
	return fmt.Sprintf("🤐 | %s замучен %s.\n📜 <b>Причина:</b> %s", t.html, formatUntil(untilAt), html.EscapeString(reason)), true
}

func handleBan(bot *telego.Bot, msg *telego.Message, text string, parts []string) {
	fParts, reason := parseModerationInput(text)

	t, rParts := resolveTargetUser(bot, msg.Chat.ID, msg, fParts)
	if t == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите пользователя (реплай, @username или ID).")
		return
	}
	if !checkTargetValid(bot, msg, t) {
		return
	}
	if !checkRankHierarchy(bot, msg.Chat.ID, msg.From.ID, t.id) {
		return
	}
	if !canUseCommand(bot, msg, "ban") {
		return
	}
	if t.id == 0 {
		if t.uname != "" {
			sendMsg(bot, msg.Chat.ID, "❌ | Пользователя нет в базе данных бота. Он должен написать сообщение, прежде чем его можно будет забанить по username.")
			return
		}
		sendMsg(bot, msg.Chat.ID, "❌ | Пользователь не найден.")
		return
	}

	dur, reason := extractDurationAndReason(rParts, reason)
	out, _ := applyPunishment(bot, msg, t, moderationActionBan, dur, reason)
	sendMsg(bot, msg.Chat.ID, out)
}

func handleMute(bot *telego.Bot, msg *telego.Message, text string, parts []string) {
	fParts, reason := parseModerationInput(text)

	t, rParts := resolveTargetUser(bot, msg.Chat.ID, msg, fParts)
	if t == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите пользователя (реплай, @username или ID).")
		return
	}
	if !checkTargetValid(bot, msg, t) {
		return
	}
	if !checkRankHierarchy(bot, msg.Chat.ID, msg.From.ID, t.id) {
		return
	}
	if !canUseCommand(bot, msg, "mute") {
		return
	}
	if t.id == 0 {
		if t.uname != "" {
			sendMsg(bot, msg.Chat.ID, "❌ | Пользователя нет в базе данных бота. Он должен написать сообщение, прежде чем его можно будет замутить по username.")
			return
		}
		sendMsg(bot, msg.Chat.ID, "❌ | Пользователь не найден.")
		return
	}
	if !t.inChat {
		sendMsg(bot, msg.Chat.ID, "❌ | Пользователь сейчас не состоит в чате.")
		return
	}

	dur, reason := extractDurationAndReason(rParts, reason)
	out, _ := applyPunishment(bot, msg, t, moderationActionMute, dur, reason)
	sendMsg(bot, msg.Chat.ID, out)
}

func handleKick(bot *telego.Bot, msg *telego.Message, text string, parts []string) {
	fParts, reason := parseModerationInput(text)

	t, rParts := resolveTargetUser(bot, msg.Chat.ID, msg, fParts)
	if t == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите пользователя (реплай, @username или ID).")
		return
	}
	_, reason = extractDurationAndReason(rParts, reason)
	if t.id == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Для кика нужен реплай или числовой ID пользователя.")
		return
	}
	if !t.inChat {
		sendMsg(bot, msg.Chat.ID, "❌ | Пользователь сейчас не состоит в чате. Используйте бан, если нужно наказание при следующем входе.")
		return
	}
	if !checkTargetValid(bot, msg, t) {
		return
	}
	if !checkRankHierarchy(bot, msg.Chat.ID, msg.From.ID, t.id) {
		return
	}
	if !canUseCommand(bot, msg, "kick") {
		return
	}

	if err := applyBanNow(bot, msg.Chat.ID, t.id, nil); err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Не удалось кикнуть пользователя.")
		return
	}
	if err := bot.UnbanChatMember(&telego.UnbanChatMemberParams{ChatID: tu.ID(msg.Chat.ID), UserID: t.id}); err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Пользователь был удалён, но не удалось завершить кик разбаном.")
		return
	}
	recordModerationEvent(msg.Chat.ID, t, moderationActionKick, moderationStatusCompleted, reason, msg.From.ID, nil)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("👟 | %s кикнут.\n📜 <b>Причина:</b> %s", t.html, html.EscapeString(reason)))
}

func applyWarnLimitAction(bot *telego.Bot, msg *telego.Message, t *targetUser, action string, duration time.Duration) string {
	switch action {
	case moderationActionBan:
		out, _ := applyPunishment(bot, msg, t, moderationActionBan, duration, "Достигнут лимит варнов")
		return out
	case moderationActionKick:
		if t == nil || t.id == 0 || !t.inChat {
			return "❌ | Не удалось кикнуть пользователя после лимита варнов."
		}
		if err := applyBanNow(bot, msg.Chat.ID, t.id, nil); err != nil {
			return "❌ | Не удалось кикнуть пользователя после лимита варнов."
		}
		if err := bot.UnbanChatMember(&telego.UnbanChatMemberParams{ChatID: tu.ID(msg.Chat.ID), UserID: t.id}); err != nil {
			return "❌ | Пользователь удалён, но разбан для завершения кика не удался."
		}
		recordModerationEvent(msg.Chat.ID, t, moderationActionKick, moderationStatusCompleted, "Достигнут лимит варнов", msg.From.ID, nil)
		return fmt.Sprintf("👟 | %s кикнут за лимит варнов.", t.html)
	default:
		if t == nil || t.id == 0 || !t.inChat {
			return "❌ | Не удалось замутить пользователя после лимита варнов."
		}
		out, _ := applyPunishment(bot, msg, t, moderationActionMute, duration, "Достигнут лимит варнов")
		return out
	}
}

func handleWarn(bot *telego.Bot, msg *telego.Message, text string, parts []string) {
	lines := strings.SplitN(text, "\n", 2)
	fParts := strings.Fields(lines[0])
	reason := "Без причины"
	if len(lines) > 1 {
		reason = strings.TrimSpace(lines[1])
	}

	t, rParts := resolveTargetUser(bot, msg.Chat.ID, msg, fParts)
	if t == nil || t.id == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Пользователь не найден.")
		return
	}
	if !checkTargetValid(bot, msg, t) {
		return
	}
	if !checkRankHierarchy(bot, msg.Chat.ID, msg.From.ID, t.id) {
		return
	}
	if !canUseCommand(bot, msg, "warn") {
		return
	}

	var dur time.Duration
	if len(rParts) > 0 {
		dur = parseTime(rParts[0])
	}

	wLim, wAct, wDurAct, wDurDef := getWarnSettings(msg.Chat.ID)
	wD := dur
	if wD == 0 {
		wD = wDurDef
	}

	db.Exec("INSERT INTO warns (chat_id, user_id, admin_id, reason, expires_at) VALUES (?, ?, ?, ?, ?)", msg.Chat.ID, t.id, msg.From.ID, reason, time.Now().Add(wD).Format(time.RFC3339Nano))
	db.Exec("DELETE FROM warns WHERE expires_at < ?", time.Now().Format(time.RFC3339Nano))

	var wC int
	db.QueryRow("SELECT COUNT(*) FROM warns WHERE chat_id = ? AND user_id = ?", msg.Chat.ID, t.id).Scan(&wC)
	msgTxt := fmt.Sprintf("⚠️ | %s получил варн [%d/%d].\n📜 <b>Причина:</b> %s\n⏳ Истекает через: %s", t.html, wC, wLim, html.EscapeString(reason), wD.String())
	if wC >= wLim {
		msgTxt += "\n\n" + applyWarnLimitAction(bot, msg, t, wAct, wDurAct)
		db.Exec("DELETE FROM warns WHERE chat_id = ? AND user_id = ?", msg.Chat.ID, t.id)
	}
	sendMsg(bot, msg.Chat.ID, msgTxt)
}

func parseModerationPage(parts []string) int {
	if len(parts) < 2 {
		return 1
	}
	page, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil || page < 1 {
		return 1
	}
	return page
}

func syncModerationAction(bot *telego.Bot, action moderationAction) moderationAction {
	if action.UserID == 0 {
		return action
	}
	if action.Status != moderationStatusActive {
		return action
	}
	if action.UntilAt != nil && time.Now().After(*action.UntilAt) {
		updateModerationActionStatusByID(action.ID, moderationStatusExpired, action.UserID, action.Username, action.DisplayName, "")
		action.Status = moderationStatusExpired
		return action
	}

	member, err := bot.GetChatMember(&telego.GetChatMemberParams{ChatID: tu.ID(action.ChatID), UserID: action.UserID})
	if err != nil {
		return action
	}

	switch action.ActionType {
	case moderationActionBan:
		if member.MemberStatus() != telego.MemberStatusBanned {
			updateModerationActionStatusByID(action.ID, moderationStatusRevoked, action.UserID, action.Username, action.DisplayName, "")
			action.Status = moderationStatusRevoked
		}
	case moderationActionMute:
		restricted, ok := member.(*telego.ChatMemberRestricted)
		if !ok || restricted.CanSendMessages {
			updateModerationActionStatusByID(action.ID, moderationStatusRevoked, action.UserID, action.Username, action.DisplayName, "")
			action.Status = moderationStatusRevoked
		}
	}
	return action
}

func loadModerationActionsPage(bot *telego.Bot, chatID int64, actionType string, statuses []string, page int, perPage int) ([]moderationAction, int, int, error) {
	cleanupExpiredModerationActions()
	if perPage <= 0 {
		perPage = 10
	}
	if page < 1 {
		page = 1
	}

	statusPlaceholders := sqlPlaceholders(len(statuses))
	countArgs := []any{chatID, actionType}
	for _, status := range statuses {
		countArgs = append(countArgs, status)
	}

	var total int
	err := db.QueryRow(
		fmt.Sprintf("SELECT COUNT(*) FROM moderation_actions WHERE chat_id = ? AND action_type = ? AND status IN (%s)", statusPlaceholders),
		countArgs...,
	).Scan(&total)
	if err != nil {
		return nil, 0, 0, err
	}
	if total == 0 {
		return nil, 0, 0, nil
	}
	page, totalPages, offset := getPageBounds(total, page, perPage)

	rows, err := db.Query(
		fmt.Sprintf(
			`SELECT id, chat_id, user_id, COALESCE(username, ''), COALESCE(display_name, ''), action_type, status, COALESCE(reason, ''), admin_id, created_at, updated_at, until_at, COALESCE(last_error, '')
			FROM moderation_actions
			WHERE chat_id = ? AND action_type = ? AND status IN (%s)
			ORDER BY created_at DESC, id DESC
			LIMIT ? OFFSET ?`,
			statusPlaceholders,
		),
		append(countArgs, perPage, offset)...,
	)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()

	var actions []moderationAction
	for rows.Next() {
		var action moderationAction
		var createdAt, updatedAt string
		var untilAt sql.NullString
		if rows.Scan(&action.ID, &action.ChatID, &action.UserID, &action.Username, &action.DisplayName, &action.ActionType, &action.Status, &action.Reason, &action.AdminID, &createdAt, &updatedAt, &untilAt, &action.LastError) != nil {
			continue
		}
		action.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdAt)
		action.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updatedAt)
		action.UntilAt = parseDBTime(untilAt)
		action = syncModerationAction(bot, action)
		if action.Status == moderationStatusActive || action.Status == moderationStatusCompleted {
			actions = append(actions, action)
		}
	}
	return actions, page, totalPages, nil
}

func formatModerationActor(action moderationAction, chatID int64) string {
	name := strings.TrimSpace(action.DisplayName)
	if action.UserID > 0 {
		if name == "" || name == action.Username {
			name = getDisplayName(action.UserID, chatID, "Пользователь")
		}
		return getMention(action.UserID, name)
	}
	if name != "" {
		return html.EscapeString(name)
	}
	if action.Username != "" {
		return html.EscapeString(action.Username)
	}
	return "Пользователь"
}

func renderModerationList(title string, actions []moderationAction, page int, totalPages int, chatID int64) string {
	out := title + "\n\n"
	for i, action := range actions {
		statusText := "активен"
		if action.Status == moderationStatusCompleted {
			statusText = "выполнен"
		}

		untilText := "навсегда"
		if action.UntilAt != nil {
			untilText = action.UntilAt.Format("2006-01-02 15:04")
		}

		out += fmt.Sprintf("%d. %s\n", i+1+(page-1)*10, formatModerationActor(action, chatID))
		out += fmt.Sprintf("📌 %s | ⏳ %s | 📅 %s\n", statusText, untilText, action.CreatedAt.Format("2006-01-02 15:04"))
		out += fmt.Sprintf("📜 %s\n\n", html.EscapeString(action.Reason))
	}
	out += fmt.Sprintf("Страница %d/%d", page, totalPages)
	return out
}

func moderationListCallbackData(actionType string, page int) string {
	return fmt.Sprintf("ml_%s_%d", actionType, page)
}

func buildModerationListKeyboard(actionType string, page int, totalPages int) *telego.InlineKeyboardMarkup {
	kb := tu.InlineKeyboard()
	row := []telego.InlineKeyboardButton{}
	if page > 1 {
		row = append(row, tu.InlineKeyboardButton("◀️").WithCallbackData(moderationListCallbackData(actionType, page-1)))
	}
	if page < totalPages {
		row = append(row, tu.InlineKeyboardButton("▶️").WithCallbackData(moderationListCallbackData(actionType, page+1)))
	}
	if len(row) > 0 {
		kb.InlineKeyboard = append(kb.InlineKeyboard, row)
		return kb
	}
	return nil
}

func sendModerationList(bot *telego.Bot, chatID int64, title string, actionType string, actions []moderationAction, page int, totalPages int) {
	text := renderModerationList(title, actions, page, totalPages, chatID)
	kb := buildModerationListKeyboard(actionType, page, totalPages)
	params := tu.Message(tu.ID(chatID), text).WithParseMode(telego.ModeHTML)
	if kb != nil {
		params = params.WithReplyMarkup(kb)
	}
	_, _ = bot.SendMessage(params)
}

func editModerationList(bot *telego.Bot, msg *telego.Message, title string, actionType string, actions []moderationAction, page int, totalPages int) {
	text := renderModerationList(title, actions, page, totalPages, msg.Chat.ID)
	kb := buildModerationListKeyboard(actionType, page, totalPages)
	params := &telego.EditMessageTextParams{
		ChatID:    tu.ID(msg.Chat.ID),
		MessageID: msg.MessageID,
		Text:      text,
		ParseMode: telego.ModeHTML,
	}
	if kb != nil {
		params.ReplyMarkup = kb
	}
	bot.EditMessageText(params)
}

func loadWarnsPage(chatID int64, page int, perPage int) ([]warnEntry, int, int, error) {
	_, _ = db.Exec("DELETE FROM warns WHERE expires_at < ?", time.Now().Format(time.RFC3339Nano))
	if perPage <= 0 {
		perPage = 10
	}
	if page < 1 {
		page = 1
	}

	var total int
	if err := db.QueryRow("SELECT COUNT(*) FROM warns WHERE chat_id = ?", chatID).Scan(&total); err != nil {
		return nil, 0, 0, err
	}
	if total == 0 {
		return nil, 0, 0, nil
	}

	page, totalPages, offset := getPageBounds(total, page, perPage)
	rows, err := db.Query(
		"SELECT id, user_id, admin_id, COALESCE(reason, ''), expires_at FROM warns WHERE chat_id = ? ORDER BY id DESC LIMIT ? OFFSET ?",
		chatID, perPage, offset,
	)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()

	var warns []warnEntry
	for rows.Next() {
		var item warnEntry
		var expiresAt string
		if rows.Scan(&item.ID, &item.UserID, &item.AdminID, &item.Reason, &expiresAt) != nil {
			continue
		}
		item.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expiresAt)
		warns = append(warns, item)
	}
	return warns, page, totalPages, nil
}

func renderWarnList(warns []warnEntry, page int, totalPages int, chatID int64) string {
	out := "⚠️ <b>Варнлист</b>\n\n"
	for i, warn := range warns {
		target := getMention(warn.UserID, getDisplayName(warn.UserID, chatID, "Пользователь"))
		admin := getMention(warn.AdminID, getDisplayName(warn.AdminID, chatID, "Администратор"))
		out += fmt.Sprintf("%d. %s\n", i+1+(page-1)*10, target)
		out += fmt.Sprintf("👮 %s | ⏳ %s\n", admin, warn.ExpiresAt.Format("2006-01-02 15:04"))
		out += fmt.Sprintf("📜 %s\n\n", html.EscapeString(warn.Reason))
	}
	out += fmt.Sprintf("Страница %d/%d", page, totalPages)
	return out
}

func sendWarnList(bot *telego.Bot, chatID int64, warns []warnEntry, page int, totalPages int) {
	text := renderWarnList(warns, page, totalPages, chatID)
	kb := buildModerationListKeyboard(moderationActionWarn, page, totalPages)
	params := tu.Message(tu.ID(chatID), text).WithParseMode(telego.ModeHTML)
	if kb != nil {
		params = params.WithReplyMarkup(kb)
	}
	_, _ = bot.SendMessage(params)
}

func editWarnList(bot *telego.Bot, msg *telego.Message, warns []warnEntry, page int, totalPages int) {
	text := renderWarnList(warns, page, totalPages, msg.Chat.ID)
	kb := buildModerationListKeyboard(moderationActionWarn, page, totalPages)
	params := &telego.EditMessageTextParams{
		ChatID:    tu.ID(msg.Chat.ID),
		MessageID: msg.MessageID,
		Text:      text,
		ParseMode: telego.ModeHTML,
	}
	if kb != nil {
		params.ReplyMarkup = kb
	}
	bot.EditMessageText(params)
}

func handleBanlist(bot *telego.Bot, msg *telego.Message, parts []string) {
	actions, page, totalPages, err := loadModerationActionsPage(bot, msg.Chat.ID, moderationActionBan, []string{moderationStatusActive}, parseModerationPage(parts), 10)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Ошибка загрузки банлиста.")
		return
	}
	if len(actions) == 0 {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | Банлист пуст.")
		return
	}
	sendModerationList(bot, msg.Chat.ID, "🔨 <b>Банлист</b>", moderationActionBan, actions, page, totalPages)
}

func handleMutelist(bot *telego.Bot, msg *telego.Message, parts []string) {
	actions, page, totalPages, err := loadModerationActionsPage(bot, msg.Chat.ID, moderationActionMute, []string{moderationStatusActive}, parseModerationPage(parts), 10)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Ошибка загрузки мутлиста.")
		return
	}
	if len(actions) == 0 {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | Мутлист пуст.")
		return
	}
	sendModerationList(bot, msg.Chat.ID, "🤐 <b>Мутлист</b>", moderationActionMute, actions, page, totalPages)
}

func handleWarnlist(bot *telego.Bot, msg *telego.Message, parts []string) {
	warns, page, totalPages, err := loadWarnsPage(msg.Chat.ID, parseModerationPage(parts), 10)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Ошибка загрузки варнлиста.")
		return
	}
	if len(warns) == 0 {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | Варнлист пуст.")
		return
	}
	sendWarnList(bot, msg.Chat.ID, warns, page, totalPages)
}

func handleKicklist(bot *telego.Bot, msg *telego.Message, parts []string) {
	actions, page, totalPages, err := loadModerationActionsPage(bot, msg.Chat.ID, moderationActionKick, []string{moderationStatusCompleted}, parseModerationPage(parts), 10)
	if err != nil {
		sendMsg(bot, msg.Chat.ID, "❌ | Ошибка загрузки киклиста.")
		return
	}
	if len(actions) == 0 {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | Киклист пуст.")
		return
	}
	sendModerationList(bot, msg.Chat.ID, "👟 <b>Киклист</b>", moderationActionKick, actions, page, totalPages)
}

func handleModerationListCallback(bot *telego.Bot, call *telego.CallbackQuery, msg *telego.Message, parts []string) {
	if len(parts) < 3 {
		bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Некорректная команда.").WithShowAlert())
		return
	}

	rank := getUserRank(call.From.ID, msg.Chat.ID, bot)
	if rank == 0 {
		bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Нет прав.").WithShowAlert())
		return
	}

	actionType := parts[1]
	page, err := strconv.Atoi(parts[2])
	if err != nil || page < 1 {
		page = 1
	}

	var title string
	var statuses []string
	switch actionType {
	case moderationActionBan:
		title = "🔨 <b>Банлист</b>"
		statuses = []string{moderationStatusActive}
	case moderationActionMute:
		title = "🤐 <b>Мутлист</b>"
		statuses = []string{moderationStatusActive}
	case moderationActionWarn:
		warns, curPage, totalPages, err := loadWarnsPage(msg.Chat.ID, page, 10)
		if err != nil {
			bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Ошибка загрузки.").WithShowAlert())
			return
		}
		if len(warns) == 0 {
			bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Список пуст.").WithShowAlert())
			return
		}
		editWarnList(bot, msg, warns, curPage, totalPages)
		bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID))
		return
	case moderationActionKick:
		title = "👟 <b>Киклист</b>"
		statuses = []string{moderationStatusCompleted}
	default:
		bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Неизвестный список.").WithShowAlert())
		return
	}

	actions, curPage, totalPages, err := loadModerationActionsPage(bot, msg.Chat.ID, actionType, statuses, page, 10)
	if err != nil {
		bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Ошибка загрузки.").WithShowAlert())
		return
	}
	if len(actions) == 0 {
		bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID).WithText("Список пуст.").WithShowAlert())
		return
	}

	editModerationList(bot, msg, title, actionType, actions, curPage, totalPages)
	bot.AnswerCallbackQuery(tu.CallbackQuery(call.ID))
}

func handlePin(bot *telego.Bot, msg *telego.Message, pin bool) {
	if msg.ReplyToMessage == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Реплай на сообщение, которое нужно закрепить/открепить.")
		return
	}
	if !canUseCommand(bot, msg, "pin") {
		return
	}
	if pin {
		if bot.PinChatMessage(&telego.PinChatMessageParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.ReplyToMessage.MessageID}) == nil {
			sendMsg(bot, msg.Chat.ID, "📌 | Сообщение успешно закреплено!")
		} else {
			sendMsg(bot, msg.Chat.ID, "❌ | Ошибка. Выдайте права.")
		}
	} else {
		if bot.UnpinChatMessage(&telego.UnpinChatMessageParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.ReplyToMessage.MessageID}) == nil {
			sendMsg(bot, msg.Chat.ID, "📌 | Сообщение откреплено!")
		} else {
			sendMsg(bot, msg.Chat.ID, "❌ | Ошибка.")
		}
	}
}

func handleDeleteMessage(bot *telego.Bot, msg *telego.Message) {
	if msg.ReplyToMessage == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Реплай на сообщение для удаления.")
		return
	}
	if !canUseCommand(bot, msg, "delete_message") {
		return
	}
	if bot.DeleteMessage(&telego.DeleteMessageParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.ReplyToMessage.MessageID}) == nil {
		bot.DeleteMessage(&telego.DeleteMessageParams{ChatID: tu.ID(msg.Chat.ID), MessageID: msg.MessageID})
	} else {
		sendMsg(bot, msg.Chat.ID, "❌ | Не удалось удалить сообщение.")
	}
}

func handleUnban(bot *telego.Bot, msg *telego.Message, parts []string) {
	t, _ := resolveTargetUser(bot, msg.Chat.ID, msg, parts)
	if t == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите пользователя.")
		return
	}
	if !canUseCommand(bot, msg, "unban") {
		return
	}

	revoked := revokeModerationActions(msg.Chat.ID, t, moderationActionBan)
	if t.id > 0 {
		if err := bot.UnbanChatMember(&telego.UnbanChatMemberParams{ChatID: tu.ID(msg.Chat.ID), UserID: t.id, OnlyIfBanned: true}); err != nil && revoked == 0 {
			sendMsg(bot, msg.Chat.ID, "❌ | Не удалось снять бан.")
			return
		}
	}
	if revoked == 0 && t.id == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Активный бан не найден.")
		return
	}
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | %s разбанен.", t.html))
}

func handleUnmute(bot *telego.Bot, msg *telego.Message, parts []string) {
	t, _ := resolveTargetUser(bot, msg.Chat.ID, msg, parts)
	if t == nil {
		sendMsg(bot, msg.Chat.ID, "ℹ️ | Укажите пользователя.")
		return
	}
	if !canUseCommand(bot, msg, "unmute") {
		return
	}

	revoked := revokeModerationActions(msg.Chat.ID, t, moderationActionMute)
	if t.id > 0 {
		if err := liftMuteNow(bot, msg.Chat.ID, t.id); err != nil && revoked == 0 {
			sendMsg(bot, msg.Chat.ID, "❌ | Не удалось снять мут.")
			return
		}
	}
	if revoked == 0 && t.id == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Активный мут не найден.")
		return
	}
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | %s размучен.", t.html))
}

func handleRemoveWarn(bot *telego.Bot, msg *telego.Message, parts []string) {
	tID := resolveTarget(bot, msg, parts)
	if tID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Укажите пользователя.")
		return
	}
	if !canUseCommand(bot, msg, "remove_warn") {
		return
	}
	tHtml := getMention(tID, fmt.Sprintf("ID:%d", tID))
	db.Exec("DELETE FROM warns WHERE id IN (SELECT id FROM warns WHERE chat_id = ? AND user_id = ? ORDER BY id DESC LIMIT 1)", msg.Chat.ID, tID)
	var wC int
	db.QueryRow("SELECT COUNT(*) FROM warns WHERE chat_id = ? AND user_id = ?", msg.Chat.ID, tID).Scan(&wC)
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | Последний варн у %s снят. Осталось: %d", tHtml, wC))
}

func handleReturn(bot *telego.Bot, msg *telego.Message, parts []string) {
	tID := resolveTarget(bot, msg, parts)
	if tID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Укажите пользователя.")
		return
	}
	if !canUseCommand(bot, msg, "return") {
		return
	}

	t := &targetUser{id: tID, html: getMention(tID, getDisplayName(tID, msg.Chat.ID, fmt.Sprintf("ID:%d", tID)))}
	revokeModerationActions(msg.Chat.ID, t, moderationActionBan)
	if err := bot.UnbanChatMember(&telego.UnbanChatMemberParams{ChatID: tu.ID(msg.Chat.ID), UserID: tID, OnlyIfBanned: true}); err != nil {
		sendMsg(bot, msg.Chat.ID, fmt.Sprintf("❌ | Не удалось снять ограничения для %s.", t.html))
		return
	}

	link := strings.TrimSpace(getConfiguredInviteLink())
	if link == "" {
		sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | %s вынесен из ЧС Telegram, но ссылка возврата не настроена. Установите её через <code>+ссылка ...</code>.", t.html))
		return
	}

	kb := tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			tu.InlineKeyboardButton("↩️ Вернуться в группу").WithURL(link),
		),
	)
	dmText := fmt.Sprintf(
		"👋 Вас вернули в чат <b>%s</b>.\n\nНажмите кнопку ниже, чтобы зайти обратно.",
		html.EscapeString(msg.Chat.Title),
	)
	if _, err := bot.SendMessage(
		tu.Message(tu.ID(tID), dmText).WithReplyMarkup(kb).WithParseMode(telego.ModeHTML),
	); err != nil {
		sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | %s вынесен из ЧС Telegram, но не удалось отправить ссылку в ЛС.", t.html))
		return
	}

	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | %s вынесен из ЧС Telegram. Пользователю отправлена ссылка возврата в ЛС.", t.html))
}

func handleClearWarns(bot *telego.Bot, msg *telego.Message, parts []string) {
	tID := resolveTarget(bot, msg, parts)
	if tID == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Укажите пользователя.")
		return
	}
	if !canUseCommand(bot, msg, "clear_warns") {
		return
	}
	db.Exec("DELETE FROM warns WHERE chat_id = ? AND user_id = ?", msg.Chat.ID, tID)
	tName := getDisplayName(tID, msg.Chat.ID, "Пользователь")
	sendMsg(bot, msg.Chat.ID, fmt.Sprintf("✅ | Все варны у %s были аннулированы.", getMention(tID, tName)))
}

func handleRemoveAllAdmins(bot *telego.Bot, msg *telego.Message) {
	if getUserRank(msg.From.ID, msg.Chat.ID, bot) != 5 {
		sendMsg(bot, msg.Chat.ID, "🚫 | Только 👑 Создатель может использовать эту команду.")
		return
	}
	db.Exec("UPDATE users SET rank = 0 WHERE chat_id = ? AND rank < 5", msg.Chat.ID)
	sendMsg(bot, msg.Chat.ID, "✅ | Все администраторы (кроме Создателя) были разжалованы.")
}

func handleDemoteMe(bot *telego.Bot, msg *telego.Message) {
	rank := getUserRank(msg.From.ID, msg.Chat.ID, bot)
	if rank == 5 {
		sendMsg(bot, msg.Chat.ID, "❌ | Создатель не может разжаловать сам себя.")
		return
	}
	if rank == 0 {
		sendMsg(bot, msg.Chat.ID, "❌ | Вы и так обычный участник.")
		return
	}
	db.Exec("UPDATE users SET rank = 0 WHERE user_id = ? AND chat_id = ?", msg.From.ID, msg.Chat.ID)
	sendMsg(bot, msg.Chat.ID, "✅ | Вы успешно разжалованы.")
}

func handleSummonMods(bot *telego.Bot, msg *telego.Message) {
	rows, err := db.Query("SELECT user_id FROM users WHERE chat_id = ? AND rank > 0 ORDER BY rank DESC LIMIT 20", msg.Chat.ID)
	if err != nil {
		return
	}
	defer rows.Close()
	var mentions []string
	for rows.Next() {
		var uid int64
		if rows.Scan(&uid) == nil {
			mentions = append(mentions, getMention(uid, "·"))
		}
	}
	if len(mentions) == 0 {
		sendMsg(bot, msg.Chat.ID, "🤷‍♂️ | В этой группе нет администрации в базе.")
		return
	}
	sendMsg(bot, msg.Chat.ID, "📢 <b>Вызов администрации:</b>\n"+strings.Join(mentions, " "))
}

func handleModerationCommands(bot *telego.Bot, msg *telego.Message, text string, textLow string, commandKey string, parts []string) {
	switch commandKey {
	case "ban":
		handleBan(bot, msg, text, parts)
	case "mute":
		handleMute(bot, msg, text, parts)
	case "kick":
		handleKick(bot, msg, text, parts)
	case "warn":
		handleWarn(bot, msg, text, parts)
	case "clear_warns":
		handleClearWarns(bot, msg, parts[2:])
	case "demote_all":
		handleRemoveAllAdmins(bot, msg)
	case "demote_me":
		handleDemoteMe(bot, msg)
	case "summon_mods":
		handleSummonMods(bot, msg)
	case "banlist":
		handleBanlist(bot, msg, parts)
	case "mutelist":
		handleMutelist(bot, msg, parts)
	case "warnlist":
		handleWarnlist(bot, msg, parts)
	case "kicklist":
		handleKicklist(bot, msg, parts)
	case "pin":
		handlePin(bot, msg, textLow == "+пин")
	case "delete_message":
		handleDeleteMessage(bot, msg)
	case "unban":
		handleUnban(bot, msg, parts)
	case "unmute":
		handleUnmute(bot, msg, parts)
	case "return":
		handleReturn(bot, msg, parts)
	case "remove_warn":
		handleRemoveWarn(bot, msg, parts)
	}
}
