package pgtest

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"vogo/internal/test/pgtest/pgdsn"
	"vogo/utility/snowflake"
)

func NewTenant(t *testing.T) string {
	t.Helper()
	if os.Getenv(RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	ctx := context.Background()
	tenantID := "empty_scan_" + strconv.FormatInt(snowflake.GenID(), 10)
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant (id, name, status)
		VALUES ($1, $2, 1)`, tenantID, "empty result regression"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if err := DropTenantPartitions(ctx, tenantID); err != nil {
			t.Errorf("cleanup tenant partitions: %v", err)
		}
		if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant WHERE id=$1", tenantID); err != nil {
			t.Errorf("cleanup empty-result fixture: %v", err)
		}
	})
	if err := CreateTenantPartitions(ctx, tenantID); err != nil {
		t.Fatal(err)
	}
	return tenantID
}

// CreateTenantPartitions 给测试里直接插入 public.tenant 的租户建好每张租户业务表的分区（Server 建租户时由
// tenancy.EnsureTenantPartitionsTx 在同一事务里建）。没有分区的租户写不进任何租户业务表。
func CreateTenantPartitions(ctx context.Context, tenantID string) error {
	_, err := g.DB().Exec(ctx, "SELECT public.vogo_create_tenant_partitions($1)", tenantID)
	return err
}

// DropTenantPartitions 删掉测试租户的分区和它的 schema。分区的数据跟着删掉。每张分区一条语句、一个事务：一次删光要同时锁住
// 这个租户的全部分区、索引和父表，锁表是整个实例共用的，和别的连接叠加时会报 out of shared memory。
func DropTenantPartitions(ctx context.Context, tenantID string) error {
	// 与 tenancy.TenantSchema 相同；pgtest 不引用 tenancy（tenancy 的测试引用 pgtest）。
	return dropTenantSchema(ctx, "tenant_"+tenantID)
}

func dropTenantSchema(ctx context.Context, schema string) (err error) {
	if os.Getenv(RunDBTestsEnv) != "1" {
		return pgdsn.ErrInvalidTarget
	}
	appDSN := os.Getenv(PostgresDSNEnv)
	node, err := parsePostgresURL(appDSN)
	if err != nil {
		return err
	}
	db := g.DB()
	if ownerDSN := os.Getenv(PartitionCleanupDSNEnv); ownerDSN != "" {
		node, err = partitionCleanupNode(appDSN, ownerDSN)
		if err != nil {
			return err
		}
		db, err = gdb.New(node)
		if err != nil {
			return pgdsn.ErrInvalidTarget
		}
		defer func() { err = errors.Join(err, db.Close(ctx)) }()
	}
	pool, err := db.Master()
	if err != nil {
		return pgdsn.ErrInvalidTarget
	}
	if err = pgdsn.Check(ctx, pool, node.Name, node.User, false); err != nil {
		return err
	}
	marker, err := db.GetValue(ctx, `SELECT COALESCE(obj_description(oid, 'pg_namespace'), '') FROM pg_namespace WHERE nspname=$1`, schema)
	if err != nil || marker.IsNil() {
		return err
	}
	id, ok := strings.CutPrefix(schema, "tenant_")
	if !ok || id == "default" || marker.String() != "vogo tenant "+id {
		return errors.New("refusing to drop an unrelated schema")
	}
	tables, err := db.GetArray(ctx, `SELECT relname FROM pg_class
		WHERE relnamespace = to_regnamespace($1) AND relkind = 'r' ORDER BY relname`, schema)
	if err != nil {
		return err
	}
	for _, table := range tables {
		if _, err = db.Exec(ctx, "DROP TABLE IF EXISTS "+pq.QuoteIdentifier(schema)+"."+pq.QuoteIdentifier(table.String())); err != nil {
			return err
		}
	}
	_, err = db.Exec(ctx, "DROP SCHEMA IF EXISTS "+pq.QuoteIdentifier(schema))
	return err
}

// dropOrphanTenantPartitions 删掉租户行已被测试删掉、分区还留着的租户 schema：很多测试清理时只删 public.tenant 的行。
// 按分区函数写的 schema 注释（vogo tenant <租户号>）认租户 schema，不按名字前缀：tenant_ 开头的也可能是别的东西。
// pgtest.Main 在每个测试包跑完后调用，测试库里不会越积越多的分区（每个租户 104 张表）。
func dropOrphanTenantPartitions(ctx context.Context) error {
	schemas, err := g.DB().GetArray(ctx, `SELECT n.nspname FROM pg_namespace n
		WHERE obj_description(n.oid, 'pg_namespace') LIKE 'vogo tenant %'
		  AND NOT EXISTS (SELECT 1 FROM public.tenant t WHERE 'vogo tenant ' || t.id = obj_description(n.oid, 'pg_namespace'))
		ORDER BY n.nspname`)
	if err != nil {
		return err
	}
	for _, schema := range schemas {
		if err = dropTenantSchema(ctx, schema.String()); err != nil {
			return err
		}
	}
	return nil
}

// UseTenant 给测试里临时起名的租户号插入 public.tenant 的行（已有就不插）并建分区，测试结束时删掉。
// 租户号要符合格式：小写字母、数字、下划线，最长 32 个字符。没有租户行和分区的租户号写不进任何租户业务表。
func UseTenant(t testing.TB, tenantID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant (id, name, status) SELECT $1::text, $1::text, 1
		WHERE NOT EXISTS (SELECT 1 FROM public.tenant WHERE id = $1::text)`, tenantID); err != nil {
		t.Fatalf("create test tenant: %v", err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant WHERE id = $1", tenantID); err != nil {
			t.Errorf("cleanup test tenant: %v", err)
		}
	})
	UseTenantPartitions(t, tenantID)
}

// UseTenantPartitions 给测试里直接插入 public.tenant 的租户建分区，测试结束时删掉。
func UseTenantPartitions(t testing.TB, tenantID string) {
	t.Helper()
	if err := CreateTenantPartitions(context.Background(), tenantID); err != nil {
		t.Fatalf("create tenant partitions: %v", err)
	}
	t.Cleanup(func() {
		if err := DropTenantPartitions(context.Background(), tenantID); err != nil {
			t.Errorf("cleanup tenant partitions: %v", err)
		}
	})
}

// CreateTenantTx 在测试事务里插入一个租户（已有就不插）并给它建分区，跟着事务一起回滚。测试里临时造一个「别的租户」
// 写数据时用：没有租户行和分区的租户号写不进任何租户业务表。租户号要符合格式：小写字母、数字、下划线，最长 32 个字符。
func CreateTenantTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.tenant (id, name, status) SELECT $1::text, $1::text, 1
		WHERE NOT EXISTS (SELECT 1 FROM public.tenant WHERE id = $1::text)`, tenantID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "SELECT public.vogo_create_tenant_partitions($1)", tenantID)
	return err
}
