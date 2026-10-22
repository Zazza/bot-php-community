package moderation

import (
	"slices"
	"testing"
)

// TestGateQuestionsPool — структурные инварианты пула: непустой текст, 4 уникальных
// варианта, корректный индекс. Содержимое вопросов — прерогатива владельца, не ассертим.
func TestGateQuestionsPool(t *testing.T) {
	if len(gateQuestions) == 0 {
		t.Fatal("gate question pool is empty")
	}
	for _, q := range gateQuestions {
		if q.text == "" {
			t.Fatalf("empty question text: %+v", q)
		}
		if len(q.options) != 4 {
			t.Fatalf("expected 4 options, got %d (%q)", len(q.options), q.options)
		}
		if q.correct < 0 || q.correct > 3 {
			t.Fatalf("correct index out of range: %d (%+v)", q.correct, q)
		}
		uniq := map[string]int{}
		for _, o := range q.options {
			uniq[o]++
		}
		for o, n := range uniq {
			if n > 1 {
				t.Fatalf("duplicate option %q in %v", o, q.options)
			}
		}
	}
}

// TestShuffleGateOptions — множество вариантов сохраняется, верный текст едет
// со своим индексом, вход не мутируется.
func TestShuffleGateOptions(t *testing.T) {
	options := []string{"Воронеж", "Казань", "Пермь", "Тверь"}
	wantText := options[0]
	shuffled, correct := shuffleGateOptions(options, 0)
	if !slices.Equal(options, []string{"Воронеж", "Казань", "Пермь", "Тверь"}) {
		t.Fatalf("input mutated: %v", options)
	}
	if shuffled[correct] != wantText {
		t.Fatalf("correct text mismatch: shuffled=%v correct=%d", shuffled, correct)
	}
	sorted := slices.Clone(shuffled)
	slices.Sort(sorted)
	sortedOrig := slices.Clone(options)
	slices.Sort(sortedOrig)
	if !slices.Equal(sorted, sortedOrig) {
		t.Fatalf("option set changed: %v -> %v", options, shuffled)
	}
}

// TestShuffleGateOptionsDistribution — верный ответ не «сидит» на позиции:
// за 200 шаффлов каждая позиция встречается ≥20 раз (пороги с запасом ~5σ,
// как в quiz TestShuffleOptions 2026-10-18).
func TestShuffleGateOptionsDistribution(t *testing.T) {
	options := []string{"Воронеж", "Казань", "Пермь", "Тверь"}
	counts := make([]int, len(options))
	for i := 0; i < 200; i++ {
		_, correct := shuffleGateOptions(options, 0)
		counts[correct]++
	}
	for pos, n := range counts {
		if n < 20 {
			t.Fatalf("position %d underrepresented: %d/200 (counts=%v)", pos, n, counts)
		}
	}
}

// TestGenGateQuestion — вопрос из пула, все вопросы достижимы (500 прогонов), и после
// шаффла кнопка correct указывает на исходно верный ТЕКСТ (ремап покрыт для всех
// correct-индексов пула, не только нулевого).
func TestGenGateQuestion(t *testing.T) {
	pool := map[string]string{} // text -> верный вариант
	for _, q := range gateQuestions {
		pool[q.text] = q.options[q.correct]
	}
	picked := map[string]int{}
	for i := 0; i < 500; i++ {
		text, options, correct := genGateQuestion()
		if _, ok := pool[text]; !ok {
			t.Fatalf("question %q not from pool", text)
		}
		picked[text]++
		if len(options) != 4 || correct < 0 || correct > 3 {
			t.Fatalf("bad gate question: text=%q options=%v correct=%d", text, options, correct)
		}
		if options[correct] != pool[text] {
			t.Fatalf("correct text mismatch: text=%q got=%q want=%q", text, options[correct], pool[text])
		}
	}
	for text := range pool {
		if picked[text] == 0 {
			t.Fatalf("question %q never picked in 500 runs", text)
		}
	}
}

// TestGateClickAllowed — регрессия: капчу новичка может решить ТОЛЬКО сам новичок.
// Раньше HandleGateCallback принимал верный ответ от любого участника → сторонний
// человек (или подельник спамера) кликал верный вариант и разматчивал аккаунт.
func TestGateClickAllowed(t *testing.T) {
	newbie := &GateRecord{TGUserID: 4242}
	cases := []struct {
		name      string
		gate      *GateRecord
		clickerID int64
		want      bool
	}{
		{"newbie_himself", newbie, 4242, true},
		{"bystander_blocked", newbie, 9999, false},
		{"zero_clicker_blocked", newbie, 0, false},
		{"nil_gate_blocked", nil, 4242, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := gateClickAllowed(c.gate, c.clickerID); got != c.want {
				t.Errorf("gateClickAllowed(clicker=%d) = %v, want %v", c.clickerID, got, c.want)
			}
		})
	}
}

// TestUserLabel — идентификация нарушителя в публичных санкционных постах:
// @username → имя (first_name [+ last_name]) → fallback. Без username пост
// больше не анонимен («участник» — только когда нет и имени).
func TestUserLabel(t *testing.T) {
	cases := []struct {
		name     string
		username string
		fullName string
		fallback string
		want     string
	}{
		{"username_wins", "ivan", "Иван Петров", "участник", "@ivan"},
		{"name_when_no_username", "", "Иван Петров", "участник", "Иван Петров"},
		{"name_trimmed", "", " Иван ", "участник", "Иван"},
		{"first_only", "", "Иван", "участника", "Иван"},
		{"whitespace_name_is_empty", "", "   ", "участник", "участник"},
		{"nothing_fallback", "", "", "участника", "участника"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := userLabel(c.username, c.fullName, c.fallback); got != c.want {
				t.Errorf("userLabel(%q, %q, %q) = %q, want %q", c.username, c.fullName, c.fallback, got, c.want)
			}
		})
	}
}

// TestUserLabelID — ЛС админам: числовой TG ID ВСЕГДА, даже при @username/имени —
// иначе админ не найдёт нарушителя для ручных мер.
func TestUserLabelID(t *testing.T) {
	cases := []struct {
		name     string
		username string
		fullName string
		fallback string
		userID   int64
		want     string
	}{
		{"username_plus_id", "ivan", "", "участник", 42, "@ivan (id 42)"},
		{"name_plus_id", "", "Иван Петров", "участник", 777, "Иван Петров (id 777)"},
		{"fallback_plus_id", "", "", "участник", 1, "участник (id 1)"},
		{"username_wins_over_name", "ivan", "Иван", "участник", 5, "@ivan (id 5)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := userLabelID(c.username, c.fullName, c.fallback, c.userID); got != c.want {
				t.Errorf("userLabelID(%q, %q, %q, %d) = %q, want %q",
					c.username, c.fullName, c.fallback, c.userID, got, c.want)
			}
		})
	}
}
