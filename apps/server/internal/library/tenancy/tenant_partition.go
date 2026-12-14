package tenancy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"vogo/internal/library/inputerror"
)

// 租户业务表都是按 tenant_id 列表分区的父表（shared schema），每个租户一个分区，放在租户自己的 schema 里，
// 表名、索引名和父表相同。分区由 manifest/sql/tenant_partitions.sql 的数据库函数以建表账号的身份建和删，
// 运行账号只能调用这些函数。

const (
	tenantSchemaPrefix     = "t_"
	tenantSchemaHashLength = 16

	createTenantPartitionsSQL = "SELECT public.vogo_create_tenant_partitions($1)"
	dropTenantPartitionSQL    = "SELECT public.vogo_drop_tenant_partition($1, $2)"
	// tenantPartitionTablesSQL 列出一个租户 schema 里的分区所属的 shared 父表。系统目录所有账号都能读。
	tenantPartitionTablesSQL = `SELECT parent.relname FROM pg_inherits i
		JOIN pg_class p ON p.oid = i.inhrelid
		JOIN pg_class parent ON parent.oid = i.inhparent
		WHERE p.relnamespace = to_regnamespace($1) AND parent.relnamespace = 'shared'::regnamespace
		ORDER BY parent.relname`

	// sqlStateDuplicateObject 是分区函数发现 schema 名或分区表名已被别的租户占用（租户号哈希前缀相撞）时报的错误码。
	sqlStateDuplicateObject = "42P07"
	// sqlStateLockNotAvailable 是分区函数拿不到父表的锁、等满 lock_timeout 后放弃时报的错误码。
	sqlStateLockNotAvailable = "55P03"
)

// ErrTenantPartitionBusy 表示删分区时拿不到父表的锁（有长查询正在用这张表），这次没删，下次再试。
var ErrTenantPartitionBusy = errors.New("tenant partition is busy")

// TenantSchema 返回租户分区所在的 schema：t_ + 租户号 sha256 的前 16 位十六进制。与 tenant_partitions.sql 里
// vogo_create_tenant_partitions 的算法相同（tenant_partition_pg_test.go 核对）。名字只是标签：分区函数按分区实际装的
// 租户号认分区，哈希前缀相撞时建分区报错，不会让两个租户共用一个 schema。
func TenantSchema(tenantId string) string {
	sum := sha256.Sum256([]byte(tenantId))
	return tenantSchemaPrefix + hex.EncodeToString(sum[:])[:tenantSchemaHashLength]
}

// tenantSearchPathSQL 把请求事务的表解析固定到本租户的分区：不写 schema 的租户表名先找本租户 schema 里的分区，
// 找不到（这个租户还没有这张表的分区）再找 shared 下的父表，平台表从 public 解析。pg_temp 写在最后：不写时 PostgreSQL
// 最先找临时表，连接池里一条连接上建的同名临时表会遮住之后所有请求的业务表。schema 名只含小写字母、数字和下划线。
func tenantSearchPathSQL(tenantId string) string {
	return `SET LOCAL search_path TO "` + TenantSchema(tenantId) + `", ` + sharedSchema + ", public, pg_temp"
}

// EnsureTenantPartitionsTx 在事务内给租户建好每张租户业务表的分区并同步分区的行级安全、策略、授权和索引名，已建好的只同步。
// 建租户、恢复租户时在写入租户数据之前调用；同一事务里刚插入的租户行函数也看得到。挂分区只锁父表的结构变更，
// 不挡其他租户读写。
// 同时在建或恢复的别的租户会占着父表的锁，等满 5 秒报「请稍后重试」。
func EnsureTenantPartitionsTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	if _, err := tx.ExecContext(ctx, createTenantPartitionsSQL, tenantId); err != nil {
		if hasSQLState(err, sqlStateDuplicateObject) {
			return inputerror.Invalid("tenant.id_unavailable")
		}
		if hasSQLState(err, sqlStateLockNotAvailable) {
			return inputerror.Invalid("tenant.partition_busy")
		}
		return err
	}
	return nil
}

// TenantPartitionTables 返回租户现有分区所属的父表名（按数据库目录，含代码里还没登记、经 Archery 新加的表）。
// 分区都删光以后返回空。
func TenantPartitionTables(ctx context.Context, tenantId string) ([]string, error) {
	values, err := g.DB().Ctx(ctx).Raw(tenantPartitionTablesSQL, TenantSchema(tenantId)).Array()
	if err != nil {
		return nil, err
	}
	tables := make([]string, 0, len(values))
	for _, value := range values {
		tables = append(tables, value.String())
	}
	return tables, nil
}

// DropTenantPartition 删除一个正在清除的租户在一张租户业务表上的分区，删完最后一张时数据库函数把它的空 schema 一起删掉。
// 删分区要独占父表，所以每张表单独一个短事务；拿不到锁时返回 ErrTenantPartitionBusy。返回 false 表示这张表上
// 本来就没有这个租户的分区。只有已删除、已归档备份、清除时间已到的租户能删，由数据库函数检查。
func DropTenantPartition(ctx context.Context, tenantId, table string) (bool, error) {
	if !generatedTablePattern.MatchString(table) {
		return false, inputerror.Internal("maintenance.purge_target_invalid")
	}
	dropped := false
	err := g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew}, func(ctx context.Context, tx gdb.TX) error {
		value, err := tx.Ctx(ctx).Raw(dropTenantPartitionSQL, tenantId, table).Value()
		if err != nil {
			return err
		}
		dropped = value.Bool()
		return nil
	})
	if hasSQLState(err, sqlStateLockNotAvailable) {
		return false, ErrTenantPartitionBusy
	}
	return dropped, err
}

func hasSQLState(err error, code string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && string(pqErr.Code) == code
}
