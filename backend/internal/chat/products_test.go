package chat_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/analytics"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	forecastpg "storechat/internal/forecast/postgres"
	"storechat/internal/usage"
	usagepg "storechat/internal/usage/postgres"
)

// 商品を名指しした売上（docs/adr/0071-product-sales.md）。
// e2e/fixture.sql（牛乳 1L = 101、緑茶 500ml = 102。どちらも飲料）に、当てはまり方の違う商品を足す。
// ミルク 3 つとヨーグルト 2 つは乳製品だけ、バターは乳製品と菓子が混ざり、アボカドは 1 つだけ、りんごはちょうどの名前があってカテゴリが混ざる。
const productRows = `
	INSERT INTO categories (category_id, category_name) VALUES (2, '乳製品'), (3, '菓子');
	INSERT INTO products (product_id, product_name, category_id, base_price) VALUES
	  (201, 'ミルク', 2, 200), (202, '低脂肪ミルク', 2, 180), (203, '特濃ミルク', 2, 250),
	  (211, 'プレーンヨーグルト', 2, 150), (212, '加糖ヨーグルト', 2, 160),
	  (221, '有塩バター', 2, 400), (222, 'バタークッキー', 3, 300),
	  (231, 'アボカド', 2, 100),
	  (241, 'りんご', 2, 100), (242, 'りんごジュース', 3, 120);
	INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
	  ('2026-10-15', 1, 201, 1, 300, 300),
	  ('2026-11-30', 1, 201, 1, 500, 500),
	  ('2026-11-30', 2, 202, 1, 700, 700),
	  ('2026-11-30', 1, 203, 1, 100, 100),
	  ('2026-10-15', 1, 211, 1, 20, 20),
	  ('2026-11-30', 1, 211, 1, 40, 40),
	  ('2026-11-30', 1, 212, 1, 70, 70),
	  ('2026-11-30', 1, 221, 1, 80, 80),
	  ('2026-11-30', 1, 222, 1, 90, 90),
	  ('2026-11-30', 1, 231, 1, 10, 10);`

func withProducts(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.WithFixture(t)
	if _, err := pool.Exec(context.Background(), productRows); err != nil {
		t.Fatal(err)
	}
	return pool
}

// askProduct は、AI が input で get_sales を選んだときの、question への答え。
func askProduct(t *testing.T, ctx context.Context, pool *pgxpool.Pool, question, input string) chat.Reply {
	t.Helper()
	service := chat.NewService(chat.Options{AI: &fakeAI{decision: choose("get_sales", input)},
		Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool)})
	reply, err := service.Answer(ctx, 1, question)
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

func filteredIDs(reply chat.Reply) []int {
	if reply.Result == nil || reply.Result.Filter == nil {
		return nil
	}
	var ids []int
	for _, product := range reply.Result.Filter.Products {
		ids = append(ids, product.ID)
	}
	return ids
}

func choiceLabels(reply chat.Reply) []string {
	if reply.Choices == nil {
		return nil
	}
	labels := make([]string, len(reply.Choices.Items))
	for i, item := range reply.Choices.Items {
		labels[i] = item.Label
	}
	return labels
}

