package execution

import (
	"context"

	"vogo/api/admin/jobcenter/execution/v1"
	jobmodel "vogo/internal/model/jobcenter"
)

func (c *ControllerV1) Logs(ctx context.Context, req *v1.LogsReq) (*v1.LogsRes, error) {
	data, err := c.jobCenterSvc.ExecutionLogs(ctx, jobmodel.ExecutionLogsInput{ExecutionId: req.ExecutionId, Cursor: req.Cursor, Limit: req.Limit})
	if err != nil {
		return nil, err
	}
	items := make([]v1.LogItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, v1.LogItem{Seq: item.Seq, ShardIndex: item.ShardIndex, AttemptNo: item.AttemptNo, Stream: item.Stream, Level: item.Level, Content: item.Content, LoggedAt: item.LoggedAt})
	}
	return &v1.LogsRes{Items: items, NextCursor: data.NextCursor, HasMore: data.HasMore, Terminal: data.Terminal}, nil
}
