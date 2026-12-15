package quiz

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// VoteChoice — значения quiz_votes.choice.
const (
	ChoiceAgree    = 0 // debate: 🔥 согласен
	ChoiceDisagree = 1 // debate: 🙅 не согласен
)

// RecordVote фиксирует голос (один на человека на пост). Возвращает created=false,
// если человек уже голосовал — тогда его первый голос остаётся в силе.
func (r *Repository) RecordVote(ctx context.Context, postID, userID int64, choice int) (created bool, err error) {
	res, err := r.db.ExecContext(ctx, `
		INSERT INTO quiz_votes (post_id, user_id, choice) VALUES ($1, $2, $3)
		ON CONFLICT (post_id, user_id) DO NOTHING
	`, postID, userID, choice)
	if err != nil {
		return false, fmt.Errorf("record quiz vote: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// VoteCounts возвращает число голосов по каждому choice (для распределения).
func (r *Repository) VoteCounts(ctx context.Context, postID int64) (map[int]int, error) {
	var rows []struct {
		Choice int `db:"choice"`
		N      int `db:"n"`
	}
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT choice, count(*) AS n FROM quiz_votes WHERE post_id = $1 GROUP BY choice
	`, postID); err != nil {
		return nil, fmt.Errorf("quiz vote counts: %w", err)
	}
	m := make(map[int]int, len(rows))
	for _, rw := range rows {
		m[rw.Choice] = rw.N
	}
	return m, nil
}

// HasVote — голосовал ли человек в этом посте.
func (r *Repository) HasVote(ctx context.Context, postID, userID int64) (bool, error) {
	var exists bool
	err := r.db.GetContext(ctx, &exists, `
		SELECT EXISTS(SELECT 1 FROM quiz_votes WHERE post_id = $1 AND user_id = $2)
	`, postID, userID)
	if err != nil {
		return false, fmt.Errorf("has quiz vote: %w", err)
	}
	return exists, nil
}

// UserVote — каким вариантом голосовал человек (-1, если ещё не голосовал).
func (r *Repository) UserVote(ctx context.Context, postID, userID int64) (int, error) {
	var choice int
	err := r.db.GetContext(ctx, &choice, `
		SELECT choice FROM quiz_votes WHERE post_id = $1 AND user_id = $2
	`, postID, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return -1, nil
		}
		return -1, fmt.Errorf("user quiz vote: %w", err)
	}
	return choice, nil
}

// PostedSince — сколько викторин вышло в чате с момента since (правило «одна на окно»).
func (r *Repository) PostedSince(ctx context.Context, chatID int64, since time.Time) (int, error) {
	var n int
	if err := r.db.GetContext(ctx, &n, `
		SELECT count(*) FROM quiz_posts WHERE chat_id = $1 AND created_at >= $2
	`, chatID, since); err != nil {
		return 0, fmt.Errorf("quiz posted since: %w", err)
	}
	return n, nil
}
