package jobcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func insertRunningNodeTx(ctx context.Context, tx gdb.TX, environmentID int64, agentType string) (int64, error) {
	id := snowflake.GenID()
	name := fmt.Sprintf("running-node-%d", id)
	_, err := tx.ExecContext(ctx, `INSERT INTO agent_node (id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,name,token_id,secret_hash,status)
		VALUES($1,'default',$2,$3,$4,$3,$3,$3,$5,'online')`, id, environmentID, name, agentType, fmt.Sprintf("%064d", id))
	return id, err
}

// startOnNodeTx 触发一次任务，把它的第一次尝试分给节点并改成指定状态，返回执行编号。
func startOnNodeTx(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, environmentID, deptID, nodeID int64, status string, minutesAgo int) (int64, error) {
	job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environmentID, DeptID: deptID, HandlerType: "http"})
	if err != nil {
		return 0, err
	}
	executionID, err := triggerJobForTest(ctx, job, f.Actor)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE job_execution_attempt SET agent_id=$2,status=$3::text,dispatched_at=NOW()-($4*INTERVAL '1 minute'),
		started_at=CASE WHEN $3::text='dispatching' THEN NULL ELSE NOW()-($4*INTERVAL '1 minute') END
		WHERE tenant_id='default' AND execution_id=$1`, executionID, nodeID, status, minutesAgo)
	return executionID, err
}

func runningPage(node int64, page int) jobmodel.NodeRunningInput {
	return jobmodel.NodeRunningInput{PageInput: jobmodel.PageInput{Page: page, PageSize: 10}, NodeId: node}
}

// 只列分给这个节点、还没结束的任务；数据范围外的只计数，不返回任务名称。
func TestNodeRunningExecutionsFollowTheDataScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, other, err := insertDeptsTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		node, err := insertRunningNodeTx(ctx, tx, environment, "task")
		if err != nil {
			return err
		}
		neighbor, err := insertRunningNodeTx(ctx, tx, environment, "task")
		if err != nil {
			return err
		}
		executions := make([]int64, 0, 5)
		for _, item := range []struct {
			dept, node int64
			status     string
			minutes    int
		}{
			{own, node, "running", 5}, {own, node, "dispatching", 1}, {other, node, "running", 9},
			{own, node, "succeeded", 7}, {own, neighbor, "running", 8},
		} {
			id, startErr := startOnNodeTx(ctx, tx, f, environment, item.dept, item.node, item.status, item.minutes)
			if startErr != nil {
				return startErr
			}
			executions = append(executions, id)
		}

		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"job-center:execution:list"}); err != nil {
			return err
		}
		all, err := Default().NodeRunningExecutions(ctx, runningPage(node, 1))
		if err != nil {
			return err
		}
		if all.Total != 3 || all.Hidden != 0 || len(all.Items) != 3 || all.Items[0].ExecutionId != executions[2] || all.Items[2].ExecutionId != executions[1] {
			return fmt.Errorf("everything on the node = %+v", all)
		}

		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"job-center:execution:list"}); err != nil {
			return err
		}
		scoped, err := Default().NodeRunningExecutions(ctx, runningPage(node, 1))
		if err != nil {
			return err
		}
		if scoped.Total != 2 || scoped.Hidden != 1 || len(scoped.Items) != 2 || scoped.Items[0].ExecutionId != executions[0] || scoped.Items[1].ExecutionId != executions[1] {
			return fmt.Errorf("a department-scoped user got %+v", scoped)
		}
		first := scoped.Items[0]
		if first.JobName == "" || first.HandlerType != "http" || first.Status != "running" || first.StartedAt == nil || first.DurationMs < 5*60*1000 {
			return fmt.Errorf("running item = %+v", first)
		}
		return nil
	})
}

// 运行中任务按 Agent 类型各自提供：别的类型的节点不能拿任务中心的任务来凑数。
func TestNodeRunningExecutionsRejectOtherAgentTypesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		node, err := insertRunningNodeTx(ctx, tx, environment, "backup")
		if err != nil {
			return err
		}
		if data, err := Default().NodeRunningExecutions(ctx, runningPage(node, 1)); err == nil {
			return fmt.Errorf("a node of another type returned %+v", data)
		}
		if data, err := Default().NodeRunningExecutions(ctx, runningPage(node+1, 1)); err == nil {
			return fmt.Errorf("a missing node returned %+v", data)
		}
		return nil
	})
}

// 几十个任务同时在跑时分页：每页不重不漏；按任务名称、执行 ID、状态筛选，数据范围外的数量不受筛选影响。
func TestNodeRunningExecutionsPageAndFilterPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		own, other, err := insertDeptsTx(ctx, tx, f.Actor)
		if err != nil {
			return err
		}
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		node, err := insertRunningNodeTx(ctx, tx, environment, "task")
		if err != nil {
			return err
		}
		if _, err = startOnNodeTx(ctx, tx, f, environment, other, node, "running", 5); err != nil {
			return err
		}
		executions := make([]int64, 0, 23)
		for range 23 {
			// 开始时间都一样，顺序只能靠编号。
			id, startErr := startOnNodeTx(ctx, tx, f, environment, own, node, "running", 5)
			if startErr != nil {
				return startErr
			}
			executions = append(executions, id)
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_execution SET job_name='每日 100% 对账' WHERE tenant_id='default' AND id=$1`, executions[3]); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_execution_attempt SET status='cancelling' WHERE tenant_id='default' AND execution_id=$1`, executions[7]); err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"job-center:execution:list"}); err != nil {
			return err
		}

		seen := map[int64]bool{}
		for page, want := range []int{10, 10, 3, 0} {
			data, pageErr := Default().NodeRunningExecutions(ctx, runningPage(node, page+1))
			if pageErr != nil {
				return pageErr
			}
			if data.Total != 23 || data.Hidden != 1 || len(data.Items) != want {
				return fmt.Errorf("page %d has %d items, total %d, hidden %d", page+1, len(data.Items), data.Total, data.Hidden)
			}
			for _, item := range data.Items {
				if seen[item.ExecutionId] {
					return fmt.Errorf("execution %d is on two pages", item.ExecutionId)
				}
				seen[item.ExecutionId] = true
			}
		}

		for name, filter := range map[string]struct {
			keyword, status string
			want            int64
		}{
			"名称里的 %": {keyword: "100%", want: executions[3]},
			"执行 ID":  {keyword: fmt.Sprint(executions[5]), want: executions[5]},
			"状态":     {status: "cancelling", want: executions[7]},
		} {
			input := runningPage(node, 1)
			input.Keyword, input.Status = filter.keyword, filter.status
			data, filterErr := Default().NodeRunningExecutions(ctx, input)
			if filterErr != nil {
				return filterErr
			}
			if data.Total != 1 || len(data.Items) != 1 || data.Items[0].ExecutionId != filter.want || data.Hidden != 1 {
				return fmt.Errorf("按%s筛选得到 %+v", name, data)
			}
		}
		return nil
	})
}
