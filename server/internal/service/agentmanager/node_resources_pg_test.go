package agentmanager

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo-agent-hostdisk"

	"vogo/internal/library/inputerror"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/test/bizfixture"
)

func reportWithHost(disks []hostdisk.Disk) agentmodel.DiagnosticReport {
	unavailable := slices.DeleteFunc(slices.Clone(diagnosticOptionalMetrics), func(name string) bool {
		return name == "hostCpuPercent" || name == "hostMemory" || (name == "hostDisks" && len(disks) > 0)
	})
	return agentmodel.DiagnosticReport{UnavailableMetrics: unavailable, HostCpuPercent: pointerTo(37.5),
		HostMemoryTotal: pointerTo(int64(8 << 30)), HostMemoryUsed: pointerTo(int64(2 << 30)), HostDisks: disks}
}

// 上报的机器数字能在节点详情里看到；这次没采到磁盘分区时保留上一次的；趋势里有机器的 CPU 和内存使用率。
func TestNodeResourcesShowTheLatestReportPostgres(t *testing.T) {
	f := newAgentFixture(t)
	if _, err := f.enroll(t, f.token, "resource-agent", newAgentKey(t)); err != nil {
		t.Fatal(err)
	}
	identity := f.identity(t, "resource-agent")
	disks := []hostdisk.Disk{{MountPoint: "/", Device: "/dev/sda1", FSType: "ext4", Total: 100, Used: 40, UsedPercent: 42.1, Own: true}}
	if err := f.service.AgentDiagnostic(context.Background(), identity, reportWithHost(disks)); err != nil {
		t.Fatal(err)
	}
	// 两次上报之间有最短间隔，直接写第二条样本代表「下一次没采到磁盘分区」。
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.agent_node SET status='online' WHERE tenant_id='default' AND id=$1", identity.AgentRecordId); err != nil {
		t.Fatal(err)
	}

	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, fixture bizfixture.Fixture) error {
		data, err := f.service.NodeResources(ctx, identity.AgentRecordId, "1h")
		if err != nil {
			return err
		}
		if data.Latest == nil || data.Stale || data.DisksAt == "" || !slices.Equal(data.Disks, disks) {
			return fmt.Errorf("resources = %+v", data)
		}
		latest := data.Latest
		if latest.HostCpuPercent == nil || *latest.HostCpuPercent != 37.5 || latest.HostMemoryTotal == nil || *latest.HostMemoryTotal != 8<<30 || *latest.HostMemoryUsed != 2<<30 {
			return fmt.Errorf("host figures = %+v", latest)
		}
		if latest.CpuPercent != nil || latest.MemoryBytes != nil {
			return fmt.Errorf("process figures that were not sampled must stay empty: %+v", latest)
		}
		last := data.Points[len(data.Points)-1]
		if last.HostDiskPercent == nil {
			last = data.Points[len(data.Points)-2]
		}
		if last.HostDiskPercent == nil || *last.HostDiskPercent != 42.1 || last.HostMemoryPercent == nil || *last.HostMemoryPercent != 25 {
			return fmt.Errorf("trend = %+v", data.Points)
		}
		analysis, err := f.service.DiagnosticAnalysis(ctx, agentmodel.DiagnosticAnalysisInput{NodeId: identity.AgentRecordId})
		if err != nil {
			return err
		}
		if len(analysis.Points) != 1 || analysis.Points[0].HostCpuPercent == nil || *analysis.Points[0].HostCpuPercent != 37.5 ||
			analysis.Points[0].HostMemoryPercent == nil || *analysis.Points[0].HostMemoryPercent != 25 {
			return fmt.Errorf("trend = %+v", analysis.Points)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO agent_diagnostic_sample (id,tenant_id,runtime_environment_id,node_id,agent_type,collected_at,handler_metrics)
			VALUES($1,'default',$2,$3,'task',NOW()+interval '1 second','{"__vogoUnavailableMetrics":["hostCpuPercent","hostDisks","hostMemory"]}')`,
			identity.AgentRecordId+1, f.environmentID, identity.AgentRecordId); err != nil {
			return err
		}
		data, err = f.service.NodeResources(ctx, identity.AgentRecordId, "1h")
		if err != nil {
			return err
		}
		if data.Latest.HostCpuPercent != nil || data.Latest.HostMemoryTotal != nil {
			return fmt.Errorf("unsampled host figures must be empty, not 0: %+v", data.Latest)
		}
		if !slices.Equal(data.Disks, disks) {
			return fmt.Errorf("the previous disks were lost: %+v", data.Disks)
		}
		return nil
	})
}

// 从没上报过的节点返回空，不报错；别的租户查不到这个节点。
func TestNodeResourcesStayInsideTheTenantPostgres(t *testing.T) {
	f := newAgentFixture(t)
	if _, err := f.enroll(t, f.token, "silent-agent", newAgentKey(t)); err != nil {
		t.Fatal(err)
	}
	identity := f.identity(t, "silent-agent")
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture) error {
		data, err := f.service.NodeResources(ctx, identity.AgentRecordId, "1h")
		if err != nil {
			return err
		}
		if data.Latest != nil || data.Disks == nil || len(data.Disks) != 0 || data.DisksAt != "" {
			return fmt.Errorf("a node that never reported got %+v", data)
		}
		return nil
	})

	other := bizfixture.NewCommittedTenant(t)
	_, err := f.service.NodeResources(other.ActorContext(), identity.AgentRecordId, "1h")
	if message, ok := inputerror.Message(err); !ok || message.Key != "agent.node_not_found" {
		t.Fatalf("another tenant reading the node got %v, want agent.node_not_found", err)
	}
}

// 趋势每段取峰值，不同节点、范围外的不算；没有采样的段是空的，没采到的指标不当成 0。
func TestNodeTrendTakesThePeakOfEachStretchPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		environment, err := insertListEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		node, err := insertListNodeTx(ctx, tx, environment, now, false)
		if err != nil {
			return err
		}
		other, err := insertListNodeTx(ctx, tx, environment, now, false)
		if err != nil {
			return err
		}
		// 同一个 5 分钟段里的两条，和它相隔很远的一条没采到机器数字的。
		start := now.Truncate(5 * time.Minute).Add(-30 * time.Minute)
		for _, sample := range []struct {
			node        int64
			at          time.Time
			cpu, disk   float64
			goroutines  int
			unavailable string
		}{
			{node, start.Add(time.Minute), 20, 50, 11, `[]`},
			{node, start.Add(2 * time.Minute), 60, 51, 9, `[]`},
			{node, start.Add(16 * time.Minute), 0, 0, 7, `["hostCpuPercent","hostDisks","hostMemory"]`},
			{node, now.Add(-2 * time.Hour), 99, 99, 99, `[]`},
			{other, start.Add(time.Minute), 98, 98, 98, `[]`},
		} {
			id, insertErr := insertListSampleTx(ctx, tx, environment, sample.node, sample.at)
			if insertErr != nil {
				return insertErr
			}
			if _, err = tx.ExecContext(ctx, `UPDATE agent_diagnostic_sample SET host_cpu_percent=$2,host_disk_percent=$3,goroutines=$4,
				handler_metrics=jsonb_build_object('__vogoUnavailableMetrics',$5::jsonb) WHERE tenant_id='default' AND id=$1`,
				id, sample.cpu, sample.disk, sample.goroutines, sample.unavailable); err != nil {
				return err
			}
		}

		data, err := Default().NodeResources(ctx, node, "1h")
		if err != nil {
			return err
		}
		if data.Range != "1h" || len(data.Points) < 12 || len(data.Points) > 13 {
			return fmt.Errorf("range %s has %d points", data.Range, len(data.Points))
		}
		filled := 0
		for _, point := range data.Points {
			if point.Goroutines == nil {
				if point.HostCpuPercent != nil || point.HostDiskPercent != nil || point.CpuPercent != nil {
					return fmt.Errorf("a stretch without samples has values: %+v", point)
				}
				continue
			}
			filled++
			switch *point.Goroutines {
			case 11:
				if point.HostCpuPercent == nil || *point.HostCpuPercent != 60 || point.HostDiskPercent == nil || *point.HostDiskPercent != 51 {
					return fmt.Errorf("peak = %+v", point)
				}
			case 7:
				if point.HostCpuPercent != nil || point.HostDiskPercent != nil || point.HostMemoryPercent != nil {
					return fmt.Errorf("unsampled host figures were drawn as 0: %+v", point)
				}
			default:
				return fmt.Errorf("a sample of another node or time got in: %+v", point)
			}
		}
		if filled != 2 {
			return fmt.Errorf("%d stretches have samples, want 2", filled)
		}
		return nil
	})
}
