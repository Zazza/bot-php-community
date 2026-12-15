package quiz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Attempt — состояние игрока в «в какой строке баг».
type Attempt struct {
	Attempts int
	Solved   bool
}

// RegisterMiss фиксирует неверную строку и возвращает число попыток игрока.
func (r *Repository) RegisterMiss(ctx context.Context, postID, userID int64) (int, error) {
	var n int
	err := r.db.GetContext(ctx, &n, `
		INSERT INTO quiz_attempts (post_id, user_id, attempts) VALUES ($1, $2, 1)
		ON CONFLICT (post_id, user_id)
		DO UPDATE SET attempts = LEAST(quiz_attempts.attempts + 1, 30000), updated_at = now()
		RETURNING attempts
	`, postID, userID)
	if err != nil {
		return 0, fmt.Errorf("register quiz miss: %w", err)
	}
	return n, nil
}

// MarkSolved отмечает, что игрок нашёл строку.
func (r *Repository) MarkSolved(ctx context.Context, postID, userID int64) error {
	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO quiz_attempts (post_id, user_id, attempts, solved, updated_at)
		VALUES ($1, $2, 0, TRUE, now())
		ON CONFLICT (post_id, user_id)
		DO UPDATE SET solved = TRUE, updated_at = now()
	`, postID, userID); err != nil {
		return fmt.Errorf("mark quiz solved: %w", err)
	}
	return nil
}

// GetAttempt возвращает состояние игрока; ok=false, если он ещё не пробовал.
func (r *Repository) GetAttempt(ctx context.Context, postID, userID int64) (Attempt, bool, error) {
	var a Attempt
	err := r.db.GetContext(ctx, &a, `
		SELECT attempts, solved FROM quiz_attempts WHERE post_id = $1 AND user_id = $2
	`, postID, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Attempt{}, false, nil
		}
		return Attempt{}, false, fmt.Errorf("get quiz attempt: %w", err)
	}
	return a, true, nil
}

// RegisterMissN — тестовый хелпер: ставит счётчик промахов на n (проверка потолка).
func (r *Repository) RegisterMissN(ctx context.Context, postID, userID int64, n int) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO quiz_attempts (post_id, user_id, attempts) VALUES ($1, $2, $3)
		ON CONFLICT (post_id, user_id) DO UPDATE SET attempts = $3
	`, postID, userID, n)
	return err
}
