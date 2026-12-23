package agentmanager

import (
	"context"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	agentmodel "vogo/internal/model/agentmanager"
)

const (
	// diagnosticTrendPoints 是趋势线的点数：分析范围平均分成这么多段，每段一个点。
	diagnosticTrendPoints = 240
	// diagnosticDefaultWindow 是没选开始时间时的分析范围，从最后一条采样往前数。
	diagnosticDefaultWindow = 24 * time.Hour
	// diagnosticMaxWindow 是一次最多分析多长时间的采样，从最后一条采样往前数；开始时间更早时从这里开始。
	diagnosticMaxWindow = 31 * 24 * time.Hour
	// diagnosticRecentSamples 是带回的最近采样条数，页面用它们显示当前值和判断队列是否一直有积压。
	diagnosticRecentSamples = 3
)

// DiagnosticAnalysis 汇总一个节点的诊断采样：最近几条采样，加上按时间段取最大值的趋势。
// 在库里汇总，不把采样逐条读给页面；取最大值是为了不把短时的尖峰平均掉。
func (s *Service) DiagnosticAnalysis(ctx context.Context, input agentmodel.DiagnosticAnalysisInput) (*agentmodel.DiagnosticAnalysisOutput, error) {
	if err := requireAllDataScope(ctx); err != nil {
		return nil, err
	}
	output := &agentmodel.DiagnosticAnalysisOutput{Recent: []agentmodel.DiagnosticItem{}, Points: []agentmodel.DiagnosticTrendPoint{}}
	tenantID := tenantIDFromContext(ctx)
	err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		model, err := diagnosticSampleModel(txCtx, tenantID, agentmodel.DiagnosticListInput{
			NodeId: input.NodeId, CollectedFrom: input.CollectedFrom, CollectedTo: input.CollectedTo,
		})
		if err != nil {
			return err
		}
		recentIDs, err := model.Fields("d.id").Order(diagnosticListOrder).Limit(diagnosticRecentSamples).Array()
		if err != nil || len(recentIDs) == 0 {
			return err
		}
		ids := make([]int64, 0, len(recentIDs))
		for _, id := range recentIDs {
			ids = append(ids, id.Int64())
		}
		if output.Recent, err = diagnosticItems(txCtx, tenantID, ids, diagnosticListOrder); err != nil || len(output.Recent) == 0 {
			return err
		}
		latest, err := time.Parse(time.RFC3339Nano, output.Recent[0].CollectedAt)
		if err != nil {
			return err
		}
		from, to, err := diagnosticWindow(input, latest, time.Now().UTC())
		if err != nil {
			return err
		}
		return loadDiagnosticTrend(txCtx, tx, tenantID, input.NodeId, from, to, output)
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

// diagnosticWindow 定出实际分析的时间范围。latest 是条件内最后一条采样的时间：没选结束时间时到它为止，
// 离线的节点也能看到停之前的情况；选了将来的结束时间时到现在为止。
func diagnosticWindow(input agentmodel.DiagnosticAnalysisInput, latest, now time.Time) (time.Time, time.Time, error) {
	from, err := parseDiagnosticTime(input.CollectedFrom, "agent.diagnostic_from_invalid")
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	to, err := parseDiagnosticTime(input.CollectedTo, "agent.diagnostic_to_invalid")
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if to.IsZero() {
		to = latest
	} else if to.After(now) {
		to = now
		if latest.After(now) {
			to = latest
		}
	}
	if from.IsZero() {
		from = latest.Add(-diagnosticDefaultWindow)
	}
	if earliest := latest.Add(-diagnosticMaxWindow); from.Before(earliest) {
		from = earliest
	}
	return from, to, nil
}

// availableDiagnostic 是聚合时排除「没采到」的样本的条件：采不到的指标在库里存 0，名字记在 handler_metrics 里。
func availableDiagnostic(metric string) string {
	return "FILTER (WHERE jsonb_exists(handler_metrics->'" + diagnosticUnavailableMetricsKey + "','" + metric + "') IS NOT TRUE)"
}

// loadDiagnosticTrend 把 from 到 to（两头都算）平均分段，每段按 (tenant_id, node_id, collected_at) 索引取一次范围、
// 算出最大值，没有采样的段不返回。不对整段数据按时间分组：分组键是表达式，数据库估不出有几组，会先把整段排序。
// 采不到的指标在库里存 0，名字记在 handler_metrics 里，算最大值时排除。
func loadDiagnosticTrend(ctx context.Context, tx gdb.TX, tenantID string, nodeID int64, from, to time.Time, output *agentmodel.DiagnosticAnalysisOutput) error {
	bucketSeconds := int(to.Sub(from)/time.Second)/diagnosticTrendPoints + 1
	var rows []struct {
		At             *gtime.Time `json:"at"`
		Samples        int         `json:"samples"`
		FirstReconnect int64       `json:"first_reconnect"`
		CpuPercent     *float64    `json:"cpu_percent"`
		MemoryBytes    *int64      `json:"memory_bytes"`
		QueueDepth     int         `json:"queue_depth"`
		WebsocketRttMs *int64      `json:"websocket_rtt_ms"`
		HostCpu        *float64    `json:"host_cpu"`
		HostMemory     *float64    `json:"host_memory"`
	}
	if err := tx.Ctx(ctx).Raw(`
		WITH points AS (
			SELECT $3::timestamptz + i * make_interval(secs => $5) AS at FROM generate_series(0, $6 - 1) AS i
		)
		SELECT p.at, s.*
		  FROM points p
		 CROSS JOIN LATERAL (
			SELECT COUNT(*) AS samples,
			       (ARRAY_AGG(reconnect_count ORDER BY collected_at))[1] AS first_reconnect,
			       MAX(cpu_percent) `+availableDiagnostic("cpuPercent")+` AS cpu_percent,
			       MAX(memory_bytes) `+availableDiagnostic("memoryBytes")+` AS memory_bytes,
			       MAX(queue_depth) AS queue_depth,
			       MAX(websocket_rtt_ms) `+availableDiagnostic("websocketRttMs")+` AS websocket_rtt_ms,
			       MAX(host_cpu_percent) `+availableDiagnostic("hostCpuPercent")+` AS host_cpu,
			       MAX(host_memory_used * 100.0 / NULLIF(host_memory_total, 0)) AS host_memory
			  FROM `+dao.AgentDiagnosticSample.Table()+`
			 WHERE tenant_id = $1 AND node_id = $2
			   AND collected_at >= p.at AND collected_at < p.at + make_interval(secs => $5) AND collected_at <= $4
		 ) s
		 WHERE s.samples > 0
		 ORDER BY p.at`, tenantID, nodeID, from, to, bucketSeconds, diagnosticTrendPoints).Scan(&rows); err != nil {
		return err
	}
	for _, row := range rows {
		output.SampleCount += row.Samples
		output.Points = append(output.Points, agentmodel.DiagnosticTrendPoint{
			At: formatDBTime(row.At), CpuPercent: row.CpuPercent, MemoryBytes: row.MemoryBytes,
			QueueDepth: row.QueueDepth, WebsocketRttMs: row.WebsocketRttMs,
			HostCpuPercent: row.HostCpu, HostMemoryPercent: row.HostMemory,
		})
	}
	if len(rows) > 0 {
		output.FirstReconnectCount = rows[0].FirstReconnect
	}
	output.From, output.To = formatDBTime(gtime.New(from)), formatDBTime(gtime.New(to))
	output.BucketSeconds = bucketSeconds
	return nil
}
