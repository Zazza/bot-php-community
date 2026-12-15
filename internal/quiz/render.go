package quiz

import (
	"fmt"
	"html"
	"strings"
)

// Буквы вариантов для «что выведет код».
const optionLetters = "ABCD"

const debateHeader = "⚔️ Холивар дня"

// esc экранирует текст для Telegram HTML (посты отправляются с ParseMode HTML).
func esc(s string) string { return html.EscapeString(s) }

// codeBlock — код для Telegram HTML: <pre><code> с экранированным содержимым.
func codeBlock(code string) string { return "<pre><code>" + esc(code) + "</code></pre>" }

// renderDebate — пост-холивар: тезис + строка «По мотивам статьи» с кликабельным
// названием (URL в тексте не показывается, превью ссылки отключается при отправке).
func renderDebate(it Item) string {
	return fmt.Sprintf("%s\n\n%s\n\nПо мотивам статьи: %s",
		debateHeader, esc(it.Thesis), articleLink(it.Title, it.URL))
}

// articleLink — название статьи как HTML-ссылка.
func articleLink(title, url string) string {
	return fmt.Sprintf(`<a href="%s">«%s»</a>`, esc(url), esc(title))
}

// renderWhat — пост «что выведет код»: вопрос, сниппет, варианты.
func renderWhat(code string, options []string) string {
	var b strings.Builder
	b.WriteString("🧩 Что выведет код?\n\n")
	b.WriteString(codeBlock(strings.TrimRight(code, "\n")))
	for i, o := range options {
		if i >= len(optionLetters) {
			break
		}
		fmt.Fprintf(&b, "\n\n%c) %s", optionLetters[i], esc(o))
	}
	return b.String()
}

// renderBugLine — пост «в какой строке баг»: сниппет с номерами строк.
func renderBugLine(code string) string {
	return "🐞 В какой строке баг?\n\n" + codeBlock(numberedSnippet(numberedLines(code), 0))
}

// numberedLines — строки сниппета без номеров.
func numberedLines(code string) []string {
	return strings.Split(strings.TrimRight(code, "\n"), "\n")
}
