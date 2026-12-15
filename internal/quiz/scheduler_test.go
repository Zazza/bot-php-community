package quiz

import (
	"slices"
	"testing"
	"time"
)

func at(day time.Weekday, h int) time.Time {
	t0 := time.Date(2026, 8, 1, h, 0, 0, 0, time.Local)
	for t0.Weekday() != day {
		t0 = t0.AddDate(0, 0, 1)
	}
	return t0
}

func TestWindowsFor(t *testing.T) {
	oncall := []time.Weekday{time.Wednesday, time.Friday}
	both := []window{{10, 13}, {15, 17}}
	cases := []struct {
		name string
		day  time.Weekday
		days []time.Weekday
		want []window
	}{
		{"regular day both windows", time.Monday, oncall, both},
		{"oncall wednesday morning only", time.Wednesday, oncall, []window{{10, 13}}},
		{"no oncall days all windows", time.Wednesday, nil, both},
	}
	for _, c := range cases {
		got := windowsFor(c.day, schedCfg{windows: both, onCallDays: c.days})
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestWindowFor(t *testing.T) {
	cases := []struct {
		hour int
		want window
		ok   bool
	}{
		{9, window{}, false}, {10, window{10, 13}, true}, {12, window{10, 13}, true},
		{13, window{}, false}, {14, window{}, false}, {15, window{15, 17}, true},
		{17, window{}, false}, {22, window{}, false},
	}
	for _, c := range cases {
		if got, ok := windowFor(c.hour, defaultWindows); ok != c.ok || got != c.want {
			t.Errorf("hour %d: got (%v, %v), want (%v, %v)", c.hour, got, ok, c.want, c.ok)
		}
	}
}

func TestShouldPost(t *testing.T) {
	cases := []struct {
		name           string
		now            time.Time
		postedInWindow int
		recent         int
		want           bool
	}{
		{"before windows", at(time.Monday, 9), 0, 0, false},
		{"window start silent", at(time.Monday, 10), 0, 0, true},
		{"window live chat", at(time.Monday, 11), 0, 3, false},
		{"gap between windows", at(time.Monday, 14), 0, 0, false},
		{"afternoon silent", at(time.Monday, 16), 0, 0, true},
		{"already posted in window", at(time.Monday, 11), 1, 0, false},
		{"oncall wednesday afternoon blocked", at(time.Wednesday, 16), 0, 0, false},
	}
	cfg := schedCfg{windows: defaultWindows, silence: silenceThreshold, onCallDays: []time.Weekday{time.Wednesday}}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inWindow := false
			if w, ok := windowFor(c.now.Hour(), windowsFor(c.now.Weekday(), cfg)); ok {
				inWindow = c.now.Hour() >= w.start && c.now.Hour() < w.end
			}
			got := inWindow && shouldPost(c.postedInWindow, c.recent)
			if got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}
