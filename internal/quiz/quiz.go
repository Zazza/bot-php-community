// Package quiz — викторина на пуле готовых вопросов: холивары, «что выведет код»,
// «в какой строке баг». Вопросы берутся из БД (залиты из встроенного pool.json),
// генерации через LLM нет; LLM используется только для итога холивара.
package quiz

import (
	"context"
	"fmt"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"phpbot/internal/llm"
	"phpbot/internal/md"
	"phpbot/internal/messages"
)

// Config — настройки викторины.
type Config struct {
	SummaryAfter time.Duration // через сколько подводить итог холивара / публиковать разбор
	MaxLines     int           // максимум строк сниппета «где баг» (лимит кнопок Telegram)
}

func defaultConfig() Config { return Config{SummaryAfter: 4 * time.Hour, MaxLines: 24} }

// maxKeyboardButtons — лимит Telegram на кнопки в одной клавиатуре (страховка).
const maxKeyboardButtons = 100

// Quiz — домен викторины: выбирает вопрос из пула, постит, обрабатывает кнопки, подводит итог.
type Quiz struct {
	api     *bot.Bot
	repo    *Repository
	sum     *llm.LLMClient // группирует ответы для итога; может быть nil (итог без LLM)
	msgs    replies        // доступ к сохранённым сообщениям чата
	cfg     Config
	chatIDs []int64
	botID   int64 // чтобы не читать собственные сообщения как аргументы
}

// SetBotID запоминает id бота (вызывается из main после getMe).
func (q *Quiz) SetBotID(id int64) { q.botID = id }

// replies — часть messages.Repository, нужная викторине: ответы в треде поста.
type replies interface {
	RepliesTo(ctx context.Context, chatID, rootID int64, limit int) ([]messages.Message, error)
}

// New создаёт Quiz. sumLLM может быть nil — тогда итог холивара строится без LLM.
func New(api *bot.Bot, repo *Repository, sumLLM *llm.LLMClient, msgs replies, chatIDs []int64, cfg Config) *Quiz {
	if d := defaultConfig(); cfg.SummaryAfter <= 0 {
		cfg.SummaryAfter = d.SummaryAfter
	}
	if d := defaultConfig(); cfg.MaxLines <= 0 {
		cfg.MaxLines = d.MaxLines
	}
	return &Quiz{api: api, repo: repo, sum: sumLLM, msgs: msgs, cfg: cfg, chatIDs: chatIDs}
}

// messageLimit — лимит Telegram на текст сообщения (UTF-16 code units), с запасом.
const messageLimit = 4000

// ErrTooLong — пост не влезает в лимит Telegram.
var ErrTooLong = fmt.Errorf("quiz post too long for telegram")

// sendMessage шлёт текст (HTML) с кнопками; при replyTo>0 — ответом в тред.
// noPreview=true отключает превью ссылок (у постов викторины ссылка только в названии статьи).
func (q *Quiz) sendMessage(ctx context.Context, chatID int64, text string, kb *models.InlineKeyboardMarkup, replyTo int64, noPreview bool) (*models.Message, error) {
	if md.UTF16Len(text) > messageLimit {
		return nil, ErrTooLong
	}
	p := &bot.SendMessageParams{
		ChatID:             chatID,
		Text:               text,
		ParseMode:          models.ParseModeHTML,
		LinkPreviewOptions: &models.LinkPreviewOptions{IsDisabled: &noPreview},
	}
	if kb != nil {
		p.ReplyMarkup = kb
	}
	if replyTo > 0 {
		p.ReplyParameters = &models.ReplyParameters{ChatID: chatID, MessageID: int(replyTo)}
	}
	m, err := q.api.SendMessage(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("quiz send: %w", err)
	}
	return m, nil
}
