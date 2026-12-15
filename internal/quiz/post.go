package quiz

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/go-telegram/bot/models"
)

// Post публикует следующий вопрос в чат: вид выбирается по чередованию, вопрос берётся
// из пула и записывается атомарно (см. Repository.CreatePost). Возвращает id поста.
func (q *Quiz) Post(ctx context.Context, chatID int64) (int64, error) {
	recent, err := q.repo.recentKinds(ctx, chatID)
	if err != nil {
		return 0, err
	}
	kind := nextKind(firstKind(recent), lastCodeKind(recent))
	it, postID, err := q.repo.CreatePost(ctx, chatID, kind, time.Now().Add(q.cfg.SummaryAfter))
	if errors.Is(err, ErrPoolExhausted) && kind != KindWhat {
		// Вида нет в пуле — берём «что выведет», чтобы окно не прошло впустую.
		it, postID, err = q.repo.CreatePost(ctx, chatID, KindWhat, time.Now().Add(q.cfg.SummaryAfter))
	}
	if err != nil {
		return postID, err
	}
	text, kb, err := q.renderPost(it, postID)
	if err != nil {
		return postID, err
	}
	sent, err := q.sendMessage(ctx, chatID, text, &kb, 0, true)
	if err != nil {
		return postID, err
	}
	if sent != nil {
		if err := q.repo.SetPostMessage(ctx, postID, int64(sent.ID)); err != nil {
			slog.Warn("quiz set post message", "err", err, "post_id", postID)
		}
	}
	slog.Info("quiz posted", "chat_id", chatID, "kind", it.Kind, "item", it.ID, "post_id", postID)
	return postID, nil
}

func firstKind(recent []string) string {
	if len(recent) == 0 {
		return ""
	}
	return recent[0]
}

// renderPost собирает текст и клавиатуру поста по виду вопроса. Для «что выведет»
// it.Options уже перемешаны (тем же порядком, что сохранён в display).
func (q *Quiz) renderPost(it Item, postID int64) (string, models.InlineKeyboardMarkup, error) {
	switch it.Kind {
	case KindDebate:
		return renderDebate(it), debateKeyboard(postID), nil
	case KindWhat:
		return renderWhat(it.Code, it.Options), whatKeyboard(postID, it.Options), nil
	case KindBugLine:
		lines := numberedLines(it.Code)
		if len(lines) > q.cfg.MaxLines {
			return "", models.InlineKeyboardMarkup{}, ErrTooLong
		}
		return renderBugLine(it.Code), buglineKeyboard(postID, lines), nil
	}
	return "", models.InlineKeyboardMarkup{}, errors.New("unknown quiz kind " + it.Kind)
}
