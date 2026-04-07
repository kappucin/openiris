package openiris

import (
	"strconv"
	"strings"

	"github.com/mymmrac/telego"
)

func isProfileCommandKey(commandKey string) bool {
	switch commandKey {
	case "info", "ping", "help", "chat_info", "who_admin", "who_vip", "profile_view", "nickname_view", "description_view", "vip_status", "nickname_set", "description_set", "vip_emoji_set", "rules_view", "rules_set", "welcome_set", "rank_set", "vip_manage", "custom_rp_add", "custom_rp_list", "chat_settings":
		return true
	default:
		return false
	}
}

func isEconomyCommandKey(commandKey string) bool {
	switch commandKey {
	case "farm", "rep_add", "rep_remove", "rep_top":
		return true
	default:
		return false
	}
}

func isMarriageCommandKey(commandKey string) bool {
	switch commandKey {
	case "marry", "divorce", "marriages", "gift":
		return true
	default:
		return false
	}
}

func isModerationCommandKey(commandKey string) bool {
	switch commandKey {
	case "ban", "mute", "kick", "warn", "banlist", "mutelist", "warnlist", "kicklist", "pin", "delete_message", "unban", "unmute", "return", "remove_warn", "clear_warns", "demote_all", "demote_me", "summon_mods":
		return true
	default:
		return false
	}
}

func identifyCommandKey(textLow string, cmd string) string {
	resolvers := []func(string, string) string{
		identifyProfileCommandKey,
		identifyEconomyCommandKey,
		identifyMarriageCommandKey,
		identifyModerationCommandKey,
	}
	for _, resolver := range resolvers {
		if commandKey := resolver(textLow, cmd); commandKey != "" {
			return commandKey
		}
	}
	if _, ok := rpCommands[cmd]; ok {
		return "rp_builtin"
	}
	if isClanCommandText(textLow) {
		return "clan_commands"
	}
	if isClubCommandText(textLow) {
		return "club_commands"
	}
	if textLow == "панель" || strings.HasPrefix(textLow, "панель ") {
		return "panel"
	}
	return ""
}

func identifyProfileCommandKey(textLow string, cmd string) string {
	switch {
	case cmd == "инфо":
		return "info"
	case cmd == "пинг":
		return "ping"
	case cmd == "помощь":
		return "help"
	case textLow == "чат инфо":
		return "chat_info"
	case textLow == "кто админ":
		return "who_admin"
	case textLow == "кто вип":
		return "who_vip"
	case textLow == "кто ты" || strings.HasPrefix(textLow, "кто ты ") || textLow == "кто я" || strings.HasPrefix(textLow, "кто я "):
		return "profile_view"
	case textLow == "ник" || strings.HasPrefix(textLow, "ник "):
		return "nickname_view"
	case textLow == "описание" || strings.HasPrefix(textLow, "описание "):
		return "description_view"
	case cmd == "вип":
		return "vip_status"
	case strings.HasPrefix(textLow, "+ник"):
		return "nickname_set"
	case strings.HasPrefix(textLow, "+описание"):
		return "description_set"
	case strings.HasPrefix(textLow, "+випэмодзи"):
		return "vip_emoji_set"
	case textLow == "правила":
		return "rules_view"
	case strings.HasPrefix(textLow, "+правила"):
		return "rules_set"
	case strings.HasPrefix(textLow, "+приветствие"):
		return "welcome_set"
	case strings.HasPrefix(textLow, "+ранг"):
		return "rank_set"
	case strings.HasPrefix(textLow, "+вип") || strings.HasPrefix(textLow, "-вип"):
		return "vip_manage"
	case strings.HasPrefix(textLow, "+командарп"):
		return "custom_rp_add"
	case textLow == "мои рп":
		return "custom_rp_list"
	case cmd == "+лимитварнов" || cmd == "+наказаниеварн" || cmd == "+времянаказания" || cmd == "+времяварна" || cmd == "+ссылка" || cmd == "+автоудаление":
		return "chat_settings"
	default:
		return ""
	}
}

func identifyEconomyCommandKey(textLow string, _ string) string {
	switch textLow {
	case "ферама", "фарма", "ферма":
		return "farm"
	case "+реп":
		return "rep_add"
	case "-реп":
		return "rep_remove"
	case "топ реп", "рейтинг":
		return "rep_top"
	default:
		return ""
	}
}

func identifyMarriageCommandKey(textLow string, _ string) string {
	switch {
	case textLow == "брак":
		return "marry"
	case textLow == "развод":
		return "divorce"
	case textLow == "браки":
		return "marriages"
	case strings.HasPrefix(textLow, "подарить "):
		return "gift"
	default:
		return ""
	}
}

