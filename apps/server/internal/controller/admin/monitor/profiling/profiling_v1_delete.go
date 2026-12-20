package profiling

import (
	"context"

	commonapi "vogo/api/admin/common"
	"vogo/api/admin/monitor/profiling/v1"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// Delete 删除 Server 实例的采集
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (*v1.DeleteRes, error) {
	return &commonapi.ProfilingDeleteRes{}, diagnosticservice.Delete(ctx, diagnostics.TargetServer, req.Ids)
}
