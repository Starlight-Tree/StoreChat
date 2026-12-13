package analytics

import (
	"context"
	"fmt"
	"time"

	"storechat/internal/domain/access"
)

// MaxRankingSize は、上位・下位に並べる商品の数の上限（openapi.yaml の n）。
const MaxRankingSize = 50

// RankingQuery は、売れ筋と死に筋の指定。From と To は、両方指定するか、両方省く（データの最終日の月）。
type RankingQuery struct {
	N        int
	From, To *time.Time
}

// RankedProduct は、ランキングの 1 件。
type RankedProduct struct {
	ProductID   int
	ProductName string
	SalesAmount int64 // 円
}

// Ranking は、売上の上位（多い順）と下位（少ない順）。
type Ranking struct {
	From, To    time.Time
	Top, Bottom []RankedProduct
}

// Rank は、期間の売上額で商品を並べ、上位と下位を N 件ずつ返す（D-10）。
func (s *Sales) Rank(ctx context.Context, query RankingQuery) (Ranking, error) {
	if query.N < 1 || query.N > MaxRankingSize {
		return Ranking{}, fmt.Errorf("%w: 件数は 1〜%d です", ErrInvalidQuery, MaxRankingSize)
	}
	if err := checkPeriod(query.From, query.To); err != nil {
		return Ranking{}, err
	}
	var ranking Ranking
	if query.From != nil {
		var err error
		if ranking.From, ranking.To, err = s.cut(ctx, *query.From, *query.To); err != nil {
			return Ranking{}, err
		}
	} else {
		_, last, err := s.DataPeriod(ctx)
		if err != nil {
			return Ranking{}, err
		}
		ranking.From, ranking.To = firstOfMonth(last), last
	}

	var err error
	// 同じ売上額なら、商品 ID の順
	if ranking.Top, err = s.rankProducts(ctx, "DESC", ranking.From, ranking.To, query.N); err != nil {
		return Ranking{}, err
	}
	if ranking.Bottom, err = s.rankProducts(ctx, "ASC", ranking.From, ranking.To, query.N); err != nil {
		return Ranking{}, err
	}
	return ranking, nil
}

// direction に入るのは、上で書いた ASC か DESC だけ
func (s *Sales) rankProducts(ctx context.Context, direction string, from, to time.Time, n int) ([]RankedProduct, error) {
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
	found := []RankedProduct{}
	for rows.Next() {
		var product RankedProduct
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
