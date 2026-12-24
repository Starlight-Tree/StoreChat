package postgres

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// Rank は、期間の売上額で商品を並べ、上位と下位を N 件ずつ返す（D-10）。
func (s *Sales) Rank(ctx context.Context, query analytics.RankingQuery) (analytics.Ranking, error) {
	if err := query.Validate(); err != nil {
		return analytics.Ranking{}, err
	}
	var ranking analytics.Ranking
	if query.From != nil {
		var err error
		if ranking.From, ranking.To, err = s.cut(ctx, *query.From, *query.To); err != nil {
			return analytics.Ranking{}, err
		}
	} else {
		_, last, err := s.DataPeriod(ctx)
		if err != nil {
			return analytics.Ranking{}, err
		}
		ranking.From, ranking.To = analytics.FirstOfMonth(last), last
	}

	products, err := s.productSales(ctx, ranking.From, ranking.To)
	if err != nil {
		return analytics.Ranking{}, err
	}
	// 同じ売上額なら、どちらの向きも商品 ID の小さい順
	slices.SortFunc(products, func(a, b analytics.RankedProduct) int {
		return cmp.Or(cmp.Compare(b.SalesAmount, a.SalesAmount), cmp.Compare(a.ProductID, b.ProductID))
	})
	n := min(query.N, len(products))
	ranking.Top = slices.Clone(products[:n])
	slices.SortFunc(products, func(a, b analytics.RankedProduct) int {
		return cmp.Or(cmp.Compare(a.SalesAmount, b.SalesAmount), cmp.Compare(a.ProductID, b.ProductID))
	})
	ranking.Bottom = products[:n]
	return ranking, nil
}

// productSales は、期間に売上のある全商品の売上額を返す（並びは決めない）。なければ、空の一覧。
func (s *Sales) productSales(ctx context.Context, from, to time.Time) ([]analytics.RankedProduct, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT product_id, product_name, sum(sales_amount)::bigint AS sales_amount
		FROM v_sales WHERE day_date BETWEEN $1 AND $2 AND ($3::int IS NULL OR store_id = $3)
		GROUP BY product_id, product_name`, from, to, access.StoreID(ctx))
	if err != nil {
		return nil, fmt.Errorf("ランキングを作れません: %w", err)
	}
	defer rows.Close()
	found := []analytics.RankedProduct{}
	for rows.Next() {
		var product analytics.RankedProduct
		if err := rows.Scan(&product.ProductID, &product.ProductName, &product.SalesAmount); err != nil {
			return nil, fmt.Errorf("ランキングを読めません: %w", err)
		}
		found = append(found, product)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ランキングを作れません: %w", err)
	}
	return found, nil
}
