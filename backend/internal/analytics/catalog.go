package analytics

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"storechat/internal/domain/access"
	"storechat/internal/domain/analytics"
)

// Catalog は、選べるものを返す。店長には、担当の店舗だけを返す。
func (s *Sales) Catalog(ctx context.Context) (analytics.Catalog, error) {
	var catalog analytics.Catalog
	var err error
	if catalog.From, catalog.To, err = s.DataPeriod(ctx); err != nil {
		return analytics.Catalog{}, err
	}
	stores, err := s.Stores(ctx)
	if err != nil {
		return analytics.Catalog{}, err
	}
	for _, store := range stores {
		if id := access.StoreID(ctx); id == nil || *id == store.ID {
			catalog.Stores = append(catalog.Stores, store)
		}
	}
	rows, err := s.pool.Query(ctx, "SELECT category_id::int, category_name FROM categories ORDER BY category_id")
	if err != nil {
		return analytics.Catalog{}, fmt.Errorf("カテゴリを読めません: %w", err)
	}
	if catalog.Categories, err = pgx.CollectRows(rows, pgx.RowToStructByPos[analytics.CatalogCategory]); err != nil {
		return analytics.Catalog{}, fmt.Errorf("カテゴリを読めません: %w", err)
	}
	rows, err = s.pool.Query(ctx, "SELECT product_id::int, product_name, category_id::int FROM products ORDER BY product_id")
	if err != nil {
		return analytics.Catalog{}, fmt.Errorf("商品を読めません: %w", err)
	}
	if catalog.Products, err = pgx.CollectRows(rows, pgx.RowToStructByPos[analytics.CatalogProduct]); err != nil {
		return analytics.Catalog{}, fmt.Errorf("商品を読めません: %w", err)
	}
	return catalog, nil
}
