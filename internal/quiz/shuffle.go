package quiz

import "math/rand/v2"

// shuffled — те же варианты в случайном порядке и индекс верного в новом порядке.
func shuffled(options []string, correct int) ([]string, int) {
	perm := rand.Perm(len(options))
	out := make([]string, len(options))
	newCorrect := -1
	for pos, src := range perm {
		out[pos] = options[src]
		if src == correct {
			newCorrect = pos
		}
	}
	return out, newCorrect
}
