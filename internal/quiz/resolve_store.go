package quiz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

// duePosts возвращает посты, у которых наступил момент итога/разбора (не более limit).
func (r *Repository) duePosts(ctx context.Context, now time.Time, limit int) ([]Post, error) {
	var rows []Post
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT id, chat_id, item_id, kind, message_id, created_at, resolve_after, resolved_at, display
		FROM quiz_posts
		WHERE resolved_at IS NULL AND resolve_after <= $1
		ORDER BY resolve_after ASC
		LIMIT $2
	`, now, limit); err != nil {
		return nil, fmt.Errorf("due quiz posts: %w", err)
	}
	out := rows[:0]
	for i := range rows {
		if err := rows[i].decode(); err != nil { // битый пост не должен стопорить очередь
			slog.Error("quiz post display broken", "err", err, "post_id", rows[i].ID)
			if _, uerr := r.db.ExecContext(ctx, `
				UPDATE quiz_posts SET resolved_at = $2 WHERE id = $1 AND resolved_msg = 0
			`, rows[i].ID, now); uerr != nil {
				slog.Warn("quiz close broken post", "err", uerr, "post_id", rows[i].ID)
			}
			continue
		}
		out = append(out, rows[i])
	}
	return out, nil
}

// resolveMaxTries — после стольких неудачных попыток опубликовать итог пост оставляется
// в покое (чтобы битый пост не retry-ился вечно).
const resolveMaxTries = 5

// claimResolve атомарно берёт пост в работу: помечает его занятым до `until`, если он
// свободен и срок наступил. ok=false — пост уже разобран, занят другим тиком или попытки
// исчерпаны.
func (r *Repository) claimResolve(ctx context.Context, postID int64, until time.Time) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE quiz_posts
		SET resolved_at = $2, resolve_tries = resolve_tries + 1
		WHERE id = $1 AND resolved_at IS NULL AND resolve_after <= now() AND resolve_tries < $3
	`, postID, until, resolveMaxTries)
	if err != nil {
		return false, fmt.Errorf("claim quiz resolve: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// releaseResolve возвращает пост в очередь после неудачной попытки (итог не опубликован).
// Следующий тик сможет взять его снова, когда пройдёт удержание.
func (r *Repository) releaseResolve(ctx context.Context, postID int64) error {
	if _, err := r.db.ExecContext(ctx, `
		UPDATE quiz_posts SET resolved_at = NULL WHERE id = $1 AND resolved_msg = 0
	`, postID); err != nil {
		return fmt.Errorf("release quiz resolve: %w", err)
	}
	return nil
}

// finishResolve — итог опубликован: окончательная отметка времени и id сообщения.
func (r *Repository) finishResolve(ctx context.Context, postID int64, at time.Time, messageID int64) error {
	if _, err := r.db.ExecContext(ctx, `
		UPDATE quiz_posts SET resolved_at = $2, resolved_msg = $3 WHERE id = $1
	`, postID, at, messageID); err != nil {
		return fmt.Errorf("finish quiz resolve: %w", err)
	}
	return nil
}

// recentKinds — виды двух последних постов чата, новые первыми.
func (r *Repository) recentKinds(ctx context.Context, chatID int64) ([]string, error) {
	var kinds []string
	if err := r.db.SelectContext(ctx, &kinds, `
		SELECT kind FROM quiz_posts WHERE chat_id = $1 ORDER BY id DESC LIMIT 2
	`, chatID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("recent quiz kinds: %w", err)
	}
	return kinds, nil
}
