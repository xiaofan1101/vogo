package profiling

import (
	"context"

	"vogo/api/admin/agentmanager/profiling/v1"
	commonapi "vogo/api/admin/common"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// Collect 采集 Agent 的性能剖析
func (c *ControllerV1) Collect(ctx context.Context, req *v1.CollectReq) (*v1.CollectRes, error) {
	id, err := diagnosticservice.Collect(ctx, diagnosticservice.CollectInput{
		TargetType: diagnostics.TargetAgent, TargetID: req.TargetId,
		ProfileTypes: commonController.ParseProfileTypes(req.ProfileTypes), Seconds: req.Seconds,
	})
	if err != nil {
		return nil, err
	}
	return &commonapi.ProfilingCollectRes{Id: id}, nil
}
