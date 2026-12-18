package postgres

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// storedKeys は、集計テーブルのキーの列（主キーの並び）。突き合わせで、行を見分ける。
var storedKeys = map[string]string{
	"agg_store_month":         "year_month, store_id",
	"agg_product_month":       "year_month, product_id",
	"agg_store_product_month": "year_month, store_id, product_id",
	"agg_store_hour_month":    "year_month, store_id, hour",
}

// Verifier は、DB の集計テーブルを、DB の明細から直接集計した値と突き合わせる。
type Verifier struct {
	direct *Direct
	source *Source
}

var _ warehouse.Verifier = (*Verifier)(nil)

// NewVerifier は、pool の DB の集計テーブルと明細を突き合わせる。
func NewVerifier(pool *pgxpool.Pool) *Verifier {
	return &Verifier{direct: NewDirect(pool), source: NewSource(pool)}
}

// Verify は、集計のその月について、DB の集計テーブルの行と、明細から直接集計した行を比べ、違う行の数を返す。
// 集計テーブルのほかの月の行は、比べない。
func (v *Verifier) Verify(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month) (int64, error) {
	keys, ok := storedKeys[aggregate.Name]
	if !ok {
		return 0, fmt.Errorf("知らない集計です: %q", aggregate.Name)
	}
	var direct, stored bytes.Buffer
	if _, err := v.direct.Aggregate(ctx, aggregate, month, &direct); err != nil {
		return 0, fmt.Errorf("明細から直接集計できません: %w", err)
	}
	// 表名と並びの列は、上の表から入れる。日付は time から作る。利用者の入力は入らない。
	query := fmt.Sprintf("COPY (SELECT * FROM %s WHERE year_month = '%s' ORDER BY %s) TO STDOUT WITH (FORMAT csv)",
		aggregate.Name, month.Start().Format("2006-01-02"), keys)
	if _, err := v.source.copyTo(ctx, query, &stored); err != nil {
		return 0, fmt.Errorf("集計テーブルを読めません: %w", err)
	}
	return warehouse.CountDifferences(direct.String(), stored.String(), strings.Count(keys, ",")+1)
}
