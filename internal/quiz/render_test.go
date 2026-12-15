package quiz

import (
	"strings"
	"testing"

	"github.com/go-telegram/bot/models"
)

func TestRenderDebate(t *testing.T) {
	it := Item{Kind: KindDebate, Thesis: "ORM замедляет разработку.", Title: "Raw SQL vs. ORM?", URL: "https://habr.com/ru/articles/1/"}
	got := renderDebate(it)
	for _, want := range []string{"⚔️ Холивар дня", it.Thesis, "По мотивам статьи:", `<a href="https://habr.com/ru/articles/1/">«Raw SQL vs. ORM?»</a>`} {
		if !strings.Contains(got, want) {
			t.Errorf("нет %q в:\n%s", want, got)
		}
	}
	// Число комментариев и голый URL в пост не попадают.
	if strings.Contains(got, "комментари") || strings.Contains(strings.ReplaceAll(got, `<a href="https://habr.com/ru/articles/1/">`, ""), "https://") {
		t.Errorf("в посте лишнее (число комментариев или голый URL):\n%s", got)
	}
}

func TestRenderDebateEscapesHTML(t *testing.T) {
	it := Item{Kind: KindDebate, Thesis: "a <b> & c", Title: "T «x» & y", URL: "https://example.com/a?b=1&c=2"}
	got := renderDebate(it)
	for _, want := range []string{"a &lt;b&gt; &amp; c", "T «x» &amp; y", "b=1&amp;c=2"} {
		if !strings.Contains(got, want) {
			t.Errorf("нет экранированного %q в:\n%s", want, got)
		}
	}
	for _, raw := range []string{"<b>", "& "} {
		if strings.Contains(strings.ReplaceAll(got, "&amp;", ""), raw) {
			t.Errorf("сырой HTML в посте не экранирован: %s", got)
		}
	}
}

func TestRenderWhat(t *testing.T) {
	got := renderWhat("var_dump(0.1 + 0.2 == 0.3);", []string{"bool(true)", "bool(false)", "float(0.3)", "PHP Fatal error"})
	for _, want := range []string{"🧩 Что выведет код?", "<pre><code>var_dump(0.1 + 0.2 == 0.3);</code></pre>", "\nA) bool(true)", "\nB) bool(false)", "\nC) float(0.3)", "\nD) PHP Fatal error"} {
		if !strings.Contains(got, want) {
			t.Errorf("нет %q в:\n%s", want, got)
		}
	}
}

func TestRenderBugLine(t *testing.T) {
	got := renderBugLine("$a = 1;\n  $b = 2;")
	want := "🐞 В какой строке баг?\n\n<pre><code> 1   $a = 1;\n 2     $b = 2;</code></pre>"
	if got != want {
		t.Errorf("got:\n%q\nwant:\n%q", got, want)
	}
	if lines := numberedLines("$a = 1;\n$b = 2;\n"); len(lines) != 2 {
		t.Errorf("numberedLines = %q", lines)
	}
}

func TestKeyboards(t *testing.T) {
	dk := debateKeyboard(7)
	if len(dk.InlineKeyboard) != 1 || len(dk.InlineKeyboard[0]) != 2 ||
		dk.InlineKeyboard[0][0].CallbackData != "qz:v:7:0" || dk.InlineKeyboard[0][1].CallbackData != "qz:v:7:1" {
		t.Errorf("debateKeyboard = %+v", dk.InlineKeyboard)
	}
	wk := whatKeyboard(9, []string{"a", "b", "c", "d"})
	if len(wk.InlineKeyboard) != 5 || wk.InlineKeyboard[2][0].CallbackData != "qz:v:9:2" ||
		wk.InlineKeyboard[4][0].CallbackData != "qz:r:9" {
		t.Errorf("whatKeyboard = %+v", wk.InlineKeyboard)
	}
	bk := buglineKeyboard(5, make([]string, 7))
	if len(bk.InlineKeyboard) != 2 || len(bk.InlineKeyboard[0]) != 5 || len(bk.InlineKeyboard[1]) != 2 ||
		bk.InlineKeyboard[1][1].CallbackData != "qz:v:5:7" || bk.InlineKeyboard[1][1].Text != "7" {
		t.Errorf("buglineKeyboard = %+v", bk.InlineKeyboard)
	}
	var _ models.InlineKeyboardMarkup = dk
}

func TestParseCB(t *testing.T) {
	cases := []struct {
		data   string
		ok     bool
		act    string
		postID int64
		choice int
	}{
		{"qz:v:12:0", true, "v", 12, 0},
		{"qz:v:12:18", true, "v", 12, 18},
		{"qz:r:12", true, "r", 12, -1},
		{"qz:v:0:1", false, "", 0, 0},
		{"qz:v:-3:1", false, "", 0, 0},
		{"qz:v:12:x", false, "", 0, 0},
		{"qz:v:12", true, "v", 12, -1},
		{"qz:v", false, "", 0, 0},
		{"quiz:12:1", false, "", 0, 0},
		{"qz:v:12:1:2", false, "", 0, 0},
	}
	for _, c := range cases {
		q, ok := parseCB(c.data)
		if ok != c.ok || (ok && (q.Act != c.act || q.PostID != c.postID || q.Choice != c.choice)) {
			t.Errorf("parseCB(%q) = %+v, %v; want act=%q post=%d choice=%d ok=%v", c.data, q, ok, c.act, c.postID, c.choice, c.ok)
		}
	}
}

func TestRenderEscapesCode(t *testing.T) {
	got := renderWhat("$a = [1 > 0 && 2 < 3];\necho \"<x>&\";", nil)
	for _, want := range []string{"1 &gt; 0 &amp;&amp; 2 &lt; 3", "&lt;x&gt;&amp;"} {
		if !strings.Contains(got, want) {
			t.Errorf("код не экранирован: нет %q в %s", want, got)
		}
	}
}
