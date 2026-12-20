package maintenance

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	systemopenapi "vogo/internal/service/system/openapi"
)

// orphanScanBatchRows 是孤儿巡检一条语句最多检查的子表行数。子表按主键 id 分批，每批一条语句、一个短事务，
// 每行到父表主键里探查一次。1000 万行的会员登录日志对 500 万会员实测（本机，2026-12-15）：1 万行一批热缓存约
// 45 毫秒、父表索引不在缓存时约 0.1 秒；5 万行一批冷缓存时到过 2.5 秒，超过后台单条语句 1 秒的合格线。
// 整张表一条语句时 1000 万行要 20 多秒，整个租户在一个事务里巡检完要几分钟，长事务的快照会挡住全库的 VACUUM 清理死行。
const orphanScanBatchRows = 10000

// tenantTablesWithoutIDSQL 列出 shared 下没有 id 列的租户表（如主键是 (tenant_id, capture_id, seq) 的诊断分片），
// 这些表不能按 id 分批，整张表一条语句查。
const tenantTablesWithoutIDSQL = `
	SELECT c.relname
	  FROM pg_catalog.pg_class c
	  JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
	 WHERE n.nspname='shared' AND c.relkind IN ('p','r')
	   AND NOT EXISTS (
	       SELECT 1 FROM pg_catalog.pg_attribute a
	        WHERE a.attrelid=c.oid AND a.attname='id' AND NOT a.attisdropped)`

// tenantOrphanSQLParts 是一条引用关系的巡检语句里随关系变化的部分；标识符都已按白名单和格式核对过。
type tenantOrphanSQLParts struct {
	child        string
	childColumn  string
	parent       string
	parentColumn string
	// parentActive 是强关系要求父记录未删除的连接条件；历史引用为空。
	parentActive string
	// childActive 只查未删除的子记录；子表不能软删除时为空。
	childActive string
	// nonZero 跳过数字引用列为 0（没有引用）的行；按文字引用（字典类型）时为空。
	nonZero        string
	arrayReference bool
}

func tenantOrphanParts(relation relations.TenantOrphanRelation) (tenantOrphanSQLParts, error) {
	parentColumn := relation.ParentColumn
	if parentColumn == "" {
		parentColumn = "id"
	}
	for _, identifier := range []string{relation.ChildTable, relation.ChildColumn, relation.ParentTable, parentColumn} {
		if !maintenanceIdentifierPattern.MatchString(identifier) {
			return tenantOrphanSQLParts{}, inputerror.Internal("maintenance.orphan_identifier_invalid")
		}
	}
	if !tenancy.IsTenantScopedTable(relation.ChildTable) {
		return tenantOrphanSQLParts{}, inputerror.Internal("maintenance.orphan_child_invalid")
	}
	if !tenancy.IsTenantScopedTable(relation.ParentTable) {
		return tenantOrphanSQLParts{}, inputerror.Internal("maintenance.orphan_parent_invalid")
	}
	parts := tenantOrphanSQLParts{
		child: relation.ChildTable, childColumn: relation.ChildColumn,
		parent: relation.ParentTable, parentColumn: parentColumn,
	}
	if relation.ParentMustBeActive {
		parts.parentActive = " AND parent.deleted_at IS NULL"
	}
	if relation.ChildSoftDelete {
		parts.childActive = " AND child.deleted_at IS NULL"
	}
	parts.arrayReference = relation.ArrayReference
	if !relation.TextReference && !relation.ArrayReference {
		parts.nonZero = fmt.Sprintf(" AND child.%s<>0", relation.ChildColumn)
	}
	return parts, nil
}

// 一条子记录里即使有多个失效引用，也只记一次。损坏的编号不能转 bigint，按父记录缺失处理，
// 不让一列的坏数据中断其他表的巡检。对父记录仍按 (tenant_id, id) 主键查找。
func (p tenantOrphanSQLParts) parentJoin(tenant string) string {
	if !p.arrayReference {
		return fmt.Sprintf("LEFT JOIN %s parent ON parent.tenant_id=%s AND parent.%s=child.%s%s", p.parent, tenant, p.parentColumn, p.childColumn, p.parentActive)
	}
	return fmt.Sprintf(`
        JOIN LATERAL (
            SELECT parent.id
              FROM jsonb_array_elements(CASE WHEN jsonb_typeof(child.%[1]s)='array' THEN child.%[1]s ELSE '[null]'::jsonb END) elem(value)
              LEFT JOIN %[2]s parent ON parent.tenant_id=%[3]s
               AND parent.id=CASE WHEN jsonb_typeof(elem.value)='string'
                    AND (elem.value #>> '{}') ~ '^[1-9][0-9]{0,18}$'
                    AND (length(elem.value #>> '{}') < 19 OR (elem.value #>> '{}') <= '9223372036854775807')
                   THEN (elem.value #>> '{}')::bigint END%[4]s
             WHERE parent.id IS NULL LIMIT 1
        ) parent ON TRUE`, p.childColumn, p.parent, tenant, p.parentActive)
}

// buildTenantOrphanProbeSQL 整张子表一条语句数孤儿（$1 租户、$2 条数上限），只用于没有 id 列、不能分批的子表。
func buildTenantOrphanProbeSQL(relation relations.TenantOrphanRelation) (string, error) {
	parts, err := tenantOrphanParts(relation)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`
		SELECT COUNT(*) FROM (
			SELECT 1
			  FROM %s child
			  %s
			 WHERE child.tenant_id=$1%s
			   AND child.%s IS NOT NULL
			   %s
			   AND parent.id IS NULL
			 LIMIT $2
		) orphan_rows
	`, parts.child, parts.parentJoin("child.tenant_id"), parts.childActive,
		parts.childColumn, parts.nonZero), nil
}