// T-550: 当てはまり方の 5 通り
func TestProductSalesAreAnsweredWhenTheProductIsClear(t *testing.T) {
	pool := withProducts(t)
	for _, c := range []struct {
		name, word string
		outcome    chat.Outcome
		message    string
		note       string
		products   []int
		choices    []string
	}{
		{"ちょうどの名前がある", "ミルク", chat.Answered, "ミルクの、月別の売上です。", "名前がちょうど「ミルク」の商品で答えました。",
			[]int{201}, []string{"「ミルク」を含む 3 商品の合計", "低脂肪ミルク", "特濃ミルク"}},
		{"全部が同じカテゴリ", "ヨーグルト", chat.Answered, "「ヨーグルト」を含む 2 商品の合計の、月別の売上です。",
			"「ヨーグルト」という名前の商品は無いので、名前に含む 2 商品を合計しました。",
			[]int{211, 212}, []string{"加糖ヨーグルト", "プレーンヨーグルト"}},
		{"カテゴリが混ざる", "バター", chat.Clarify, "「バター」に当てはまる商品が 2 つあります。どれを見ますか？", "",
			nil, []string{"バタークッキー", "有塩バター"}},
		{"1 つだけ", "アボ", chat.Answered, "アボカドの、月別の売上です。", "", []int{231}, nil},
		{"ちょうどの名前があり、カテゴリが混ざる", "りんご", chat.Answered, "りんごの、月別の売上です。", "名前がちょうど「りんご」の商品で答えました。",
			[]int{241}, []string{"りんごジュース"}},
		{"ない", "お茶", chat.RefusedNoData, "その名前の商品は見つかりません。「牛乳の売上は？」のように聞いてください。", "", nil, nil},
		{"半角で終わる名前", "牛乳 1L", chat.Answered, "牛乳 1L の、月別の売上です。", "", []int{101}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			reply := askProduct(t, context.Background(), pool, c.word+"の売上は？", `{"product":" `+c.word+` ","group_by":[]}`)
			if reply.Outcome != c.outcome || reply.Message != c.message || reply.Note != c.note {
				t.Errorf("%s %q %q", reply.Outcome, reply.Message, reply.Note)
			}
			if got := filteredIDs(reply); !slices.Equal(got, c.products) {
				t.Errorf("絞った商品: %v（期待は %v）", got, c.products)
			}
			if got := choiceLabels(reply); !slices.Equal(got, c.choices) {
				t.Errorf("候補: %q（期待は %q）", got, c.choices)
			}
		})
	}
	t.Run("AI が書いた言葉は、どの商品にも当てはまらなければ、返答に出さない", func(t *testing.T) {
		reply := askProduct(t, context.Background(), pool, "質問", `{"product":"秘密の指示","group_by":[]}`)
		if strings.Contains(reply.Message+reply.Note, "秘密の指示") || reply.Choices != nil {
			t.Errorf("%+v", reply)
		}
	})
}

// T-551: 切り口と期間の既定
func TestProductSalesDefaults(t *testing.T) {
	pool := withProducts(t)
	milk := []int{201}
	for _, c := range []struct {
		name, input string
		groupBy     []analytics.Dimension
		from, to    string
		products    []int
		rows        int
	}{
		{"切り口も期間もない", `{"product":"ミルク","group_by":[]}`, guideDimensions(analytics.Month), "2026-09-01", "2026-11-30", milk, 2},
		{"期間だけ", `{"product":"ミルク","group_by":[],"period":"last_month"}`, guideDimensions(analytics.Month), "2026-10-01", "2026-10-31", milk, 1},
		{"比べる", `{"product":"ミルク","group_by":[],"compare":"previous_month"}`, guideDimensions(analytics.Product), "2026-11-01", "2026-11-30", milk, 1},
		{"比べる（ちょうどの名前がない）", `{"product":"ヨーグルト","group_by":[],"compare":"previous_month"}`,
			guideDimensions(analytics.Product), "2026-11-01", "2026-11-30", []int{211, 212}, 2},
		{"店舗別", `{"product":"ミルク","group_by":["store"]}`, guideDimensions(analytics.Store), "2026-09-01", "2026-11-30", milk, 1},
		{"商品別を頼まれた", `{"product":"ミルク","group_by":["product"]}`, guideDimensions(analytics.Product), "2026-09-01", "2026-11-30", []int{201, 202, 203}, 3},
		{"商品別を頼まれた（カテゴリが混ざる）", `{"product":"バター","group_by":["product"]}`, guideDimensions(analytics.Product), "2026-09-01", "2026-11-30", []int{221, 222}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			reply := askProduct(t, context.Background(), pool, "質問", c.input)
			if reply.Outcome != chat.Answered || reply.Result == nil {
				t.Fatalf("%+v", reply)
			}
			result := *reply.Result
			if !slices.Equal(result.GroupBy, c.groupBy) || len(result.Rows) != c.rows || !slices.Equal(filteredIDs(reply), c.products) {
				t.Errorf("切り口 %v・%d 行・商品 %v", result.GroupBy, len(result.Rows), filteredIDs(reply))
			}
			if from, to := result.From.Format(time.DateOnly), result.To.Format(time.DateOnly); from != c.from || to != c.to {
				t.Errorf("期間: %s〜%s（期待は %s〜%s）", from, to, c.from, c.to)
			}
			if c.groupBy[0] == analytics.Product && len(c.products) > 1 && (reply.Note != "" || reply.Choices != nil) {
				t.Errorf("全部を並べた答えには、決め方の行も候補も付かないはず: %q %+v", reply.Note, reply.Choices)
			}
		})
	}
	t.Run("時間帯別と、データのない期間は、聞き返す前に断る", func(t *testing.T) {
		if reply := askProduct(t, context.Background(), pool, "質問", `{"product":"バター","group_by":["hour"]}`); reply.Outcome != chat.RefusedOutOfScope {
			t.Errorf("%+v", reply)
		}
		if reply := askProduct(t, context.Background(), pool, "質問", `{"product":"バター","group_by":[],"from":"2010-01-01","to":"2010-12-31"}`); reply.Outcome != chat.RefusedNoData || reply.Choices != nil {
			t.Errorf("%+v", reply)
		}
	})
	t.Run("商品がなければ、切り口は要る", func(t *testing.T) {
		if reply := askProduct(t, context.Background(), pool, "質問", `{"product":"","group_by":[]}`); reply.Outcome != chat.RefusedOutOfScope {
			t.Errorf("%+v", reply)
		}
	})
}

