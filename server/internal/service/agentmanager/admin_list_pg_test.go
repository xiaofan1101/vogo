package agentmanager

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/listfilter"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertListEnvironmentTx 建一个运行环境，deleted 为真时建成已删除的。
func insertListEnvironmentTx(ctx context.Context, tx gdb.TX, deleted bool) (int64, error) {
	id := snowflake.GenID()
	_, err := tx.ExecContext(ctx, `INSERT INTO agent_runtime_environment (id, tenant_id, code, name, deleted_at)
		VALUES ($1, 'default', $2, $2, CASE WHEN $3 THEN NOW() END)`, id, fmt.Sprintf("list-env-%d", id), deleted)
	return id, err
}

// insertListNodeTx 在环境里建一个 Agent 节点，创建时间是 createdAt，deleted 为真时建成已删除的。
func insertListNodeTx(ctx context.Context, tx gdb.TX, environmentID int64, createdAt time.Time, deleted bool) (int64, error) {
	id := snowflake.GenID()
	_, err := tx.ExecContext(ctx, `INSERT INTO agent_node
		(id, tenant_id, runtime_environment_id, machine_id, agent_type, agent_id, name, token_id, secret_hash, status, created_at, deleted_at)
		VALUES ($1, 'default', $2, $3, 'task', $3, $3, $3, $4, 'online', $5, CASE WHEN $6 THEN NOW() END)`,
		id, environmentID, fmt.Sprintf("list-node-%d", id), fmt.Sprintf("%064d", id), createdAt, deleted)
	return id, err
}

// insertListSampleTx 给节点写一条诊断采样，采集时间是 collectedAt。
func insertListSampleTx(ctx context.Context, tx gdb.TX, environmentID, nodeID int64, collectedAt time.Time) (int64, error) {
	id := snowflake.GenID()
	_, err := tx.ExecContext(ctx, `INSERT INTO agent_diagnostic_sample (id, tenant_id, runtime_environment_id, node_id, agent_type, collected_at)
		VALUES ($1, 'default', $2, $3, 'task', $4)`, id, environmentID, nodeID, collectedAt)
	return id, err
}

// 诊断采样列表先只在采样表上取出一页的编号、再连表取显示字段：所属节点或环境已删除的采样不列出、也不计数；
// 按采集时间倒序，同一时间的按编号倒序，翻页不重不漏；显示的环境名、节点编号和名称照常带出；翻过最后一页时是空页。
func TestDiagnosticListHidesDeletedOwnersAndPagesNewestFirstPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		base := time.Now().UTC().Truncate(time.Second)
		environment, err := insertListEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		deletedEnvironment, err := insertListEnvironmentTx(ctx, tx, true)
		if err != nil {
			return err
		}
		node, err := insertListNodeTx(ctx, tx, environment, base, false)
		if err != nil {
			return err
		}
		deletedNode, err := insertListNodeTx(ctx, tx, environment, base, true)
		if err != nil {
			return err
		}
		nodeOfDeletedEnvironment, err := insertListNodeTx(ctx, tx, deletedEnvironment, base, false)
		if err != nil {
			return err
		}
		oldest, err := insertListSampleTx(ctx, tx, environment, node, base.Add(-3*time.Minute))
		if err != nil {
			return err
		}
		newer, err := insertListSampleTx(ctx, tx, environment, node, base.Add(-time.Minute))
		if err != nil {
			return err
		}
		// 与 newer 同一时间、编号更大：排在 newer 前面。
		newest, err := insertListSampleTx(ctx, tx, environment, node, base.Add(-time.Minute))
		if err != nil {
			return err
		}
		if _, err = insertListSampleTx(ctx, tx, environment, deletedNode, base); err != nil {
			return err
		}
		if _, err = insertListSampleTx(ctx, tx, deletedEnvironment, nodeOfDeletedEnvironment, base); err != nil {
			return err
		}

		var listed []int64
		for page := 1; page <= 2; page++ {
			list, err := Default().DiagnosticList(ctx, agentmodel.DiagnosticListInput{PageInput: agentmodel.PageInput{Page: page, PageSize: 2}, RuntimeEnvironmentId: environment})
			if err != nil {
				return err
			}
			if list.Total != 3 {
				return fmt.Errorf("page %d: total=%d, want the 3 samples of live nodes", page, list.Total)
			}
			for _, item := range list.Items {
				if item.EnvironmentName != fmt.Sprintf("list-env-%d", environment) || item.AgentId != fmt.Sprintf("list-node-%d", node) {
					return fmt.Errorf("sample %d shows environment %q agent %q", item.Id, item.EnvironmentName, item.AgentId)
				}
				listed = append(listed, item.Id)
			}
		}
		if want := []int64{newest, newer, oldest}; !slices.Equal(listed, want) {
			return fmt.Errorf("listed %v, want %v (newest first, same time by id descending)", listed, want)
		}
		hidden, err := Default().DiagnosticList(ctx, agentmodel.DiagnosticListInput{PageInput: agentmodel.PageInput{Page: 1, PageSize: 10}, RuntimeEnvironmentId: deletedEnvironment})
		if err != nil {
			return err
		}
		if hidden.Total != 0 || len(hidden.Items) != 0 {
			return fmt.Errorf("samples of a deleted environment were listed: total=%d items=%d", hidden.Total, len(hidden.Items))
		}
		beyond, err := Default().DiagnosticList(ctx, agentmodel.DiagnosticListInput{PageInput: agentmodel.PageInput{Page: 1001, PageSize: 10}, RuntimeEnvironmentId: environment})
		if err != nil || len(beyond.Items) != 0 {
			return fmt.Errorf("a page past the last row must be empty, got %+v err=%v", beyond, err)
		}
		return nil
	})
}

