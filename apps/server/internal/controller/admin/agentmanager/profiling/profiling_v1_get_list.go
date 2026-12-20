package profiling

import (
	"context"

	"vogo/api/admin/agentmanager/profiling/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// GetList 获取 Agent 的采集列表
func (c *ControllerV1) GetList(ctx context.Context, _ *v1.GetListReq) (*v1.GetListRes, error) {
	items, err := diagnosticservice.List(ctx, diagnostics.TargetAgent)
	if err != nil {
		return nil, err
	}
	return commonController.ProfilingList(items), nil
}
