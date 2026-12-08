package monitor

import (
	"context"

	commonApi "vogo/api/admin/common"
	v1 "vogo/api/admin/monitor"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/library/diagnostics"
	diagnosticservice "vogo/internal/service/diagnostic"
)

// ServerProfiling 是系统监控 → 性能诊断：只采 Server 实例，仅平台可用。
var ServerProfiling = cServerProfiling{}

type cServerProfiling struct{}

// Targets 获取可以采集的 Server 实例
func (c *cServerProfiling) Targets(ctx context.Context, _ *v1.ServerProfilingTargetsReq) (*commonApi.ProfilingTargetsRes, error) {
	targets, err := diagnosticservice.Targets(ctx, diagnostics.TargetServer)
	if err != nil {
		return nil, err
	}
	return commonController.ProfilingTargets(targets), nil
}

// List 获取 Server 实例的采集列表
func (c *cServerProfiling) List(ctx context.Context, _ *v1.ServerProfilingListReq) (*commonApi.ProfilingListRes, error) {
	items, err := diagnosticservice.List(ctx, diagnostics.TargetServer)
	if err != nil {
		return nil, err
	}
	return commonController.ProfilingList(items), nil
}

// Collect 采集 Server 实例的性能剖析
func (c *cServerProfiling) Collect(ctx context.Context, req *v1.ServerProfilingCollectReq) (*commonApi.ProfilingCollectRes, error) {
	id, err := diagnosticservice.Collect(ctx, diagnosticservice.CollectInput{
		TargetType: diagnostics.TargetServer, TargetID: req.TargetId,
		ProfileTypes: commonController.ParseProfileTypes(req.ProfileTypes), Seconds: req.Seconds,
	})
	if err != nil {
		return nil, err
	}
	return &commonApi.ProfilingCollectRes{Id: id}, nil
}

// Analysis 解析 Server 实例的一种剖析
func (c *cServerProfiling) Analysis(ctx context.Context, req *v1.ServerProfilingAnalysisReq) (*commonApi.ProfilingAnalysisRes, error) {
	profileType := diagnostics.ProfileType(req.ProfileType)
	item, analysis, err := diagnosticservice.Analyze(ctx, diagnostics.TargetServer, req.Id, profileType, req.SampleIndex)
	if err != nil {
		return nil, err
	}
	return commonController.ProfilingAnalysis(item, profileType, analysis), nil
}

// Download 下载 Server 实例的采集 zip
func (c *cServerProfiling) Download(ctx context.Context, req *v1.ServerProfilingDownloadReq) (*commonApi.ProfilingDownloadRes, error) {
	download, err := diagnosticservice.Open(ctx, diagnostics.TargetServer, req.Id)
	if err != nil {
		return nil, err
	}
	return nil, commonController.WriteProfilingDownload(ctx, download)
}

// Delete 删除 Server 实例的采集
func (c *cServerProfiling) Delete(ctx context.Context, req *v1.ServerProfilingDeleteReq) (*commonApi.ProfilingDeleteRes, error) {
	return &commonApi.ProfilingDeleteRes{}, diagnosticservice.Delete(ctx, diagnostics.TargetServer, req.Ids)
}
