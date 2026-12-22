package apisweep

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/lib/pq"

	"vogo/internal/cmd"
	"vogo/internal/consts"
)

// 后台阶段：接口都调完以后，先把每个定时任务手动排一次队，再按正式启动的方式启动后台任务（通知投递、备份、定时任务引擎等），
// 等排队的执行都跑完。后台任务和定时任务处理函数里的数据库语句这样也执行到。这一段的两种接口调用在报告里记作 background 填法。
//
// 必须先排队再启动：引擎一启动就会自动排队（导出任务每 5 秒一次），不允许并发的任务已有排队或执行中的记录时，
// 手动执行会被拒绝（cron.run_pending），先启动再排就会时好时坏。
const (
	// backgroundWait 是等定时任务全部跑完的上限：内置任务都是短任务，超时说明有任务卡住，报出来。
	backgroundWait = 2 * time.Minute
	// backgroundPoll 是查定时任务执行记录的间隔。
	backgroundPoll = 500 * time.Millisecond
	// cronPageSize 一页取全部定时任务（内置任务几十个，分页上限 100）。
	cronPageSize = 100
	// cronQueuedOrRunning 是还没结束的执行状态：0 执行中、3 排队（见 service/monitor/cron 的状态常量）。
	cronQueuedOrRunning = "0,3"
)

func (s *sweep) background(t *testing.T) {
	t.Helper()
	requestIDs := s.queueAllCrons(t)
	ctx, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	if err := cmd.StartBackgroundForTest(ctx); err != nil {
		t.Fatal(err)
	}
	if pending := s.waitCrons(requestIDs); pending > 0 {
		t.Errorf("后台阶段：%d 个定时任务 %s 内没有跑完", pending, backgroundWait)
	}
}

// queueAllCrons 用「立即执行」接口把平台的每个定时任务各排一次，返回这些执行的请求编号（执行记录里是 manual:<编号>）。
func (s *sweep) queueAllCrons(t *testing.T) []string {
	t.Helper()
	list := s.byKey["GET /admin/cron/list"]
	run := s.byKey["POST /admin/cron/run"]
	res := s.do(list, s.env.platform, "background", request{query: map[string]any{"page": 1, "pageSize": cronPageSize}})
	data, _ := res.Data.(map[string]any)
	items, _ := data["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("后台阶段：定时任务列表是空的：code=%d %s", res.Code, res.Message)
	}
	var requestIDs []string
	for i, item := range items {
		row, _ := item.(map[string]any)
		requestID := fmt.Sprintf("apisweep-background-%04d-%d", i, time.Now().UnixNano())
		req := request{body: map[string]any{"id": row["id"], "requestId": requestID}}
		// test-data.sql 特意保留了一个未注册处理函数的停用任务，手动执行应明确拒绝。
		if row["invokeTarget"] == "vd_test_missing_handler" {
			req.wantError = &failureExpectation{Status: http.StatusBadRequest, Code: consts.CodeParamInvalid, Reason: "cron.handler_not_registered"}
		}
		res = s.do(run, s.env.platform, "background", req)
		if res.Code == consts.CodeSuccess {
			requestIDs = append(requestIDs, "manual:"+requestID)
		} else if req.wantError == nil {
			t.Errorf("后台阶段：定时任务 %v 未能排队，HTTP %d code=%d reason=%s", row["id"], res.Status, res.Code, res.Reason)
		}
	}
	return requestIDs
}

// waitCrons 等这些执行都结束（成功、失败、取消或结果未知都算结束），返回到时还没结束的个数。
func (s *sweep) waitCrons(requestIDs []string) int {
	deadline := time.Now().Add(backgroundWait)
	for {
		var pending int
		err := s.env.db.QueryRow(`SELECT count(*) FROM shared.sys_cron_log
			WHERE request_id = ANY($1) AND status IN (`+cronQueuedOrRunning+`)`, pq.Array(requestIDs)).Scan(&pending)
		if err == nil && pending == 0 || time.Now().After(deadline) {
			return pending
		}
		time.Sleep(backgroundPoll)
	}
}
