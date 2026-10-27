package system

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"
)

// 编辑表单的长度限制与数据库列一致，超长时提示具体字段，而不是写库失败返回系统内部错误。
func TestEditRequestsRejectValuesLongerThanTheColumns(t *testing.T) {
	ctx := context.Background()
	long := func(n int) string { return strings.Repeat("字", n) }
	for name, req := range map[string]any{
		"dict type name":  DictTypeEditReq{Name: long(65), Type: "demo", Status: 1},
		"dict data label": DictDataEditReq{DictType: "demo", Label: long(129), Value: "v", Status: 1},
		"dict data value": DictDataEditReq{DictType: "demo", Label: "l", Value: long(129), Status: 1},
		"dict data class": DictDataEditReq{DictType: "demo", Label: "l", Value: "v", CssClass: long(129), Status: 1},
		"menu name":       MenuEditReq{Name: long(65), Title: "t", Type: 1, Status: 1},
		"menu title":      MenuEditReq{Name: "n", Title: long(65), Type: 1, Status: 1},
		"menu path":       MenuEditReq{Name: "n", Title: "t", Path: long(256), Type: 1, Status: 1},
		"menu auth code":  MenuEditReq{Name: "n", Title: "t", AuthCode: long(129), Type: 1, Status: 1},
	} {
		if err := gvalid.New().Data(req).Run(ctx); err == nil {
			t.Errorf("%s longer than its column must be rejected", name)
		}
	}
	for name, req := range map[string]any{
		"dict type": DictTypeEditReq{Name: long(64), Type: "demo", Status: 1},
		"dict data": DictDataEditReq{DictType: "demo", Label: long(128), Value: long(128), Status: 1},
		"menu":      MenuEditReq{Name: long(64), Title: long(64), Path: long(255), AuthCode: long(128), Type: 1, Status: 1},
	} {
		if err := gvalid.New().Data(req).Run(ctx); err != nil {
			t.Errorf("%s at the column limit must be accepted, got %v", name, err)
		}
	}
}
