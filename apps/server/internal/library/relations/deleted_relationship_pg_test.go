package relations_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/relations"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// countUpdates 数出 f 里发出的 UPDATE 语句；事务里的语句用事务自己的 ctx，f 要把 tx.Ctx(ctx) 传下去。
func countUpdates(ctx context.Context, f func(context.Context) error) (int, error) {
	statements, err := gdb.CatchSQL(ctx, f)
	count := 0
	for _, statement := range statements {
		if strings.HasPrefix(strings.TrimSpace(strings.ToUpper(statement)), "UPDATE") {
			count++
		}
	}
	return count, err
}

// 连带软删除从属记录每张表只发一条 UPDATE：删除时间、删除人、删除批次一起写上（回收站按批次恢复），有 updated_at 的表照样刷新；
// 已在回收站里的（别的批次删的）不动，别的父记录的不动。
func TestSoftDeletePermissionRelationsStampsInOneStatementPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertRuntimeEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		other, err := insertRuntimeEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		live, err := insertAgentConfigurationTx(ctx, tx, environment, "task")
		if err != nil {
			return err
		}
		earlier, err := insertAgentConfigurationTx(ctx, tx, environment, "probe")
		if err != nil {
			return err
		}
		untouched, err := insertAgentConfigurationTx(ctx, tx, other, "task")
		if err != nil {
			return err
		}
		earlierBatch := snowflake.GenID()
		if err = relations.SoftDeletePermissionRelationsTx(ctx, tx, consts.DefaultTenantId, "agent_runtime_environment", environment, f.Actor, earlierBatch); err != nil {
			return err
		}
		// 先删掉的那一行留在回收站里；live 恢复回来，模拟只单独删过 earlier
		if _, err = dao.AgentConfiguration.Ctx(ctx).TX(tx).Unscoped().Where(do.AgentConfiguration{TenantId: consts.DefaultTenantId, Id: live}).
			Data("deleted_at", gdb.Raw("NULL")).Update(); err != nil {
			return err
		}
		if _, err = dao.AgentConfiguration.Ctx(ctx).TX(tx).Unscoped().Where(do.AgentConfiguration{TenantId: consts.DefaultTenantId, Id: live}).
			Data(do.AgentConfiguration{DeletedBy: gdb.Raw("NULL"), DeleteBatchId: gdb.Raw("NULL")}).Update(); err != nil {
			return err
		}
		before, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Where(do.AgentConfiguration{TenantId: consts.DefaultTenantId, Id: live}).Value("updated_at")
		if err != nil {
			return err
		}

		batch := snowflake.GenID()
		updates, err := countUpdates(ctx, func(ctx context.Context) error {
			return relations.SoftDeletePermissionRelationsTx(ctx, tx.Ctx(ctx), consts.DefaultTenantId, "agent_runtime_environment", environment, f.Actor, batch)
		})
		if err != nil {
			return err
		}
		if updates != 1 {
			return fmt.Errorf("one owned table must be soft deleted by one UPDATE, got %d", updates)
		}
		var rows []struct {
			Id            int64
			DeletedBy     int64
			DeleteBatchId int64
			Deleted       bool
			UpdatedAt     *gtime.Time
		}
		if err = dao.AgentConfiguration.Ctx(ctx).TX(tx).Unscoped().
			Fields("id, COALESCE(deleted_by, 0) AS deleted_by, COALESCE(delete_batch_id, 0) AS delete_batch_id, deleted_at IS NOT NULL AS deleted, updated_at").
			Where("tenant_id", consts.DefaultTenantId).WhereIn("id", []int64{live, earlier, untouched}).Scan(&rows); err != nil {
			return err
		}
		got := map[int64]string{}
		for _, row := range rows {
			got[row.Id] = fmt.Sprintf("by=%d batch=%d deleted=%t fresh=%t", row.DeletedBy, row.DeleteBatchId, row.Deleted, row.UpdatedAt.After(before.GTime()))
		}
		want := map[int64]string{
			live:      fmt.Sprintf("by=%d batch=%d deleted=true fresh=true", f.Actor, batch),
			earlier:   fmt.Sprintf("by=%d batch=%d deleted=true fresh=false", f.Actor, earlierBatch),
			untouched: "by=0 batch=0 deleted=false fresh=false",
		}
		for id, w := range want {
			if got[id] != w {
				return fmt.Errorf("configuration %d: got %q, want %q", id, got[id], w)
			}
		}

		// 删角色：角色菜单、角色数据范围、用户角色三张表各一条
		menuID, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where("tenant_id", consts.DefaultTenantId).OrderAsc("id").Value("id")
		if err != nil {
			return err
		}
		if _, err = dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
			Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, RoleId: f.Role, MenuId: menuID.Int64(),
		}).Insert(); err != nil {
			return err
		}
		roleUpdates, err := countUpdates(ctx, func(ctx context.Context) error {
			return relations.SoftDeletePermissionRelationsTx(ctx, tx.Ctx(ctx), consts.DefaultTenantId, "admin_role", f.Role, f.Actor, snowflake.GenID())
		})
		if err != nil {
			return err
		}
		if roleUpdates != 3 {
			return fmt.Errorf("role relations live in three tables and need three UPDATEs, got %d", roleUpdates)
		}
		remaining, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: consts.DefaultTenantId, RoleId: f.Role}).Count()
		if err != nil {
			return err
		}
		stamped, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminRoleMenu{TenantId: consts.DefaultTenantId, RoleId: f.Role, DeletedBy: f.Actor}).
			WhereNotNull("deleted_at").WhereNotNull("delete_batch_id").Count()
		if err != nil {
			return err
		}
		if remaining != 0 || stamped == 0 {
			return fmt.Errorf("role menus must all be soft deleted with the stamp, remaining=%d stamped=%d", remaining, stamped)
		}
		return nil
	})
}
