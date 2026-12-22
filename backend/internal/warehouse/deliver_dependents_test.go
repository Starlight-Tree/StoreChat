package warehouse_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// T-399: 入庫の予定は、店舗とカテゴリを指すので、それらの後に配る。読むのが並行でも、書く順は変わらない（外部キーに引っかからない）
func TestDeliverWritesTheDeliverySchedulesAfterTheStoresAndCategories(t *testing.T) {
	tasks, aggregates := deliveryTasks(t)
	tasks = append([]warehouse.Task{{Table: table(t, "delivery_schedules")}}, tasks...) // 一覧の先頭に置いても、順は同じ
	fake := &fakeDelivery{rows: 2}

	if _, err := warehouse.Deliver(context.Background(), fake, fake, tasks, fake, fake, aggregates, 8); err != nil {
		t.Fatal(err)
	}
	position := func(prefix string) int {
		for i, label := range fake.written {
			if strings.HasPrefix(label, prefix) {
				return i
			}
		}
		t.Fatalf("%s を書いていません: %v", prefix, fake.written)
		return -1
	}
	schedules := position("delivery_schedules")
	for _, parent := range []string{"stores", "categories", "regions"} {
		if position(parent) > schedules {
			t.Errorf("%s より先に delivery_schedules を書いています: %v", parent, fake.written)
		}
	}
	for _, daily := range []string{"sales_daily", "member_visits"} {
		if schedules > position(daily) {
			t.Errorf("日次の表（%s）より後に delivery_schedules を書いています: %v", daily, fake.written)
		}
	}
	if !slices.Contains(fake.written, "delivery_schedules") {
		t.Errorf("書いた順: %v", fake.written)
	}
}
