package quiz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// errSkipResolve — итог по посту не публикуется (тишина в треде), но пост считается
// обработанным и больше не попадает в очередь.
var errSkipResolve = errors.New("quiz resolve skipped")

// resolveDue публикует итоги/разборы по постам, у которых наступил срок.
func (q *Quiz) resolveDue(ctx context.Context, now time.Time) {
	posts, err := q.repo.duePosts(ctx, now, 5)
	if err != nil {
		slog.Warn("quiz resolve due", "err", err)
		return
	}
	for _, p := range posts {
		if err := q.resolvePost(ctx, p, now); err != nil && !errors.Is(err, errSkipResolve) {
			slog.Warn("quiz resolve post", "err", err, "post_id", p.ID, "kind", p.Kind)
		}
	}
}

// resolveHold — сколько пост держится «занятым» после захвата (на время сборки и
// отправки итога), чтобы второй тик не начал ту же работу.
const resolveHold = 5 * time.Minute

// resolvePost подводит итог одному посту. Пост захватывается атомарно; если отправить
// итог не удалось — захват снимается и пост вернётся в очередь (не более resolveMaxTries раз).
// Тишина в треде холивара — не ошибка: такой итог публиковать нечего.
func (q *Quiz) resolvePost(ctx context.Context, p Post, now time.Time) error {
	claimed, err := q.repo.claimResolve(ctx, p.ID, now.Add(resolveHold))
	if err != nil || !claimed {
		return err
	}
	if p.MessageID == 0 {
		return errSkipResolve
	}
	var text string
	switch p.Kind {
	case KindDebate:
		text, err = q.debateSummary(ctx, p)
	case KindBugLine:
		text, err = buglineDebrief(ctx, q.repo, p)
	default:
		return errSkipResolve // «что выведет»: верный ответ остаётся приватным
	}
	if err != nil {
		_ = q.repo.releaseResolve(ctx, p.ID)
		return err
	}
	sent, err := q.sendMessage(ctx, p.ChatID, text, nil, p.MessageID, true)
	if err != nil {
		_ = q.repo.releaseResolve(ctx, p.ID)
		return err
	}
	var msgID int64
	if sent != nil {
		msgID = int64(sent.ID)
	}
	if err := q.repo.finishResolve(ctx, p.ID, now, msgID); err != nil {
		return err
	}
	slog.Info("quiz resolved", "post_id", p.ID, "kind", p.Kind, "chat_id", p.ChatID)
	return nil
}

// debateSummary — итог холивара: голоса и группировка аргументов из треда. Меньше
// minReplies текстовых ответов — бот молчит.
func (q *Quiz) debateSummary(ctx context.Context, p Post) (string, error) {
	replies, err := q.msgs.RepliesTo(ctx, p.ChatID, p.MessageID, 100)
	if err != nil {
		return "", fmt.Errorf("debate replies: %w", err)
	}
	args := buildArguments(replies, q.botID)
	if len(args) < minReplies {
		return "", errSkipResolve
	}
	item, err := q.repo.GetItem(ctx, p.ItemID)
	if err != nil {
		return "", err
	}
	counts, err := q.repo.VoteCounts(ctx, p.ID)
	if err != nil {
		return "", err
	}
	tally := voteTally{Agree: counts[ChoiceAgree], Disagree: counts[ChoiceDisagree]}
	body, err := q.summarizeDebate(ctx, summaryInput{Thesis: item.Thesis, Agree: tally.Agree, Disagree: tally.Disagree, Arguments: args})
	if err != nil {
		return "", err
	}
	return debateSummaryHeader(tally) + "\n\n" + body, nil
}

// buglineDebrief — разбор «где баг»: код с меткой и пояснение. Один ответ в тред поста.
func buglineDebrief(ctx context.Context, r *Repository, p Post) (string, error) {
	item, err := r.GetItem(ctx, p.ItemID)
	if err != nil {
		return "", err
	}
	lines := numberedLines(item.Code)
	var b strings.Builder
	fmt.Fprintf(&b, "🐞 Разбор: баг в строке %d\n\n", item.BugLine)
	b.WriteString(codeBlock(numberedSnippet(lines, item.BugLine)) + "\n\n")
	b.WriteString(esc(item.Explanation))
	return b.String(), nil
}

// numberedSnippet — сниппет с номерами строк и меткой у строки с дефектом.
func numberedSnippet(lines []string, bugLine int) string {
	var b strings.Builder
	for n, line := range lines {
		mark := "  "
		if n+1 == bugLine {
			mark = "→ "
		}
		fmt.Fprintf(&b, "%2d %s%s\n", n+1, mark, line)
	}
	return strings.TrimRight(b.String(), "\n")
}
