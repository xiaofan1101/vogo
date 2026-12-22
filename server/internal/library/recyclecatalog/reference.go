package recyclecatalog

import (
	"vogo/internal/library/tenancy"
)

// IsReferenceParent 统一约束生成器和引用选项接口可用的父资源。
func (r DeletedDataResource) IsReferenceParent() bool {
	return !r.Platform && !r.NoTenant && tenancy.IsTenantScopedTable(r.Table)
}
