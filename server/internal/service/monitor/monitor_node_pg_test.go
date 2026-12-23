package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/servernode"
	"vogo/internal/model"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

type nodeSample struct {
	host       string
	node       int64
	at         time.Time
	available  bool
	cpu        float64
	goroutines int
}

func insertNodeSamples(t *testing.T, samples []nodeSample) {
	t.Helper()
	for _, sample := range samples {
		message := ""
		if !sample.available {
			message = monitorSampleIssuesKey
		}
		if _, err := g.DB().Exec(context.Background(), `INSERT INTO public.monitor_host_sample
			(id,instance_id,node_id,sampled_at,available,cpu_percent,goroutine_num,database_available,redis_available,message,text_params)
			VALUES($1,$2,$3,$4,$5,$6,$7,true,true,$8,'{"issues":[{"key":"monitor.cpu_unavailable"}]}')`,
			snowflake.GenID(), sample.host, sample.node, sample.at, sample.available, sample.cpu, sample.goroutines, message); err != nil {
			t.Fatal(err)
		}
	}
}

// 节点详情只认节点号和主机名都相同的样本。防的是同一台机器上另一个进程、或以前用过这个节点号的别的机器的样本混进来。
// 没有完整样本的时间段是空值，不画成 0。
func TestNodeMetricsOnlyUseSamplesOfThatNodePostgres(t *testing.T) {
	pgtest.RequireDB(t)
	hosts := testHostNodes(t, "node-metrics", 2)
	now := time.Now().UTC()
	insertNodeSamples(t, []nodeSample{
		{hosts[0], 0, now.Add(-10 * time.Hour), true, 20, 100},
		{hosts[0], 0, now.Add(-10*time.Hour + time.Second), true, 35, 90},
		{hosts[0], 0, now.Add(-5 * time.Hour), false, 99, 999},
		{hosts[0], 0, now.Add(-time.Second), false, 50, 120},
		{hosts[0], 1, now.Add(-10*time.Hour + 2*time.Second), true, 80, 800},
		{hosts[1], 0, now.Add(-3 * time.Hour), true, 90, 900},
	})

	metrics, err := Default().NodeMetrics(context.Background(), &model.MonitorNodeMetricsInput{NodeId: 0, Hostname: hosts[0], Range: "24h"})
	if err != nil {
		t.Fatal(err)
	}

	cpuPeak, goroutinePeak, filled := 0.0, 0, 0
	for _, point := range metrics.Items {
		if (point.CpuPercent == nil) != (point.Goroutines == nil) {
			t.Fatalf("point %s mixes empty and filled values", point.At)
		}
		if point.CpuPercent == nil {
			continue
		}
		filled++
		cpuPeak = max(cpuPeak, *point.CpuPercent)
		goroutinePeak = max(goroutinePeak, *point.Goroutines)
	}
	if len(metrics.Items) < 24 || filled < 1 || filled > 2 || cpuPeak != 35 || goroutinePeak != 100 {
		t.Errorf("trend has %d points, %d filled, cpu peak %v, goroutine peak %d; want the whole day with only this node's complete samples (35, 100)",
			len(metrics.Items), filled, cpuPeak, goroutinePeak)
	}
	if latest := metrics.Latest; latest == nil || latest.CpuPercent != 50 || latest.Available || latest.Message == "" || latest.Goroutines != 120 {
		t.Errorf("latest = %+v, want this node's newest sample with its collection message", latest)
	}

	empty, err := Default().NodeMetrics(context.Background(), &model.MonitorNodeMetricsInput{NodeId: 5, Hostname: hosts[0], Range: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Latest != nil {
		t.Errorf("a node without samples got %+v", empty.Latest)
	}
}

// 本进程采的样本记上自己的节点号，节点详情才查得到。
func TestHostSampleRecordsTheNodeNumberPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	host := testHostNodes(t, "node-number", 1)[0]
	servernode.Set(servernode.Identity{NodeID: 7, InstanceID: host})

	if err := Default().collectHostSample(context.Background(), host); err != nil {
		t.Fatal(err)
	}

	metrics, err := Default().NodeMetrics(context.Background(), &model.MonitorNodeMetricsInput{NodeId: 7, Hostname: host, Range: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	if metrics.Latest == nil || metrics.Latest.MemoryTotal <= 0 || metrics.Latest.Goroutines <= 0 {
		t.Fatalf("latest = %+v, want the sample this process just collected", metrics.Latest)
	}
}

// 每次采样顺便把本机的磁盘分区写进自己的节点记录；没领节点号时不写，也不报错。
func TestHostSamplingReportsTheDisksPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	host := testHostNodes(t, "node-disks", 1)[0]
	const nodeID = 1013
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.server_node WHERE node_id=$1", nodeID)
	})
	if _, err := g.DB().Exec(context.Background(), "INSERT INTO public.server_node(node_id,instance_id,hostname,lease_until) VALUES($1,$2,$2,NOW()+interval '1 minute')", nodeID, host); err != nil {
		t.Fatal(err)
	}
	servernode.Set(servernode.Identity{NodeID: nodeID, InstanceID: host})

	Default().collectHostSampleOnce(context.Background(), host)

	nodes, err := servernode.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range nodes {
		if node.NodeID == nodeID {
			if node.HostDisksAt == nil || len(node.HostDisks) == 0 || node.HostDisks[0].Total <= 0 {
				t.Fatalf("disks = %+v at %v", node.HostDisks, node.HostDisksAt)
			}
			return
		}
	}
	t.Fatal("the node is missing")
}
