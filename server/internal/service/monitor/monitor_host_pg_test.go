package monitor

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// testHostNodes 返回 count 个本测试专用的节点标识，测试结束时删掉它们的样本。
func testHostNodes(t *testing.T, prefix string, count int) []string {
	t.Helper()
	nodes := make([]string, 0, count)
	for index := 0; index < count; index++ {
		nodes = append(nodes, fmt.Sprintf("%s-%d-%d", prefix, index, snowflake.GenID()))
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.monitor_host_sample WHERE instance_id IN(?)", nodes); err != nil {
			t.Errorf("cleanup host samples: %v", err)
		}
	})
	return nodes
}

// hostSampleCounts 返回各节点的样本条数。
func hostSampleCounts(t *testing.T, nodes []string) map[string]int {
	t.Helper()
	rows, err := g.DB().GetAll(context.Background(), "SELECT instance_id, count(*) AS samples FROM public.monitor_host_sample WHERE instance_id IN(?) GROUP BY instance_id", nodes)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, row := range rows {
		counts[row["instance_id"].String()] = row["samples"].Int()
	}
	return counts
}

// 每台 Server 各写各的样本：一次采集只往全局表 public.monitor_host_sample 写一条，记在本节点名下，不按租户逐个采集、逐个写；
// 两个节点各采一次就是两条，各在自己名下。防的是按租户扇出（租户越多同一台服务器同一时刻的样本越多），
// 或几个节点的样本记到同一个名下，按节点看时互相覆盖。
func TestHostSamplesAreRecordedPerNodePostgres(t *testing.T) {
	// 除平台租户外再建两个启用的租户：按租户扇出时每个节点会写出三条。
	pgtest.NewTenant(t)
	pgtest.NewTenant(t)
	nodes := testHostNodes(t, "sample-node", 2)

	for _, node := range nodes {
		if err := Default().collectHostSample(context.Background(), node); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := fmt.Sprint(hostSampleCounts(t, nodes)), fmt.Sprint(map[string]int{nodes[0]: 1, nodes[1]: 1}); got != want {
		t.Fatalf("samples per node = %s, want one sample under each node %s", got, want)
	}
}

// 本进程的采样循环一启动就采一次，之后按间隔接着采；ctx 结束（进程退出）后停止，不再写样本。
func TestHostSamplingRunsUntilTheContextEndsPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	nodes := testHostNodes(t, "sample-loop", 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		Default().runHostSampling(ctx, nodes[0], 20*time.Millisecond)
		close(done)
	}()

	deadline := time.Now().Add(10 * time.Second)
	for hostSampleCounts(t, nodes)[nodes[0]] < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("the sampling loop wrote %d samples in 10 seconds, want it to keep sampling", hostSampleCounts(t, nodes)[nodes[0]])
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the sampling loop did not stop after its context ended")
	}
	stopped := hostSampleCounts(t, nodes)[nodes[0]]
	time.Sleep(100 * time.Millisecond)
	if got := hostSampleCounts(t, nodes)[nodes[0]]; got != stopped {
		t.Fatalf("the stopped sampling loop went on writing: %d samples, then %d", stopped, got)
	}
}

// 总览按节点列出各自最新的一条样本：每个节点只出现一次、是它自己最新的那条（不管别的节点的样本更新还是更旧），
// 超过 1 小时没上报的节点不列出。防的是只取全表最新一条，只看到碰巧最后写入的那台。
func TestMonitorOverviewListsTheLatestSampleOfEachNodePostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	nodes := testHostNodes(t, "overview-node", 3)
	now := time.Now().UTC()
	if err := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		insertHostSamples(ctx, t, tx, []hostSample{
			{nodes[0], now.Add(-5 * time.Minute), true, 10, 10, 10, true, true},
			{nodes[0], now.Add(-time.Minute), true, 30, 30, 30, true, true},
			{nodes[1], now.Add(-30 * time.Minute), true, 90, 90, 90, true, true},
			{nodes[1], now.Add(-2 * time.Minute), false, 70, 70, 70, false, true},
			{nodes[2], now.Add(-2 * time.Hour), true, 50, 50, 50, true, true},
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	overview, err := Default().Overview(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant}), &model.MonitorRangeInput{Range: "24h"})
	if err != nil {
		t.Fatal(err)
	}
	hosts := map[string][]model.MonitorHostTrendItem{}
	for _, host := range overview.Hosts {
		hosts[host.InstanceId] = append(hosts[host.InstanceId], host)
	}
	if latest := hosts[nodes[0]]; len(latest) != 1 || latest[0].CpuPercent != 30 || !latest[0].Available || !latest[0].DatabaseAvailable {
		t.Errorf("%s in overview = %+v, want its own latest sample once (cpu 30, available)", nodes[0], latest)
	}
	if latest := hosts[nodes[1]]; len(latest) != 1 || latest[0].CpuPercent != 70 || latest[0].Available || latest[0].DatabaseAvailable {
		t.Errorf("%s in overview = %+v, want its own latest sample once (cpu 70, unavailable, database down)", nodes[1], latest)
	}
	if stale := hosts[nodes[2]]; len(stale) != 0 {
		t.Errorf("a node silent for two hours is still listed: %+v", stale)
	}
}

// 主机趋势按时间段列出每个节点：24 小时档一个节点每小时一行，各项取这一小时采集完整的样本的峰值，这一小时有一次采集不完整
// 就记为不可用。防的是只取最新的若干条样本：每台 Server 每分钟各采一条，节点一多，「24 小时趋势」只剩最近几十分钟，
// 早些时候的节点整段看不到。
func TestHostTrendListsEveryNodeAcrossTheWholeRangePostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	nodes := testHostNodes(t, "trend-node", 2)
	now := time.Now().UTC()
	earlier := now.Add(-20 * time.Hour).Truncate(time.Hour)
	samples := []hostSample{
		{nodes[1], earlier.Add(10 * time.Minute), true, 30, 40, 50, true, true},
		{nodes[1], earlier.Add(20 * time.Minute), true, 60, 20, 50, true, true},
		{nodes[1], earlier.Add(30 * time.Minute), false, 99, 99, 99, false, true},
	}
	const recentMinutes = 150
	for minute := range recentMinutes {
		samples = append(samples, hostSample{nodes[0], now.Add(-time.Duration(minute) * time.Minute), true, 10, 10, 10, true, true})
	}
	if err := g.DB().Transaction(context.Background(), func(ctx context.Context, tx gdb.TX) error {
		insertHostSamples(ctx, t, tx, samples)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	trend, err := Default().HostTrend(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant}), &model.MonitorRangeInput{Range: "24h"})
	if err != nil {
		t.Fatal(err)
	}
	var earlierRows []model.MonitorHostTrendItem
	recentRows := 0
	for _, item := range trend.Items {
		switch item.InstanceId {
		case nodes[1]:
			earlierRows = append(earlierRows, item)
		case nodes[0]:
			recentRows++
		}
	}
	if len(earlierRows) != 1 || earlierRows[0].CpuPercent != 60 || earlierRows[0].MemoryPercent != 40 || earlierRows[0].Available || earlierRows[0].DatabaseAvailable {
		t.Errorf("the node sampled 20 hours ago = %+v, want one row with the hour's peaks of complete samples (cpu 60, memory 40), unavailable, database down", earlierRows)
	}
	// 最近 150 分钟的样本落在 3 到 4 个整点时段里，每段一行。
	if recentRows < 3 || recentRows > 4 {
		t.Errorf("the node sampled every minute has %d rows, want one per hour", recentRows)
	}
}
