package quiz

// Чередование форматов: холивар ↔ задача с кодом, код по очереди «что выведет» / «где баг».
// Порядок для первых четырёх постов: debate, what, debate, bugline, debate, what, …

// nextKind выбирает вид следующего поста по двум последним постам чата.
// lastKind — вид последнего поста ("" — постов ещё не было); lastCode — вид последнего
// поста с кодом ("" — ещё не было).
func nextKind(lastKind, lastCode string) string {
	if lastKind == "" || lastKind != KindDebate {
		return KindDebate
	}
	if lastCode == "" || lastCode == KindBugLine {
		return KindWhat
	}
	return KindBugLine
}

// lastCodeKind — вид последнего поста с кодом по двум последним постам (новые первыми).
func lastCodeKind(recent []string) string {
	for _, k := range recent {
		if k == KindWhat || k == KindBugLine {
			return k
		}
	}
	return ""
}
