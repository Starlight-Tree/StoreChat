package usage_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/domain/usage"
)

// 質問の記録の保存期間（docs/adr/0026-question-log-retention.md）

var retentionBase = time.Date(2026, 12, 12, 12, 0, 0, 0, japan)

func insertLog(t *testing.T, pool *pgxpool.Pool, userID int, at time.Time, question string) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		"INSERT INTO question_logs (user_id, asked_at, question, outcome) VALUES ($1, $2, $3, 'answered')", userID, at, question)
	if err != nil {
		t.Fatal(err)
	}
}

func questions(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT question FROM question_logs ORDER BY asked_at, log_id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := []string{}
	for rows.Next() {
		var question string
		if err := rows.Scan(&question); err != nil {
			t.Fatal(err)
		}
		found = append(found, question)
	}
	return found
}

// T-162
func TestOldQuestionLogsAreDeleted(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := retentionBase
	ledger := newLedger(pool, usage.DefaultLimits(), &now)

	insertLog(t, pool, user, retentionBase.AddDate(0, 0, -91), "91 日前")
	insertLog(t, pool, user, retentionBase.Add(-90*24*time.Hour-time.Minute), "90 日と 1 分前")
	insertLog(t, pool, user, retentionBase.Add(-90*24*time.Hour+time.Minute), "90 日より 1 分あと")
	insertLog(t, pool, user, retentionBase.AddDate(0, 0, -1), "昨日")

	deleted, err := ledger.Purge(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 2 {
		t.Errorf("消した数: %d（2 のはず）", deleted)
	}
	if got, want := questions(t, pool), []string{"90 日より 1 分あと", "昨日"}; !reflect.DeepEqual(got, want) {
		t.Errorf("残った記録\n得た: %v\n期待: %v", got, want)
	}
}

// T-163: 質問を記録するときに消す。前に消してから 1 日以上たったときだけ
func TestQuestionLogsArePurgedAtMostDaily(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := retentionBase
	ledger := newLedger(pool, usage.DefaultLimits(), &now)
	has := func(question string) bool {
		for _, found := range questions(t, pool) {
			if found == question {
				return true
			}
		}
		return false
	}

	begin(t, ledger, user) // 最初の記録で消す（まだ消すものはない）
	insertLog(t, pool, user, retentionBase.AddDate(0, 0, -100), "古い")

	now = retentionBase.Add(23 * time.Hour)
	begin(t, ledger, user)
	if !has("古い") {
		t.Error("前に消してから 1 日たたないうちに、また消しました")
	}

	now = retentionBase.Add(24*time.Hour + time.Minute)
	begin(t, ledger, user)
	if has("古い") {
		t.Error("前に消してから 1 日たったのに、消していません")
	}

	// ガイドの答えを記録するときも、同じように消す
	insertLog(t, pool, user, retentionBase.AddDate(0, 0, -100), "古い 2")
	now = retentionBase.Add(48*time.Hour + 2*time.Minute)
	if _, err := ledger.RecordGuide(context.Background(), user, "ガイド", "answered"); err != nil {
		t.Fatal(err)
	}
	if has("古い 2") {
		t.Error("ガイドの記録のときに、消していません")
	}
}

// T-163: 消すのに失敗しても、質問は記録できる
func TestFailedPurgeDoesNotStopRecording(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	ctx := context.Background()
	// 消す文が、必ず失敗するようにする
	_, err := pool.Exec(ctx, `CREATE FUNCTION refuse_delete() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN RAISE EXCEPTION 'テストのため、消せない'; END $$;
		CREATE TRIGGER refuse_delete BEFORE DELETE ON question_logs FOR EACH STATEMENT EXECUTE FUNCTION refuse_delete();`)
	if err != nil {
		t.Fatal(err)
	}
	now := retentionBase
	ledger := newLedger(pool, usage.DefaultLimits(), &now)

	if _, err := ledger.Purge(ctx); err == nil {
		t.Fatal("消す文は、失敗するはずです（テストの準備の誤り）")
	}
	if _, err := ledger.Begin(ctx, user, "質問"); err != nil {
		t.Errorf("消すのに失敗しても、質問は記録できるはずです: %v", err)
	}
	now = now.Add(25 * time.Hour)
	if _, err := ledger.RecordGuide(ctx, user, "ガイド", "answered"); err != nil {
		t.Errorf("消すのに失敗しても、ガイドの答えは記録できるはずです: %v", err)
	}
	if got := len(questions(t, pool)); got != 2 {
		t.Errorf("記録の数: %d（2 のはず）", got)
	}
}

// insertUser は、入り方・役割・最後のログインの時刻を決めて、users に 1 行足す。店長は、店舗 1 の担当にする。
func insertUser(t *testing.T, pool *pgxpool.Pool, email, signIn, role string, lastLogin time.Time) int {
	t.Helper()
	var storeID *int
	if role == "manager" {
		one := 1
		storeID = &one
	}
	var id int
	err := pool.QueryRow(context.Background(),
		"INSERT INTO users (email, sign_in, role, store_id, last_login_at) VALUES ($1, $2, $3, $4, $5) RETURNING user_id",
		email, signIn, role, storeID, lastLogin).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func userEmails(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT email FROM users ORDER BY email")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := []string{}
	for rows.Next() {
		var email string
		if err := rows.Scan(&email); err != nil {
			t.Fatal(err)
		}
		found = append(found, email)
	}
	return found
}

// T-191: Google で入った本部のユーザーのうち、最後のログインから 90 日たち、質問の記録がない行だけが消える。
// 店長とテストアカウントは消えない（docs/adr/0030-open-google-login.md）
func TestStaleGoogleUsersArePurged(t *testing.T) {
	pool := dbtest.WithFixture(t)
	now := retentionBase
	ledger := newLedger(pool, usage.DefaultLimits(), &now)
	stale := retentionBase.AddDate(0, 0, -91)

	insertUser(t, pool, "stale@example.com", "google", "hq", stale)
	insertUser(t, pool, "just-over@example.com", "google", "hq", retentionBase.Add(-90*24*time.Hour-time.Minute))
	insertUser(t, pool, "just-under@example.com", "google", "hq", retentionBase.Add(-90*24*time.Hour+time.Minute))
	insertUser(t, pool, "recent@example.com", "google", "hq", retentionBase.AddDate(0, 0, -1))
	// 質問の記録が残っている行は消さない
	asked := insertUser(t, pool, "asked-recently@example.com", "google", "hq", stale)
	insertLog(t, pool, asked, retentionBase.AddDate(0, 0, -1), "昨日の質問")
	// 記録も 90 日より前なら、記録を消したあとに、行も消す
	askedLongAgo := insertUser(t, pool, "asked-long-ago@example.com", "google", "hq", stale)
	insertLog(t, pool, askedLongAgo, retentionBase.AddDate(0, 0, -100), "100 日前の質問")
	// 店長とテストアカウントは、何日ログインしなくても消さない
	insertUser(t, pool, "manager@example.com", "google", "manager", stale)
	insertUser(t, pool, "test-account@example.com", "password", "hq", stale)

	if _, err := ledger.Purge(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := userEmails(t, pool)
	want := []string{"asked-recently@example.com", "just-under@example.com", "manager@example.com",
		"recent@example.com", "test-account@example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("残ったユーザー\n得た: %v\n期待: %v", got, want)
	}
}