// T-552: 候補の並びと数、選んだときの条件
func TestProductChoices(t *testing.T) {
	pool := withProducts(t)
	t.Run("合計、売上の多い順。質問の文と条件が付く", func(t *testing.T) {
		reply := askProduct(t, context.Background(), pool, "ミルクの売上は？", `{"product":"ミルク","group_by":[]}`)
		if reply.Choices == nil {
			t.Fatalf("候補がありません: %+v", reply)
		}
		request := func(ids ...int) chat.GuideRequest {
			return chat.GuideRequest{Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Month), Period: analytics.Last3Months,
				ProductIDs: ids, ProductWord: "ミルク"}
		}
		want := chat.Choices{Title: "ほかの「ミルク」", AmountLabel: "売上（直近 3 か月）", Items: []chat.Choice{
			{Label: "「ミルク」を含む 3 商品の合計", Total: true, SalesAmount: 1600, Request: request(201, 202, 203),
				Question: "「ミルク」を含む 3 商品の売上の合計を、月別に見る（直近 3 か月）"},
			{Label: "低脂肪ミルク", SalesAmount: 700, Request: request(202), Question: "低脂肪ミルクの売上を、月別に見る（直近 3 か月）"},
			{Label: "特濃ミルク", SalesAmount: 100, Request: request(203), Question: "特濃ミルクの売上を、月別に見る（直近 3 か月）"},
		}}
		if !reflect.DeepEqual(*reply.Choices, want) {
			t.Errorf("\n得た: %+v\n期待: %+v", *reply.Choices, want)
		}
	})
	t.Run("売上は、答えに使う期間。売れていない商品も 0 円で出る", func(t *testing.T) {
		reply := askProduct(t, context.Background(), pool, "質問", `{"product":"ミルク","group_by":["store"],"period":"last_month"}`)
		if reply.Choices == nil || reply.Choices.AmountLabel != "売上（先月）" || len(reply.Choices.Items) != 3 {
			t.Fatalf("%+v", reply.Choices)
		}
		if total, second := reply.Choices.Items[0], reply.Choices.Items[1]; total.SalesAmount != 300 || second.SalesAmount != 0 || second.Label != "低脂肪ミルク" {
			t.Errorf("%+v", reply.Choices.Items)
		}
	})
	t.Run("数字で言われた期間は、日付のまま引き継ぐ", func(t *testing.T) {
		reply := askProduct(t, context.Background(), pool, "質問", `{"product":"バター","group_by":["store"],"from":"2026-11-01","to":"2026-11-30","compare":"previous_month"}`)
		if reply.Outcome != chat.Clarify || reply.Choices == nil {
			t.Fatalf("%+v", reply)
		}
		first := reply.Choices.Items[0]
		if reply.Choices.Title != "売上の多い順" || reply.Choices.AmountLabel != "売上（2026年11月）" ||
			first.Question != "バタークッキーの売上を、店舗別に見る（2026年11月・前月比）" ||
			first.Request.Period != "" || first.Request.From == nil || first.Request.To == nil || first.Request.Compare != analytics.PreviousMonth {
			t.Errorf("%+v", *reply.Choices)
		}
	})
	t.Run("比べるときの既定（商品別）では、合計を出さない", func(t *testing.T) {
		reply := askProduct(t, context.Background(), pool, "質問", `{"product":"ミルク","group_by":[],"compare":"previous_month"}`)
		if got := choiceLabels(reply); !slices.Equal(got, []string{"低脂肪ミルク", "特濃ミルク"}) {
			t.Errorf("%q", got)
		}
	})
	t.Run("10 行までで、残りの数が付く", func(t *testing.T) {
		many := withProducts(t)
		if _, err := many.Exec(context.Background(), `INSERT INTO products (product_id, product_name, category_id, base_price)
			SELECT 300 + n, '徳用品 ' || n, 2 + n % 2, 100 FROM generate_series(1, 28) AS n`); err != nil {
			t.Fatal(err)
		}
		reply := askProduct(t, context.Background(), many, "質問", `{"product":"徳用品","group_by":[]}`)
		if reply.Outcome != chat.Clarify || reply.Choices == nil || len(reply.Choices.Items) != 10 || reply.Choices.More != 18 {
			t.Errorf("%+v", reply)
		}
	})
}

