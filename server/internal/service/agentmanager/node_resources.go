package agentmanager

import (
	"context"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo-agent-hostdisk"

	"vogo/internal/dao"
	"vogo/internal/library/trendrange"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

// nodeResourcesFreshFor 是一次上报至少在多长时间内算「现在」的数字；上报间隔配得更长时按两个间隔算（漏一次不算过期）。
const nodeResourcesFreshFor = 5 * time.Minute

// NodeResources 返回一个 Agent 节点最近一次上报的机器、进程和磁盘分区情况，以及一段时间的趋势，不分 Agent 类型。
// 离线的节点也返回，标为过期。
func (s *Service) NodeResources(ctx context.Context, nodeID int64, rangeName string) (*agentmodel.NodeResources, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	if err := ensurePositiveID(nodeID, "agent.name_node_id"); err != nil {
		return nil, err
	}
	tenantID := tenantIDFromContext(ctx)
	spec := trendrange.Resolve(rangeName, time.Now())
	output := &agentmodel.NodeResources{Range: spec.Name, Points: []agentmodel.NodeTrendPoint{}, Disks: []hostdisk.Disk{}}
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		var node entity.AgentNode
		if err := normalizeOptionalScan(tx.Model(dao.AgentNode.Table()).Ctx(txCtx).
			Fields("id,runtime_environment_id,agent_type,status,host_disks,host_disks_at").
			Where(do.AgentNode{Id: nodeID, TenantId: tenantID}).Scan(&node)); err != nil {
			return err
		}
		if node.Id == 0 {
			return adminBusinessError("agent.node_not_found")
		}
		if node.HostDisksAt != nil {
			if err := node.HostDisks.Scan(&output.Disks); err != nil {
				return err
			}
			output.DisksAt = formatDBTime(node.HostDisksAt)
		}
		sampleID, err := tx.Model(dao.AgentDiagnosticSample.Table()).Ctx(txCtx).Fields("id").
			Where(do.AgentDiagnosticSample{TenantId: tenantID, NodeId: nodeID}).OrderDesc("collected_at").Limit(1).Value()
		if err != nil || sampleID.IsEmpty() {
			return err
		}
		items, err := diagnosticItems(txCtx, tenantID, []int64{sampleID.Int64()}, diagnosticListOrder)
		if err != nil || len(items) == 0 {
			return err
		}
		output.Latest = &items[0]
		if output.Points, err = nodeTrendTx(txCtx, tx, tenantID, nodeID, spec); err != nil {
			return err
		}
		var configuration entity.AgentConfiguration
		if err = normalizeOptionalScan(tx.Model(dao.AgentConfiguration.Table()).Ctx(txCtx).Fields("settings").
			Where(do.AgentConfiguration{TenantId: tenantID, RuntimeEnvironmentId: node.RuntimeEnvironmentId,
				AgentType: node.AgentType, Status: "enabled"}).Scan(&configuration)); err != nil {
			return err
		}
		collectedAt, err := time.Parse(time.RFC3339Nano, output.Latest.CollectedAt)
		if err != nil {
			return err
		}
		output.Stale = nodeResourcesStale(node.Status, collectedAt, diagnosticInterval(configuration.Settings), time.Now())
		return nil
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

// nodeTrendTx 按时间段取峰值，每段走一次 (tenant_id, node_id, collected_at) 索引；没有采样的段各项为空，图上断开。
// 采不到的指标在库里存 0，名字记在 handler_metrics 里，算峰值时排除。
func nodeTrendTx(ctx context.Context, tx gdb.TX, tenantID string, nodeID int64, spec trendrange.Range) ([]agentmodel.NodeTrendPoint, error) {
	var rows []struct {
		At                *gtime.Time `json:"at"`
		HostCpuPercent    *float64    `json:"host_cpu"`
		HostMemoryPercent *float64    `json:"host_memory"`
		HostDiskPercent   *float64    `json:"host_disk"`
		CpuPercent        *float64    `json:"cpu"`
		MemoryBytes       *int64      `json:"memory"`
		Goroutines        *int        `json:"goroutines"`
	}
	query := trendrange.PointsSQL(spec.Interval, 1, 2) + `
		SELECT p.at, s.*
		  FROM points p
		 CROSS JOIN LATERAL (
			SELECT MAX(host_cpu_percent) ` + availableDiagnostic("hostCpuPercent") + ` AS host_cpu,
			       MAX(host_memory_used * 100.0 / NULLIF(host_memory_total, 0)) AS host_memory,
			       MAX(host_disk_percent) ` + availableDiagnostic("hostDisks") + ` AS host_disk,
			       MAX(cpu_percent) ` + availableDiagnostic("cpuPercent") + ` AS cpu,
			       MAX(memory_bytes) ` + availableDiagnostic("memoryBytes") + ` AS memory,
			       MAX(goroutines) AS goroutines
			  FROM ` + dao.AgentDiagnosticSample.Table() + `
			 WHERE tenant_id = $3 AND node_id = $4 AND collected_at >= p.lo AND collected_at < p.hi
		 ) s
		 ORDER BY p.at`
	if err := tx.Ctx(ctx).Raw(query, spec.Since, spec.Until, tenantID, nodeID).Scan(&rows); err != nil {
		return nil, err
	}
	points := make([]agentmodel.NodeTrendPoint, 0, len(rows))
	for _, row := range rows {
		points = append(points, agentmodel.NodeTrendPoint{At: formatDBTime(row.At), HostCpuPercent: row.HostCpuPercent,
			HostMemoryPercent: row.HostMemoryPercent, HostDiskPercent: row.HostDiskPercent, CpuPercent: row.CpuPercent,
			MemoryBytes: row.MemoryBytes, Goroutines: row.Goroutines})
	}
	return points, nil
}

// ownDiskPercent 是程序目录所在分区的使用率，没采到磁盘分区时为 0（hostDisks 会记在采不到的指标里）。
func ownDiskPercent(disks []hostdisk.Disk) float64 {
	for _, disk := range disks {
		if disk.Own {
			return disk.UsedPercent
		}
	}
	return 0
}

func nodeResourcesStale(status string, collectedAt time.Time, interval time.Duration, now time.Time) bool {
	if status != "online" && status != "draining" {
		return true
	}
	return now.Sub(collectedAt) > max(nodeResourcesFreshFor, 2*interval)
}

// validHostFigures 检查所在机器的数字：Agent 在租户的机器上，报什么都有可能，不合理的整份拒绝，不入库。
func validHostFigures(report agentmodel.DiagnosticReport) bool {
	if report.HostCpuPercent != nil && (*report.HostCpuPercent < 0 || *report.HostCpuPercent > 100) {
		return false
	}
	if (report.HostMemoryTotal == nil) != (report.HostMemoryUsed == nil) {
		return false
	}
	if report.HostMemoryTotal != nil && (*report.HostMemoryTotal <= 0 || *report.HostMemoryUsed < 0 || *report.HostMemoryUsed > *report.HostMemoryTotal) {
		return false
	}
	if len(report.HostDisks) > hostdisk.MaxDisks {
		return false
	}
	for _, disk := range report.HostDisks {
		if disk.MountPoint == "" || disk.Total <= 0 || disk.Used < 0 || disk.Used > disk.Total || disk.UsedPercent < 0 || disk.UsedPercent > 100 {
			return false
		}
		for _, text := range []string{disk.MountPoint, disk.Device, disk.FSType} {
			if utf8.RuneCountInString(text) > hostdisk.MaxTextLength {
				return false
			}
		}
	}
	return true
}
