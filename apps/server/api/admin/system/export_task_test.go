package system_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"

	exporttaskv1 "vogo/api/admin/system/exporttask/v1"
)

func TestExportTaskGeneratedRangeFilters(t *testing.T) {
	// 可视化建表允许 128 列。除去主键、租户和六个审计字段，120 个区间各有两个端点。
	query := map[string]any{
		"createdFrom": "2026-05-11T00:00:00Z", "createdTo": "2026-05-12T00:00:00Z",
		"filters": "{}", "selectedIds": []string{"9007199254740993"},
	}
	for i := 0; i < 120; i++ {
		query[fmt.Sprintf("price%dFrom", i)] = "0.01"
		query[fmt.Sprintf("price%dTo", i)] = "99.95"
	}
	check := func(wantOK bool) {
		t.Helper()
		for _, req := range []any{
			exporttaskv1.PreviewReq{ExportType: "gen_control_matrix", Query: query},
			exporttaskv1.CreateReq{ExportType: "gen_control_matrix", Query: query},
		} {
			if err := gvalid.New().Data(req).Run(context.Background()); (err == nil) != wantOK {
				t.Errorf("%T with %d query keys: %v", req, len(query), err)
			}
		}
	}
	check(true)
	for len(query) < 257 {
		query[fmt.Sprintf("extra%d", len(query))] = "1"
	}
	check(false)
}
