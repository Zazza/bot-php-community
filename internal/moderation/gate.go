package moderation

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"phpbot/internal/users"
)

// OnNewMember — гейт новичка: мьют + капча (вопрос о городе, inline-кнопки).
// serviceMessageID — id service-сообщения «теперь в группе» (new_chat_members),
// чтобы удалить его при кике/уходе новичка (0, если такого сообщения не было).
func (f *Flow) OnNewMember(ctx context.Context, chatID, userID int64, username string, serviceMessageID int64) {
	if !f.gateEnabled {
		_, _ = f.users.Upsert(ctx, &users.User{TGUserID: userID, Username: username, Status: "member"})
		return
	}
	display := atUser(username, "новичок")
	if _, err := f.users.Upsert(ctx, &users.User{TGUserID: userID, Username: username, Status: "suspect"}); err != nil {
		slog.Error("gate upsert suspect", "err", err)
	}
	// мьют до решения капчи. Muted-юзер всё ещё может нажать inline-кнопку.
	if err := f.mute(ctx, chatID, userID); err != nil {
		slog.Error("gate mute", "err", err)
	}

	question, options, correct := genGateQuestion()
	deadline := time.Now().Add(f.captchaTO)
	gateID, err := f.repo.CreateGate(ctx, chatID, userID, username, correct, deadline)
	if err != nil {
		slog.Error("gate create", "err", err)
		return
	}
	if serviceMessageID != 0 {
		_ = f.repo.SetServiceMessage(ctx, gateID, serviceMessageID)
	}
	text := fmt.Sprintf("Привет, %s! 👋 Подтверди, что не бот: %s", display, question)
	sent, err := f.api.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID, Text: text, ReplyMarkup: gateKeyboard(gateID, options),
	})
	if err != nil {
		slog.Error("gate send captcha", "err", err)
		return
	}
	if sent != nil {
		_ = f.repo.SetCaptchaMessage(ctx, gateID, int64(sent.ID))
	}
}

// HandleGateCallback — тап по варианту капчи. Возвращает текст toast (ephemeral).
func (f *Flow) HandleGateCallback(ctx context.Context, cb *models.CallbackQuery) string {
	if cb.From.ID == 0 {
		return ""
	}
	parts := strings.Split(cb.Data, ":") // gate:<id>:<opt>
	if len(parts) != 3 {
		return "Некорректная кнопка"
	}
	gateID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "Некорректная кнопка"
	}
	opt, err := strconv.Atoi(parts[2])
	if err != nil {
		return "Некорректная кнопка"
	}
	g, err := f.repo.GetGate(ctx, gateID)
	if err != nil || g == nil {
		return "Проверка уже не активна"
	}
	if g.State != "pending" {
		return "Проверка уже завершена"
	}

	if !gateClickAllowed(g, cb.From.ID) {
		return "Это проверка не для тебя 🙂"
	}

	if opt == g.CorrectOption {
		// Верно → размьют до «только текст» (линк-провация).
		if err := f.restrictTextOnly(ctx, g.ChatID, g.TGUserID); err != nil {
			slog.Error("gate restrict text-only", "err", err)
		}
		_ = f.repo.SetGateSolved(ctx, gateID, time.Now().Add(f.probation))
		_ = f.users.SetStatus(ctx, g.TGUserID, "member")
		newText := fmt.Sprintf("✅ %s — верно! Пиши, но без ссылок/медиа первые %d ч (анти-спам).",
			atUser(g.Username, "новичок"), int(f.probation.Hours()))
		f.editAndClear(ctx, g.ChatID, g.CaptchaMessageID, newText)
		return "✅ Верно!"
	}

	// Неверно.
	attempts, _ := f.repo.IncAttempts(ctx, gateID)
	if attempts >= f.maxAttempts {
		_ = f.kickUser(ctx, g.ChatID, g.TGUserID)
		_ = f.repo.SetGateKicked(ctx, gateID)
		_ = f.users.SetStatus(ctx, g.TGUserID, "banned")
		f.deleteCaptchaAndService(ctx, g.ChatID, g.CaptchaMessageID, g.ServiceMessageID)
		return "❌ Неверно, лимит попыток исчерпан — пока!"
	}
	return "❌ Неверно, попробуй ещё"
}

