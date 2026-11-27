package jobcenter

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	systemservice "vogo/internal/service/system"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// retriedShardsFixture 是一个两分片执行：第一个分片重试到第 retried 次，另有一条已删除的尝试；第二个分片只有首次尝试。
type retriedShardsFixture struct {
	ExecutionId int64
	ShardIds    []int64
	Retried     int
}

func insertRetriedShardsTx(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, retried int) (retriedShardsFixture, error) {
	environment, err := insertTaskEnvironmentTx(ctx, tx, false)
	if err != nil {
		return retriedShardsFixture{}, err
	}
	job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: 2})
	if err != nil {
		return retriedShardsFixture{}, err
	}
	executionID, err := triggerJobForTest(ctx, job, f.Actor)
	if err != nil {
		return retriedShardsFixture{}, err
	}
	var shards []struct {
		Id int64 `json:"id"`
	}
	if err = dao.JobExecutionShard.Ctx(ctx).TX(tx).Fields("id").Where(do.JobExecutionShard{TenantId: consts.DefaultTenantId, ExecutionId: executionID}).
		Order("shard_index ASC").Scan(&shards); err != nil {
		return retriedShardsFixture{}, err
	}
	if len(shards) != 2 {
		return retriedShardsFixture{}, fmt.Errorf("trigger created %d shards, want 2", len(shards))
	}
	retriedShard := shards[0].Id
	for attemptNo := 2; attemptNo <= retried; attemptNo++ {
		if _, err = tx.ExecContext(ctx, `INSERT INTO job_execution_attempt (id,tenant_id,execution_id,shard_id,attempt_no,status,error_message)
			VALUES($1,'default',$2,$3,$4,'failed',$5)`, utility.GenID(), executionID, retriedShard, attemptNo, fmt.Sprintf("attempt %d", attemptNo)); err != nil {
			return retriedShardsFixture{}, err
		}
	}
	// 回收站里的尝试不计入总数，也不出现在详情和分页里。
	if _, err = tx.ExecContext(ctx, `INSERT INTO job_execution_attempt (id,tenant_id,execution_id,shard_id,attempt_no,status,deleted_at)
		VALUES($1,'default',$2,$3,$4,'failed',NOW())`, utility.GenID(), executionID, retriedShard, retried+1); err != nil {
		return retriedShardsFixture{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE job_execution_shard SET current_attempt=$1 WHERE tenant_id='default' AND id=$2`, retried, retriedShard); err != nil {
		return retriedShardsFixture{}, err
	}
	return retriedShardsFixture{ExecutionId: executionID, ShardIds: []int64{shards[0].Id, shards[1].Id}, Retried: retried}, nil
}

func attemptNumbersOf(items []jobmodel.ExecutionAttemptItem, shardID int64) []int {
	numbers := make([]int, 0)
	for _, item := range items {
		if item.ShardId == shardID {
			numbers = append(numbers, item.AttemptNo)
		}
	}
	return numbers
}

func attemptRange(from, to int) []int {
	numbers := make([]int, 0, to-from+1)
	for number := from; number <= to; number++ {
		numbers = append(numbers, number)
	}
	return numbers
}

// 修复前执行详情返回执行全部分片的全部尝试：1000 个分片、每个分片最多 101 次尝试时一次详情约 10 万行，详情抽屉每秒还会刷新一次。
func TestExecutionDetailReturnsRecentAttemptsPerShardPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fixture, err := insertRetriedShardsTx(ctx, tx, f, executionDetailAttemptsPerShard+5)
		if err != nil {
			return err
		}
		detail, err := JobCenter().ExecutionDetail(ctx, fixture.ExecutionId)
		if err != nil {
			return err
		}
		retried, single := fixture.ShardIds[0], fixture.ShardIds[1]
		if got, want := attemptNumbersOf(detail.Attempts, retried), attemptRange(fixture.Retried-executionDetailAttemptsPerShard+1, fixture.Retried); !slices.Equal(got, want) {
			return fmt.Errorf("retried shard returned attempts %v, want the latest %v", got, want)
		}
		if got := attemptNumbersOf(detail.Attempts, single); !slices.Equal(got, []int{1}) {
			return fmt.Errorf("single-attempt shard returned attempts %v, want [1]", got)
		}
		if len(detail.Attempts) != executionDetailAttemptsPerShard+1 {
			return fmt.Errorf("detail returned %d attempts, want %d", len(detail.Attempts), executionDetailAttemptsPerShard+1)
		}
		counts := map[int64]int{}
		for _, shard := range detail.Shards {
			counts[shard.Id] = shard.AttemptCount
		}
		if counts[retried] != fixture.Retried || counts[single] != 1 {
			return fmt.Errorf("shard attempt counts = %v, want %d for the retried shard and 1 for the other", counts, fixture.Retried)
		}
		return nil
	})
}

func shardAttemptsPage(ctx context.Context, executionID, shardID int64, page, pageSize int) (*jobmodel.ExecutionShardAttemptsOutput, error) {
	return JobCenter().ExecutionShardAttempts(ctx, jobmodel.ExecutionShardAttemptsInput{
		PageInput: jobmodel.PageInput{Page: page, PageSize: pageSize}, ExecutionId: executionID, ShardId: shardID,
	})
}

// 详情只带每个分片最近几次尝试，完整记录按分片分页读取：总数和每页都只含该分片未删除的尝试，按尝试序号升序。
func TestExecutionShardAttemptsPagesOneShardPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fixture, err := insertRetriedShardsTx(ctx, tx, f, 7)
		if err != nil {
			return err
		}
		retried, single := fixture.ShardIds[0], fixture.ShardIds[1]
		for _, page := range []struct {
			page int
			want []int
		}{{1, []int{1, 2, 3}}, {3, []int{7}}, {4, []int{}}} {
			output, pageErr := shardAttemptsPage(ctx, fixture.ExecutionId, retried, page.page, 3)
			if pageErr != nil {
				return pageErr
			}
			if output.Total != fixture.Retried {
				return fmt.Errorf("page %d total = %d, want %d", page.page, output.Total, fixture.Retried)
			}
			if got := attemptNumbersOf(output.Items, retried); !slices.Equal(got, page.want) || len(output.Items) != len(page.want) {
				return fmt.Errorf("page %d returned attempts %v (%d items), want %v", page.page, got, len(output.Items), page.want)
			}
		}
		output, err := shardAttemptsPage(ctx, fixture.ExecutionId, single, 1, 20)
		if err != nil {
			return err
		}
		if output.Total != 1 || !slices.Equal(attemptNumbersOf(output.Items, single), []int{1}) {
			return fmt.Errorf("single-attempt shard page = total %d attempts %v", output.Total, attemptNumbersOf(output.Items, single))
		}
		other, err := insertRetriedShardsTx(ctx, tx, f, 1)
		if err != nil {
			return err
		}
		if _, err = shardAttemptsPage(ctx, other.ExecutionId, retried, 1, 20); err == nil {
			return fmt.Errorf("read the attempts of a shard through another execution")
		}
		return nil
	})
}

// 分片尝试分页与执行详情使用同一个数据范围判断：部门范围的用户读不到未归属部门任务的尝试。
func TestExecutionShardAttemptsFollowExecutionDataScopePostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if _, _, err := insertDeptsTx(ctx, tx, f.Actor); err != nil {
			return err
		}
		fixture, err := insertRetriedShardsTx(ctx, tx, f, 2)
		if err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeDept, []string{"job-center:execution:list"}); err != nil {
			return err
		}
		if _, err = shardAttemptsPage(ctx, fixture.ExecutionId, fixture.ShardIds[0], 1, 20); err == nil {
			return fmt.Errorf("a department-scoped user read the attempts of an unassigned job's execution")
		}
		return nil
	})
}
