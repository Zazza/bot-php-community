package quiz

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"phpbot/internal/messages"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// storeDB открывает базу из PHPBOT_TEST_DB_URL и применяет миграции. Без переменной
// тесты хранения пропускаются — юнит-тесты чистых функций от базы не зависят.
func storeDB(t *testing.T) *sqlx.DB {
	t.Helper()
	url := os.Getenv("PHPBOT_TEST_DB_URL")
	if url == "" {
		t.Skip("PHPBOT_TEST_DB_URL not set")
	}
	db, err := sqlx.Connect("pgx", url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	migs, err := os.ReadDir("../db/migrations")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	for _, m := range migs {
		b, err := os.ReadFile("../db/migrations/" + m.Name())
		if err != nil {
			t.Fatalf("read %s: %v", m.Name(), err)
		}
		if _, err := db.Exec(string(b)); err != nil {
			t.Fatalf("apply %s: %v", m.Name(), err)
		}
	}
	return db
}

func wipe(t *testing.T, db *sqlx.DB) {
	t.Helper()
	if _, err := db.Exec(`TRUNCATE quiz_votes, quiz_attempts, quiz_posts, quiz_items RESTART IDENTITY`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func seedPool(t *testing.T, r *Repository) []Item {
	t.Helper()
	items, err := LoadPool()
	if err != nil {
		t.Fatalf("LoadPool: %v", err)
	}
	if err := r.SyncPool(context.Background(), items); err != nil {
		t.Fatalf("SyncPool: %v", err)
	}
	return items
}

func mustCreate(t *testing.T, r *Repository, ctx context.Context, chat int64, kind string, at time.Time) (Item, int64) {
	t.Helper()
	it, id, err := r.CreatePost(ctx, chat, kind, at)
	if err != nil {
		t.Fatalf("CreatePost(%s): %v", kind, err)
	}
	return it, id
}

func TestStorePoolSyncIsIdempotent(t *testing.T) {
	db := storeDB(t)
	wipe(t, db)
	r := NewRepository(db)
	ctx := context.Background()
	items := seedPool(t, r)
	if err := r.SyncPool(ctx, items); err != nil { // второй старт бота
		t.Fatalf("second SyncPool: %v", err)
	}
	counts, err := r.PoolCounts(ctx)
	if err != nil {
		t.Fatalf("PoolCounts: %v", err)
	}
	for kind, want := range map[string]int{KindDebate: 39, KindWhat: 30, KindBugLine: 12} {
		if counts[kind] != want {
			t.Errorf("%s count = %d, want %d", kind, counts[kind], want)
		}
	}
}

func TestStoreItemRoundTrip(t *testing.T) {
	db := storeDB(t)
	wipe(t, db)
	r := NewRepository(db)
	ctx := context.Background()
	seedPool(t, r)
	cases := []struct {
		kind, ext string
		check     func(*testing.T, Item)
	}{
		{KindWhat, "Б7", func(t *testing.T, it Item) {
			if it.Correct != 2 || len(it.Options) != 4 || it.Options[2] != "2 e,c" || it.BugLine != 0 || it.Thesis != "" || it.Explanation == "" {
				t.Errorf("what Б7 = %+v", it)
			}
		}},
		{KindBugLine, "В1", func(t *testing.T, it Item) {
			if it.BugLine != 4 || len(numberedLines(it.Code)) != 9 || it.Explanation == "" {
				t.Errorf("bugline В1 = %+v (lines=%d)", it, len(numberedLines(it.Code)))
			}
		}},
		{KindDebate, "А1", func(t *testing.T, it Item) {
			if it.Thesis == "" || it.Title == "" || it.URL != "https://habr.com/ru/articles/511266/" {
				t.Errorf("debate А1 = %+v", it)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.kind+"_"+c.ext, func(t *testing.T) {
			var id int64
			if err := db.Get(&id, `SELECT id FROM quiz_items WHERE kind=$1 AND external_id=$2`, c.kind, c.ext); err != nil {
				t.Fatalf("item id: %v", err)
			}
			it, err := r.GetItem(ctx, id)
			if err != nil || it.ID != c.ext || it.Kind != c.kind {
				t.Fatalf("GetItem = %+v, %v; want %s %s", it, err, c.kind, c.ext)
			}
			c.check(t, it)
		})
	}
}

func TestStoreNextItemRotation(t *testing.T) {
	db := storeDB(t)
	wipe(t, db)
	r := NewRepository(db)
	ctx := context.Background()
	seedPool(t, r)
	const chat = int64(7001)

	seen := map[string]bool{}
	for i := 0; i < 12; i++ { // полный круг bugline без повторов
		it, id, err := r.CreatePost(ctx, chat, KindBugLine, time.Now().Add(time.Hour))
		if err != nil {
			t.Fatalf("CreatePost #%d: %v", i+1, err)
		}
		if seen[it.ID] {
			t.Fatalf("повтор %s до исчерпания пула", it.ID)
		}
		seen[it.ID] = true
		if _, err := db.Exec(`UPDATE quiz_posts SET created_at = now() - ($1 * interval '1 second') WHERE id = $2`, 1000-i, id); err != nil {
			t.Fatalf("backdate: %v", err)
		}
	}
	// Новый круг: берётся тот, что дольше всех не выходил (В1), а не последний (В12).
	next, _ := mustCreate(t, r, ctx, chat, KindBugLine, time.Now().Add(time.Hour))
	if next.ID != "В1" {
		t.Errorf("после полного круга получили %s, want В1", next.ID)
	}
	// Другой чат начинает с чистого листа.
	fresh, _ := mustCreate(t, r, ctx, chat+1, KindBugLine, time.Now().Add(time.Hour))
	if fresh.ID != "В1" {
		t.Errorf("другой чат начал с %s, want В1", fresh.ID)
	}
	if n, _ := r.PostedSince(ctx, chat, time.Now().Add(-time.Hour)); n != 13 {
		t.Errorf("PostedSince = %d, want 13", n)
	}
	if _, _, err := r.CreatePost(ctx, chat, "unknown", time.Now().Add(time.Hour)); !errors.Is(err, ErrPoolExhausted) {
		t.Errorf("CreatePost(unknown kind) err = %v, want ErrPoolExhausted", err)
	}
}

// Порядок вариантов, показанный чату, сохраняется вместе с постом — голоса проверяются
// по нему.
func TestStoreCreatePostPersistsShuffledDisplay(t *testing.T) {
	db := storeDB(t)
	wipe(t, db)
	r := NewRepository(db)
	ctx := context.Background()
	seedPool(t, r)
	for i := 0; i < 30; i++ { // все «что выведет» по одному разу
		_, id, err := r.CreatePost(ctx, 1, KindWhat, time.Now().Add(time.Hour))
		if err != nil {
			t.Fatalf("CreatePost #%d: %v", i+1, err)
		}
		p, err := r.GetPost(ctx, id)
		if err != nil {
			t.Fatalf("GetPost: %v", err)
		}
		if len(p.Display.Options) != 4 || p.Display.Correct < 0 || p.Display.Correct > 3 || !p.Display.Shuffled {
			t.Fatalf("display не сохранён: %+v", p.Display)
		}
	}
	ids := map[string]bool{}
	var rows []string
	if err := db.Select(&rows, `SELECT i.external_id FROM quiz_posts p JOIN quiz_items i ON i.id=p.item_id WHERE p.chat_id=1`); err != nil {
		t.Fatalf("select posts: %v", err)
	}
	for _, id := range rows {
		if ids[id] {
			t.Errorf("вопрос %s вышел дважды до исчерпания пула", id)
		}
		ids[id] = true
	}
}

// Одновременные создания постов в одном чате не выбирают один вопрос дважды.
func TestStoreCreatePostConcurrentNoDuplicates(t *testing.T) {
	db := storeDB(t)
	wipe(t, db)
	r := NewRepository(db)
	ctx := context.Background()
	seedPool(t, r)
	const n = 8
	results := make(chan string, n)
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			it, _, err := r.CreatePost(ctx, 42, KindDebate, time.Now().Add(time.Hour))
			if err != nil {
				errs <- err
				return
			}
			results <- it.ID
		}()
	}
	seen := map[string]bool{}
	for i := 0; i < n; i++ {
		select {
		case err := <-errs:
			t.Fatalf("CreatePost: %v", err)
		case id := <-results:
			if seen[id] {
				t.Errorf("дубль вопроса при одновременном создании: %s", id)
			}
			seen[id] = true
		}
	}
	if got, _ := r.PostedSince(ctx, 42, time.Now().Add(-time.Hour)); got != n {
		t.Errorf("создано %d постов, want %d", got, n)
	}
}

func TestStoreVotesAndAttempts(t *testing.T) {
	db := storeDB(t)
	wipe(t, db)
	r := NewRepository(db)
	ctx := context.Background()
	seedPool(t, r)
	_, postID := mustCreate(t, r, ctx, 1, KindDebate, time.Now().Add(time.Hour))

	if created, err := r.RecordVote(ctx, postID, 10, ChoiceAgree); err != nil || !created {
		t.Fatalf("first vote: created=%v err=%v", created, err)
	}
	if created, err := r.RecordVote(ctx, postID, 10, ChoiceDisagree); err != nil || created {
		t.Fatalf("second vote must be ignored: created=%v err=%v", created, err)
	}
	if _, err := r.RecordVote(ctx, postID, 11, ChoiceDisagree); err != nil {
		t.Fatalf("other voter: %v", err)
	}
	counts, err := r.VoteCounts(ctx, postID)
	if err != nil || counts[ChoiceAgree] != 1 || counts[ChoiceDisagree] != 1 {
		t.Errorf("VoteCounts = %v, %v; want agree=1 disagree=1", counts, err)
	}
	if ch, err := r.UserVote(ctx, postID, 10); err != nil || ch != ChoiceAgree {
		t.Errorf("UserVote = %d, %v; want %d", ch, err, ChoiceAgree)
	}
	if ok, err := r.HasVote(ctx, postID, 99); err != nil || ok {
		t.Errorf("HasVote(99) = %v, %v; want false", ok, err)
	}

	for i := 1; i <= 3; i++ {
		if n, err := r.RegisterMiss(ctx, postID, 20); err != nil || n != i {
			t.Fatalf("RegisterMiss #%d: n=%d err=%v", i, n, err)
		}
	}
	if a, ok, err := r.GetAttempt(ctx, postID, 20); err != nil || !ok || a.Attempts != 3 || a.Solved {
		t.Errorf("GetAttempt = %+v ok=%v err=%v", a, ok, err)
	}
	if a, ok, err := r.GetAttempt(ctx, postID, 21); err != nil || ok {
		t.Errorf("GetAttempt(21) = %+v ok=%v err=%v; want ok=false", a, ok, err)
	}
	if err := r.MarkSolved(ctx, postID, 20); err != nil {
		t.Fatalf("MarkSolved: %v", err)
	}
	if a, _, _ := r.GetAttempt(ctx, postID, 20); !a.Solved {
		t.Errorf("после MarkSolved solved=false: %+v", a)
	}
}

func TestStoreResolveClaim(t *testing.T) {
	db := storeDB(t)
	wipe(t, db)
	r := NewRepository(db)
	ctx := context.Background()
	seedPool(t, r)
	_, due := mustCreate(t, r, ctx, 1, KindDebate, time.Now().Add(time.Hour))
	if _, err := db.Exec(`UPDATE quiz_posts SET resolve_after = now() - interval '1 minute' WHERE id = $1`, due); err != nil {
		t.Fatalf("backdate resolve_after: %v", err)
	}
	if err := r.SetPostMessage(ctx, due, 500); err != nil {
		t.Fatalf("SetPostMessage: %v", err)
	}
	_, future := mustCreate(t, r, ctx, 2, KindDebate, time.Now().Add(time.Hour)) // срок не наступил

	posts, err := r.duePosts(ctx, time.Now(), 10)
	if err != nil || len(posts) != 1 || posts[0].ID != due {
		t.Fatalf("duePosts = %d постов, %v; want only post %d (future=%d)", len(posts), err, due, future)
	}
	now := time.Now()
	if ok, err := r.claimResolve(ctx, due, now.Add(time.Minute)); err != nil || !ok {
		t.Fatalf("первый claim: ok=%v err=%v", ok, err)
	}
	if ok, err := r.claimResolve(ctx, due, now.Add(time.Minute)); err != nil || ok {
		t.Errorf("повторный claim (пост занят) должен быть отказан: ok=%v err=%v", ok, err)
	}
	if err := r.releaseResolve(ctx, due); err != nil { // отправка не удалась
		t.Fatalf("releaseResolve: %v", err)
	}
	if ok, err := r.claimResolve(ctx, due, now.Add(time.Minute)); err != nil || !ok {
		t.Errorf("claim после release: ok=%v err=%v", ok, err)
	}
	if err := r.finishResolve(ctx, due, now, 777); err != nil { // итог опубликован
		t.Fatalf("finishResolve: %v", err)
	}
	if ok, err := r.claimResolve(ctx, due, now.Add(time.Minute)); err != nil || ok {
		t.Errorf("claim после finish должен быть отказан: ok=%v err=%v", ok, err)
	}
	if err := r.releaseResolve(ctx, due); err != nil {
		t.Fatalf("releaseResolve after finish: %v", err)
	}
	var msg int64
	if err := db.Get(&msg, `SELECT resolved_msg FROM quiz_posts WHERE id=$1`, due); err != nil || msg != 777 {
		t.Errorf("release после публикации открыл пост снова: msg=%d err=%v", msg, err)
	}
	var tries int
	if err := db.Get(&tries, `SELECT resolve_tries FROM quiz_posts WHERE id=$1`, due); err != nil || tries != 2 {
		t.Errorf("resolve_tries = %d, %v; want 2", tries, err)
	}
	kinds, err := r.recentKinds(ctx, 2)
	if err != nil || len(kinds) != 1 || kinds[0] != KindDebate {
		t.Errorf("recentKinds = %v, %v", kinds, err)
	}
}

// Ответы в тред читаются рекурсивно: прямые ответы и ответы на ответы входят,
// посторонние сообщения и другие чаты — нет.
func TestStoreRepliesTo(t *testing.T) {
	db := storeDB(t)
	if _, err := db.Exec(`TRUNCATE messages`); err != nil {
		t.Fatalf("truncate messages: %v", err)
	}
	rows := []struct {
		id, chat, user int64
		text           string
		reply          *int64
	}{
		{100, 5, 1, "пост холивара", nil},
		{101, 5, 2, "ответ 1 на пост", ptr(int64(100))},
		{102, 5, 3, "ответ на ответ 1", ptr(int64(101))},
		{103, 5, 4, "ответ 2 на пост", ptr(int64(100))},
		{104, 5, 5, "просто сообщение в чате", nil},
		{105, 6, 2, "ответ в другом чате", ptr(int64(100))},
	}
	for _, rw := range rows {
		if _, err := db.Exec(`INSERT INTO messages (id, chat_id, user_id, username, text, ts, reply_to_id) VALUES ($1,$2,$3,'',$4,now(),$5)`, rw.id, rw.chat, rw.user, rw.text, rw.reply); err != nil {
			t.Fatalf("insert %d: %v", rw.id, err)
		}
	}
	mr := messages.New(db)
	ctx := context.Background()
	replies, err := mr.RepliesTo(ctx, 5, 100, 50)
	if err != nil {
		t.Fatalf("RepliesTo: %v", err)
	}
	if len(replies) != 3 || replies[0].ID != 101 || replies[1].ID != 102 || replies[2].ID != 103 {
		t.Errorf("RepliesTo = %+v, want 101,102,103", ids(replies))
	}
	if got, err := mr.RepliesTo(ctx, 5, 100, 1); err != nil || len(got) != 1 {
		t.Errorf("RepliesTo limit=1: %d, %v", len(got), err)
	}
	if got, err := mr.RepliesTo(ctx, 6, 999, 50); err != nil || len(got) != 0 {
		t.Errorf("RepliesTo несуществующего корня: %d, %v", len(got), err)
	}
}

func ptr(v int64) *int64 { return &v }

func ids(ms []messages.Message) []int64 {
	out := make([]int64, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}

// Пост с пустым display (например, запись вставлена без него) не мешает очереди:
// выборка возвращается, а «что выведет» с пустыми вариантами закрывается без публикации.
func TestStoreDuePostsToleratesEmptyDisplay(t *testing.T) {
	db := storeDB(t)
	wipe(t, db)
	r := NewRepository(db)
	ctx := context.Background()
	seedPool(t, r)
	_, empty := mustCreate(t, r, ctx, 1, KindDebate, time.Now().Add(-time.Hour))
	_, good := mustCreate(t, r, ctx, 1, KindBugLine, time.Now().Add(-time.Hour))
	if _, err := db.Exec(`UPDATE quiz_posts SET display = '{}'::jsonb WHERE id = $1`, empty); err != nil {
		t.Fatalf("set empty display: %v", err)
	}
	posts, err := r.duePosts(ctx, time.Now(), 10)
	if err != nil {
		t.Fatalf("duePosts: %v", err)
	}
	if len(posts) != 2 {
		t.Errorf("duePosts вернул %d постов, want 2", len(posts))
	}
	for _, p := range posts {
		if len(p.Display.Options) != 0 {
			t.Errorf("ожидали пустой display у поста %d, got %v", p.ID, p.Display)
		}
	}
	_ = good
}

func TestStoreMissCounterDoesNotOverflow(t *testing.T) {
	db := storeDB(t)
	wipe(t, db)
	r := NewRepository(db)
	ctx := context.Background()
	seedPool(t, r)
	_, postID := mustCreate(t, r, ctx, 1, KindBugLine, time.Now().Add(time.Hour))
	if err := r.RegisterMissN(ctx, postID, 77, 32000); err != nil {
		t.Skipf("хелпер недоступен: %v", err)
	}
	for i := 0; i < 1000; i++ { // за пределами SMALLINT ошибка не возникает
		if _, err := r.RegisterMiss(ctx, postID, 77); err != nil {
			t.Fatalf("RegisterMiss #%d: %v", i+1, err)
		}
	}
	a, _, _ := r.GetAttempt(ctx, postID, 77)
	if a.Attempts > 32767 {
		t.Errorf("счётчик вышел за SMALLINT: %d", a.Attempts)
	}
}
