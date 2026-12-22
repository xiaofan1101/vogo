package gen

import (
	"context"
	"testing"

	genv1 "vogo/api/admin/devtool/gen/v1"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

// 删除生成配置时提交了小于等于 0 的 ID（参数校验只限定必填和个数）：批量 ID 工具在查库前拒绝，接口按请求语言返回
// 带编码的输入错误。防的是这类报错没有编码，统一响应把它当内部错误，页面只显示「系统内部错误」。
func TestDeleteRejectsNonPositiveIdsAsInputError(t *testing.T) {
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	_, err := NewV1().Delete(ctx, &genv1.DeleteReq{Ids: []int64{0}})
	if err == nil {
		t.Fatal("a non-positive id must be rejected")
	}
	reason, message, ok := inputerror.ClientText(ctx, err)
	if !ok || reason != "common.batch_id_invalid" || message != i18n.Text(i18n.EnUS, "common.batch_id_invalid", nil) {
		t.Fatalf("the API must return the coded input error, got reason %q message %q client %v (%v)", reason, message, ok, err)
	}
}
