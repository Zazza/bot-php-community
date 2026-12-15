package quiz

import (
	"slices"
	"testing"
)

func TestShuffled(t *testing.T) {
	opts := []string{"a", "b", "c", "d"}
	sorted := slices.Clone(opts)
	slices.Sort(sorted)
	positions := map[int]int{}
	for i := 0; i < 400; i++ {
		got, correct := shuffled(opts, 2)
		srt := slices.Clone(got)
		slices.Sort(srt)
		if !slices.Equal(srt, sorted) {
			t.Fatalf("набор вариантов изменился: %v", got)
		}
		if got[correct] != "c" {
			t.Fatalf("верный вариант не совпал с текстом: %v correct=%d", got, correct)
		}
		positions[correct]++
	}
	if !slices.Equal(opts, []string{"a", "b", "c", "d"}) {
		t.Errorf("входной срез изменён: %v", opts)
	}
	for pos := 0; pos < 4; pos++ {
		if positions[pos] == 0 {
			t.Errorf("верный вариант ни разу не оказался на позиции %d: %v", pos, positions)
		}
	}
}
