package relations_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/relations"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func insertRuntimeEnvironmentTx(ctx context.Context, tx gdb.TX) (int64, error) {
	id := snowflake.GenID()
	_, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{
		Id: id, TenantId: consts.DefaultTenantId, Code: fmt.Sprintf("owned-ref-%d", id), Name: "从属引用", Status: "enabled",
	}).Insert()
	return id, err
}

func insertAgentConfigurationTx(ctx context.Context, tx gdb.TX, environmentID int64, agentType string) (int64, error) {
	id := snowflake.GenID()
	_, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(do.AgentConfiguration{
		Id: id, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: environmentID, AgentType: agentType, Status: "enabled",
	}).Insert()
	return id, err
}

// insertEnrollmentTicketTx 建一张注册票据：票据属于 environmentID，引用的配置是 configurationID（可以是别的运行环境的配置）。
func insertEnrollmentTicketTx(ctx context.Context, tx gdb.TX, environmentID, configurationID int64) error {
	id := snowflake.GenID()
	_, err := dao.AgentEnrollmentTicket.Ctx(ctx).TX(tx).Data(do.AgentEnrollmentTicket{
		Id: id, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: environmentID, ConfigurationId: configurationID,
		TokenHash: fmt.Sprintf("%064x", id), ExpiresAt: gtime.New(time.Now().Add(time.Hour)), Status: "issued",
	}).Insert()
	return err
}

// purgeBlockedByTickets 检查永久删除被拦，提示里注册票据的条数是 want。
func purgeBlockedByTickets(err error, want int) error {
	message, ok := inputerror.Message(err)
	if !ok || message.Key != "relations.purge_dependents_exist" {
		return fmt.Errorf("purging must be blocked with relations.purge_dependents_exist, got %v", err)
	}
	expected := i18n.Text(i18n.ZhCN, message.Key, i18n.Params{"items": i18n.List{i18n.M("relations.dependent_item", i18n.Params{
		"name": i18n.M("relations.tables.agent_enrollment_ticket"), "count": want,
	})}})
	if got := i18n.Text(i18n.ZhCN, message.Key, message.Params); got != expected || !strings.Contains(got, fmt.Sprint(want)) {
		return fmt.Errorf("purge message = %q, want %q", got, expected)
	}
	return nil
}

// 永久删除运行环境会连带永久删除它的全部 Agent 配置（从属记录，含已在回收站里的），引用这些配置的注册票据（历史引用，永久删除前
// 也要拦）要先处理：只算这个运行环境的配置被引用的票据，别的运行环境的配置被引用不算；运行环境没有配置时不拦。
// 普通删除只看强关系，注册票据是历史引用，不拦。
func TestOwnedRecordReferencesBlockPurgingTheParentPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertRuntimeEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		other, err := insertRuntimeEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		empty, err := insertRuntimeEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		active, err := insertAgentConfigurationTx(ctx, tx, environment, "task")
		if err != nil {
			return err
		}
		recycled, err := insertAgentConfigurationTx(ctx, tx, environment, "shell")
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE agent_configuration SET deleted_at=NOW() WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, recycled); err != nil {
			return err
		}
		otherConfiguration, err := insertAgentConfigurationTx(ctx, tx, other, "task")
		if err != nil {
			return err
		}
		// 票据都挂在另一个运行环境下，只能经从属的配置查到它们引用了要删除的运行环境。
		for _, configuration := range []int64{active, recycled, otherConfiguration} {
			if err := insertEnrollmentTicketTx(ctx, tx, other, configuration); err != nil {
				return err
			}
		}

		if err := purgeBlockedByTickets(relations.ValidateDeletedDataReferences(ctx, tx, "agent_runtime_environment", environment, false), 2); err != nil {
			return err
		}
		if err := relations.ValidateDeletedDataReferences(ctx, tx, "agent_runtime_environment", environment, true); err != nil {
			return fmt.Errorf("historical ticket references must not block deleting the environment: %w", err)
		}
		if err := relations.ValidateDeletedDataReferences(ctx, tx, "agent_runtime_environment", empty, false); err != nil {
			return fmt.Errorf("an environment without configurations has nothing referencing its owned records: %w", err)
		}
		return nil
	})
}

// 删除运行环境会同时删除其 Agent 配置，指向配置的数组引用也要一起检查。
func TestArrayReferenceBlocksOwnedRecordDeletionPostgres(t *testing.T) {
	relations.RegisterGeneratedArrayReference("sys_log", "target_ids", "agent_configuration")
	t.Cleanup(func() { delete(relations.TenantRestoreReferenceColumns, "sys_log") })
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, err := insertRuntimeEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		config, err := insertAgentConfigurationTx(ctx, tx, parent, "task")
		if err != nil {
			return err
		}
		// 一次探测两个从属 ID。只有其中一项被引用，不能误拦其他父记录。
		if _, err := insertAgentConfigurationTx(ctx, tx, parent, "shell"); err != nil {
			return err
		}
		other, err := insertRuntimeEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		if _, err = insertAgentConfigurationTx(ctx, tx, other, "shell"); err != nil {
			return err
		}
		ids := []string{"1", fmt.Sprint(config)}
		if _, err := dao.SysLog.Ctx(ctx).TX(tx).Data(do.SysLog{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, Title: "array", Method: "POST", Url: "/array", Status: 1, TargetIds: gjson.New(ids)}).Insert(); err != nil {
			return err
		}
		if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "agent_runtime_environment", other); err != nil {
			return fmt.Errorf("unrelated parent: %w", err)
		}
		return bizfixture.ExpectClientError(relations.RestrictDeletedDataChildrenTx(ctx, tx, "agent_runtime_environment", parent), "relations.dependents_exist")
	})
}