func identifyModerationCommandKey(textLow string, cmd string) string {
	switch {
	case cmd == "бан":
		return "ban"
	case cmd == "мут":
		return "mute"
	case cmd == "кик":
		return "kick"
	case cmd == "варн":
		return "warn"
	case strings.HasPrefix(textLow, "банлист"):
		return "banlist"
	case strings.HasPrefix(textLow, "мутлист"):
		return "mutelist"
	case strings.HasPrefix(textLow, "варнлист"):
		return "warnlist"
	case strings.HasPrefix(textLow, "киклист"):
		return "kicklist"
	case textLow == "+пин" || textLow == "-пин":
		return "pin"
	case textLow == "-смс":
		return "delete_message"
	case cmd == "разбан":
		return "unban"
	case cmd == "размут":
		return "unmute"
	case cmd == "вернуть":
		return "return"
	case strings.HasPrefix(textLow, "снять варн"):
		return "remove_warn"
	case textLow == "снять все варны" || strings.HasPrefix(textLow, "снять все варны "):
		return "clear_warns"
	case textLow == "снять всех":
		return "demote_all"
	case textLow == "разжаловать меня":
		return "demote_me"
	case textLow == "созвать модеров":
		return "summon_mods"
	default:
		return ""
	}
}

func isClanCommandText(textLow string) bool {
	return strings.Contains(textLow, "клан") ||
		strings.HasPrefix(textLow, "+клан") ||
		strings.HasPrefix(textLow, "-клан") ||
		strings.HasPrefix(textLow, "мой клан") ||
		strings.HasPrefix(textLow, "создать клан") ||
		strings.HasPrefix(textLow, "удалить клан") ||
		strings.HasPrefix(textLow, "участники клана")
}

func isClubCommandText(textLow string) bool {
	return strings.Contains(textLow, "кружок") ||
		strings.Contains(textLow, "кружки") ||
		strings.Contains(textLow, "кружка")
}

func identifyClanAction(textLow string) string {
	switch {
	case strings.HasPrefix(textLow, "создать клан"):
		return "create"
	case textLow == "мой клан":
		return "mine"
	case textLow == "удалить клан":
		return "delete_self"
	case strings.HasPrefix(textLow, "удалить клан "):
		return "force_delete"
	case strings.HasPrefix(textLow, "!удалить клан "):
		return "force_delete_bang"
	case textLow == "кланы" || strings.HasPrefix(textLow, "кланы "):
		return "list"
	case strings.HasPrefix(textLow, "клан вступить") || strings.HasPrefix(textLow, "+клан"):
		return "join"
	case textLow == "выйти из клана" || textLow == "-клан":
		return "leave"
	case strings.HasPrefix(textLow, "клан тип"):
		return "type"
	case textLow == "клан созвать всех":
		return "summon"
	case strings.HasPrefix(textLow, "участники клана"):
		return "members"
	case textLow == "клан исключить":
		return "kick"
	case textLow == "клан запретить":
		return "ban"
	case textLow == "клан пригласить":
		return "invite"
	case strings.HasPrefix(textLow, "клан изменить"):
		return "edit"
	default:
		return ""
	}
}

func identifyClubAction(textLow string) string {
	switch {
	case strings.HasPrefix(textLow, "создать кружок"):
		return "create"
	case textLow == "мои кружки":
		return "mine"
	case textLow == "кружки" || strings.HasPrefix(textLow, "кружки "):
		return "list"
	case strings.HasPrefix(textLow, "кружок вступить") || strings.HasPrefix(textLow, "+кружок"):
		return "join"
	case strings.HasPrefix(textLow, "выйти из кружка") || strings.HasPrefix(textLow, "-кружок"):
		return "leave"
	case strings.HasPrefix(textLow, "удалить кружок"):
		return "delete"
	case strings.HasPrefix(textLow, "участники кружка"):
		return "members"
	case strings.HasPrefix(textLow, "кружок "):
		return "club_with_id"
	default:
		return ""
	}
}

func dispatchPrimaryCommand(bot *telego.Bot, msg *telego.Message, text string, textLow string, cmd string, parts []string, commandKey string) bool {
	switch {
	case isProfileCommandKey(commandKey):
		return dispatchWithPermission(bot, msg, commandKey, func() {
			handleProfileAndSettings(bot, msg, text, commandKey, parts)
		})
	case isEconomyCommandKey(commandKey):
		return dispatchWithPermission(bot, msg, commandKey, func() {
			handleEconomyAndRep(bot, msg, textLow)
		})
	case isMarriageCommandKey(commandKey):
		return dispatchWithPermission(bot, msg, commandKey, func() {
			handleMarriageCommands(bot, msg, textLow)
		})
	case commandKey == "clan_commands":
		return dispatchWithPermission(bot, msg, commandKey, func() {
			handleClanCommands(bot, msg, text, textLow, parts)
		})
	case commandKey == "club_commands":
		return dispatchWithPermission(bot, msg, commandKey, func() {
			handleClubCommands(bot, msg, text, textLow, parts)
		})
	case isModerationCommandKey(commandKey):
		return dispatchWithPermission(bot, msg, commandKey, func() {
			handleModerationCommands(bot, msg, text, textLow, commandKey, parts)
		})
	case commandKey == "panel":
		return dispatchWithPermission(bot, msg, commandKey, func() {
			handlePanel(bot, msg, parts)
		})
	default:
		return false
	}
}

func dispatchWithPermission(bot *telego.Bot, msg *telego.Message, commandKey string, handler func()) bool {
	if commandKey != "" && !canUseCommand(bot, msg, commandKey) {
		return true
	}
	handler()
	return true
}

func parsePage(parts []string, index int) int {
	if len(parts) <= index {
		return 1
	}
	page, err := strconv.Atoi(parts[index])
	if err != nil {
		return 1
	}
	return page
}
