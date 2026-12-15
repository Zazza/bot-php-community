package quiz

import (
	"context"
	"errors"

	"github.com/go-telegram/bot/models"
)

// answer — реакция на нажатие кнопки: текст и показывать ли его модальным окном.
type answer struct {
	Text      string
	ShowAlert bool
}

// HandleCallback обрабатывает кнопки викторины (callback_data с префиксом qz:).
// ok=false — нажатие не относится к викторине; тогда ответ не шлётся.
func (q *Quiz) HandleCallback(ctx context.Context, cb *models.CallbackQuery) (answer, bool) {
	if cb == nil {
		return answer{}, false
	}
	cq, ok := parseCB(cb.Data)
	if !ok {
		return answer{}, false
	}
	post, err := q.repo.GetPost(ctx, cq.PostID)
	if err != nil {
		if errors.Is(err, ErrPostNotFound) {
			return answer{Text: "Этот вопрос уже не активен."}, true
		}
		return answer{Text: "Ошибка, попробуй ещё."}, true
	}
	if post.Kind != KindDebate && post.Kind != KindWhat && post.Kind != KindBugLine {
		return answer{Text: "Этот вопрос уже не активен."}, true
	}
	if cq.Act == cbActVote && cq.Choice < 0 {
		return answer{Text: "Некорректная кнопка."}, true
	}
	var a answer
	switch {
	case cq.Act == cbActVote && post.Kind == KindDebate:
		a = q.voteDebate(ctx, post, cb.From.ID, cq.Choice)
	case cq.Act == cbActVote && post.Kind == KindWhat:
		a = q.voteWhat(ctx, post, cb.From.ID, cq.Choice)
	case cq.Act == cbActVote && post.Kind == KindBugLine:
		a = q.pickLine(ctx, post, cb.From.ID, cq.Choice)
	case cq.Act == cbActReveal && post.Kind == KindWhat:
		a = q.revealWhat(ctx, post, cb.From.ID)
	default:
		a = answer{Text: "Некорректная кнопка.", ShowAlert: false}
	}
	return a, true
}