// 节点列表带出所属环境当前启用的配置版本，页面拿它和 Agent 确认的版本对比，标出还没更新的节点；没有启用配置的环境为 0。
func TestNodeListCarriesTheCurrentConfigRevisionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		configured, err := insertListEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		unconfigured, err := insertListEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		for _, configuration := range []struct {
			environment int64
			revision    int
			status      string
		}{{configured, 5, "enabled"}, {unconfigured, 9, "disabled"}} {
			if _, err = tx.ExecContext(ctx, `INSERT INTO agent_configuration (id, tenant_id, runtime_environment_id, agent_type, revision, status)
				VALUES ($1, 'default', $2, 'task', $3, $4)`, snowflake.GenID(), configuration.environment, configuration.revision, configuration.status); err != nil {
				return err
			}
		}
		for _, testCase := range []struct{ environment, want int64 }{{configured, 5}, {unconfigured, 0}} {
			node, err := insertListNodeTx(ctx, tx, testCase.environment, time.Now(), false)
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `UPDATE agent_node SET config_revision=3 WHERE tenant_id='default' AND id=$1`, node); err != nil {
				return err
			}
			list, err := Default().NodeList(ctx, agentmodel.NodeListInput{RuntimeEnvironmentId: testCase.environment})
			if err != nil {
				return err
			}
			if len(list.Items) != 1 || list.Items[0].ConfigRevision != 3 || list.Items[0].CurrentConfigRevision != testCase.want {
				return fmt.Errorf("nodes %+v, want confirmed revision 3 and current revision %d", list.Items, testCase.want)
			}
		}
		return nil
	})
}

// 先按环境分页再统计节点，不能让一个环境的多个节点占满别的环境的位置。
func TestRuntimeEnvironmentPageCountsNodesAfterOrderingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		first, err := insertListEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		second, err := insertListEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		if _, err = insertListEnvironmentTx(ctx, tx, true); err != nil {
			return err
		}
		for i, deleted := range []bool{false, false, true} {
			node, err := insertListNodeTx(ctx, tx, first, time.Now(), deleted)
			if err != nil {
				return err
			}
			if i == 0 {
				if _, err := dao.AgentNode.Ctx(ctx).TX(tx).Where(do.AgentNode{TenantId: "default", Id: node}).
					Data(do.AgentNode{Status: "offline"}).Update(); err != nil {
					return err
				}
			}
		}
		ctx, err = listfilter.WithSort(ctx, "taskEnvironment", "code", "desc")
		if err != nil {
			return err
		}
		for page, id := range []int64{second, first} {
			list, err := runtimeEnvironmentList(ctx, tx, "default", agentmodel.RuntimeEnvironmentListInput{
				PageInput: agentmodel.PageInput{Page: page + 1, PageSize: 1}, Keyword: "list-env-",
			})
			if err != nil {
				return err
			}
			if list.Total != 2 || len(list.Items) != 1 || list.Items[0].Id != id ||
				list.Items[0].NodeCount != page*2 || list.Items[0].OnlineCount != page {
				return fmt.Errorf("page %d: got %+v (total %d), want environment %d, %d nodes, %d online", page+1, list.Items, list.Total, id, page*2, page)
			}
		}
		return nil
	})
}

// 节点列表只列未删除的节点，按创建时间倒序；所属环境已删除的节点照常列出，环境编码和名称为空。
func TestNodeListShowsLiveNodesNewestFirstPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		base := time.Now().UTC().Truncate(time.Second)
		environment, err := insertListEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		deletedEnvironment, err := insertListEnvironmentTx(ctx, tx, true)
		if err != nil {
			return err
		}
		older, err := insertListNodeTx(ctx, tx, environment, base.Add(-2*time.Hour), false)
		if err != nil {
			return err
		}
		newer, err := insertListNodeTx(ctx, tx, environment, base.Add(-time.Hour), false)
		if err != nil {
			return err
		}
		if _, err = insertListNodeTx(ctx, tx, environment, base, true); err != nil {
			return err
		}
		orphan, err := insertListNodeTx(ctx, tx, deletedEnvironment, base.Add(-30*time.Minute), false)
		if err != nil {
			return err
		}

		list, err := Default().NodeList(ctx, agentmodel.NodeListInput{PageInput: agentmodel.PageInput{Page: 1, PageSize: 10}, RuntimeEnvironmentId: environment})
		if err != nil {
			return err
		}
		var listed []int64
		for _, item := range list.Items {
			if item.EnvironmentName != fmt.Sprintf("list-env-%d", environment) {
				return fmt.Errorf("node %d shows environment %q", item.Id, item.EnvironmentName)
			}
			listed = append(listed, item.Id)
		}
		if want := []int64{newer, older}; list.Total != 2 || !slices.Equal(listed, want) {
			return fmt.Errorf("listed %v (total %d), want %v", listed, list.Total, want)
		}
		orphans, err := Default().NodeList(ctx, agentmodel.NodeListInput{PageInput: agentmodel.PageInput{Page: 1, PageSize: 10}, RuntimeEnvironmentId: deletedEnvironment})
		if err != nil {
			return err
		}
		if orphans.Total != 1 || len(orphans.Items) != 1 || orphans.Items[0].Id != orphan ||
			orphans.Items[0].EnvironmentCode != "" || orphans.Items[0].EnvironmentName != "" {
			return fmt.Errorf("node of a deleted environment: got %+v (total %d), want it listed without environment", orphans.Items, orphans.Total)
		}
		return nil
	})
}
