package quiz

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"phpbot/internal/messages"
)

func TestNewKeepsPartialConfig(t *testing.T) {
	cases := []struct {
		name                 string
		in                   Config
		wantAfter, wantLines interface{}
	}{
		{"only summary after", Config{SummaryAfter: 30 * time.Minute}, 30 * time.Minute, 24},
		{"zero summary after falls back", Config{}, 4 * time.Hour, 24},
		{"negative summary after falls back", Config{SummaryAfter: -time.Hour}, 4 * time.Hour, 24},
		{"explicit max lines kept", Config{SummaryAfter: time.Hour, MaxLines: 12}, time.Hour, 12},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			q := New(nil, nil, nil, nil, nil, c.in)
			if q.cfg.SummaryAfter != c.wantAfter || q.cfg.MaxLines != c.wantLines {
				t.Errorf("cfg = %+v, want SummaryAfter=%v MaxLines=%v", q.cfg, c.wantAfter, c.wantLines)
			}
		})
	}
}

func TestSanitizeArgument(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"plain", "ORM скрывает SQL и учит плохо.", "ORM скрывает SQL и учит плохо."},
		{"at mention removed", "@ivan ты не прав, запросы медленные", "ты не прав, запросы медленные"},
		{"short mention removed", "@ab ты не прав", "ты не прав"},
		{"url removed", "вот доказательство https://example.com/a?b=1 читай", "вот доказательство читай"},
		{"url case insensitive", "hTtPs://evil.example/x тут", "тут"},
		{"bare domain removed", "смотрите evil.example/бесплатно и telegram.me/evilbot", "смотрите и"},
		{"md link keeps text", "см. [статью](https://example.com) там всё есть", "см. статью там всё есть"},
		{"tg link removed", "напиши t.me/ivan он объяснит", "напиши он объяснит"},
		{"ftp scheme removed", "ftp://files.example.org/doc", ""},
		{"script scheme removed", "жми javascript:alert(1) и data:text/html,x", "жми и"},
		{"bare ip removed", "заходи 192.168.1.1:8080/x или 1.2.3.4", "заходи или"},
		{"phone removed", "звони +7 900 123-45-67 не звони", "звони не звони"},
		{"version kept", "поставь php 8.2.15 и node 20.11.0", "поставь php 8.2.15 и node 20.11.0"},
		{"command stripped", "/start\nа по сути: индексы нужны", "а по сути: индексы нужны"},
		{"html tag removed", `согласен <a href="tg://join?invite=abc">тут</a> всё ясно`, "согласен тут всё ясно"},
		{"entity encoded link removed", `<a href="https&#58;//evil.example/x">вот</a> доказано`, "вот доказано"},
		{"bold and spoiler tags removed", "<b>жирно</b> <tg-spoiler>спойлер</tg-spoiler> текст", "жирно спойлер текст"},
		{"nbsp and zero width", "слово тут​@ivan", "слово тут"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := sanitizeArgument(c.in); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestBuildArguments(t *testing.T) {
	replies := []messages.Message{
		{UserID: 42, Text: "Это сообщение бота, его читать не надо вообще"},
		{UserID: 1, Text: "Сырой SQL быстрее и понятнее на сложных выборках."},
		{UserID: 2, Text: "коротко"},
		{UserID: 2, Text: "ORM даёт миграции и защиту от инъекций из коробки."},
		{UserID: 3, Text: "@ivan Сырой SQL быстрее и понятнее на сложных выборках."},
		{UserID: 4, Text: "/start\nа по делу: всё зависит от команды и её опыта"},
	}
	got := buildArguments(replies, 42)
	if len(got) != 3 {
		t.Fatalf("got %d аргументов %+v, want 3", len(got), got)
	}
	if got[0].N != 1 || got[0].Text != "Сырой SQL быстрее и понятнее на сложных выборках." {
		t.Errorf("первый аргумент: %+v", got[0])
	}
	if got[1].N != 2 || !strings.HasPrefix(got[2].Text, "а по делу") {
		t.Errorf("аргументы: %+v", got)
	}
	for _, a := range got {
		if strings.Contains(a.Text, "@") || strings.Contains(a.Text, "http") {
			t.Errorf("в аргументе осталась ссылка или упоминание: %+v", a)
		}
	}
}

func TestCleanModelText(t *testing.T) {
	in := "@ivan, **вы** правы: `SELECT` быстрее. Подробнее: https://example.com/x [тут](https://y.z) <b>жирно</b>\n\n\nВторой абзац & итог."
	got := cleanModelText(in)
	for _, bad := range []string{"@ivan", "**", "`", "https://", "[тут]", "<b>", "<a "} {
		if strings.Contains(got, bad) {
			t.Errorf("в итоге осталось %q: %q", bad, got)
		}
	}
	for _, want := range []string{"вы правы: SELECT быстрее.", "тут жирно", "Второй абзац &amp; итог."} {
		if !strings.Contains(got, want) {
			t.Errorf("в итоге нет %q: %q", want, got)
		}
	}
	inj := `Согласен <a href="tg://join?invite=AbCdEf123">подробности</a> тут`
	if got := cleanModelText(inj); strings.Contains(got, "<a") || !strings.Contains(got, "подробности тут") {
		t.Errorf("HTML-тег из ответа модели попал в пост: %q", got)
	}
	long := strings.Repeat("слово ", 400)
	out := cleanModelText(long)
	if n := utf8.RuneCountInString(out); n > maxSummaryRunes+2 || !strings.HasSuffix(out, "…") {
		t.Errorf("длинный итог не обрезан: %d рун", n)
	}
}

func TestBuildSummaryPromptAndHeader(t *testing.T) {
	in := summaryInput{Thesis: "Тезис.", Agree: 3, Disagree: 1, Arguments: []argument{{N: 1, Text: "За."}, {N: 2, Text: "Против."}}}
	p := buildSummaryPrompt(in)
	for _, want := range []string{"Тезис спора: Тезис.", "Голосов «согласен»: 3", "Голосов «не согласен»: 1", "1. За.", "2. Против."} {
		if !strings.Contains(p, want) {
			t.Errorf("нет %q в промпте:\n%s", want, p)
		}
	}
	if h := debateSummaryHeader(voteTally{Agree: 3, Disagree: 1}); h != "📊 Итог спора\n\n🔥 Согласны: 3 · 🙅 Не согласны: 1" {
		t.Errorf("header = %q", h)
	}
}

func TestNumberedSnippet(t *testing.T) {
	got := numberedSnippet([]string{"$a = 1;", "$b = 2;", "return $b;"}, 2)
	want := " 1   $a = 1;\n 2 → $b = 2;\n 3   return $b;"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLoadPoolValidates(t *testing.T) {
	items, err := LoadPool()
	if err != nil {
		t.Fatalf("LoadPool: %v", err)
	}
	n := map[string]int{}
	for _, it := range items {
		n[it.Kind]++
	}
	if n[KindDebate] != 39 || n[KindWhat] != 30 || n[KindBugLine] != 12 {
		t.Errorf("пул = %v, want debate 39 / what 30 / bugline 12", n)
	}
	b18 := ""
	for _, it := range items {
		if it.ID == "Б18" {
			seen := map[string]bool{}
			for _, o := range it.Options {
				k := strings.ToLower(o)
				if seen[k] {
					t.Errorf("Б18: варианты различаются только регистром: %v", it.Options)
				}
				seen[k] = true
			}
			b18 = it.Options[it.Correct]
		}
	}
	if b18 != "12 6 привет" {
		t.Errorf("Б18 верный вариант = %q", b18)
	}
}
