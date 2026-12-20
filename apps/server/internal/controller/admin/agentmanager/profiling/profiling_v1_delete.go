package profiling

import (
	"context"

	"vogo/api/admin/agentmanager/profiling/v1"
	commonapi "vogo/api/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// Delete 删除 Agent 的采集
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &commonapi.ProfilingDeleteRes{}, diagnosticservice.Delete(ctx, diagnostics.TargetAgent, req.Ids)
}