// OnLeftMember — новичок ушёл/кикнут (напр. Combot снёс первым): убрать orphan-капчу.
func (f *Flow) OnLeftMember(ctx context.Context, chatID, userID int64) {
	g, err := f.repo.PendingGateForUser(ctx, chatID, userID)
	if err != nil || g == nil {
		return
	}
	f.deleteCaptchaAndService(ctx, chatID, g.CaptchaMessageID, g.ServiceMessageID)
	_ = f.repo.SetGateCancelled(ctx, g.ID)
	slog.Info("gate cleanup on leave", "user", userID)
}

// Start запускает свипер гейта: кик по таймауту, cleanup ушедших, снятие провации.
func (f *Flow) Start(ctx context.Context) {
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-f.stop:
				return
			case <-t.C:
				f.sweep(ctx)
			}
		}
	}()
	slog.Info("moderation gate sweeper started")
}

// Stop дожидается свипера.
func (f *Flow) Stop() {
	close(f.stop)
	f.wg.Wait()
}

func (f *Flow) sweep(ctx context.Context) {
	now := time.Now()
	// 1. Просроченные pending → кик + удалить капчу.
	if due, err := f.repo.PendingDue(ctx, now); err == nil {
		for _, g := range due {
			_ = f.kickUser(ctx, g.ChatID, g.TGUserID)
			f.deleteCaptchaAndService(ctx, g.ChatID, g.CaptchaMessageID, g.ServiceMessageID)
			_ = f.repo.SetGateKicked(ctx, g.ID)
			_ = f.users.SetStatus(ctx, g.TGUserID, "banned")
			slog.Info("gate timeout kick", "user", g.TGUserID)
		}
	}
	// 2. Cleanup: pending, чей дедлайн ещё не горит, но юзер уже ушёл (getChatMember fallback).
	if pending, err := f.repo.PendingNotDue(ctx, now); err == nil {
		for _, g := range pending {
			if f.userGone(ctx, g.ChatID, g.TGUserID) {
				f.deleteCaptchaAndService(ctx, g.ChatID, g.CaptchaMessageID, g.ServiceMessageID)
				_ = f.repo.SetGateCancelled(ctx, g.ID)
				slog.Info("gate cleanup: user gone", "user", g.TGUserID)
			}
		}
	}
	// 3. Снять линк-провацию по истечении.
	if prob, err := f.repo.ProbationDue(ctx, now); err == nil {
		for _, g := range prob {
			_ = f.unmuteFull(ctx, g.ChatID, g.TGUserID)
			_ = f.repo.SetGateReleased(ctx, g.ID)
			slog.Info("gate probation released", "user", g.TGUserID)
		}
	}
}

// --- restrict / message helpers ---

func (f *Flow) mute(ctx context.Context, chatID, userID int64) error {
	return muteUser(ctx, f.api, chatID, userID)
}

func (f *Flow) restrictTextOnly(ctx context.Context, chatID, userID int64) error {
	return restrictUserTextOnly(ctx, f.api, chatID, userID)
}

func (f *Flow) unmuteFull(ctx context.Context, chatID, userID int64) error {
	return unmuteUserFull(ctx, f.api, chatID, userID)
}

// deleteCaptchaAndService удаляет сообщение капчи и service-сообщение «теперь в группе»
// (чтобы при кике/уходе новичка в чате не оставалось следов входа).
func (f *Flow) deleteCaptchaAndService(ctx context.Context, chatID, captchaMsgID, serviceMsgID int64) {
	deleteChatMessage(ctx, f.api, chatID, captchaMsgID)
	deleteChatMessage(ctx, f.api, chatID, serviceMsgID)
}

// editAndClear правит текст капчи и убирает кнопки.
func (f *Flow) editAndClear(ctx context.Context, chatID, messageID int64, text string) {
	if messageID == 0 {
		return
	}
	_, err := f.api.EditMessageText(ctx, &bot.EditMessageTextParams{
		ChatID:      chatID,
		MessageID:   int(messageID),
		Text:        text,
		ReplyMarkup: &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{}},
	})
	if err != nil {
		slog.Warn("gate edit message", "err", err)
	}
}

func (f *Flow) userGone(ctx context.Context, chatID, userID int64) bool {
	return isUserGone(ctx, f.api, chatID, userID)
}

func atUser(username, fallback string) string {
	if username == "" {
		return fallback
	}
	return "@" + username
}

