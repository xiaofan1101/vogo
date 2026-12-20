package genfield

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/library/fieldpolicy"
)

// UpdateNullable 只有明确提交的可写字段才能清空。服务内部直接调用 Edit 使用完整表单。
func UpdateNullable[T any](ctx context.Context, resource, field string, value *T) any {
	if !fieldpolicy.CanEdit(ctx, resource, field) {
		return nil
	}
	if value != nil {
		return value
	}
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		if _, present := r.GetRequestMap()[field]; !present {
			return nil
		}
	}
	return gdb.Raw("NULL")
}
