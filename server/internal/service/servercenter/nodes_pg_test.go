package servercenter

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	"vogo-agent-hostdisk"

	"vogo/internal/library/servernode"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

// 节点号会被新进程复用：详情开着的时候节点号换了主人，不能把新进程的数据当成原来那台的。
func TestNodeMetricsRejectAReusedNodeNumberPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	const nodeID = 1011
	host := "metrics-host"
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.server_node WHERE node_id=$1", nodeID)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.monitor_host_sample WHERE instance_id=$1", host)
	})
	if _, err := g.DB().Exec(ctx, "INSERT INTO public.server_node(node_id,instance_id,hostname,lease_until) VALUES($1,'new-process',$2,NOW()+interval '1 minute')", nodeID, host); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, "INSERT INTO public.monitor_host_sample(id,instance_id,node_id,sampled_at,available,cpu_percent) VALUES($1,$2,$3,NOW(),true,42)", snowflake.GenID(), host, nodeID); err != nil {
		t.Fatal(err)
	}

	if _, err := NodeMetrics(ctx, nodeID, "old-process", "1h"); err == nil {
		t.Error("the old process got the metrics of the process that took over its node number")
	}
	metrics, err := NodeMetrics(ctx, nodeID, "new-process", "1h")
	if err != nil {
		t.Fatal(err)
	}
	if metrics.Latest == nil || metrics.Latest.CpuPercent != 42 {
		t.Errorf("latest = %+v, want the sample of the running process", metrics.Latest)
	}
}

// 节点详情显示这台机器的磁盘分区和正在跑的定时任务。节点号会被复用、进程会崩溃：上一个进程留下的、
// 租约已过期的、别的节点的都不能算进来。
func TestNodeShowsItsDisksAndRunningTasksPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	const nodeID = 1012
	taskID := snowflake.GenID()
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.server_node WHERE node_id=$1", nodeID)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.sys_cron_log WHERE tenant_id='default' AND task_id=$1", taskID)
	})
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.server_node(node_id,instance_id,hostname,started_at,lease_until)
		VALUES($1,'running-process','running-host',NOW()-interval '1 hour',NOW()+interval '1 minute')`, nodeID); err != nil {
		t.Fatal(err)
	}
	insert := func(name string, node, status int, startedAgo, lease string) {
		t.Helper()
		id := snowflake.GenID()
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_cron_log(id,tenant_id,task_name,invoke_target,status,started_at,lease_until,task_id,definition_version,trigger_kind,request_id,server_node_id)
			VALUES($1,'default',$2,'x',$3,NOW()-$4::interval,NOW()+$5::interval,$6,1,'manual',$7,$8)`, id, name, status, startedAgo, lease, taskID, strconv.FormatInt(id, 10), node); err != nil {
			t.Fatal(err)
		}
	}
	insert("later", nodeID, 0, "1 minute", "1 minute")
	insert("earlier", nodeID, 0, "2 minutes", "1 minute")
	insert("finished", nodeID, 1, "3 minutes", "1 minute")
	insert("lease-expired", nodeID, 0, "4 minutes", "-1 minute")
	insert("previous-process", nodeID, 0, "2 hours", "1 minute")
	insert("other-node", nodeID+1, 0, "1 minute", "1 minute")

	items, err := RunningTasks(ctx, nodeID, "running-process")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].TaskName != "earlier" || items[1].TaskName != "later" || items[0].TriggerKind != "manual" || items[0].StartedAt == nil {
		t.Fatalf("running tasks = %+v", items)
	}
	if _, err = RunningTasks(ctx, nodeID, "old-process"); err == nil {
		t.Error("the old process got the tasks of the process that took over its node number")
	}

	previous, known := servernode.Current()
	servernode.Set(servernode.Identity{NodeID: nodeID, InstanceID: "running-process"})
	if known {
		t.Cleanup(func() { servernode.Set(previous) })
	}
	disks := []hostdisk.Disk{{MountPoint: "/", Device: "/dev/sda1", FSType: "ext4", Total: 100, Used: 40, UsedPercent: 42.1}}
	if err = servernode.ReportHostDisks(ctx, disks); err != nil {
		t.Fatal(err)
	}
	metrics, err := NodeMetrics(ctx, nodeID, "running-process", "1h")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(metrics.Disks, disks) || metrics.DisksAt == nil {
		t.Fatalf("disks = %+v at %v", metrics.Disks, metrics.DisksAt)
	}
}
