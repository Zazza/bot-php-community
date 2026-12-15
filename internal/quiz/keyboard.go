package quiz

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/go-telegram/bot/models"
)

// Префиксы callback_data. Новый пул живёт под «qz:», чтобы посты старой викторины
// (quiz:<id>:<opt>) не интерпретировались по новой схеме.
const (
	cbPrefix    = "qz:"
	cbActVote   = "v" // qz:v:<post>:<choice> — голос/вариант/строка
	cbActReveal = "r" // qz:r:<post> — показать ответ (what: только проголосовавшему)
)

// cbData собирает callback_data.
func cbData(act string, postID int64, choice int) string {
	if choice < 0 {
		return fmt.Sprintf("%s%s:%d", cbPrefix, act, postID)
	}
	return fmt.Sprintf("%s%s:%d:%d", cbPrefix, act, postID, choice)
}

// cbQuery — разобранный callback_data.
type cbQuery struct {
	Act    string
	PostID int64
	Choice int // -1, если аргумента нет
}

// parseCB разбирает qz:<act>:<post>[:<choice>]. ok=false — чужой или битый формат.
func parseCB(data string) (q cbQuery, ok bool) {
	if !strings.HasPrefix(data, cbPrefix) {
		return cbQuery{}, false
	}
	parts := strings.Split(strings.TrimPrefix(data, cbPrefix), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return cbQuery{}, false
	}
	var err error
	q.Act = parts[0]
	q.PostID, err = strconv.ParseInt(parts[1], 10, 64)
	if err != nil || q.PostID <= 0 {
		return cbQuery{}, false
	}
	q.Choice = -1
	if len(parts) == 3 {
		q.Choice, err = strconv.Atoi(parts[2])
		if err != nil || q.Choice < 0 {
			return cbQuery{}, false
		}
	}
	return q, true
}

// debateKeyboard — кнопки холивара.
func debateKeyboard(postID int64) models.InlineKeyboardMarkup {
	return models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{{
		{Text: "🔥 Согласен", CallbackData: cbData(cbActVote, postID, ChoiceAgree)},
		{Text: "🙅 Не согласен", CallbackData: cbData(cbActVote, postID, ChoiceDisagree)},
	}}}
}

// whatKeyboard — кнопки «что выведет»: варианты + «Показать ответ».
func whatKeyboard(postID int64, options []string) models.InlineKeyboardMarkup {
	var rows [][]models.InlineKeyboardButton
	for i, o := range options {
		if i >= len(optionLetters) {
			break
		}
		rows = append(rows, []models.InlineKeyboardButton{{
			Text:         fmt.Sprintf("%c) %s", optionLetters[i], o),
			CallbackData: cbData(cbActVote, postID, i),
		}})
	}
	rows = append(rows, []models.InlineKeyboardButton{{
		Text:         "👁 Показать ответ",
		CallbackData: cbData(cbActReveal, postID, -1),
	}})
	return models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

// buglineKeyboard — кнопки с номерами строк, по 5 в ряд.
func buglineKeyboard(postID int64, lines []string) models.InlineKeyboardMarkup {
	var rows [][]models.InlineKeyboardButton
	var row []models.InlineKeyboardButton
	for i := range lines {
		row = append(row, models.InlineKeyboardButton{
			Text:         strconv.Itoa(i + 1),
			CallbackData: cbData(cbActVote, postID, i+1),
		})
		if len(row) == 5 {
			rows = append(rows, row)
			row = nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	return models.InlineKeyboardMarkup{InlineKeyboard: rows}
}
