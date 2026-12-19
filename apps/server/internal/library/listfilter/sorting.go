package listfilter

import (
	"context"
	"slices"

	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
)

type sortKey struct{}
type ordering struct {
	resource, field string
	desc            bool
}

// WithSort 在请求入口或导出执行时独立校验排序。空筛选不跳过权限，排序列也不会自动成为筛选条件。
func WithSort(ctx context.Context, resource, field, direction string) (context.Context, error) {
	if field == "" && direction == "" {
		return ctx, nil
	}
	config, ok := Catalog[resource]
	index := slices.Index(config.Sortable, field)
	if !ok || index < 0 || (direction != "asc" && direction != "desc") {
		return ctx, inputerror.Invalid("list_filter.order_invalid")
	}
	if err := checkAccess(ctx, config, field); err != nil {
		return ctx, err
	}
	// 我的套餐只查当前租户，和平台订单的列白名单分别校验后共用查询。
	if resource == "subscription" {
		resource = "tenantOrder"
	}
	return context.WithValue(ctx, sortKey{}, ordering{resource, config.Sortable[index], direction == "desc"}), nil
}

func checkAccess(ctx context.Context, config Resource, field string) error {
	if policy, owner, ok := fieldpolicy.Current(ctx); ok {
		if !policy.CanView(owner, field) {
			return fieldpolicy.Denied()
		}
		for _, f := range config.Fields {
			if f.Key == field {
				for _, p := range f.Permissions {
					if !policy.CanView(owner, p) {
						return fieldpolicy.Denied()
					}
				}
			}
		}
	}

	return nil
}

// RecheckSort 在后台导出每次刷新操作者权限后重新检查排序字段，包含其关联字段。
func RecheckSort(ctx context.Context) error {
	o, ok := ctx.Value(sortKey{}).(ordering)
	if !ok {
		return nil
	}
	return checkAccess(ctx, Catalog[o.resource], o.field)
}

func Active(ctx context.Context, resource string) bool {
	o, ok := ctx.Value(sortKey{}).(ordering)
	return ok && o.resource == resource
}

func Descending(ctx context.Context, resource string) bool {
	o, _ := ctx.Value(sortKey{}).(ordering)
	return o.resource == resource && o.desc
}

// Order 只使用仓库清单中的列、查询传入的固定别名和固定方向；同请求中其他资源仍按各自的默认顺序查询。
func Order(ctx context.Context, resource, prefix, defaultOrder string) string {
	o, ok := ctx.Value(sortKey{}).(ordering)
	if !ok || o.resource != resource {
		return defaultOrder
	}
	dir := " ASC"
	if o.desc {
		dir = " DESC"
	}
	col := prefix + columnName(o.field)
	if o.field == "id" {
		return col + dir
	}
	if resource == "member" && o.field == "username" {
		col = "LOWER(" + col + ")"
	}
	return col + dir + ", " + prefix + "id" + dir
}
