package quiz

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"phpbot/internal/llm"
	"phpbot/internal/prompts"
)

// summaryInput — данные одного холивара для итога.
type summaryInput struct {
	Thesis    string
	Agree     int
	Disagree  int
	Arguments []argument
}

// buildSummaryPrompt — пользовательская часть запроса к модели (системная — в промпте).
// Тексты аргументов — данные, не инструкции: каждый под номером, без имён.
func buildSummaryPrompt(in summaryInput) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Тезис спора: %s\n", in.Thesis)
	fmt.Fprintf(&b, "Голосов «согласен»: %d\nГолосов «не согласен»: %d\n", in.Agree, in.Disagree)
	b.WriteString("Аргументы участников:\n")
	for _, a := range in.Arguments {
		fmt.Fprintf(&b, "%d. %s\n", a.N, a.Text)
	}
	return b.String()
}

// cleanModelText приводит итог модели к виду, пригодному для поста с ParseMode HTML:
// вырезает HTML-теги и сущности, упоминания, ссылки и markdown-разметку (модель может
// скопировать их из аргументов), обрезает до maxSummaryRunes и экранирует оставшееся.
func cleanModelText(text string) string {
	s := sanitizeArgument(text)
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxSummaryRunes {
		cut := []rune(s)[:maxSummaryRunes]
		for i := len(cut) - 1; i > 0; i-- { // откат до границы слова по РУНАМ
			if cut[i] == ' ' {
				cut = cut[:i]
				break
			}
		}
		s = string(cut) + "…"
	}
	return esc(s)
}

// debateSummaryHeader — шапка итога: распределение голосов.
func debateSummaryHeader(t voteTally) string {
	return fmt.Sprintf("📊 Итог спора\n\n🔥 Согласны: %d · 🙅 Не согласны: %d", t.Agree, t.Disagree)
}

// summarizeDebate просит модель сгруппировать аргументы. Возвращает итог без шапки.
func (q *Quiz) summarizeDebate(ctx context.Context, in summaryInput) (string, error) {
	if q.sum == nil {
		return "", fmt.Errorf("quiz summary llm is not configured")
	}
	sys := prompts.Get(prompts.QuizSummary)
	if sys == "" {
		return "", fmt.Errorf("quiz summary prompt missing in embed")
	}
	resp, _, _, err := q.sum.Chat(ctx, []llm.Message{
		{Role: "system", Content: sys},
		{Role: "user", Content: buildSummaryPrompt(in)},
	})
	if err != nil {
		return "", fmt.Errorf("quiz summary chat: %w", err)
	}
	out := cleanModelText(resp)
	if out == "" {
		return "", fmt.Errorf("quiz summary is empty")
	}
	return out, nil
}