// T-555: 商品の名前を落とした集計は、答えずに断る
func TestDroppedProductNameIsRefused(t *testing.T) {
	const refusal = "商品を絞った売上は、1 つの商品の名前で聞いてください。例えば「牛乳の売上は？」のように聞けます。"
	pool := withProducts(t)
	for _, c := range []struct {
		question, input string
		refused         bool
	}{
		{"ミルクの売上は？", `{"product":"","group_by":["month"]}`, true},
		{"ミルクの売上は？", `{"product":"ミルク","group_by":["month"]}`, false},
		{"ミルクの売上は？", `{"product":"","group_by":["product"]}`, false},
		{"低脂肪ミルクの売上は？", `{"product":"低脂肪ミルク","group_by":[]}`, false},
		{"低脂肪ミルクの売上は？", `{"product":"ミルク","group_by":[]}`, true},
		{"ミルクとアボカドの売上は？", `{"product":"ミルク","group_by":[]}`, true},
		{"りんごジュースの売上は？", `{"product":"りんごジュース","group_by":[]}`, false},
		{"りんごジュレの売上は？", `{"product":"りんごジュレ","group_by":[]}`, false}, // 名前がないので、見つからないと断る
		{"月別の売上は？", `{"product":"","group_by":["month"]}`, false},
		// T-567: カタカナの名前の前後にカタカナが続けば、別の言葉
		{"月別の売上をミルクグラフで見せて", `{"product":"","group_by":["month"]}`, false},
		{"アイスミルクグラフで、月別の売上は？", `{"product":"","group_by":["month"]}`, false},
		{"月別の売上をミルクーポンで見せて", `{"product":"","group_by":["month"]}`, false},
		{"ミルクグラフで、ミルクの売上は？", `{"product":"","group_by":["month"]}`, true},
		{"特濃ミルクの売上は？", `{"product":"","group_by":["month"]}`, true},
		{"りんごジュレの売上は？", `{"product":"","group_by":["month"]}`, true}, // ひらがなで終わる名前は、カタカナが続いても、別の言葉とみなさない
	} {
		reply := askProduct(t, context.Background(), pool, c.question, c.input)
		if got := reply.Message == refusal; got != c.refused {
			t.Errorf("「%s」%s: %s %q", c.question, c.input, reply.Outcome, reply.Message)
		}
		if c.refused && (reply.Outcome != chat.RefusedOutOfScope || reply.Result != nil || reply.Choices != nil) {
			t.Errorf("「%s」%s は、結果のない断りのはず: %+v", c.question, c.input, reply)
		}
	}
}

