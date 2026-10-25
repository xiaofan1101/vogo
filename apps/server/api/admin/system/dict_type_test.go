package system

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"
)

// 字典类型编码只用小写字母、数字和下划线，页面按编码读取选项时使用同一规则。
func TestDictTypeCodeUsesSafeCharacters(t *testing.T) {
	ctx := context.Background()
	for _, code := range []string{"sys_user_gender", "a", "order_status_2"} {
		if err := gvalid.New().Data(DictTypeEditReq{Name: "字典", Type: code, Status: 1}).Run(ctx); err != nil {
			t.Fatalf("%q rejected: %v", code, err)
		}
	}
	for _, code := range []string{"Bad Type", "1abc", "sys-user", "字典", "a" + strings.Repeat("b", 64)} {
		if err := gvalid.New().Data(DictTypeEditReq{Name: "字典", Type: code, Status: 1}).Run(ctx); err == nil {
			t.Fatalf("%q accepted", code)
		}
	}
}
