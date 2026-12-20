package profiling

import (
	"context"

	"vogo/api/admin/monitor/profiling/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// GetList 获取 Server 实例的采集列表
func (c *ControllerV1) GetList(ctx context.Context, _ *v1.GetListReq) (*v1.GetListRes, error) {
	items, err := diagnosticservice.List(ctx, diagnostics.TargetServer)
	if err != nil {
		return nil, err
	}
	return commonController.ProfilingList(items), nil
}