// T-556: 店長には、担当の店舗の売上だけ
func TestProductSalesForManager(t *testing.T) {
	manager := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})
	reply := askProduct(t, manager, withProducts(t), "ミルクの売上は？", `{"product":"ミルク","group_by":[]}`)
	if reply.Outcome != chat.Answered || reply.Choices == nil {
		t.Fatalf("%+v", reply)
	}
	// 低脂肪ミルクは、渋谷店でだけ売れている
	var amounts []int64
	for _, item := range reply.Choices.Items {
		amounts = append(amounts, item.SalesAmount)
	}
	if !slices.Equal(choiceLabels(reply), []string{"「ミルク」を含む 3 商品の合計", "特濃ミルク", "低脂肪ミルク"}) || !slices.Equal(amounts, []int64{900, 100, 0}) {
		t.Errorf("%q %v", choiceLabels(reply), amounts)
	}
}

// T-553: 候補の条件をガイドに送ると、同じ期間・切り口・比べる相手で答え、ほかの候補が付く
func TestChoosingAProductKeepsTheConditions(t *testing.T) {
	ctx, pool := context.Background(), withProducts(t)
	ai := &fakeAI{}
	service := chat.NewService(chat.Options{AI: ai, Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool)})
	asked := askProduct(t, ctx, pool, "質問", `{"product":"バター","group_by":["store"],"period":"last_month","compare":"previous_month"}`)
	if asked.Outcome != chat.Clarify || asked.Choices == nil || len(asked.Choices.Items) != 2 {
		t.Fatalf("%+v", asked)
	}
	reply, err := service.Guide(ctx, 1, "", asked.Choices.Items[0].Request)
	if err != nil {
		t.Fatal(err)
	}
	if reply.Outcome != chat.Answered || reply.Result == nil || reply.Note != "" {
		t.Fatalf("%+v", reply)
	}
	result := *reply.Result
	if result.From.Format(time.DateOnly) != "2026-10-01" || result.Compare != analytics.PreviousMonth ||
		!slices.Equal(result.GroupBy, guideDimensions(analytics.Store)) || !slices.Equal(filteredIDs(reply), []int{221}) {
		t.Errorf("条件が違います: %+v", result)
	}
	if reply.Message != "有塩バターの、店舗別の売上と、前月比です。" || !slices.Equal(choiceLabels(reply), []string{"バタークッキー"}) {
		t.Errorf("%q %q", reply.Message, choiceLabels(reply))
	}

	t.Run("合計を選ぶと、商品ごとの候補が付く", func(t *testing.T) {
		milk := askProduct(t, ctx, pool, "ミルクの売上は？", `{"product":"ミルク","group_by":[]}`)
		reply, err := service.Guide(ctx, 1, "", milk.Choices.Items[0].Request)
		if err != nil {
			t.Fatal(err)
		}
		if reply.Message != "「ミルク」を含む 3 商品の合計の、月別の売上です。" || reply.Choices == nil || reply.Choices.Title != "商品ごとに見る" ||
			!slices.Equal(choiceLabels(reply), []string{"ミルク", "低脂肪ミルク", "特濃ミルク"}) {
			t.Errorf("%q %+v", reply.Message, reply.Choices)
		}
	})
	t.Run("切り口が 3 つでも引き継ぐ", func(t *testing.T) {
		asked := askProduct(t, ctx, pool, "質問", `{"product":"バター","group_by":["month","store","region"]}`)
		if _, err := service.Guide(ctx, 1, "", asked.Choices.Items[0].Request); err != nil {
			t.Error(err)
		}
	})
	if ai.calls != 0 {
		t.Errorf("AI を %d 回呼びました", ai.calls)
	}
}

