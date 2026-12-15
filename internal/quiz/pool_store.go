package quiz

import (
	"context"
	"fmt"
)

// SyncPool заливает встроенный пул в quiz_items идемпотентно: новые вопросы вставляются,
// существующие обновляются из pool.json (единый источник правды). Использованность
// вопросов хранится в quiz_posts и заливкой не затрагивается.
func (r *Repository) SyncPool(ctx context.Context, items []Item) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sync quiz pool: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	const q = `
		INSERT INTO quiz_items (kind, external_id, payload)
		VALUES ($1, $2, $3::jsonb)
		ON CONFLICT (kind, external_id) DO UPDATE SET payload = EXCLUDED.payload
	`
	for _, it := range items {
		payload, err := it.payloadJSON()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, q, it.Kind, it.ID, string(payload)); err != nil {
			return fmt.Errorf("sync quiz pool: upsert %q: %w", it.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sync quiz pool: commit: %w", err)
	}
	return nil
}

// PoolCounts — сколько вопросов каждого вида в пуле (для лога при старте).
func (r *Repository) PoolCounts(ctx context.Context) (map[string]int, error) {
	var rows []struct {
		Kind string `db:"kind"`
		N    int    `db:"n"`
	}
	if err := r.db.SelectContext(ctx, &rows, `
		SELECT kind, count(*) AS n FROM quiz_items GROUP BY kind
	`); err != nil {
		return nil, fmt.Errorf("quiz pool counts: %w", err)
	}
	m := make(map[string]int, len(rows))
	for _, rw := range rows {
		m[rw.Kind] = rw.N
	}
	return m, nil
}
