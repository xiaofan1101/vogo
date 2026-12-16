package tenancy

import (
	"context"
	"errors"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
	"vogo/internal/test/pgtest"
)

// 新租户建好分区后，租户事务里不写 schema 的表名直接落到它自己的分区：数据写进 TenantSchema 算出的 schema，
// 和数据库函数用的是同一个名字（两边算法不一致时 search_path 找不到分区，查询会退回 shared 下的父表）。
func TestTenantTransactionsUseTheTenantsOwnPartitionPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	err := Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.Exec("INSERT INTO sys_log (id, tenant_id, title) VALUES (1, $1, 'partition')", tenantID); err != nil {
			return err
		}
		schema, err := tx.GetValue("SELECT relnamespace::regnamespace::text FROM pg_class WHERE oid = 'sys_log'::regclass")
		if err != nil {
			return err
		}
		if schema.String() != TenantSchema(tenantID) {
			t.Errorf("sys_log must resolve to the tenant partition in %s, got %s", TenantSchema(tenantID), schema.String())
		}
		stored, err := tx.GetValue("SELECT count(*) FROM " + `"` + TenantSchema(tenantID) + `".sys_log`)
		if err != nil {
			return err
		}
		if stored.Int() != 1 {
			t.Errorf("the row must be stored in the tenant partition, got %d rows", stored.Int())
		}
		return errors.New("rollback")
	})
	if err == nil || err.Error() != "rollback" {
		t.Fatal(err)
	}
}

// 建分区可以重复调用（已建好的只同步）；同名 schema 已被别的用途占用（注释对不上）时报「租户编号不可用」，不会混用别人的 schema。
func TestEnsureTenantPartitionsIsRepeatableAndRejectsATakenSchemaPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		return EnsureTenantPartitionsTx(ctx, tx, tenantID)
	}); err != nil {
		t.Fatalf("creating the partitions again must only sync them: %v", err)
	}

	collision := tenantID + "_x"
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// 造一个同名 schema、注释写成别的租户，冒充「这个 schema 名已被占用」。
		if _, err := tx.Exec(`CREATE SCHEMA "` + TenantSchema(collision) + `"`); err != nil {
			return err
		}
		if _, err := tx.Exec(`COMMENT ON SCHEMA "` + TenantSchema(collision) + `" IS 'vogo tenant someone_else'`); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO public.tenant (id, name, status) VALUES ($1, $1, 1)", collision); err != nil {
			return err
		}
		return EnsureTenantPartitionsTx(ctx, tx, collision)
	})
	if message, ok := inputerror.Message(err); !ok || message.Key != "tenant.id_unavailable" {
		t.Fatalf("a schema taken by another tenant must be reported as tenant.id_unavailable, got %v", err)
	}
}

// 删分区只给已删除、已归档备份、清除时间已到的租户：在用的租户删不了，数据库函数直接报错。
func TestDropTenantPartitionRefusesAnActiveTenantPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	if _, err := DropTenantPartition(context.Background(), tenantID, "sys_log"); err == nil {
		t.Fatal("the partitions of an active tenant must not be dropped")
	}
	if _, err := DropTenantPartition(context.Background(), tenantID, "not_a_tenant_table"); err == nil {
		t.Fatal("a table outside the tenant table whitelist must be rejected")
	}
	count, err := g.DB().GetValue(context.Background(), `SELECT count(*) FROM pg_class
		WHERE relnamespace = to_regnamespace($1) AND relkind = 'r'`, TenantSchema(tenantID))
	if err != nil {
		t.Fatal(err)
	}
	if count.Int() != len(TenantScopedTableNames()) {
		t.Fatalf("the active tenant must keep a partition for every tenant table, got %d of %d", count.Int(), len(TenantScopedTableNames()))
	}
}

// 父表的授权后来改了、或者分区还是以前开着行级安全的样子，建表账号执行同步存储过程后，在用的和已删除还没清除的
// 租户的分区都跟上：授权与父表一致，不启用行级安全、没有策略。存储过程每处理完一个租户提交一次（带 SET 子句的存储过程
// 不能提交，以前一调用就失败）。
func TestSyncTenantPartitionsFollowsTheParentTablesPostgres(t *testing.T) {
	active, archived := pgtest.NewTenant(t), pgtest.NewTenant(t)
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `UPDATE public.tenant SET deleted_at=NOW(), archive_status='archived', archived_at=NOW(),
		purge_after=NOW()+INTERVAL '30 days' WHERE id=$1`, archived); err != nil {
		t.Fatal(err)
	}
	// 模拟分区落后于父表：给两个租户的 sys_log 分区开着行级安全、带一条策略（以前的分区就是这样），收回运行账号的权限。
	for _, tenantID := range []string{active, archived} {
		partition := `"` + TenantSchema(tenantID) + `".sys_log`
		for _, statement := range []string{
			"ALTER TABLE " + partition + " ENABLE ROW LEVEL SECURITY",
			"ALTER TABLE " + partition + " FORCE ROW LEVEL SECURITY",
			"CREATE POLICY stale_policy ON " + partition + " USING (true)",
			"REVOKE ALL ON " + partition + " FROM vogo_app",
		} {
			if _, err := g.DB().Exec(ctx, statement); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := g.DB().Exec(ctx, "CALL public.vogo_sync_tenant_partitions()"); err != nil {
		t.Fatalf("the sync procedure must run and commit per tenant: %v", err)
	}
	for _, tenantID := range []string{active, archived} {
		partition := `"` + TenantSchema(tenantID) + `".sys_log`
		state, err := g.DB().GetOne(ctx, `SELECT
			(SELECT relrowsecurity OR relforcerowsecurity FROM pg_class WHERE oid = $1::regclass) AS rls,
			EXISTS (SELECT 1 FROM pg_policy WHERE polrelid = $1::regclass) AS policy,
			has_table_privilege('vogo_app', $1::regclass, 'SELECT,INSERT,UPDATE,DELETE') AS app_dml`, partition)
		if err != nil {
			t.Fatal(err)
		}
		if state["rls"].Bool() || state["policy"].Bool() || !state["app_dml"].Bool() {
			t.Errorf("the partitions of tenant %s must follow the parent again, got %v", tenantID, state)
		}
	}
}
