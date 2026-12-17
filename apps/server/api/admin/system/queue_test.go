package system

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"
)

// 任务中心的执行记录与告警投递不属于业务队列。
func TestQueueRequestsAcceptOnlyBusinessQueues(t *testing.T) {
	ctx := context.Background()
	for _, req := range []any{
		QueueListReq{Page: 1, PageSize: 10, Queue: "job_execution"},
		QueueRetryReq{Queue: "job_alert_event", Ids: []int64{1}},
		QueueCancelReq{Queue: "job_execution", Ids: []int64{1}},
	} {
		if err := gvalid.New().Data(req).Run(ctx); err == nil {
			t.Fatalf("task-center queue accepted: %+v", req)
		}
	}
	if err := gvalid.New().Data(QueueListReq{Page: 1, PageSize: 10, Queue: "export_task"}).Run(ctx); err != nil {
		t.Fatalf("business queue rejected: %v", err)
	}
}
