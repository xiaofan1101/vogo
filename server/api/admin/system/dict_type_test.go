package system_test

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"

	dictdatav1 "vogo/api/admin/system/dictdata/v1"
	dicttypev1 "vogo/api/admin/system/dicttype/v1"
)

// 字典类型编码只用小写字母、数字和下划线，页面按编码读取选项时使用同一规则。
func TestDictTypeCodeUsesSafeCharacters(t *testing.T) {
	ctx := context.Background()
	for _, code := range []string{"sys_user_gender", "a", "order_status_2"} {
		if err := gvalid.New().Data(dicttypev1.CreateReq{Fields: dicttypev1.Fields{Name: "字典", Type: code, Status: 1}}).Run(ctx); err != nil {
			t.Fatalf("%q rejected: %v", code, err)
		}
	}
	for _, code := range []string{"Bad Type", "1abc", "sys-user", "字典", "a" + strings.Repeat("b", 64)} {
		if err := gvalid.New().Data(dicttypev1.CreateReq{Fields: dicttypev1.Fields{Name: "字典", Type: code, Status: 1}}).Run(ctx); err == nil {
			t.Fatalf("%q accepted", code)
		}
	}
}

// 字典和字典项的备注随列表返回，编辑表单与导入文件使用同一个上限。
func TestDictRemarksAreLengthLimited(t *testing.T) {
	ctx := context.Background()
	remark := func(n int) string { return strings.Repeat("字", n) }
	for name, req := range map[string]any{
		"dict type": dicttypev1.CreateReq{Fields: dicttypev1.Fields{Name: "字典", Type: "demo", Status: 1, Remark: remark(500)}},
		"dict data": dictdatav1.CreateReq{Fields: dictdatav1.Fields{DictType: "demo", Label: "l", Value: "v", Status: 1, Remark: remark(500)}},
	} {
		if err := gvalid.New().Data(req).Run(ctx); err != nil {
			t.Errorf("%s remark within the limit must be accepted, got %v", name, err)
		}
	}
	for name, req := range map[string]any{
		"dict type": dicttypev1.CreateReq{Fields: dicttypev1.Fields{Name: "字典", Type: "demo", Status: 1, Remark: remark(501)}},
		"dict data": dictdatav1.CreateReq{Fields: dictdatav1.Fields{DictType: "demo", Label: "l", Value: "v", Status: 1, Remark: remark(501)}},
	} {
		if err := gvalid.New().Data(req).Run(ctx); err == nil {
			t.Errorf("%s remark beyond 500 characters must be rejected", name)
		}
	}
}
