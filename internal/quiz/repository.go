// Package quiz — викторина на пуле готовых вопросов: холивары, «что выведет код»,
// «в какой строке баг». Вопросы берутся из БД (залиты из встроенного pool.json),
// генерации через LLM нет; LLM используется только для итога холивара.
package quiz

import "github.com/jmoiron/sqlx"

// Repository читает/пишет пул вопросов, посты, голоса и попытки.
type Repository struct {
	db *sqlx.DB
}

// NewRepository создаёт repository.
func NewRepository(db *sqlx.DB) *Repository { return &Repository{db: db} }
