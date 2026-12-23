package diagnostic

import (
	"context"

	"vogo/api/admin/agentmanager/diagnostic/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) GetAnalysis(ctx context.Context, req *v1.GetAnalysisReq) (*v1.GetAnalysisRes, error) {
	data, err := c.agentManagerSvc.DiagnosticAnalysis(ctx, agentmodel.DiagnosticAnalysisInput{
		NodeId: req.NodeId, CollectedFrom: req.CollectedFrom, CollectedTo: req.CollectedTo,
	})
	if err != nil {
		return nil, err
	}
	points := make([]v1.TrendPoint, 0, len(data.Points))
	for _, point := range data.Points {
		points = append(points, v1.TrendPoint{
			At: point.At, CpuPercent: point.CpuPercent, MemoryBytes: point.MemoryBytes,
			QueueDepth: point.QueueDepth, WebsocketRttMs: point.WebsocketRttMs,
			HostCpuPercent: point.HostCpuPercent, HostMemoryPercent: point.HostMemoryPercent,
		})
	}
	return &v1.GetAnalysisRes{
		From: data.From, To: data.To, BucketSeconds: data.BucketSeconds, SampleCount: data.SampleCount,
		FirstReconnectCount: data.FirstReconnectCount, Recent: toAPIItems(data.Recent), Points: points,
	}, nil
}
