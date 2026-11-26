package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/testutil/bizfixture"
)

func TestBuildExecutionResultStaysWithinTotalBudget(t *testing.T) {
	exitCode := int64(1)
	shards := make([]executionResultShard, 0, maxJobShardCount)
	excerpt, _ := truncateUTF8Bytes(strings.Repeat("界", executionResultShardExcerptBytes), executionResultShardExcerptBytes)
	for index := 0; index < maxJobShardCount; index++ {
		shards = append(shards, executionResultShard{
			Index: index, Status: jobmodel.ExecutionStatusFailed, ExitCode: &exitCode, HasOutput: true, Output: excerpt, OutputTruncated: true,
		})
	}
	result := buildExecutionResult(shards)
	encoded := result.MustToJson()
	if len(encoded) > executionResultMaxBytes {
		t.Fatalf("execution result summary is %d bytes, want <= %d", len(encoded), executionResultMaxBytes)
	}
	if !result.Get("summaryTruncated").Bool() || len(result.Get("shards").Array()) != maxJobShardCount ||
		result.Get("shards.999.index").Int() != 999 || result.Get("shards.999.exitCode").Int() != 1 {
		t.Fatalf("every shard must keep index, status and exit code when excerpts are dropped")
	}
	if !result.Get("shards.999.outputOmitted").Bool() || result.Get("shards.999.output").String() != "" {
		t.Fatalf("shards past the byte budget must omit their excerpt")
	}
}

func TestTruncateUTF8BytesKeepsRuneBoundary(t *testing.T) {
	value, cut := truncateUTF8Bytes(strings.Repeat("界", 2000), executionResultShardExcerptBytes)
	if !cut || len(value) > executionResultShardExcerptBytes || !utf8.ValidString(value) {
		t.Fatalf("truncated excerpt = %d bytes valid=%t cut=%t", len(value), utf8.ValidString(value), cut)
	}
	if same, cut := truncateUTF8Bytes("short", executionResultShardExcerptBytes); same != "short" || cut {
		t.Fatal("short output must not be marked truncated")
	}
}

const largeResultShards, largeResultOutputBytes = 300, 64 * 1024

// prepareLargeShardOutputsTx 触发一个多分片执行，并让每个分片以 64 KiB 输出成功结束。
func prepareLargeShardOutputsTx(ctx context.Context, tx gdb.TX, operator int64) (int64, error) {
	environment, err := insertTaskEnvironmentTx(ctx, tx, false)
	if err != nil {
		return 0, err
	}
	job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: largeResultShards})
	if err != nil {
		return 0, err
	}
	output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: operator})
	if err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE job_execution_shard SET status='succeeded',finished_at=NOW(),
		result=jsonb_build_object('output',repeat('x',$3::int),'outputTruncated',false,'exitCode',0)
		WHERE tenant_id=$1 AND execution_id=$2`, consts.DefaultTenantId, output.ExecutionId, largeResultOutputBytes); err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE job_execution_attempt SET status='succeeded',finished_at=NOW()
		WHERE tenant_id=$1 AND execution_id=$2`, consts.DefaultTenantId, output.ExecutionId)
	return output.ExecutionId, err
}

// 修复前汇总把所有分片的完整 result 读进内存再整体写回 job_execution.result：
// 300 片 × 64 KiB 会写回约 19 MiB，最大规格（10000 片 × 1 MiB）可达 10 GiB。
func TestTerminalAggregationBoundsResultForLargeShardOutputsPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		executionID, err := prepareLargeShardOutputsTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		status, firstTerminal, err := aggregateExecution(ctx, tx, consts.DefaultTenantId, executionID, time.Now().UTC())
		if err != nil {
			return err
		}
		if status != jobmodel.ExecutionStatusSucceeded || !firstTerminal {
			return fmt.Errorf("aggregation = %s first=%t", status, firstTerminal)
		}
		var stored struct {
			Bytes  int         `json:"bytes"`
			Result *gjson.Json `json:"result"`
		}
		if err = dao.JobExecution.Ctx(ctx).TX(tx).Fields("octet_length(result::text) AS bytes,result").
			Where(do.JobExecution{TenantId: consts.DefaultTenantId, Id: executionID}).Scan(&stored); err != nil {
			return err
		}
		if stored.Bytes > executionResultMaxBytes {
			return fmt.Errorf("aggregated execution result is %d bytes, want <= %d", stored.Bytes, executionResultMaxBytes)
		}
		first := stored.Result.Get("shards.0.output").String()
		if len(first) != executionResultShardExcerptBytes || !stored.Result.Get("shards.0.outputTruncated").Bool() {
			return fmt.Errorf("shard excerpt = %d bytes truncated=%t", len(first), stored.Result.Get("shards.0.outputTruncated").Bool())
		}
		return nil
	})
}

func TestExecutionSummaryReadsOnlyExcerptsAndShardResultKeepsFullOutputPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		executionID, err := prepareLargeShardOutputsTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		shards, err := loadExecutionResultShardsTx(ctx, tx, consts.DefaultTenantId, executionID)
		if err != nil {
			return err
		}
		read := 0
		for _, shard := range shards {
			read += len(shard.Output)
		}
		if len(shards) != largeResultShards || read > largeResultShards*executionResultShardExcerptBytes {
			return fmt.Errorf("summary read %d bytes for %d shards", read, len(shards))
		}
		var shardID int64
		value, err := dao.JobExecutionShard.Ctx(ctx).TX(tx).Fields("id").
			Where(do.JobExecutionShard{TenantId: consts.DefaultTenantId, ExecutionId: executionID, ShardIndex: 7}).Value()
		if err != nil {
			return err
		}
		shardID = value.Int64()
		full, err := JobCenter().ExecutionShardResult(ctx, executionID, shardID)
		if err != nil {
			return err
		}
		result := gjson.New([]byte(full.Result))
		if full.ShardIndex != 7 || len(result.Get("output").String()) != largeResultOutputBytes {
			return fmt.Errorf("shard result = index %d output %d bytes", full.ShardIndex, len(result.Get("output").String()))
		}
		if _, err = JobCenter().ExecutionShardResult(ctx, executionID+1, shardID); err == nil {
			return errors.New("a shard must not be readable through another execution")
		}
		return nil
	})
}
