package http_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
	analyticshttp "storechat/internal/analytics/http"
	"storechat/internal/auth"
	authhttp "storechat/internal/auth/http"
	"storechat/internal/chat"
	chathttp "storechat/internal/chat/http"
	"storechat/internal/forecast"
	forecasthttp "storechat/internal/forecast/http"
	httpapi "storechat/internal/http"
	"storechat/internal/usage"
	usagehttp "storechat/internal/usage/http"
)

// fake は、入口が使う部品の代わり。どの操作が、どの context と利用者で呼ばれたかを残す。
type fake struct {
	store  *access.Store // 店長なら、担当の店舗
	cookie auth.Identity // セッション Cookie の人
	fail   error         // 部品が返す失敗
	panics bool          // 部品の中で落ちる

	monthly      analytics.MonthlyReport // 集計のページの部品が返す結果
	monthlyMonth *time.Time              // 集計のページの部品に渡された月と店舗
	monthlyStore *int

	totals usage.Totals // 利用の合計の部品が返す結果

	outlook      analytics.OutlookReport // 欠品の見込みの部品が返す結果と失敗
	outlookErr   error
	outlookStore *int // 欠品の見込みの部品に渡された店舗

	reorder      analytics.ReorderReport // 発注点の部品が返す結果と失敗
	reorderErr   error
	reorderStore *int                  // 発注点の部品に渡された店舗
	events       analytics.EventReport // 行事の発注の期限の部品が返す結果と失敗
	eventsErr    error
	eventsStore  *int // 行事の発注の期限の部品に渡された店舗

	trend     analytics.StockTrend // 在庫の推移の部品が返す結果と失敗
	trendErr  error
	change    analytics.SalesChange        // 売上が動いた理由の部品が返す結果
	risks     analytics.StockoutRiskReport // 欠品リスクが高い組の部品が返す結果
	trendPair [2]int                       // 在庫の推移の部品に渡された店舗と商品

	storeTrends        []analytics.StockTrend // 店舗ごとの在庫の推移の部品が返す結果と失敗
	storeTrendsErr     error
	storeTrendsProduct int // 店舗ごとの在庫の推移の部品に渡された商品

	paper        chat.Paper // A3 のレポートの部品が返す紙と失敗
	paperErr     error
	paperRequest chat.PaperRequest // A3 のレポートの部品に渡された求め
	printed      *chat.Paper       // PDF にした紙

	answer     *chat.Reply // 質問の部品が返す答え。nil なら、結果のない答え
	explored   chat.Reply  // 調べる部品が返す答えと失敗
	exploreErr error
	exploredIn string // 調べる部品に渡された会話と番号
	exploredID int64
	saved      []byte // 会話の履歴に残した答えと、その番号
	savedID    int64

	reviewers    string              // 採用できる人のメールアドレス
	explorations []usage.Exploration // 調べた質問の部品が返すもの
	reviewErr    error               // 採用・使わない・戻すの失敗
	reviewed     []string            // 部品に渡された、操作・番号・SQL・人

	stores map[string]*int // 操作の名前 → 呼ばれた context で絞られる店舗
	users  map[string]int  // 操作の名前 → 渡された利用者の番号
}

func newFake() *fake {
	return &fake{stores: map[string]*int{}, users: map[string]int{}, cookie: auth.Identity{Email: "a@example.com", SignIn: auth.SignInGoogle}}
}

func (f *fake) call(ctx context.Context, name string) error {
	if f.panics {
		panic("部品の中で落ちた")
	}
	f.stores[name] = access.StoreID(ctx)
	return f.fail
}

// server は、本物の入口と組み立てに、にせの部品を渡したもの。
func (f *fake) server() http.Handler { return httpapi.New(f.options()) }

func (f *fake) options() httpapi.Options {
	reviewers, err := access.ParseReviewers(f.reviewers)
	if err != nil {
		panic(err)
	}
	return httpapi.Options{
		Auth:      authhttp.New(f, f, 0, reviewers),
		Analytics: analyticshttp.New(f),
		Forecast:  forecasthttp.New(f),
		Chat:      chathttp.New(f, f, f, f),
		Usage:     usagehttp.New(f),
		Users:     f,
		Platform:  f,
		Reviewers: reviewers,
	}
}