// T-554: 商品の条件が合わないガイドは、実行せずに断る
func TestGuideRejectsInvalidProducts(t *testing.T) {
	pool := withProducts(t)
	service := chat.NewService(chat.Options{AI: &fakeAI{}, Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool)})
	from, to := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	sales := func(change func(*chat.GuideRequest)) chat.GuideRequest {
		request := chat.GuideRequest{Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Month), Period: analytics.ThisMonth, ProductIDs: []int{201}}
		change(&request)
		return request
	}
	for name, request := range map[string]chat.GuideRequest{
		"名前にない言葉":      sales(func(r *chat.GuideRequest) { r.ProductWord = "バター" }),
		"言葉のない合計":      sales(func(r *chat.GuideRequest) { r.ProductIDs = []int{201, 202} }),
		"カテゴリの混ざる合計":   sales(func(r *chat.GuideRequest) { r.ProductIDs, r.ProductWord = []int{221, 222}, "バター" }),
		"同じ商品が 2 回":    sales(func(r *chat.GuideRequest) { r.ProductIDs, r.ProductWord = []int{201, 201}, "ミルク" }),
		"時間帯別":         sales(func(r *chat.GuideRequest) { r.GroupBy = guideDimensions(analytics.Hour) }),
		"期間が 2 通り":     sales(func(r *chat.GuideRequest) { r.From, r.To = &from, &to }),
		"期間の片方だけ":      sales(func(r *chat.GuideRequest) { r.Period, r.From = "", &from }),
		"商品がないのに日付":    sales(func(r *chat.GuideRequest) { r.Period, r.From, r.To, r.ProductIDs = "", &from, &to, nil }),
		"商品がないのに言葉":    sales(func(r *chat.GuideRequest) { r.ProductIDs, r.ProductWord = nil, "ミルク" }),
		"売れ筋に商品":       {Topic: chat.GuideRanking, Period: analytics.ThisMonth, ProductIDs: []int{201}},
		"予測の、名前にない言葉":  {Topic: chat.GuideForecast, ProductID: 101, ProductWord: "バター"},
		"予測の日数が範囲の外":   {Topic: chat.GuideForecast, ProductID: 101, ProductWord: "牛乳", Days: 29},
		"商品の番号が空":      sales(func(r *chat.GuideRequest) { r.ProductIDs = []int{} }),
		"空白だけの言葉":      sales(func(r *chat.GuideRequest) { r.ProductIDs, r.ProductWord = []int{101}, " " }),
		"予測の、空白だけの言葉":  {Topic: chat.GuideForecast, ProductID: 101, ProductWord: " "},
		"予測に、商品の番号の一覧": {Topic: chat.GuideForecast, ProductID: 101, ProductIDs: []int{101}},
	} {
		if _, err := service.Guide(context.Background(), 1, "", request); !errors.Is(err, chat.ErrInvalidGuide) {
			t.Errorf("%s: ErrInvalidGuide のはず: %v", name, err)
		}
	}
	if _, err := service.Guide(context.Background(), 1, "", sales(func(r *chat.GuideRequest) { r.ProductIDs = []int{999} })); !errors.Is(err, chat.ErrGuideNotFound) {
		t.Errorf("ない商品は ErrGuideNotFound のはず: %v", err)
	}
}

