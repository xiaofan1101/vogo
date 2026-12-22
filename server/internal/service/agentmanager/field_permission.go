package agentmanager

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/fieldpolicy"
)

// Agent 管理的写操作都要求全部数据范围（requireAllDataScope）。字段守卫比对这些资源的字段前先做同一检查，
// 没有全部数据范围的操作人一律得到服务层的拒绝，不会因提交的字段值猜对猜错而得到不同结果。
func init() {
	requireAll := func(ctx context.Context, _ gdb.TX, _ string) error {
		return requireAllDataScope(ctx)
	}
	for _, resource := range []string{
		"agent-manager:ca",
		"agent-manager:configuration",
		"agent-manager:environment",
		"agent-manager:node",
	} {
		fieldpolicy.RegisterRecordAccess(resource, requireAll)
	}
}