// userLabel — публичная идентификация участника в санкционных сообщениях чата:
// @username при наличии, иначе имя (first_name [+ last_name]), иначе fallback.
// У многих нет @username — посты больше не анонимны.
func userLabel(username, name, fallback string) string {
	if username != "" {
		return "@" + username
	}
	if name = strings.TrimSpace(name); name != "" {
		return name
	}
	return fallback
}

// userLabelID — идентификация в ЛС админам: userLabel + числовой TG ID всегда —
// без @username и имени админ не найдёт нарушителя для ручных мер.
func userLabelID(username, name, fallback string, userID int64) string {
	return fmt.Sprintf("%s (id %d)", userLabel(username, name, fallback), userID)
}

// FullName — отображаемое имя TG-профиля (first + last, без лишних пробелов).
// Единая композиция для spam_flags.display_name и kick_votes.target_name.
func FullName(first, last string) string {
	return strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
}

// gateClickAllowed — капча адресована конкретному новичку: засчитывается только
// его клик. Иначе любой участник (или подельник спамера) решит капчу за него
// и размотчит аккаунт.
func gateClickAllowed(g *GateRecord, clickerID int64) bool {
	return g != nil && g.TGUserID == clickerID && clickerID != 0
}

// gateQuestion — статичный вопрос капчи «знаешь, куда пришёл»: ответ очевиден
// осознанному участнику (город из названия чата), но недоступен генерик-солверам
// ботов — у них решатель математики, а не парсер фактов сообщества.
type gateQuestion struct {
	text    string
	options []string
	correct int
}

// Пул одобрен владельцем 2026-10-22; верный ответ каждого — «Воронеж».
var gateQuestions = []gateQuestion{
	{"В каком городе живёт наше сообщество?", []string{"Воронеж", "Казань", "Пермь", "Тверь"}, 0},
	{"Наш PHP-митап проходит в городе…", []string{"Саратов", "Воронеж", "Тула", "Уфа"}, 1},
	{"Наш город — это…", []string{"Курск", "Омск", "Воронеж", "Тюмень"}, 2},
	{"Ты пришёл в чат PHP-сообщества города…", []string{"Воронеж", "Волгоград", "Ижевск", "Курган"}, 0},
	{"Какой город в названии этого чата?", []string{"Рязань", "Псков", "Воронеж", "Киров"}, 2},
}

// genGateQuestion возвращает случайный вопрос пула, варианты перемешаны
// (шаффл против выучивания верного ответа по позиции кнопки; см. quiz 2026-10-18).
// Битый correct в статичном пуле не должен делать капчу непроходимой (fail-open).
func genGateQuestion() (string, []string, int) {
	q := gateQuestions[rand.Intn(len(gateQuestions))]
	options, correct := shuffleGateOptions(q.options, q.correct)
	if correct < 0 {
		slog.Error("gate pool: invalid correct index, fallback to 0", "text", q.text, "correct", q.correct)
		correct = 0
	}
	return q.text, options, correct
}

// shuffleGateOptions возвращает перемешанную копию вариантов и индекс верного
// ответа в ней; исходный слайс не мутируется.
func shuffleGateOptions(options []string, correct int) ([]string, int) {
	perm := rand.Perm(len(options))
	out := make([]string, len(options))
	newCorrect := -1
	for i, p := range perm {
		out[i] = options[p]
		if p == correct {
			newCorrect = i
		}
	}
	return out, newCorrect
}

// gateKeyboard — варианты капчи, layout 2 в ряд. callback_data: gate:<id>:<opt>.
func gateKeyboard(gateID int64, options []string) models.InlineKeyboardMarkup {
	prefix := "gate:" + strconv.FormatInt(gateID, 10) + ":"
	btns := make([]models.InlineKeyboardButton, len(options))
	for i, o := range options {
		btns[i] = models.InlineKeyboardButton{Text: o, CallbackData: prefix + strconv.Itoa(i)}
	}
	rows := make([][]models.InlineKeyboardButton, 0, (len(btns)+1)/2)
	for i := 0; i < len(btns); i += 2 {
		end := i + 2
		if end > len(btns) {
			end = len(btns)
		}
		rows = append(rows, btns[i:end])
	}
	return models.InlineKeyboardMarkup{InlineKeyboard: rows}
}
