package bigquery_test

import (
	"context"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// T-312: 会員と地域の一覧も、丸ごと載せられる
func TestReplaceAllAlsoLoadsMembersAndRegions(t *testing.T) {
	for name, columns := range map[string]string{
		"regions": "region_id:INTEGER region_name:STRING",
		"members": "member_id:INTEGER registered_on:DATE",
	} {
		t.Run(name, func(t *testing.T) {
			fake := &fakeBigQuery{outputRows: 1}
			if _, err := newDestination(t, fake).ReplaceAll(context.Background(), warehouse.Table{Name: name, Whole: true}, strings.NewReader("1,x\n")); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, field := range fake.received().table.Schema.Fields {
				got = append(got, field.Name+":"+field.Type)
			}
			if strings.Join(got, " ") != columns {
				t.Errorf("表の列: %v（期待は %s）", got, columns)
			}
		})
	}
}
