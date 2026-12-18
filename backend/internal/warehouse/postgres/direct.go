package postgres

import (
	"context"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// directQueries は、集計を DB の明細から直接計算する SELECT。列は、集計テーブルの列の順。順は、キーの昇順。
// %[1]s は月の最初の日、%[2]s は次の月の最初の日（COPY には値を渡せないので、time から作った日付の文字だけを入れる）。
var directQueries = map[string]string{
	// 在庫と会員の 10 列は、T-267・T-268 で、明細から数えるようにする。それまでは 0
	"agg_store_month": `
		SELECT '%[1]s', s.store_id,
		       coalesce(sa.sales_amount, 0), coalesce(sa.units, 0), coalesce(sd.customers, 0),
		       0, 0, 0, 0, 0, 0, 0, 0, 0, 0
		FROM stores s
		LEFT JOIN (SELECT store_id, sum(sales_amount) AS sales_amount, sum(units) AS units
		           FROM sales_daily WHERE day_date >= '%[1]s' AND day_date < '%[2]s' GROUP BY store_id) sa USING (store_id)
		LEFT JOIN (SELECT store_id, sum(customers) AS customers
		           FROM store_daily WHERE day_date >= '%[1]s' AND day_date < '%[2]s' GROUP BY store_id) sd USING (store_id)
		ORDER BY s.store_id`,
}

// Direct は、DB の明細から、集計を直接計算する。BigQuery で集計して DB に戻した値と突き合わせる、正しい値になる。
type Direct struct{ source *Source }

// NewDirect は、pool の DB の明細から計算する。
func NewDirect(pool *pgxpool.Pool) *Direct { return &Direct{source: NewSource(pool)} }

// Aggregate は、集計のその月の分を、集計テーブルの列の順の、見出しなしの CSV にして w に書き、行数を返す。
// 月の最初の日から、次の月の最初の日の前日までを数える。明細がない店舗も、0 で 1 行ある。
func (d *Direct) Aggregate(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month, w io.Writer) (int64, error) {
	query, ok := directQueries[aggregate.Name]
	if !ok {
		return 0, fmt.Errorf("知らない集計です: %q", aggregate.Name)
	}
	const date = "2006-01-02"
	query = fmt.Sprintf(query, month.Start().Format(date), month.End().Format(date))
	return d.source.copyTo(ctx, "COPY ("+query+") TO STDOUT WITH (FORMAT csv)", w)
}