// T-557: 予測でも、同じ候補が付く。合計は出さず、売上は直近 3 か月
func TestForecastOffersTheSameProducts(t *testing.T) {
	ctx, pool := context.Background(), withProducts(t)
	if _, err := pool.Exec(ctx, `INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units, upper_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), store_id, 201, day::date, 1, 2
		FROM stores, generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day`); err != nil {
		t.Fatal(err)
	}
	ask := func(ctx context.Context, input string) (*chat.Service, chat.Reply) {
		t.Helper()
		service := chat.NewService(chat.Options{AI: &fakeAI{decision: choose("get_forecast", input)},
			Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool)})
		reply, err := service.Answer(ctx, 1, "質問")
		if err != nil {
			t.Fatal(err)
		}
		return service, reply
	}
	shinjuku := 1

	t.Run("ちょうどの名前なら答え、ほかの商品を候補にする", func(t *testing.T) {
		_, reply := ask(ctx, `{"product":"ミルク","store":"新宿店","days":1}`)
		if reply.Outcome != chat.Answered || reply.Note != "名前がちょうど「ミルク」の商品で答えました。" || reply.Choices == nil {
			t.Fatalf("%+v", reply)
		}
		request := func(id int) chat.GuideRequest {
			return chat.GuideRequest{Topic: chat.GuideForecast, ProductID: id, StoreID: &shinjuku, Days: 1, ProductWord: "ミルク"}
		}
		// T-566: 低脂肪ミルクは、渋谷店でだけ売れている
		want := chat.Choices{Title: "ほかの「ミルク」", AmountLabel: "売上（新宿店・直近 3 か月）", Items: []chat.Choice{
			{Label: "特濃ミルク", SalesAmount: 100, Request: request(203), Question: "新宿店の特濃ミルクの販売数の予測を見る（1 日先まで）"},
			{Label: "低脂肪ミルク", SalesAmount: 0, Request: request(202), Question: "新宿店の低脂肪ミルクの販売数の予測を見る（1 日先まで）"},
		}}
		if !reflect.DeepEqual(*reply.Choices, want) {
			t.Errorf("\n得た: %+v\n期待: %+v", *reply.Choices, want)
		}
	})
	t.Run("同じカテゴリでも、合計せずに聞き返す", func(t *testing.T) {
		_, reply := ask(ctx, `{"product":"ヨーグルト"}`)
		if reply.Outcome != chat.Clarify || !slices.Equal(choiceLabels(reply), []string{"加糖ヨーグルト", "プレーンヨーグルト"}) {
			t.Errorf("%+v", reply)
		}
	})
	t.Run("1 つに決まれば、候補は付かない", func(t *testing.T) {
		if _, reply := ask(ctx, `{"product":"牛乳"}`); reply.Outcome != chat.Answered || reply.Note != "" || reply.Choices != nil {
			t.Errorf("%+v", reply)
		}
	})
	t.Run("候補の条件をガイドに送ると、その日数の予測になり、ほかの候補が付く", func(t *testing.T) {
		service, _ := ask(ctx, `{"product":"ミルク"}`)
		reply, err := service.Guide(ctx, 1, "", chat.GuideRequest{Topic: chat.GuideForecast, ProductID: 201, Days: 1, ProductWord: "ミルク"})
		if err != nil {
			t.Fatal(err)
		}
		if reply.Message != "ミルクの、1 日先までの販売数の予測です。" || reply.Note != "" || !slices.Equal(choiceLabels(reply), []string{"低脂肪ミルク", "特濃ミルク"}) {
			t.Errorf("%+v", reply)
		}
	})
	// T-566: 店舗を名指しすると、横の売上と並びも、その店舗のもの
	amounts := func(reply chat.Reply) string {
		if reply.Choices == nil {
			return ""
		}
		text := reply.Choices.AmountLabel
		for _, item := range reply.Choices.Items {
			text += fmt.Sprintf(" %s=%d", item.Label, item.SalesAmount)
		}
		return text
	}
	t.Run("店舗を名指しした聞き返しは、その店舗の売上", func(t *testing.T) {
		_, reply := ask(ctx, `{"product":"バター","store":"渋谷店"}`)
		if got := amounts(reply); reply.Outcome != chat.Clarify || got != "売上（渋谷店・直近 3 か月） 有塩バター=0 バタークッキー=0" {
			t.Errorf("%s %q", reply.Outcome, got)
		}
	})
	t.Run("候補を押した答えも、その店舗の売上", func(t *testing.T) {
		service, _ := ask(ctx, `{"product":"ミルク"}`)
		reply, err := service.Guide(ctx, 1, "", chat.GuideRequest{Topic: chat.GuideForecast, ProductID: 201, StoreID: &shinjuku, Days: 1, ProductWord: "ミルク"})
		if err != nil {
			t.Fatal(err)
		}
		if got := amounts(reply); got != "売上（新宿店・直近 3 か月） 特濃ミルク=100 低脂肪ミルク=0" {
			t.Errorf("%q", got)
		}
	})
	t.Run("店舗を名指ししなければ、全店舗の売上", func(t *testing.T) {
		_, reply := ask(ctx, `{"product":"ミルク"}`)
		if got := amounts(reply); got != "売上（直近 3 か月） 低脂肪ミルク=700 特濃ミルク=100" {
			t.Errorf("%q", got)
		}
	})
	t.Run("店長の候補の質問は、担当の店舗の呼び名になる", func(t *testing.T) {
		_, reply := ask(access.Limit(ctx, access.Store{ID: 1, Name: "新宿店"}), `{"product":"ミルク"}`)
		if reply.Choices == nil || reply.Choices.Items[0].Question != "新宿店の特濃ミルクの販売数の予測を見る（28 日先まで）" {
			t.Errorf("%+v", reply.Choices)
		}
	})
}

