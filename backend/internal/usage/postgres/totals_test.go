package postgres_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/usage"
)

func insertUsage(t *testing.T, pool *pgxpool.Pool, userID int, at time.Time, via, outcome string, yen float64) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `INSERT INTO question_logs (user_id, asked_at, question, outcome, via, cost_yen)
		VALUES ($1, $2, 'ひみつの質問', $3, $4, $5)`, userID, at, outcome, via, yen)
	if err != nil {
		t.Fatal(err)
	}
}

func at(month time.Month, day, hour, minute int) time.Time {
	return time.Date(2026, month, day, hour, minute, 0, 0, japan)
}

// T-391: 利用の合計は、今日の値と上限、直近 30 日の日ごとの行（日本時間）を返す。記録のない日は 0（docs/adr/0051-role-pages.md）
func TestTotalsCoverTodayAndTheLastThirtyDays(t *testing.T) {
	pool := dbtest.New(t)
	first, second := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := at(12, 22, 12, 0)
	ledger := newLedger(pool, usage.Limits{QuestionsPerDay: 100, YenPerDay: 300}, &now)

	insertUsage(t, pool, first, at(12, 22, 0, 0), "chat", "answered", 1.5) // 今日の最初の時刻
	insertUsage(t, pool, second, at(12, 22, 9, 0), "guide", "answered", 0)
	insertUsage(t, pool, first, at(12, 21, 23, 59), "chat", "answered", 2)  // きのうの最後
	insertUsage(t, pool, first, at(11, 23, 0, 0), "chat", "answered", 4)    // 30 日のうち、いちばん古い日
	insertUsage(t, pool, first, at(11, 22, 23, 59), "chat", "answered", 8)  // その前の日は、入らない
	insertUsage(t, pool, second, at(11, 22, 12, 0), "guide", "answered", 0) // 同じく、入らない

	got, err := ledger.Totals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := (usage.Today{CostYen: 1.5, CostLimitYen: 300, GuideAnswers: 1, GuideLimit: usage.DefaultGuideAnswersOverallPerDay}); got.Today != want {
		t.Errorf("今日: 得た %+v、期待 %+v", got.Today, want)
	}
	if len(got.Days) != 30 {
		t.Fatalf("日ごとの行は 30 行のはず: %d 行", len(got.Days))
	}
	for i, day := range got.Days { // 古い日から、今日まで
		if want := at(11, 23, 0, 0).AddDate(0, 0, i); !day.Date.Equal(want) {
			t.Fatalf("%d 行目の日: 得た %v、期待 %v", i, day.Date, want)
		}
	}
	oldest, yesterday, today := got.Days[0], got.Days[28], got.Days[29]
	if oldest.CostYen != 4 || oldest.Answered != 1 || yesterday.CostYen != 2 || yesterday.Answered != 1 {
		t.Errorf("日の区切りが違います: いちばん古い日 %+v、きのう %+v", oldest, yesterday)
	}
	if today.CostYen != 1.5 || today.Answered != 1 || today.GuideAnswers != 1 || today.Users != 2 {
		t.Errorf("今日の行: %+v", today)
	}
	empty := got.Days[1]
	empty.Date = time.Time{}
	if empty != (usage.Day{}) {
		t.Errorf("記録のない日は、全部 0 のはず: %+v", got.Days[1])
	}
}

// T-392: 日ごとの行は、使った人の数、文章の質問の数（答えた・聞き返しと案内・断った・失敗）、ガイドの答えの数、AI の費用。
// 人ごとの値・メールアドレス・質問の文は入らない
func TestDayTotalsSplitQuestionsByOutcome(t *testing.T) {
	pool := dbtest.New(t)
	first, second, third := addUser(t, pool, "secret-a@example.com"), addUser(t, pool, "secret-b@example.com"), addUser(t, pool, "secret-c@example.com")
	now := at(12, 22, 12, 0)
	ledger := newLedger(pool, usage.Limits{QuestionsPerDay: 100, YenPerDay: 300}, &now)

	rows := []struct {
		user         int
		via, outcome string
		yen          float64
	}{
		{first, "chat", "answered", 1}, {first, "chat", "answered", 1},
		{second, "chat", "clarify", 0.5}, {second, "chat", "guided", 0.5},
		{first, "chat", "refused_no_data", 0}, {first, "chat", "refused_out_of_scope", 0},
		{second, "chat", "refused_invalid", 0}, {second, "chat", "refused_limit", 0},
		{first, "chat", "error", 3},
		{third, "guide", "answered", 0}, {third, "guide", "refused_out_of_scope", 0}, // ガイドは、結果によらず、ガイドの答えに数える
	}
	for _, row := range rows {
		insertUsage(t, pool, row.user, at(12, 22, 10, 0), row.via, row.outcome, row.yen)
	}

	got, err := ledger.Totals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	today := got.Days[len(got.Days)-1]
	want := usage.Day{Date: today.Date, Users: 3, Answered: 2, Clarified: 2, Refused: 4, Failed: 1, GuideAnswers: 2, CostYen: 6}
	if today != want {
		t.Errorf("得た %+v\n期待 %+v", today, want)
	}
	if text := fmt.Sprintf("%+v", got); strings.Contains(text, "secret-") || strings.Contains(text, "ひみつ") {
		t.Errorf("メールアドレスか質問の文が入っています: %s", text)
	}
}
