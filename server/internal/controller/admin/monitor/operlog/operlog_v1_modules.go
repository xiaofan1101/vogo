package operlog

import (
	"context"

	"vogo/api/admin/monitor/operlog/v1"
	systemauditlog "vogo/internal/service/system/auditlog"
)

// Modules 获取操作日志模块列表
func (c *ControllerV1) Modules(ctx context.Context, req *v1.ModulesReq) (res *v1.ModulesRes, err error) {
	options := systemauditlog.OperationLogModuleOptions(ctx)
	items := make([]v1.ModuleItem, 0, len(options))
	for _, option := range options {
		items = append(items, v1.ModuleItem{Value: option.Value, Label: option.Label})
	}
	return &v1.ModulesRes{Items: items}, nil
}
