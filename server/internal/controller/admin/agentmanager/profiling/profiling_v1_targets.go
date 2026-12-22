package profiling

import (
	"context"

	"vogo/api/admin/agentmanager/profiling/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// Targets 获取本租户可以采集的 Agent
func (c *ControllerV1) Targets(ctx context.Context, _ *v1.TargetsReq) (*v1.TargetsRes, error) {
	targets, err := diagnosticservice.Targets(ctx, diagnostics.TargetAgent)
	if err != nil {
		return nil, err
	}
	return commonController.ProfilingTargets(targets), nil
}
