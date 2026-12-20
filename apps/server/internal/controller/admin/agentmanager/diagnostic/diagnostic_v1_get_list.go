package diagnostic

import (
	"context"

	"vogo/api/admin/agentmanager/diagnostic/v1"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	agentmodel "vogo/internal/model/agentmanager"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "taskDiagnostic", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	data, err := c.agentManagerSvc.DiagnosticList(ctx, agentmodel.DiagnosticListInput{
		PageInput:            agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		RuntimeEnvironmentId: req.EnvironmentId, NodeId: req.NodeId, AgentType: req.AgentType,
		CollectedFrom: req.CollectedFrom, CollectedTo: req.CollectedTo,
	})
	if err != nil {
		return nil, err
	}
	items := make([]v1.Item, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.Item{
			Id: item.Id, EnvironmentId: item.RuntimeEnvironmentId, EnvironmentName: item.EnvironmentName,
			NodeId: item.NodeId, AgentId: item.AgentId, AgentName: item.AgentName, AgentType: item.AgentType,
			CollectedAt: item.CollectedAt, CpuPercent: item.CpuPercent, MemoryBytes: item.MemoryBytes,
			HeapBytes: item.HeapBytes, DiskFreeBytes: item.DiskFreeBytes, Goroutines: item.Goroutines,
			GcPauseNs: item.GcPauseNs, OpenFds: item.OpenFds, RunningTasks: item.RunningTasks,
			QueueDepth: item.QueueDepth, SpoolBytes: item.SpoolBytes, OutboxItems: item.OutboxItems,
			DeadLetterItems: item.DeadLetterItems, ReconnectCount: item.ReconnectCount,
			WebsocketRttMs: item.WebsocketRttMs, UnavailableMetrics: item.UnavailableMetrics,
			HandlerMetrics: item.HandlerMetrics,
		})
	}
	return &v1.GetListRes{Items: items, Total: data.Total, TotalCapped: data.TotalCapped}, nil
}
