package quiz

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
)

// Окна постинга и правило тишины — как в прежней викторине.
type window struct{ start, end int }

func (w window) String() string { return fmt.Sprintf("%02d:00-%02d:00", w.start, w.end) }

var defaultWindows = []window{{10, 13}, {15, 17}}

const silenceThreshold = 2 * time.Hour

type schedCfg struct {
	windows    []window
	silence    time.Duration
	onCallDays []time.Weekday
}

// Scheduler — два тика: постинг в окнах по тишина-триггеру и итоги по сроку.
type Scheduler struct {
	q    *Quiz
	msgs silenceCounter
	repo *Repository
	cfg  schedCfg
	cron *cron.Cron
}

// silenceCounter — часть messages.Repository, нужная тишина-триггеру.
type silenceCounter interface {
	CountSince(ctx context.Context, chatID int64, since time.Time) (int, error)
}

// NewScheduler создаёт Scheduler. onCallDays — дни «Дежурства» (тогда только утреннее окно).
func NewScheduler(q *Quiz, msgs silenceCounter, repo *Repository, onCallDays []time.Weekday) *Scheduler {
	return &Scheduler{q: q, msgs: msgs, repo: repo,
		cfg: schedCfg{windows: defaultWindows, silence: silenceThreshold, onCallDays: onCallDays}}
}

// Start запускает тики. checkSpec — постинг, resolveSpec — итоги.
func (s *Scheduler) Start(ctx context.Context, checkSpec, resolveSpec string) error {
	c := cron.New()
	add := func(spec string, fn func()) error {
		if _, err := c.AddFunc(spec, fn); err != nil {
			return fmt.Errorf("add cron func %q: %w", spec, err)
		}
		return nil
	}
	if err := add(checkSpec, func() {
		bg, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		s.tick(bg)
	}); err != nil {
		return err
	}
	if err := add(resolveSpec, func() {
		bg, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		s.q.resolveDue(bg, time.Now())
	}); err != nil {
		return err
	}
	c.Start()
	s.cron = c
	slog.Info("quiz scheduler started", "check", checkSpec, "resolve", resolveSpec,
		"windows", s.cfg.windows, "summary_after", s.q.cfg.SummaryAfter)
	return nil
}

func (s *Scheduler) tick(ctx context.Context) {
	now := time.Now()
	for _, chatID := range s.q.chatIDs {
		if err := s.maybePost(ctx, chatID, now); err != nil {
			slog.Warn("quiz tick", "err", err, "chat_id", chatID)
		}
	}
}

func (s *Scheduler) maybePost(ctx context.Context, chatID int64, now time.Time) error {
	w, ok := windowFor(now.Hour(), windowsFor(now.Weekday(), s.cfg))
	if !ok {
		return nil
	}
	windowStart := time.Date(now.Year(), now.Month(), now.Day(), w.start, 0, 0, 0, now.Location())
	posted, err := s.repo.PostedSince(ctx, chatID, windowStart)
	if err != nil {
		return fmt.Errorf("posted since window start: %w", err)
	}
	recent, err := s.msgs.CountSince(ctx, chatID, now.Add(-s.cfg.silence))
	if err != nil {
		return fmt.Errorf("count recent: %w", err)
	}
	if !shouldPost(posted, recent) {
		return nil
	}
	if _, err := s.q.Post(ctx, chatID); err != nil {
		return fmt.Errorf("post quiz: %w", err)
	}
	return nil
}

func windowsFor(day time.Weekday, cfg schedCfg) []window {
	if len(cfg.windows) == 0 {
		return cfg.windows
	}
	for _, d := range cfg.onCallDays {
		if d == day {
			return cfg.windows[:1]
		}
	}
	return cfg.windows
}

func windowFor(hour int, ws []window) (window, bool) {
	for _, w := range ws {
		if hour >= w.start && hour < w.end {
			return w, true
		}
	}
	return window{}, false
}

// shouldPost — в этом окне ещё не постили и чат тих (живая беседа важнее викторины).
func shouldPost(postedInWindow, recent int) bool {
	return postedInWindow == 0 && recent == 0
}

// Stop останавливает тики.
func (s *Scheduler) Stop() {
	if s.cron != nil {
		s.cron.Stop()
	}
}
