package agentmanager

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/test/bizfixture"
)

// 诊断汇总在库里按时间段取最大值：两头的采样都算进去、别的节点和时间范围外的不算；采不到的指标在库里存 0，
// 不能当成 0 画出来；没选时间时从最后一条采样往前看 24 小时，离线多日的节点也能看到停之前的情况。
func TestDiagnosticAnalysisSummarizesOneNodePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertListEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		last := time.Now().UTC().Truncate(time.Second).Add(-10 * 24 * time.Hour)
		node, err := insertListNodeTx(ctx, tx, environment, last, false)
		if err != nil {
			return err
		}
		other, err := insertListNodeTx(ctx, tx, environment, last, false)
		if err != nil {
			return err
		}
		insert := func(nodeID int64, at time.Time, cpu float64, queue, reconnects int, metrics string) error {
			id, err := insertListSampleTx(ctx, tx, environment, nodeID, at)
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, `UPDATE agent_diagnostic_sample SET cpu_percent=$2, queue_depth=$3, reconnect_count=$4, handler_metrics=$5::jsonb
				WHERE tenant_id='default' AND id=$1`, id, cpu, queue, reconnects, metrics)
			return err
		}
		const noCPU = `{"__vogoUnavailableMetrics":["cpuPercent"]}`
		for _, sample := range []struct {
			node          int64
			at            time.Time
			cpu           float64
			queue, relink int
			metrics       string
		}{
			{node, last.Add(-25 * time.Hour), 99, 9, 1, `{}`},
			{node, last.Add(-24 * time.Hour), 20, 1, 2, `{}`},
			{node, last.Add(-23 * time.Hour), 0, 3, 3, noCPU},
			{node, last.Add(-2 * time.Second), 30, 2, 4, noCPU},
			{node, last.Add(-time.Second), 70, 4, 5, `{}`},
			{node, last, 40, 5, 6, `{}`},
			{other, last, 90, 8, 7, `{}`},
		} {
			if err = insert(sample.node, sample.at, sample.cpu, sample.queue, sample.relink, sample.metrics); err != nil {
				return err
			}
		}

		got, err := Default().DiagnosticAnalysis(ctx, agentmodel.DiagnosticAnalysisInput{NodeId: node})
		if err != nil {
			return err
		}
		if got.From != last.Add(-24*time.Hour).Format(time.RFC3339) || got.To != last.Format(time.RFC3339) || got.BucketSeconds != 361 {
			return fmt.Errorf("window %s ~ %s, %d seconds per point", got.From, got.To, got.BucketSeconds)
		}
		if got.SampleCount != 5 || got.FirstReconnectCount != 2 || len(got.Recent) != 3 || got.Recent[0].ReconnectCount != 6 {
			return fmt.Errorf("samples=%d first reconnects=%d recent=%+v", got.SampleCount, got.FirstReconnectCount, got.Recent)
		}
		if len(got.Points) != 3 || *got.Points[0].CpuPercent != 20 || got.Points[1].CpuPercent != nil || got.Points[1].QueueDepth != 3 ||
			*got.Points[2].CpuPercent != 70 || got.Points[2].QueueDepth != 5 {
			return fmt.Errorf("points %+v, want the peak of each period and no CPU value where it was unavailable", got.Points)
		}

		ranged, err := Default().DiagnosticAnalysis(ctx, agentmodel.DiagnosticAnalysisInput{
			NodeId: node, CollectedFrom: last.Add(-26 * time.Hour).Format(time.RFC3339), CollectedTo: last.Add(-24 * time.Hour).Format(time.RFC3339),
		})
		if err != nil {
			return err
		}
		if ranged.SampleCount != 2 || ranged.Recent[0].ReconnectCount != 2 || *ranged.Points[0].CpuPercent != 99 {
			return fmt.Errorf("the chosen range must include both ends only, got %+v", ranged)
		}

		empty, err := Default().DiagnosticAnalysis(ctx, agentmodel.DiagnosticAnalysisInput{NodeId: node, CollectedFrom: last.Add(time.Hour).Format(time.RFC3339)})
		if err != nil {
			return err
		}
		if len(empty.Recent) != 0 || len(empty.Points) != 0 || empty.From != "" {
			return fmt.Errorf("a range without samples must be empty, got %+v", empty)
		}
		_, err = Default().DiagnosticAnalysis(ctx, agentmodel.DiagnosticAnalysisInput{NodeId: node, CollectedFrom: "yesterday"})
		return bizfixture.ExpectClientError(err, "agent.diagnostic_from_invalid")
	})
}

// 开始时间再早也只从最后一条采样往前看 31 天；结束时间填到将来时只看到现在。
func TestDiagnosticWindowIsBounded(t *testing.T) {
	now := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	latest := now.Add(-time.Minute)
	from, to, err := diagnosticWindow(agentmodel.DiagnosticAnalysisInput{
		CollectedFrom: "2020-01-01T00:00:00Z", CollectedTo: "2099-01-01T00:00:00Z",
	}, latest, now)
	if err != nil {
		t.Fatal(err)
	}
	if !from.Equal(latest.Add(-diagnosticMaxWindow)) || !to.Equal(now) {
		t.Fatalf("window %s ~ %s, want 31 days before the newest sample up to now", from, to)
	}
}
