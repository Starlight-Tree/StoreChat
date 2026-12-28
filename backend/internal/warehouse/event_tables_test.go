package warehouse_test

import (
	"context"
	"slices"
	"testing"

	"storechat/internal/warehouse"
)

// T-635: 行事の商品の一覧は商品を指すので、商品の後に配る（docs/adr/0079-event-order-deadline.md）
func TestDeliverWritesTheEventProductsAfterTheProducts(t *testing.T) {
	tasks, aggregates := deliveryTasks(t)
	tasks = append([]warehouse.Task{{Table: table(t, "event_products")}, {Table: table(t, "event_dates")}}, tasks...)
	fake := &fakeDelivery{rows: 2}
	if _, err := warehouse.Deliver(context.Background(), fake, fake, tasks, fake, fake, aggregates, 8); err != nil {
		t.Fatal(err)
	}
	products, events := slices.Index(fake.written, "products"), slices.Index(fake.written, "event_products")
	if products < 0 || events < products || !slices.Contains(fake.written, "event_dates") {
		t.Errorf("書いた順: %v（products → event_products のはず）", fake.written)
	}
}
