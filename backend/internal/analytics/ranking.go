package analytics

import (
	"context"
	"fmt"
	"time"

	"storechat/internal/domain/access"
	"storechat/internal/domain/analytics"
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

	var err error
	// 同じ売上額なら、商品 ID の順
	if ranking.Top, err = s.rankProducts(ctx, "DESC", ranking.From, ranking.To, query.N); err != nil {
		return analytics.Ranking{}, err
	}
	if ranking.Bottom, err = s.rankProducts(ctx, "ASC", ranking.From, ranking.To, query.N); err != nil {
		return analytics.Ranking{}, err
	}
	return ranking, nil
}

// direction に入るのは、上で書いた ASC か DESC だけ
func (s *Sales) rankProducts(ctx context.Context, direction string, from, to time.Time, n int) ([]analytics.RankedProduct, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT product_id, product_name, sum(sales_amount)::bigint AS sales_amount
		FROM v_sales WHERE day_date BETWEEN $1 AND $2 AND ($4::int IS NULL OR store_id = $4)
		GROUP BY product_id, product_name
		ORDER BY sales_amount `+direction+`, product_id
		LIMIT $3`, from, to, n, access.StoreID(ctx))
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
