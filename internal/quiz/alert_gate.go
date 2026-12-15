package quiz

import (
	"strings"

	"phpbot/internal/md"
)

// revealGate решает, раскрывать ли правильный ответ нажавшему «Показать ответ»:
// только проголосовавшему; сбой БД — fail-closed, без раскрытия.
func revealGate(voted bool, err error) (text string, reveal bool) {
	if err != nil {
		return "Ошибка, попробуй ещё", false
	}
	if !voted {
		return "Сначала выбери вариант 🙂", false
	}
	return "", true
}

// alertMaxUTF16 — лимит Telegram answerCallbackQuery: text 0–200, считаются UTF-16
// code units (эмодзи = 2). Превышение → 400, алерт/тост молча не покажется.
const alertMaxUTF16 = 200

// composeAlert собирает текст всплывающего ответа под лимит alertMaxUTF16 с приоритетом
// объяснения «почему»: head (верный вариант) сохраняется целиком, затем в остаток бюджета
// укладывается explanation (обрезается по границе слова с «…», лишь если сам не влезает),
// и только если после этого остаётся место И пояснение не урезано — добавляется декор tail
// (тэлли голосов). Так «почему» больше не режется ради счётчика — под нож первым идёт декор.
func composeAlert(head, explanation, tail string) string {
	out := head
	truncated := false
	if explanation != "" {
		body, cut := fitRunes("\n💡 "+explanation, alertMaxUTF16-utf16Len(out))
		out += body
		truncated = cut
	}
	if tail != "" && !truncated && utf16Len(out)+utf16Len(tail) <= alertMaxUTF16 {
		out += tail
	}
	return out
}

// fitRunes возвращает префикс s, влезающий в budget UTF-16, и флаг «обрезано». При обрезке
// откатывается до последней границы слова (пробела) и дописывает «…», чтобы не рвать на
// полуслове. budget≤1 или пустой префикс → ("", true).
func fitRunes(s string, budget int) (string, bool) {
	if utf16Len(s) <= budget {
		return s, false
	}
	if budget <= 1 {
		return "", true
	}
	limit := budget - 1 // место под «…»
	var b strings.Builder
	n := 0
	for _, r := range s {
		cost := utf16Len(string(r))
		if n+cost > limit {
			break
		}
		b.WriteRune(r)
		n += cost
	}
	out := b.String()
	if i := strings.LastIndexByte(out, ' '); i > 0 {
		out = out[:i]
	}
	out = strings.TrimRight(out, " \n")
	if out == "" {
		return "", true
	}
	return out + "…", true
}

// capAlert — финальный предохранитель под лимит answerCallbackQuery (на случай, когда одна
// только head-шапка длиннее лимита). Основная укладка с приоритетом «почему» — в composeAlert;
// здесь простое посимвольное усечение с «…».
func capAlert(s string) string {
	if utf16Len(s) <= alertMaxUTF16 {
		return s
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		cost := utf16Len(string(r))
		if n+cost+1 > alertMaxUTF16 { // +1 — место под «…»
			break
		}
		b.WriteRune(r)
		n += cost
	}
	return b.String() + "…"
}

// utf16Len возвращает длину строки в UTF-16 code units (как считает Telegram).
func utf16Len(s string) int { return md.UTF16Len(s) }
