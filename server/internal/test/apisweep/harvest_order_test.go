package apisweep

import (
	"slices"
	"testing"
)

// 编号为 0 表示还没有这条记录。响应按 map 遍历、顺序随机，收进去就会让后面的读接口时好时坏地拿 0 当参数。
func TestHarvestSkipsZeroIDs(t *testing.T) {
	for range 50 {
		h := newHarvest()
		h.collect(apiPrefix+"/admin/role/workspace", map[string]any{
			"role": map[string]any{"id": "0"}, "depts": []any{map[string]any{"id": "101"}},
		})
		if ids := h.ids["/admin/role"]; !slices.Equal(ids, []any{"101"}) {
			t.Fatalf("harvested %v", ids)
		}
	}
}
