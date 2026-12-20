package profiling

import (
	"context"

	"vogo/api/admin/agentmanager/profiling/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// Analysis 解析 Agent 的一种剖析
func (c *ControllerV1) Analysis(ctx context.Context, req *v1.AnalysisReq) (*v1.AnalysisRes, error) {
	profileType := diagnostics.ProfileType(req.ProfileType)
	item, analysis, err := diagnosticservice.Analyze(ctx, diagnostics.TargetAgent, req.Id, profileType, req.SampleIndex)
	if err != nil {
		return nil, err
	}
	return commonController.ProfilingAnalysis(item, profileType, analysis), nil
}
