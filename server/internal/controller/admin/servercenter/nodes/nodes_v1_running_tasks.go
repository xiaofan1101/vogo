package nodes

import (
	"context"
	"time"

	"vogo/api/admin/servercenter/nodes/v1"
	servercenterservice "vogo/internal/service/servercenter"
	"vogo/utility/viewtime"
)

// RunningTasks Server 节点正在执行的定时任务
func (c *ControllerV1) RunningTasks(ctx context.Context, req *v1.RunningTasksReq) (*v1.RunningTasksRes, error) {
	items, err := servercenterservice.RunningTasks(ctx, req.NodeId, req.InstanceId)
	if err != nil {
		return nil, err
	}
	res := &v1.RunningTasksRes{Items: make([]v1.RunningTask, 0, len(items))}
	for _, item := range items {
		res.Items = append(res.Items, v1.RunningTask{Id: item.Id, TaskName: item.TaskName, TriggerKind: item.TriggerKind,
			StartedAt: viewtime.Format(item.StartedAt), DurationMs: max(time.Since(item.StartedAt.Time).Milliseconds(), 0)})
	}
	return res, nil
}
