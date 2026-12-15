package quiz

import (
	_ "embed"
)

// Виды вопросов пула (колонка quiz_items.kind).
const (
	KindDebate  = "debate"
	KindWhat    = "what"
	KindBugLine = "bugline"
)

//go:embed pool.json
var poolRaw []byte

// Item — вопрос пула (строка quiz_items): формулировка и эталон из встроенного pool.json.
type Item struct {
	ID          string   `db:"external_id"`
	Kind        string   `db:"kind"`
	Thesis      string   `db:"thesis"`      // debate
	Title       string   `db:"title"`       // debate: название статьи для строки «По мотивам»
	URL         string   `db:"url"`         // debate
	Code        string   `db:"code"`        // what, bugline
	Options     []string `db:"options"`     // what
	Correct     int      `db:"correct"`     // what: индекс верного варианта
	BugLine     int      `db:"bugline"`     // bugline: строка с дефектом
	Explanation string   `db:"explanation"` // what, bugline
}

// poolFile — формат встроенного pool.json.
type poolFile struct {
	Debates []struct {
		ID     string `json:"id"`
		Topic  string `json:"topic"`
		Thesis string `json:"thesis"`
		Title  string `json:"title"`
		URL    string `json:"url"`
	} `json:"debates"`
	WhatPrints []struct {
		ID          string   `json:"id"`
		Topic       string   `json:"topic"`
		Code        string   `json:"code"`
		Options     []string `json:"options"`
		Correct     int      `json:"correct"`
		Explanation string   `json:"explanation"`
	} `json:"what_prints"`
	BugLine []struct {
		ID          string `json:"id"`
		Title       string `json:"title"`
		Code        string `json:"code"`
		BugLine     int    `json:"bugline"`
		Explanation string `json:"explanation"`
	} `json:"bug_line"`
}
