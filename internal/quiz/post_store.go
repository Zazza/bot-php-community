package quiz

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ErrPostNotFound — поста с таким id нет (или он удалён).
var ErrPostNotFound = errors.New("quiz post not found")

// display — как пост показан чату. Для «что выведет»: порядок вариантов и индекс верного
// в нём (варианты перемешаны при постинге). Для остальных видов пуст.
type display struct {
	Options  []string `json:"options,omitempty"`
	Correct  int      `json:"correct"`
	Shuffled bool     `json:"shuffled,omitempty"`
}

// Post — опубликованный вопрос (строка quiz_posts).
type Post struct {
	ID           int64      `db:"id"`
	ChatID       int64      `db:"chat_id"`
	ItemID       int64      `db:"item_id"`
	Kind         string     `db:"kind"`
	MessageID    int64      `db:"message_id"`
	CreatedAt    time.Time  `db:"created_at"`
	ResolveAfter time.Time  `db:"resolve_after"`
	ResolvedAt   *time.Time `db:"resolved_at"`

	DisplayRaw []byte `db:"display"`
	Display    display
}

// decode разбирает display из JSON-колонки.
func (p *Post) decode() error {
	if len(p.DisplayRaw) == 0 {
		return nil
	}
	if err := json.Unmarshal(p.DisplayRaw, &p.Display); err != nil {
		return fmt.Errorf("parse quiz post display: %w", err)
	}
	return nil
}

// CreatePost выбирает вопрос вида kind для чата и записывает пост ОДНОЙ транзакцией
// под advisory-блокировкой по чату: одновременные /quiz и cron-тик не выберут один и тот
// же вопрос дважды. Для «что выведет» варианты перемешиваются здесь же, и показанный
// порядок сохраняется вместе с постом (голоса проверяются именно по нему).
// resolveAfter — момент итога/разбора. Возвращает вопрос и id поста.
func (r *Repository) CreatePost(ctx context.Context, chatID int64, kind string, resolveAfter time.Time) (Item, int64, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return Item{}, 0, fmt.Errorf("create quiz post: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, fmt.Sprintf("quiz:%d", chatID)); err != nil {
		return Item{}, 0, fmt.Errorf("create quiz post: lock: %w", err)
	}
	var row itemRow
	err = tx.GetContext(ctx, &row, `
		SELECT i.external_id, i.kind, i.payload
		FROM quiz_items i
		LEFT JOIN quiz_posts p ON p.item_id = i.id AND p.chat_id = $1
		WHERE i.kind = $2
		GROUP BY i.id
		ORDER BY count(p.id) ASC, coalesce(max(p.created_at), '1970-01-01') ASC, i.id ASC
		LIMIT 1
	`, chatID, kind)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, 0, ErrPoolExhausted
	}
	if err != nil {
		return Item{}, 0, fmt.Errorf("create quiz post: pick: %w", err)
	}
	it, err := row.toItem()
	if err != nil {
		return Item{}, 0, err
	}
	disp := display{}
	if it.Kind == KindWhat {
		opts, correct := shuffled(it.Options, it.Correct)
		disp = display{Options: opts, Correct: correct, Shuffled: true}
		it.Options, it.Correct = opts, correct
	}
	dispJSON, err := json.Marshal(disp)
	if err != nil {
		return Item{}, 0, fmt.Errorf("encode quiz post display: %w", err)
	}
	var id int64
	if err := tx.GetContext(ctx, &id, `
		INSERT INTO quiz_posts (chat_id, item_id, kind, resolve_after, display)
		VALUES ($1, (SELECT id FROM quiz_items WHERE kind = $2 AND external_id = $3), $2, $4, $5::jsonb)
		RETURNING id
	`, chatID, it.Kind, it.ID, resolveAfter, string(dispJSON)); err != nil {
		return Item{}, 0, fmt.Errorf("create quiz post: insert: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Item{}, 0, fmt.Errorf("create quiz post: commit: %w", err)
	}
	return it, id, nil
}

// SetPostMessage привязывает id сообщения TG (для треда и подсчёта реплаев).
func (r *Repository) SetPostMessage(ctx context.Context, id, messageID int64) error {
	if _, err := r.db.ExecContext(ctx, `
		UPDATE quiz_posts SET message_id = $2 WHERE id = $1
	`, id, messageID); err != nil {
		return fmt.Errorf("set quiz post message: %w", err)
	}
	return nil
}

// GetPost возвращает пост по id.
func (r *Repository) GetPost(ctx context.Context, id int64) (*Post, error) {
	var p Post
	err := r.db.GetContext(ctx, &p, `
		SELECT id, chat_id, item_id, kind, message_id, created_at, resolve_after, resolved_at, display
		FROM quiz_posts WHERE id = $1
	`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPostNotFound
		}
		return nil, fmt.Errorf("get quiz post: %w", err)
	}
	if err := p.decode(); err != nil {
		return nil, err
	}
	return &p, nil
}

// GetItem — вопрос пула по id.
func (r *Repository) GetItem(ctx context.Context, itemID int64) (Item, error) {
	var row itemRow
	err := r.db.GetContext(ctx, &row, `
		SELECT external_id, kind, payload FROM quiz_items WHERE id = $1
	`, itemID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Item{}, fmt.Errorf("quiz item %d: %w", itemID, ErrPostNotFound)
		}
		return Item{}, fmt.Errorf("get quiz item: %w", err)
	}
	return row.toItem()
}
