package agentmanager

import (
	"context"

	adminapi "vogo/api/admin/agentmanager"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerService "vogo/internal/service/agentmanager"
)

func (c *cAgentManager) DiagnosticList(ctx context.Context, req *adminapi.DiagnosticListReq) (*adminapi.DiagnosticListRes, error) {
	ctx, sortErr := listfilter.WithSort(ctx, "taskDiagnostic", req.SortBy, req.SortDirection)
	if sortErr != nil {
		return nil, sortErr
	}
	ctx = pgmodel.WithExactListTotal(ctx, req.ExactTotal)
	data, err := agentmanagerService.AgentManager().DiagnosticList(ctx, agentmodel.DiagnosticListInput{
		PageInput:            agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		RuntimeEnvironmentId: req.EnvironmentId, NodeId: req.NodeId, AgentType: req.AgentType,
		CollectedFrom: req.CollectedFrom, CollectedTo: req.CollectedTo,
	})
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.DiagnosticItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, adminapi.DiagnosticItem{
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
	return &adminapi.DiagnosticListRes{Items: items, Total: data.Total, TotalCapped: data.TotalCapped}, nil
}
