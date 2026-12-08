package agentmanager

import (
	"context"

	adminapi "vogo/api/admin/agentmanager"
	commonApi "vogo/api/admin/common"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// ProfilingTargets 获取本租户可以采集的 Agent
func (c *cAgentManager) ProfilingTargets(ctx context.Context, _ *adminapi.ProfilingTargetsReq) (*commonApi.ProfilingTargetsRes, error) {
	targets, err := diagnosticservice.Targets(ctx, diagnostics.TargetAgent)
	if err != nil {
		return nil, err
	}
	return commonController.ProfilingTargets(targets), nil
}

// ProfilingList 获取 Agent 的采集列表
func (c *cAgentManager) ProfilingList(ctx context.Context, _ *adminapi.ProfilingListReq) (*commonApi.ProfilingListRes, error) {
	items, err := diagnosticservice.List(ctx, diagnostics.TargetAgent)
	if err != nil {
		return nil, err
	}
	return commonController.ProfilingList(items), nil
}

// ProfilingCollect 采集 Agent 的性能剖析
func (c *cAgentManager) ProfilingCollect(ctx context.Context, req *adminapi.ProfilingCollectReq) (*commonApi.ProfilingCollectRes, error) {
	id, err := diagnosticservice.Collect(ctx, diagnosticservice.CollectInput{
		TargetType: diagnostics.TargetAgent, TargetID: req.TargetId,
		ProfileTypes: commonController.ParseProfileTypes(req.ProfileTypes), Seconds: req.Seconds,
	})
	if err != nil {
		return nil, err
	}
	return &commonApi.ProfilingCollectRes{Id: id}, nil
}

// ProfilingAnalysis 解析 Agent 的一种剖析
func (c *cAgentManager) ProfilingAnalysis(ctx context.Context, req *adminapi.ProfilingAnalysisReq) (*commonApi.ProfilingAnalysisRes, error) {
	profileType := diagnostics.ProfileType(req.ProfileType)
	item, analysis, err := diagnosticservice.Analyze(ctx, diagnostics.TargetAgent, req.Id, profileType, req.SampleIndex)
	if err != nil {
		return nil, err
	}
	return commonController.ProfilingAnalysis(item, profileType, analysis), nil
}

// ProfilingDownload 下载 Agent 的采集 zip
func (c *cAgentManager) ProfilingDownload(ctx context.Context, req *adminapi.ProfilingDownloadReq) (*commonApi.ProfilingDownloadRes, error) {
	download, err := diagnosticservice.Open(ctx, diagnostics.TargetAgent, req.Id)
	if err != nil {
		return nil, err
	}
	return nil, commonController.WriteProfilingDownload(ctx, download)
}

// ProfilingDelete 删除 Agent 的采集
func (c *cAgentManager) ProfilingDelete(ctx context.Context, req *adminapi.ProfilingDeleteReq) (*commonApi.ProfilingDeleteRes, error) {
	return &commonApi.ProfilingDeleteRes{}, diagnosticservice.Delete(ctx, diagnostics.TargetAgent, req.Ids)
}
