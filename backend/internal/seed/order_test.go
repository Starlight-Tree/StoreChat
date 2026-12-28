package seed_test

import (
	"sync"
	"testing"
	"time"

	"storechat/internal/seed"
)

// 入荷までの日数がすべて 1 日のデータ（docs/adr/0066-order-lead-time.md）。発注を足す前と同じ数になるかを見る
var oneDayLead = sync.OnceValue(func() *seed.Dataset {
	config := seed.Default()
	config.LeadDays = nil
	config.Events = false // 行事の商品（ADR-0079）も、足す前の形
	return seed.Generate(config)
})

// weekdayOf は、曜日（1 が月曜）。
func weekdayOf(day time.Time) int {
	if day.Weekday() == time.Sunday {
		return 7
	}
	return int(day.Weekday())
}

// leadDays は、商品 → 入荷までの日数。同じ商品が 2 回あれば、止める。
func leadDays(t *testing.T, data *seed.Dataset) map[int]int {
	t.Helper()
	lead := map[int]int{}
	for _, row := range data.LeadTimes {
		if _, dup := lead[row.ProductID]; dup {
			t.Fatalf("同じ商品の入荷までの日数が 2 つあります: %+v", row)
		}
		lead[row.ProductID] = row.Days
	}
	return lead
}

type orderKey struct {
	store, product int
	arrives        time.Time
}

// T-485: 入荷までの日数（乳製品 2 日、行事の商品 7 日、ほか 1 日）と発注が入り、入庫と合う（docs/adr/0066-order-lead-time.md・docs/adr/0079-event-order-deadline.md）
func TestOrdersArriveAfterTheirLeadDaysOnScheduledDays(t *testing.T) {
	data := full()
	category := map[int]int{}
	for _, p := range data.Products {
		category[p.ID] = p.CategoryID
	}
	dairy := 0
	for _, c := range data.Categories {
		if c.Name == "乳製品" {
			dairy = c.ID
		}
	}
	if dairy == 0 {
		t.Fatal("乳製品のカテゴリがありません")
	}

	lead := leadDays(t, data)
	if len(lead) != len(data.Products) {
		t.Fatalf("入荷までの日数: %d 商品（商品は %d）", len(lead), len(data.Products))
	}
	for id, days := range lead {
		want := 1
		if category[id] == dairy {
			want = 2
		}
		if id > regularProducts {
			want = 7
		}
		if days != want {
			t.Errorf("商品 %d（カテゴリ %d）の入荷までの日数: %d 日（%d 日のはず）", id, category[id], days, want)
		}
	}

	scheduled := map[[3]int]bool{}
	for _, s := range data.DeliverySchedules {
		scheduled[[3]int{s.StoreID, s.CategoryID, s.DayOfWeek}] = true
	}
	first, last := data.Days[0].Date, data.Days[len(data.Days)-1].Date
	received := map[orderKey]int{}
	for _, row := range data.Inventory {
		if row.Received > 0 {
			received[orderKey{row.StoreID, row.ProductID, row.Date}] = row.Received
		}
	}

	ordered := map[orderKey]int{}
	arrived, failed := 0, 0
	for i, o := range data.PurchaseOrders {
		if i > 0 && o.OrderedOn.Before(data.PurchaseOrders[i-1].OrderedOn) {
			t.Fatalf("発注日の順になっていません: %+v の後に %+v", data.PurchaseOrders[i-1], o)
		}
		if o.Units <= 0 || o.OrderedOn.Before(first) || o.OrderedOn.After(last) {
			t.Fatalf("数が 0 以下か、発注日がデータの外です: %+v", o)
		}
		if !o.ArrivesOn.Equal(o.OrderedOn.AddDate(0, 0, lead[o.ProductID])) {
			t.Fatalf("入荷の日が、発注日の %d 日後ではありません: %+v", lead[o.ProductID], o)
		}
		if !scheduled[[3]int{o.StoreID, category[o.ProductID], weekdayOf(o.ArrivesOn)}] {
			t.Fatalf("入庫の予定のない曜日に入荷します: %+v（曜日 %d）", o, weekdayOf(o.ArrivesOn))
		}
		key := orderKey{o.StoreID, o.ProductID, o.ArrivesOn}
		if _, dup := ordered[key]; dup {
			t.Fatalf("同じ入荷の日の発注が 2 つあります: %+v", o)
		}
		ordered[key] = o.Units
		if o.ArrivesOn.After(last) {
			continue
		}
		arrived++
		switch got := received[key]; got {
		case o.Units:
		case 0:
			failed++
		default:
			t.Fatalf("入庫 %d と発注の数が違います: %+v", got, o)
		}
	}
	// 届かない発注は、今の「入庫が来ない」（4.5%）と同じくらい
	if share := float64(failed) / float64(arrived); share < 0.035 || share > 0.055 {
		t.Errorf("届かなかった発注: %d / %d（%.2f%%）", failed, arrived, 100*share)
	}
	// 入庫には、同じ数の発注がある。最初の日の前に出したはずの分（最初の日の補充など）は、表に無い
	for key, units := range received {
		if key.arrives.AddDate(0, 0, -lead[key.product]).Before(first) {
			continue
		}
		if ordered[key] != units {
			t.Fatalf("入庫 %d に、同じ数の発注がありません（発注 %d）: %+v", units, ordered[key], key)
		}
	}
}

// T-487: 最後の日までに出して、まだ届いていない発注も入る。入荷の日は、最後の日の翌日から入荷までの日数の間で、組ごとに 1 つまで
func TestOpenOrdersAtTheEndAreKept(t *testing.T) {
	data := full()
	lead := leadDays(t, data)
	category := map[int]int{}
	for _, p := range data.Products {
		category[p.ID] = p.CategoryID
	}
	scheduled := map[[3]int]bool{}
	for _, s := range data.DeliverySchedules {
		scheduled[[3]int{s.StoreID, s.CategoryID, s.DayOfWeek}] = true
	}
	last := data.Days[len(data.Days)-1].Date

	open := map[[2]int]int{}
	for _, o := range data.PurchaseOrders {
		if !o.ArrivesOn.After(last) {
			continue
		}
		if o.ArrivesOn.After(last.AddDate(0, 0, lead[o.ProductID])) {
			t.Errorf("入荷の日が、最後の日の %d 日後より先です: %+v", lead[o.ProductID], o)
		}
		open[[2]int{o.StoreID, o.ProductID}]++
	}
	for pair, n := range open {
		if n > 1 {
			t.Errorf("店舗 %d・商品 %d の、まだ届いていない発注が %d つあります（入庫の間隔は 2 日以上なので 1 つまで）", pair[0], pair[1], n)
		}
	}

	// 入荷の日が窓にある組のほとんどに、発注がある（在庫が、次の入庫までの見込みの 1.25 倍 ＋ 4 以上ある組だけ、発注しない）
	due := 0
	for _, s := range data.Stores {
		for _, p := range data.Products[:regularProducts] { // 行事の商品は、扱う期間の前なので、発注が無い
			for ahead := 1; ahead <= lead[p.ID]; ahead++ {
				if scheduled[[3]int{s.ID, category[p.ID], weekdayOf(last.AddDate(0, 0, ahead))}] {
					due++
				}
			}
		}
	}
	if due == 0 || float64(len(open)) < 0.8*float64(due) {
		t.Errorf("まだ届いていない発注: %d 組（入荷の日が窓にある組は %d）", len(open), due)
	}
}
