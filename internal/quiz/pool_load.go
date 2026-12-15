package quiz

import (
	"encoding/json"
	"fmt"
	"strings"
)

// LoadPool разбирает встроенный pool.json и проверяет, что каждый вопрос пригоден для
// поста. Ошибка здесь — битая сборка, поэтому старт бота падает (fail-fast).
func LoadPool() ([]Item, error) {
	var f poolFile
	if err := json.Unmarshal(poolRaw, &f); err != nil {
		return nil, fmt.Errorf("parse quiz pool: %w", err)
	}
	seen := make(map[string]struct{}, len(f.Debates)+len(f.WhatPrints)+len(f.BugLine))
	out := make([]Item, 0, len(seen))
	add := func(it Item) error {
		if _, dup := seen[it.ID]; dup {
			return fmt.Errorf("quiz pool: duplicate id %q", it.ID)
		}
		seen[it.ID] = struct{}{}
		out = append(out, it)
		return nil
	}
	for _, d := range f.Debates {
		if strings.TrimSpace(d.Thesis) == "" || strings.TrimSpace(d.Title) == "" || !strings.HasPrefix(d.URL, "https://") {
			return nil, fmt.Errorf("quiz pool: debate %q incomplete", d.ID)
		}
		if err := add(Item{ID: d.ID, Kind: KindDebate, Thesis: d.Thesis, Title: d.Title, URL: d.URL}); err != nil {
			return nil, err
		}
	}
	for _, w := range f.WhatPrints {
		if strings.TrimSpace(w.Code) == "" || len(w.Options) != 4 || w.Correct < 0 || w.Correct > 3 {
			return nil, fmt.Errorf("quiz pool: what %q invalid", w.ID)
		}
		seenOpts := make(map[string]struct{}, len(w.Options))
		for _, o := range w.Options {
			if strings.TrimSpace(o) == "" {
				return nil, fmt.Errorf("quiz pool: what %q has empty option", w.ID)
			}
			key := strings.ToLower(strings.TrimSpace(o))
			if _, dup := seenOpts[key]; dup {
				return nil, fmt.Errorf("quiz pool: what %q has options differing only by case/space: %q", w.ID, o)
			}
			seenOpts[key] = struct{}{}
		}
		if err := add(Item{ID: w.ID, Kind: KindWhat, Code: w.Code, Options: w.Options, Correct: w.Correct, Explanation: w.Explanation}); err != nil {
			return nil, err
		}
	}
	for _, b := range f.BugLine {
		if strings.TrimSpace(b.Code) == "" || b.BugLine < 1 || b.BugLine > len(strings.Split(b.Code, "\n")) {
			return nil, fmt.Errorf("quiz pool: bugline %q invalid", b.ID)
		}
		if err := add(Item{ID: b.ID, Kind: KindBugLine, Code: b.Code, BugLine: b.BugLine, Explanation: b.Explanation}); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("quiz pool is empty")
	}
	return out, nil
}
