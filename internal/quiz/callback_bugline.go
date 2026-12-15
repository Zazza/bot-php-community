package quiz

import (
	"context"
	"fmt"
)

// pickLine — нажатие на номер строки в «где баг». Верный клик завершает игру для игрока
// и показывает пояснение; неверный — «Не тут, попробуй ещё» и счётчик промахов.
// После missMax промахов игрок получает подсказку (номер строки), чтобы не застрять.
func (q *Quiz) pickLine(ctx context.Context, post *Post, userID int64, line int) answer {
	item, err := q.repo.GetItem(ctx, post.ItemID)
	if err != nil {
		return answer{Text: "Ошибка, попробуй ещё."}
	}
	if line < 1 || line > len(numberedLines(item.Code)) {
		return answer{Text: "Некорректная кнопка."}
	}
	before, tried, err := q.repo.GetAttempt(ctx, post.ID, userID)
	if err != nil {
		return answer{Text: "Ошибка, попробуй ещё."}
	}
	if tried && before.Solved {
		return answer{Text: "Ты уже нашёл эту строку 🙂", ShowAlert: true}
	}
	if line == item.BugLine {
		if err := q.repo.MarkSolved(ctx, post.ID, userID); err != nil {
			return answer{Text: "Ошибка, попробуй ещё."}
		}
		misses := 0
		if tried {
			misses = before.Attempts
		}
		head := fmt.Sprintf("✅ Точно — строка %d.", item.BugLine)
		if misses > 0 {
			head += fmt.Sprintf(" Промахов: %d.", misses)
		}
		return answer{Text: capAlert(composeAlert(head, item.Explanation, "")), ShowAlert: true}
	}
	n, err := q.repo.RegisterMiss(ctx, post.ID, userID)
	if err != nil {
		return answer{Text: "Ошибка, попробуй ещё."}
	}
	if n >= missMax {
		return answer{Text: capAlert(missText(n) + fmt.Sprintf("\nБаг в строке %d.", item.BugLine))}
	}
	return answer{Text: missText(n)}
}
