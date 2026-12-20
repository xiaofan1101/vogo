package profiling

import (
	"context"

	commonapi "vogo/api/admin/common"
	"vogo/api/admin/monitor/profiling/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// Collect 采集 Server 实例的性能剖析
func (c *ControllerV1) Collect(ctx context.Context, req *v1.CollectReq) (*v1.CollectRes, error) {
	id, err := diagnosticservice.Collect(ctx, diagnosticservice.CollectInput{
		TargetType: diagnostics.TargetServer, TargetID: req.TargetId,
		ProfileTypes: commonController.ParseProfileTypes(req.ProfileTypes), Seconds: req.Seconds,
	})
	if err != nil {
		return nil, err
	}
	return &commonapi.ProfilingCollectRes{Id: id}, nil
}
