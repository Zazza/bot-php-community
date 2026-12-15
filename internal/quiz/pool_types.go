package quiz

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ErrPoolExhausted — в пуле нет ни одного вопроса нужного вида.
var ErrPoolExhausted = errors.New("quiz pool exhausted")

// itemPayload — содержимое quiz_items.payload (ключи фиксированы, omitempty — чтобы
// вопрос вида нёс только свои поля).
type itemPayload struct {
	Thesis      string   `json:"thesis,omitempty"`
	Title       string   `json:"title,omitempty"`
	URL         string   `json:"url,omitempty"`
	Code        string   `json:"code,omitempty"`
	Options     []string `json:"options,omitempty"`
	Correct     *int     `json:"correct,omitempty"`
	BugLine     *int     `json:"bugline,omitempty"`
	Explanation string   `json:"explanation,omitempty"`
}

// itemRow — строка quiz_items, как её отдаёт SQL.
type itemRow struct {
	ID      string `db:"external_id"`
	Kind    string `db:"kind"`
	Payload []byte `db:"payload"`
}

// toItem разбирает payload строки пула в Item.
func (r itemRow) toItem() (Item, error) {
	var p itemPayload
	if err := json.Unmarshal(r.Payload, &p); err != nil {
		return Item{}, fmt.Errorf("parse payload of %s %q: %w", r.Kind, r.ID, err)
	}
	it := Item{
		ID: r.ID, Kind: r.Kind,
		Thesis: p.Thesis, Title: p.Title, URL: p.URL,
		Code: p.Code, Options: p.Options, Explanation: p.Explanation,
	}
	if p.Correct != nil {
		it.Correct = *p.Correct
	}
	if p.BugLine != nil {
		it.BugLine = *p.BugLine
	}
	if it.Options == nil {
		it.Options = []string{}
	}
	return it, nil
}

// payloadJSON кодирует содержимое вопроса для записи в quiz_items.
func (it Item) payloadJSON() ([]byte, error) {
	p := itemPayload{
		Thesis: it.Thesis, Title: it.Title, URL: it.URL,
		Code: it.Code, Options: it.Options, Explanation: it.Explanation,
	}
	if it.Kind == KindWhat {
		c := it.Correct
		p.Correct = &c
	}
	if it.Kind == KindBugLine {
		b := it.BugLine
		p.BugLine = &b
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("encode payload of %s %q: %w", it.Kind, it.ID, err)
	}
	return b, nil
}