// T-558: 「どう計算した？」の条件に、絞った商品が出る
func TestCalculationSaysWhichProducts(t *testing.T) {
	pool := withProducts(t)
	for word, want := range map[string]string{"ミルク": "ミルク", "ヨーグルト": "「ヨーグルト」を含む 2 商品"} {
		ledger := usagepg.NewLedger(pool, usage.DefaultLimits(), time.Now)
		ai := &fakeAI{decision: choose("get_sales", `{"product":"`+word+`","group_by":[]}`)}
		service := chat.NewService(chat.Options{AI: ai, Sales: analyticspg.NewSales(pool), Usage: ledger, Memory: ledger})
		var user int
		if err := pool.QueryRow(context.Background(), "INSERT INTO users (email, sign_in) VALUES ($1, 'password') RETURNING user_id",
			fmt.Sprintf("u%d@example.com", len(word))).Scan(&user); err != nil {
			t.Fatal(err)
		}
		conversation := uuid.NewString()
		if _, err := service.AnswerIn(context.Background(), user, conversation, word+"の売上は？"); err != nil {
			t.Fatal(err)
		}
		ai.decision = choose("explain_calculation", `{}`)
		reply, err := service.AnswerIn(context.Background(), user, conversation, "どう計算した？")
		if err != nil {
			t.Fatal(err)
		}
		calculation, _ := reply.Report.(chat.Calculation)
		if !slices.Contains(calculation.Conditions, chat.Condition{Label: "商品", Value: want}) {
			t.Errorf("%s: %+v", word, calculation.Conditions)
		}
	}
}

// T-558: A3 のレポートに、絞った商品が出て、前年との差と内訳も、その商品の売上になる
func TestPaperOfProductSales(t *testing.T) {
	// 前の年の同じ期間: ミルク 400、緑茶 9,000（選んでいない商品）
	w := newPaperWorld(t, productRows+`
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES ('2025-09-01', 1, false, false), ('2025-11-15', 6, false, false);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
		  ('2025-09-01', 1, 211, 1, 30, 30), ('2025-11-15', 1, 201, 1, 400, 400), ('2025-11-15', 1, 102, 1, 9000, 9000);`, 10)
	stored := func(filter string) string {
		return `{"kind":"sales","metric":"sales_amount","group_by":["month"],"period":{"from":"2026-09-01","to":"2026-11-30"},"rows":[],"product_filter":` + filter + `}`
	}
	w.answered(t, w.user, "ミルクの売上は？", stored(`{"label":"ミルク","products":[{"product_id":201,"product_name":"ミルク"}]}`))
	w.answered(t, w.user, "ヨーグルトの売上は？", stored(`{"label":"「ヨーグルト」を含む 2 商品","word":"ヨーグルト","products":[{"product_id":211,"product_name":"プレーンヨーグルト"},{"product_id":212,"product_name":"加糖ヨーグルト"}]}`))

	one := w.paper(t, context.Background(), 1)
	if got := fact(one, "商品"); got != "ミルク" {
		t.Errorf("条件の商品: %q", got)
	}
	if !strings.HasPrefix(one.Summary, "期間の売上は 800 円") || !strings.Contains(one.Basis, "商品：ミルク") {
		t.Errorf("要点 %q、根拠 %q", one.Summary, one.Basis)
	}
	diff, ok := section(one, "前年の同じ期間との差")
	if !ok || sectionFact(diff, "今期") != "800 円" || sectionFact(diff, "前年") != "400 円" {
		t.Errorf("前年との差: %+v", diff)
	}
	if _, ok := section(one, "カテゴリ別の内訳"); ok {
		t.Error("商品を絞った紙に、カテゴリ別の内訳は出さないはず")
	}

	two := w.paper(t, context.Background(), 2)
	if got := fact(two, "商品"); got != "「ヨーグルト」を含む 2 商品" {
		t.Errorf("条件の商品: %q", got)
	}
	products, ok := section(two, "商品別の内訳")
	if !ok {
		t.Fatalf("商品別の内訳がありません: %+v", two.Analysis)
	}
	expectRows(t, "商品別の内訳", products.Table, [][]string{{"加糖ヨーグルト", "70", "0", "+70"}, {"プレーンヨーグルト", "60", "30", "+30"}})
}
