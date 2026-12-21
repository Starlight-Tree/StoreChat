package bigquery

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	bq "cloud.google.com/go/bigquery"
	"google.golang.org/api/googleapi"
)

// ensureTable は、dataset に、表が無ければ作る。partitionField があれば、その日付の列で、月ごとに区切る。もうあれば、何もしない。
// 同じ表を、いくつもの仕事が同時に作ろうとしても、先の 1 つだけが作り、残りは「もうある」で済む。
func ensureTable(ctx context.Context, client *bq.Client, dataset, name string, schema bq.Schema, partitionField string) error {
	metadata := &bq.TableMetadata{Schema: schema}
	if partitionField != "" {
		metadata.TimePartitioning = &bq.TimePartitioning{Type: bq.MonthPartitioningType, Field: partitionField}
	}
	err := client.Dataset(dataset).Table(name).Create(ctx, metadata)
	if apiErr, ok := errors.AsType[*googleapi.Error](err); ok && apiErr.Code == http.StatusConflict {
		return nil
	}
	if err != nil {
		return fmt.Errorf("表を作れません: %w", err)
	}
	return nil
}
