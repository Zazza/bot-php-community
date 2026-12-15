package quiz

import "testing"

func TestNextKind(t *testing.T) {
	cases := []struct {
		name             string
		recent           []string // последние посты чата, новые первыми
		want             string
		wantLastCodeKind string
	}{
		{"no posts yet", nil, KindDebate, ""},
		{"after debate, first code", []string{KindDebate}, KindWhat, ""},
		{"after what", []string{KindWhat, KindDebate}, KindDebate, KindWhat},
		{"after debate+what", []string{KindDebate, KindWhat}, KindBugLine, KindWhat},
		{"after bugline", []string{KindBugLine, KindDebate}, KindDebate, KindBugLine},
		{"after debate+bugline", []string{KindDebate, KindBugLine}, KindWhat, KindBugLine},
		{"long history alternates", []string{KindDebate, KindBugLine, KindDebate, KindWhat}, KindWhat, KindBugLine},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var last string
			if len(c.recent) > 0 {
				last = c.recent[0]
			}
			lc := lastCodeKind(c.recent)
			if lc != c.wantLastCodeKind {
				t.Errorf("lastCodeKind = %q, want %q", lc, c.wantLastCodeKind)
			}
			if got := nextKind(last, lc); got != c.want {
				t.Errorf("nextKind = %q, want %q", got, c.want)
			}
		})
	}
}

// Полная последовательность первых постов не зависит от истории и чередуется ровно.
func TestNextKindSequence(t *testing.T) {
	var recent []string
	var got []string
	for i := 0; i < 6; i++ {
		k := nextKind(firstKind(recent), lastCodeKind(recent))
		got = append(got, k)
		recent = append([]string{k}, recent...)
	}
	want := []string{KindDebate, KindWhat, KindDebate, KindBugLine, KindDebate, KindWhat}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sequence = %v, want %v", got, want)
		}
	}
}
