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
	ctx = pgmodel.WithListPosition(ctx, pgmodel.ListPosition{KnownTotal: req.KnownTotal, AnchorId: req.AnchorId, AnchorIndex: req.AnchorIndex})
	data, err := c.agentManagerSvc.DiagnosticList(ctx, agentmodel.DiagnosticListInput{
		PageInput:            agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		RuntimeEnvironmentId: req.EnvironmentId, NodeId: req.NodeId, AgentType: req.AgentType,
		CollectedFrom: req.CollectedFrom, CollectedTo: req.CollectedTo,
	})
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: toAPIItems(data.Items), Total: data.Total, TotalCapped: data.TotalCapped}, nil
}
