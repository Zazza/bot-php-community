package quiz

import (
	"fmt"
	"math"
)

// voteTally — распределение голосов холивара.
type voteTally struct {
	Agree, Disagree int
}

// total — общее число голосов.
func (t voteTally) total() int { return t.Agree + t.Disagree }

// debateTallyText — «🔥 3 (60%) · 🙅 2 (40%)». Проценты целые; при нуле голосов — прочерк.
func debateTallyText(t voteTally) string {
	if t.total() == 0 {
		return "Голосов пока нет."
	}
	pct := func(n int) int { return int(math.Round(100 * float64(n) / float64(t.total()))) }
	return fmt.Sprintf("🔥 Согласны: %d (%d%%)\n🙅 Не согласны: %d (%d%%)", t.Agree, pct(t.Agree), t.Disagree, pct(t.Disagree))
}

// debateVerdictText — положение голосующего относительно остальных. «Один» — только когда
// его голос единственный; далее — единодушие (никто не против), большинство, меньшинство, ничья.
func debateVerdictText(t voteTally, choice int) string {
	var mine, other int
	if choice == ChoiceAgree {
		mine, other = t.Agree, t.Disagree
	} else {
		mine, other = t.Disagree, t.Agree
	}
	switch {
	case t.total() <= 1:
		return "Пока ты здесь один 🙂"
	case other == 0:
		return "Пока все на твоей стороне"
	case mine > other:
		return "Ты в большинстве"
	case mine < other:
		return "Ты в меньшинстве"
	default:
		return "Голоса поровну"
	}
}

// missMax — после стольких неверных строк разбор становится доступен игроку.
const missMax = 3

// missText — ответ на неверную строку. n — число промахов игрока после этого клика.
// Попытки не ограничены: игрок может кликать дальше, после missMax промахов ему
// сообщается номер строки (см. pickLine).
func missText(n int) string {
	left := missMax - n
	if left <= 0 {
		return "Не тут. Ладно, подсказываю ↓"
	}
	verb := "осталось"
	if left == 1 {
		verb = "осталась"
	}
	return fmt.Sprintf("Не тут, попробуй ещё (%s %d %s)", verb, left, pluralAttempts(left))
}

func pluralAttempts(n int) string {
	switch {
	case n%10 == 1 && n%100 != 11:
		return "попытка"
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		return "попытки"
	default:
		return "попыток"
	}
}
