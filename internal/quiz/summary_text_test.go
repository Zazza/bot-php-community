package quiz

import (
	"strings"
	"testing"
)

func TestDebateTallyText(t *testing.T) {
	cases := []struct {
		name        string
		tally       voteTally
		wantContain []string
	}{
		{"no votes", voteTally{}, []string{"Голосов пока нет"}},
		{"unanimous agree", voteTally{Agree: 3}, []string{"Согласны: 3 (100%)", "Не согласны: 0 (0%)"}},
		{"three to one", voteTally{Agree: 3, Disagree: 1}, []string{"Согласны: 3 (75%)", "Не согласны: 1 (25%)"}},
		{"two to one rounds", voteTally{Agree: 1, Disagree: 2}, []string{"Согласны: 1 (33%)", "Не согласны: 2 (67%)"}},
		{"tie", voteTally{Agree: 2, Disagree: 2}, []string{"Согласны: 2 (50%)", "Не согласны: 2 (50%)"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := debateTallyText(c.tally)
			for _, w := range c.wantContain {
				if !strings.Contains(got, w) {
					t.Errorf("%q не найдено в %q", w, got)
				}
			}
		})
	}
}

func TestDebateVerdictText(t *testing.T) {
	cases := []struct {
		name   string
		tally  voteTally
		choice int
		want   string
	}{
		// Регрессия: второй человек, нажавший ту же кнопку, получал «ты здесь один» —
		// одиночество считалось по числу голосов ПРОТИВНИКОВ, а не по общему числу голосов.
		{"second voter same side is not alone", voteTally{Agree: 2}, ChoiceAgree, "Пока все на твоей стороне"},
		{"third voter same side is not alone", voteTally{Agree: 3}, ChoiceAgree, "Пока все на твоей стороне"},
		{"second voter same side disagree", voteTally{Disagree: 2}, ChoiceDisagree, "Пока все на твоей стороне"},
		{"alone agree", voteTally{Agree: 1}, ChoiceAgree, "Пока ты здесь один 🙂"},
		{"alone disagree", voteTally{Disagree: 1}, ChoiceDisagree, "Пока ты здесь один 🙂"},
		{"majority", voteTally{Agree: 3, Disagree: 1}, ChoiceAgree, "Ты в большинстве"},
		{"minority", voteTally{Agree: 3, Disagree: 1}, ChoiceDisagree, "Ты в меньшинстве"},
		{"tie", voteTally{Agree: 2, Disagree: 2}, ChoiceAgree, "Голоса поровну"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := debateVerdictText(c.tally, c.choice); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestMissText(t *testing.T) {
	cases := map[int][]string{
		1: {"Не тут", "осталось 2 попытки"},
		2: {"Не тут", "осталась 1 попытка"},
		3: {"Не тут", "подсказываю"},
	}
	for n, want := range cases {
		got := missText(n)
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("missText(%d) = %q, нет %q", n, got, w)
			}
		}
	}
}
