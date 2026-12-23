package v1

import "github.com/gogf/gf/v2/frame/g"

// RunningTasksReq 查一台 Server 节点正在执行的定时任务，instanceId 的作用同 MetricsReq。
type RunningTasksReq struct {
	g.Meta     `path:"/nodes/running-tasks" method:"get" tags:"Server中心" summary:"Server 节点的运行中任务"`
	NodeId     int64  `json:"nodeId" v:"between:0,1023#monitor.server_node_not_found"`
	InstanceId string `json:"instanceId" v:"required|max-length:128#monitor.server_node_not_found|monitor.server_node_not_found"`
}

type RunningTasksRes struct {
	Items []RunningTask `json:"items" dc:"先开始的在前，最多 100 条"`
}

type RunningTask struct {
	Id          int64  `json:"id,string"`
	TaskName    string `json:"taskName"`
	TriggerKind string `json:"triggerKind"`
	StartedAt   string `json:"startedAt"`
	DurationMs  int64  `json:"durationMs"`
}
