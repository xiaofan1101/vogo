package servercenter

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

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