// send は、ログインした人として、要求を 1 つ送る。
func send(handler http.Handler, method, target, body string, header ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer cookie")
	for i := 0; i+1 < len(header); i += 2 {
		request.Header.Set(header[i], header[i+1])
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

const userID = 7

// ログインの部品
func (f *fake) UserOf(context.Context, string) (int, string, error) {
	return userID, auth.SignInGoogle, nil
}
func (f *fake) StoreOf(context.Context, int) (*access.Store, error)   { return f.store, nil }
func (f *fake) Register(context.Context, string) (string, error)      { return auth.SignInGoogle, nil }
func (f *fake) RecordLogin(context.Context, string) error             { return nil }
func (f *fake) DisplayNameOf(context.Context, string) (string, error) { return "a", nil }
func (f *fake) RoleOf(context.Context, string) (string, error) {
	if f.store != nil {
		return access.RoleManager, nil
	}
	return access.RoleHQ, nil
}
func (f *fake) SetDisplayName(ctx context.Context, user int, _ string) error {
	f.users["display name"] = user
	return f.call(ctx, "display name")
}
func (f *fake) VerifyCookie(context.Context, string) (auth.Identity, error) { return f.cookie, nil }
func (f *fake) Verify(context.Context, string) (auth.Identity, error) {
	return auth.Identity{Email: "a@example.com", SignIn: auth.SignInGoogle}, f.fail
}
func (f *fake) SessionCookie(context.Context, string) (string, time.Time, error) {
	return "cookie", time.Unix(0, 0).UTC(), nil
}

// 集計の部品
func (f *fake) Total(ctx context.Context, _ analytics.Query) (analytics.Result, error) {
	return analytics.Result{}, f.call(ctx, "sales")
}
func (f *fake) Rank(ctx context.Context, _ analytics.RankingQuery) (analytics.Ranking, error) {
	return analytics.Ranking{}, f.call(ctx, "ranking")
}
func (f *fake) Inventory(ctx context.Context, _ *time.Time) (analytics.InventoryReport, error) {
	return analytics.InventoryReport{}, f.call(ctx, "inventory")
}
func (f *fake) Stockouts(ctx context.Context, _ *time.Time) (analytics.StockoutReport, error) {
	return analytics.StockoutReport{}, f.call(ctx, "stockouts")
}
func (f *fake) Spend(ctx context.Context, _ *time.Time) (analytics.SpendReport, error) {
	return analytics.SpendReport{}, f.call(ctx, "spend")
}
func (f *fake) Repeat(ctx context.Context, _ *time.Time) (analytics.RepeatReport, error) {
	return analytics.RepeatReport{}, f.call(ctx, "repeat")
}
func (f *fake) MonthlyReport(ctx context.Context, month *time.Time, store *int) (analytics.MonthlyReport, error) {
	f.monthlyMonth, f.monthlyStore = month, store
	return f.monthly, f.call(ctx, "monthly")
}
func (f *fake) Catalog(ctx context.Context) (analytics.Catalog, error) {
	return analytics.Catalog{}, f.call(ctx, "catalog")
}

// 予測の部品
func (f *fake) Get(ctx context.Context, _ forecast.Query) (forecast.Forecast, error) {
	return forecast.Forecast{}, f.call(ctx, "forecast")
}
func (f *fake) Summary(ctx context.Context) (forecast.Summary, error) {
	return forecast.Summary{}, f.call(ctx, "accuracy")
}

// 質問・ガイド・会話の部品
func (f *fake) AnswerIn(ctx context.Context, user int, _, _ string) (chat.Reply, error) {
	f.users["chat"] = user
	if f.answer != nil {
		return *f.answer, f.call(ctx, "chat")
	}
	return chat.Reply{Outcome: chat.Answered, Message: "答え"}, f.call(ctx, "chat")
}
func (f *fake) Guide(ctx context.Context, user int, _ string, _ chat.GuideRequest) (chat.Reply, error) {
	f.users["guide"] = user
	return chat.Reply{Outcome: chat.Answered, Message: "答え"}, f.call(ctx, "guide")
}
func (f *fake) Conversations(ctx context.Context, user int) ([]usage.ConversationSummary, error) {
	f.users["conversations"] = user
	return nil, f.call(ctx, "conversations")
}
func (f *fake) Conversation(ctx context.Context, user int, _ string) ([]usage.Exchange, error) {
	f.users["conversation"] = user
	return nil, f.call(ctx, "conversation")
}
func (f *fake) DeleteConversation(ctx context.Context, user int, _ string) (bool, error) {
	f.users["delete conversation"] = user
	return true, f.call(ctx, "delete conversation")
}
func (f *fake) Paper(ctx context.Context, user int, request chat.PaperRequest) (chat.Paper, error) {
	f.users["paper"] = user
	f.paperRequest = request
	if err := f.call(ctx, "paper"); err != nil {
		return chat.Paper{}, err
	}
	return f.paper, f.paperErr
}
func (f *fake) PrintPaper(paper chat.Paper) ([]byte, error) {
	f.printed = &paper
	return []byte("%PDF-1.4 にせの PDF"), nil
}
func (f *fake) Outlook(ctx context.Context, store *int) (analytics.OutlookReport, error) {
	f.outlookStore = store
	if err := f.call(ctx, "outlook"); err != nil {
		return analytics.OutlookReport{}, err
	}
	return f.outlook, f.outlookErr
}
func (f *fake) ReorderPoints(ctx context.Context, store *int) (analytics.ReorderReport, error) {
	f.reorderStore = store
	if err := f.call(ctx, "reorder"); err != nil {
		return analytics.ReorderReport{}, err
	}
	return f.reorder, f.reorderErr
}
func (f *fake) EventDeadlines(ctx context.Context, store *int) (analytics.EventReport, error) {
	f.eventsStore = store
	if err := f.call(ctx, "events"); err != nil {
		return analytics.EventReport{}, err
	}
	return f.events, f.eventsErr
}
func (f *fake) SalesChange(ctx context.Context, _ analytics.ChangeQuery) (analytics.SalesChange, error) {
	return f.change, f.call(ctx, "change")
}
func (f *fake) StockoutRisks(ctx context.Context, _ *int) (analytics.StockoutRiskReport, error) {
	return f.risks, f.call(ctx, "risks")
}
func (f *fake) StockTrend(ctx context.Context, store, product int) (analytics.StockTrend, error) {
	f.trendPair = [2]int{store, product}
	if err := f.call(ctx, "trend"); err != nil {
		return analytics.StockTrend{}, err
	}
	return f.trend, f.trendErr
}
func (f *fake) StoreTrends(ctx context.Context, product int) ([]analytics.StockTrend, error) {
	f.storeTrendsProduct = product
	if err := f.call(ctx, "store-trends"); err != nil {
		return nil, err
	}
	return f.storeTrends, f.storeTrendsErr
}

func (f *fake) Totals(ctx context.Context) (usage.Totals, error) {
	return f.totals, f.call(ctx, "usage")
}

func (f *fake) SaveSteps(context.Context, int64, []byte) error { return nil }
func (f *fake) SaveReply(_ context.Context, id int64, reply []byte) error {
	f.savedID, f.saved = id, reply
	return nil
}

func (f *fake) Explore(ctx context.Context, user int, conversation string, id int64) (chat.Reply, error) {
	f.users["Explore"], f.exploredIn, f.exploredID = user, conversation, id
	if f.exploreErr != nil {
		return chat.Reply{}, f.exploreErr
	}
	return f.explored, f.call(ctx, "Explore")
}

// 調べた質問の部品（docs/adr/0075-adopted-queries.md）
func (f *fake) Explorations(ctx context.Context) ([]usage.Exploration, error) {
	return f.explorations, f.call(ctx, "explorations")
}
func (f *fake) Exploration(_ context.Context, id int64) (usage.Exploration, error) {
	for _, one := range f.explorations {
		if one.ID == id {
			return one, nil
		}
	}
	return usage.Exploration{}, usage.ErrNoQuestion
}
func (f *fake) Adopt(_ context.Context, id int64, sql string, reviewer int) error {
	f.reviewed = append(f.reviewed, fmt.Sprint("adopt ", id, " ", sql, " ", reviewer))
	return f.reviewErr
}
func (f *fake) Reject(_ context.Context, id int64) error {
	f.reviewed = append(f.reviewed, fmt.Sprint("reject ", id))
	return f.reviewErr
}
func (f *fake) Reopen(_ context.Context, id int64) error {
	f.reviewed = append(f.reviewed, fmt.Sprint("reopen ", id))
	return f.reviewErr
}
