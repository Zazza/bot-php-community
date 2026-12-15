package quiz

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"phpbot/internal/messages"
)

// minReplies — меньше столько текстовых ответов в треде — итог холивара не постится.
const minReplies = 2

// maxSummaryRunes — итог длиннее обрезается (пост должен оставаться коротким).
const maxSummaryRunes = 900

var (
	htmlTag      = regexp.MustCompile(`(?is)<[^>]*>`)
	htmlEntity   = regexp.MustCompile(`&#\d+;|&#[xX][0-9a-fA-F]+;|&[a-zA-Z]+;`)
	mdLink       = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	anyURL       = regexp.MustCompile(`(?i)\b(?:[a-z][a-z0-9+.-]*:(?://|\b)|t\.me/|telegram\.me/|www\.)\S*`)
	bareDomain   = regexp.MustCompile(`(?i)\b(?:(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z\x{0410}-\x{044F}]{2,24}|(?:\d{1,3}\.){3}\d{1,3})\b(?::\d{2,5})?(?:/[^\s]*)?`)
	jsScheme     = regexp.MustCompile(`(?i)\b(?:javascript|data|vbscript)\s*:[^\s]*`)
	phoneLike    = regexp.MustCompile(`\+?\d[\d\s()\-]{8,}\d`)
	atMention    = regexp.MustCompile(`@[A-Za-z0-9_]+`)
	botCommand   = regexp.MustCompile(`(?m)^/\w+`)
	multiSpace   = regexp.MustCompile(`[ \t]{2,}`)
	multiNewline = regexp.MustCompile(`\n{3,}`)
)

// argument — один аргумент участника, уже обезличенный и без ссылок.
type argument struct {
	N    int
	Text string
}

// sanitizeArgument вырезает из текста ответа то, что не должно попасть в пост бота:
// HTML-теги и сущности (пост уходит как HTML), ссылки — с схемой и без, markdown-ссылки,
// @упоминания (иначе участникам летят уведомления), команды.
func sanitizeArgument(text string) string {
	s := strings.ReplaceAll(text, " ", " ")
	s = strings.ReplaceAll(s, "​", "")
	s = htmlEntity.ReplaceAllString(s, " ")
	s = mdLink.ReplaceAllString(s, "$1")
	s = htmlTag.ReplaceAllString(s, "")
	s = jsScheme.ReplaceAllString(s, "")
	s = anyURL.ReplaceAllString(s, "")
	s = bareDomain.ReplaceAllString(s, "")
	s = phoneLike.ReplaceAllStringFunc(s, keepIfNumberHeavy)
	s = atMention.ReplaceAllString(s, "")
	s = botCommand.ReplaceAllString(s, "")
	s = multiSpace.ReplaceAllString(s, " ")
	s = multiNewline.ReplaceAllString(s, "\n")
	return strings.TrimSpace(s)
}

// minArgRunes — короче столько символов текст не считается аргументом.
const minArgRunes = 12

// maxArguments — столько аргументов уходит в LLM (порядок — хронологический).
const maxArguments = 30

// buildArguments собирает аргументы из треда: без команд, не короче minArgRunes, без
// повторов. botID — сообщения самого бота пропускаются. Сторону («за»/«против») здесь
// не определяем: голос кнопкой и текст могут расходиться, поэтому сторону решает модель.
func buildArguments(replies []messages.Message, botID int64) []argument {
	seen := map[string]struct{}{}
	out := make([]argument, 0, len(replies))
	for _, m := range replies {
		if m.UserID == botID || len(out) >= maxArguments {
			continue
		}
		text := sanitizeArgument(m.Text)
		if utf8.RuneCountInString(text) < minArgRunes {
			continue
		}
		key := strings.ToLower(text)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, argument{N: len(out) + 1, Text: text})
	}
	return out
}

// keepIfNumberHeavy — вырезает телефоноподобный матч, только если в нём не меньше 10 цифр
// (иначе это номер версии, счёт или id, которые трогать не надо).
func keepIfNumberHeavy(m string) string {
	n := 0
	for _, r := range m {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	if n >= 10 {
		return ""
	}
	return m
}