// buildTenantOrphanBatchSQL 按子表主键 id 取一批子记录（$1 租户、$2 上一批最后的 id、$3 每批行数），返回这批的行数
// scanned、最后的 id last_id 和其中的孤儿数 orphans。取批不带引用列和删除状态的条件：每批正好读 $3 行，不会为了凑够
// 一批扫过大量不相关的行；孤儿条件和整表语句相同，只在这一批里判断，父表按主键逐行探查。
func buildTenantOrphanBatchSQL(relation relations.TenantOrphanRelation) (string, error) {
	parts, err := tenantOrphanParts(relation)
	if err != nil {
		return "", err
	}
	columns := []string{"child.id"}
	if parts.childColumn != "id" {
		columns = append(columns, "child."+parts.childColumn)
	}
	if parts.childActive != "" {
		columns = append(columns, "child.deleted_at")
	}
	return fmt.Sprintf(`
		WITH batch AS MATERIALIZED (
			SELECT %s
			  FROM %s child
			 WHERE child.tenant_id=$1 AND child.id>$2
			 ORDER BY child.id
			 LIMIT $3
		)
		SELECT COUNT(*) AS scanned, COALESCE(MAX(batch.id), 0) AS last_id,
		       (SELECT COUNT(*)
		          FROM batch child
		          %s
		         WHERE child.%s IS NOT NULL%s
		           %s
		           AND parent.id IS NULL) AS orphans
		  FROM batch
	`, strings.Join(columns, ", "), parts.child, parts.parentJoin("$1"),
		parts.childColumn, parts.childActive, parts.nonZero), nil
}

// ScanTenantOrphans 巡检一个租户：租户内登记的引用关系（relations.TenantOrphanRelations）和受管接口定位记录，
// 返回报出的各项（「租户:子表.列->父表=条数」），没有孤儿时返回空。定时巡检对每个未删除的租户调用它。
// 每条关系按子表主键分批检查，每批一个短事务；一条关系数到 systemopenapi.OrphanScanRowLimit 条就不再往下查。
func ScanTenantOrphans(ctx context.Context, tenantID string) ([]string, error) {
	return scanTenantOrphans(ctx, tenantID, orphanScanBatchRows)
}

func scanTenantOrphans(ctx context.Context, tenantID string, batchRows int) ([]string, error) {
	scope, err := tenancy.Service().GetTenantScope(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	keyless, err := tenantTablesWithoutID(ctx)
	if err != nil {
		return nil, err
	}
	found := make([]string, 0)
	for _, relation := range relations.TenantOrphanRelations() {
		count, err := countTenantOrphans(ctx, scope, tenantID, relation, !keyless[relation.ChildTable], batchRows)
		if err != nil {
			return nil, err
		}
		if count > 0 {
			found = append(found, tenantID+":"+relation.ChildTable+"."+relation.ChildColumn+"->"+relation.ParentTable+"="+systemopenapi.FormatOrphanCount(count))
		}
	}
	err = withOrphanScanTenant(ctx, scope, func(ctx context.Context, tx gdb.TX) error {
		locators, err := systemopenapi.ScanManagedAPILocatorsTx(ctx, tx, tenantID)
		found = append(found, locators...)
		return err
	})
	return found, err
}

// countTenantOrphans 数一条引用关系的孤儿，数到 systemopenapi.OrphanScanRowLimit 条为止。
func countTenantOrphans(ctx context.Context, scope tenancy.ScopeInfo, tenantID string, relation relations.TenantOrphanRelation, batched bool, batchRows int) (int64, error) {
	if !batched {
		return countTenantOrphansAtOnce(ctx, scope, tenantID, relation)
	}
	query, err := buildTenantOrphanBatchSQL(relation)
	if err != nil {
		return 0, err
	}
	var total int64
	cursor := int64(math.MinInt64)
	for {
		var batch gdb.Record
		err := withOrphanScanTenant(ctx, scope, func(ctx context.Context, tx gdb.TX) error {
			var err error
			batch, err = tx.Ctx(ctx).Raw(query, tenantID, cursor, batchRows).One()
			return err
		})
		if err != nil {
			return 0, err
		}
		total += batch["orphans"].Int64()
		if total >= systemopenapi.OrphanScanRowLimit || batch["scanned"].Int() < batchRows {
			return total, nil
		}
		cursor = batch["last_id"].Int64()
	}
}

func countTenantOrphansAtOnce(ctx context.Context, scope tenancy.ScopeInfo, tenantID string, relation relations.TenantOrphanRelation) (int64, error) {
	query, err := buildTenantOrphanProbeSQL(relation)
	if err != nil {
		return 0, err
	}
	var count int64
	err = withOrphanScanTenant(ctx, scope, func(ctx context.Context, tx gdb.TX) error {
		value, err := tx.Ctx(ctx).Raw(query, tenantID, systemopenapi.OrphanScanRowLimit).Value()
		count = value.Int64()
		return err
	})
	return count, err
}

// withOrphanScanTenant 在租户事务里执行巡检的一条语句；调用方已在事务里时（测试）并入调用方的事务。
func withOrphanScanTenant(ctx context.Context, scope tenancy.ScopeInfo, fn func(ctx context.Context, tx gdb.TX) error) error {
	return tenancy.Service().WithResolvedTenantContext(ctx, scope, gdb.PropagationRequired, fn)
}

func tenantTablesWithoutID(ctx context.Context) (map[string]bool, error) {
	rows, err := g.DB().GetAll(ctx, tenantTablesWithoutIDSQL)
	if err != nil {
		return nil, err
	}
	tables := make(map[string]bool, len(rows))
	for _, row := range rows {
		tables[row["relname"].String()] = true
	}
	return tables, nil
}
