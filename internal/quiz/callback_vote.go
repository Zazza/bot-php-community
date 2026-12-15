package quiz

import (
	"context"
	"fmt"
)

// voteDebate — кнопка «Согласен / Не согласен». Один голос на человека; повторный клик
// показывает распределение, но голос не меняет. После голоса видно, в большинстве ли ты.
func (q *Quiz) voteDebate(ctx context.Context, post *Post, userID int64, choice int) answer {
	if choice != ChoiceAgree && choice != ChoiceDisagree {
		return answer{Text: "Некорректная кнопка."}
	}
	created, err := q.repo.RecordVote(ctx, post.ID, userID, choice)
	if err != nil {
		return answer{Text: "Ошибка, попробуй ещё."}
	}
	counts, err := q.repo.VoteCounts(ctx, post.ID)
	if err != nil {
		return answer{Text: "Ошибка, попробуй ещё."}
	}
	tally := voteTally{Agree: counts[ChoiceAgree], Disagree: counts[ChoiceDisagree]}
	if !created {
		mine, err := q.repo.UserVote(ctx, post.ID, userID)
		if err != nil {
			return answer{Text: "Ошибка, попробуй ещё."}
		}
		return answer{Text: capAlert("Ты уже высказался 🙂\n" + debateTallyText(tally) +
			"\n" + debateVerdictText(tally, mine)), ShowAlert: true}
	}
	return answer{Text: capAlert(debateTallyText(tally) + "\n" + debateVerdictText(tally, choice)), ShowAlert: true}
}

// voteWhat — вариант «что выведет код». Первый ответ final: верно/неверно и пояснение.
func (q *Quiz) voteWhat(ctx context.Context, post *Post, userID int64, choice int) answer {
	if choice < 0 || choice >= len(post.Display.Options) {
		return answer{Text: "Некорректная кнопка."}
	}
	created, err := q.repo.RecordVote(ctx, post.ID, userID, choice)
	if err != nil {
		return answer{Text: "Ошибка, попробуй ещё."}
	}
	if !created {
		return answer{Text: "Ты уже отвечал 🙂"}
	}
	item, err := q.repo.GetItem(ctx, post.ItemID)
	if err != nil {
		return answer{Text: "Ошибка, попробуй ещё."}
	}
	right := post.Display.Correct
	if right < 0 || right >= len(post.Display.Options) { // защита от пустого/битого display
		return answer{Text: "Этот вопрос уже не активен.", ShowAlert: true}
	}
	picked := post.Display.Options[choice]
	correctOpt := post.Display.Options[right]
	head := fmt.Sprintf("Ты выбрал %c) %s — ✅ Верно!", optionLetters[choice], picked)
	if choice != right {
		head = fmt.Sprintf("Ты выбрал %c) %s — ❌. Правильно: %c) %s", optionLetters[choice], picked, optionLetters[right], correctOpt)
	}
	return answer{Text: capAlert(composeAlert(head, item.Explanation, ""))}
}

// revealWhat — «Показать ответ»: доступен только тем, кто уже отвечал (fail-closed при сбое БД).
func (q *Quiz) revealWhat(ctx context.Context, post *Post, userID int64) answer {
	voted, err := q.repo.HasVote(ctx, post.ID, userID)
	if text, ok := revealGate(voted, err); !ok {
		return answer{Text: text}
	}
	item, err := q.repo.GetItem(ctx, post.ItemID)
	if err != nil {
		return answer{Text: "Ошибка, попробуй ещё."}
	}
	right := post.Display.Correct
	if right < 0 || right >= len(post.Display.Options) { // защита от пустого/битого display
		return answer{Text: "Этот вопрос уже не активен.", ShowAlert: true}
	}
	counts, _ := q.repo.VoteCounts(ctx, post.ID)
	head := fmt.Sprintf("👁 Правильно: %c) %s", optionLetters[right], post.Display.Options[right])
	total, correct := 0, 0
	for c, n := range counts {
		total += n
		if c == right {
			correct = n
		}
	}
	tally := ""
	if total > 0 {
		tally = fmt.Sprintf(" (верно %d из %d)", correct, total)
	}
	return answer{Text: capAlert(composeAlert(head, item.Explanation, tally)), ShowAlert: true}
}
