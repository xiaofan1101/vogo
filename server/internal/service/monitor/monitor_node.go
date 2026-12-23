package monitor

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/trendrange"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/utility/viewtime"
)

type monitorNodeTrendRow struct {
	At                 *gtime.Time `json:"at"`
	CpuPercent         *float64    `json:"cpu_percent"`
	MemoryPercent      *float64    `json:"memory_percent"`
	DiskPercent        *float64    `json:"disk_percent"`
	ProcessCpuPercent  *float64    `json:"process_cpu_percent"`
	ProcessMemoryBytes *int64      `json:"process_memory_bytes"`
	GoroutineNum       *int        `json:"goroutine_num"`
}

// NodeMetrics 返回一台 Server 节点最近一条样本和一段时间的趋势（时间段同主机趋势，各项取峰值）。
// 进程重启后多半领回原来的节点号，所以重启之前的样本也在里面，能看到退出前的情况。
func (s *MonitorService) NodeMetrics(ctx context.Context, input *model.MonitorNodeMetricsInput) (*model.MonitorNodeMetricsOutput, error) {
	spec := trendrange.Resolve(input.Range, time.Now())
	instanceId := monitorInstanceIdOf(input.Hostname)
	output := &model.MonitorNodeMetricsOutput{Range: spec.Name, Items: []model.MonitorNodeTrendPoint{}}

	var latest *entity.MonitorHostSample
	if err := pgmodel.Public(ctx, dao.MonitorHostSample).
		Where(do.MonitorHostSample{InstanceId: instanceId, NodeId: input.NodeId}).
		OrderDesc(dao.MonitorHostSample.Columns().SampledAt).Limit(1).Scan(&latest); err != nil {
		return nil, err
	}
	if latest == nil {
		return output, nil
	}
	output.Latest = monitorNodeSample(ctx, latest)

	var rows []monitorNodeTrendRow
	query := fmt.Sprintf(`%s
		SELECT p.at, s.*
		  FROM points p
		 CROSS JOIN LATERAL (
			SELECT MAX(cpu_percent) AS cpu_percent, MAX(memory_percent) AS memory_percent, MAX(disk_percent) AS disk_percent,
			       MAX(process_cpu_percent) AS process_cpu_percent, MAX(process_memory_bytes) AS process_memory_bytes,
			       MAX(goroutine_num) AS goroutine_num
			  FROM public.monitor_host_sample
			 WHERE instance_id = $3 AND node_id = $4 AND available AND sampled_at >= p.lo AND sampled_at < p.hi
		 ) s
		 ORDER BY p.at`, trendrange.PointsSQL(spec.Interval, 1, 2))
	if err := g.DB().Ctx(ctx).Raw(query, spec.Since, spec.Until, instanceId, input.NodeId).Scan(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		output.Items = append(output.Items, model.MonitorNodeTrendPoint{At: viewtime.Format(row.At),
			CpuPercent: row.CpuPercent, MemoryPercent: row.MemoryPercent, DiskPercent: row.DiskPercent,
			ProcessCpuPercent: row.ProcessCpuPercent, ProcessMemory: row.ProcessMemoryBytes, Goroutines: row.GoroutineNum})
	}
	return output, nil
}

func monitorNodeSample(ctx context.Context, row *entity.MonitorHostSample) *model.MonitorNodeSample {
	return &model.MonitorNodeSample{At: viewtime.Format(row.SampledAt), Available: row.Available, CpuPercent: row.CpuPercent,
		MemoryTotal: row.MemoryTotal, MemoryUsed: row.MemoryUsed, MemoryPercent: row.MemoryPercent,
		DiskTotal: row.DiskTotal, DiskUsed: row.DiskUsed, DiskPercent: row.DiskPercent,
		ProcessCpuPercent: row.ProcessCpuPercent, ProcessMemory: row.ProcessMemoryBytes, Goroutines: row.GoroutineNum,
		DatabaseAvailable: row.DatabaseAvailable, RedisAvailable: row.RedisAvailable,
		Message: i18n.Stored(ctx, row.Message, storedParamsJSON(row.TextParams))}
}
