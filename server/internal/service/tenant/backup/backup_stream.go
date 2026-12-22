package backup

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/notification/inbox"
)

// backupTableSource 是备份和数据导出读的一张表：tenantColumn 是认租户的列（租户表本身是 id，其余是 tenant_id）。
type backupTableSource struct {
	schema       string
	name         string
	tenantColumn string
}

func (s backupTableSource) qualified() string {
	return s.schema + "." + s.name
}

// tenantArchiveTables 按固定顺序列出备份和数据导出读的表：租户本身、平台侧这个租户的记录（tenantBackupPublicArrayTables），
// 再按白名单顺序列出全部租户业务表。
func tenantArchiveTables() ([]backupTableSource, error) {
	sources := []backupTableSource{{schema: "public", name: "tenant", tenantColumn: "id"}}
	for _, table := range tenantBackupPublicArrayTables {
		sources = append(sources, backupTableSource{schema: "public", name: table, tenantColumn: "tenant_id"})
	}
	for _, table := range tenancy.TenantScopedTableNames() {
		qualified, err := tenancy.TenantQualifiedTable(table)
		if err != nil {
			return nil, err
		}
		schema, name, _ := strings.Cut(qualified, ".")
		sources = append(sources, backupTableSource{schema: schema, name: name, tenantColumn: "tenant_id"})
	}
	return sources, nil
}

// readTenantSnapshotTx 在一个只读的 REPEATABLE READ 事务里读租户的数据，备份和数据导出共用：事务里的每条查询看到的是同一个时刻的
// 数据库，各表相互一致。租户不存在、或者数据已经在清除（purging、purged）时报租户不存在；已删除但还没清除的租户照常读：
// 它的数据谁都不能再写，平台可以不设维护直接人工备份（lockTenantTaskStartTx）。
//
// 快照要一直开到最后一张表读完。期间数据库不能清理这个时刻之后被更新、删除的旧版本行（VACUUM 推迟），大租户备份
// 要几十分钟时，写得多的表会暂时膨胀；备份结束、事务关闭后照常清理。
func readTenantSnapshotTx(ctx context.Context, tenantId string, read func(ctx context.Context, tx gdb.TX) error) error {
	// A single database snapshot and explicit tenant RLS context are required even
	// when a background worker has no authenticated HTTP request context.
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{Propagation: gdb.PropagationRequiresNew, Isolation: sql.LevelRepeatableRead, ReadOnly: true}, func(ctx context.Context, tx gdb.TX) error {
		var scope struct {
			Id string `json:"id"`
		}
		if err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Fields(dao.Tenant.Columns().Id).
			Where(do.Tenant{Id: tenantId}).WhereNotIn(dao.Tenant.Columns().ArchiveStatus, []string{"purging", "purged"}).
			Unscoped().Scan(&scope); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if scope.Id == "" {
			return inputerror.New(consts.CodeParamInvalid, "tenant.not_found")
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantId); err != nil {
			return err
		}
		return read(ctx, tx)
	})
}

// backupCursorName 是分批读一张表用的游标；同一个事务里一次只读一张表。
const backupCursorName = "vogo_backup_rows"

// 后台系统消息还包括审批、监控等业务提醒。仅从系统来源中过滤个人安全事件，保留公告和任务。
const adminNoticeExportFilter = ` AND NOT (source_kind = 'system' AND source_key LIKE ANY (ARRAY[
	'` + inbox.LoginAlertPrefix + `%', '` + inbox.AccountSecurityPrefix + `%',
	'` + inbox.MfaResetPrefix + `%', '` + inbox.PasswordResetPrefix + `%']))`

// 只有租户数据导出使用这里的游标。个人安全提醒及其收件状态仅供本人查看，
// 以同一快照下的消息来源筛选通知和收件记录，避免为全租户收件记录在内存中建立 ID 清单。
// 平台恢复用的备份由 fetchBackupBatch 原样读取。
func dataExportRowFilter(qualified string) string {
	switch qualified {
	case "shared.admin_notice":
		return adminNoticeExportFilter
	case "shared.admin_notice_recipient":
		return ` AND EXISTS (SELECT 1 FROM shared.admin_notice n
			WHERE n.tenant_id = $1 AND n.id = admin_notice_recipient.notice_id` + adminNoticeExportFilter + `)`
	case "shared.tenant_member_notice":
		return " AND source_kind = 'announcement'"
	case "shared.tenant_member_notice_recipient":
		return ` AND EXISTS (SELECT 1 FROM shared.tenant_member_notice n
			WHERE n.tenant_id = $1 AND n.id = tenant_member_notice_recipient.notice_id AND n.source_kind = 'announcement')`
	default:
		return ""
	}
}

// streamTableRowsTx 在快照事务里用游标按主键顺序分批读出租户在一张表里的行（每行一个 row_to_json 文本），逐行交给 emit。
// 每次从游标取 backupBatchRows 行，逐行扫描时数据库驱动边收边交出来，内存里最多一批。emit 拿到的切片只在这次调用里有效。
// 按主键排序让文件里的行有固定顺序：会员表按会员编号从小到大，恢复会员资料按编号分批接着做时要用。
func streamTableRowsTx(ctx context.Context, tx gdb.TX, source backupTableSource, tenantId string, emit func(line []byte) error) error {
	order, err := primaryKeyOrderTx(ctx, tx, source.qualified())
	if err != nil {
		return err
	}
	query := fmt.Sprintf(`DECLARE %s NO SCROLL CURSOR FOR SELECT row_to_json(t)::text FROM (SELECT * FROM %s WHERE %s = $1%s%s) t`,
		backupCursorName, source.qualified(), source.tenantColumn, dataExportRowFilter(source.qualified()), order)
	if _, err := tx.ExecContext(ctx, query, tenantId); err != nil {
		return err
	}
	for {
		fetched, err := fetchCursorBatchTx(ctx, tx, emit)
		if err != nil {
			return err
		}
		if fetched < backupBatchRows {
			break
		}
	}
	_, err = tx.ExecContext(ctx, "CLOSE "+backupCursorName)
	return err
}

// fetchCursorBatchTx 从游标取一批，逐行交给 emit，返回取到的行数。
func fetchCursorBatchTx(ctx context.Context, tx gdb.TX, emit func(line []byte) error) (int, error) {
	rows, err := tx.GetSqlTX().QueryContext(ctx, fmt.Sprintf("FETCH %d FROM %s", backupBatchRows, backupCursorName))
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	fetched := 0
	for rows.Next() {
		var line sql.RawBytes
		if err := rows.Scan(&line); err != nil {
			return fetched, err
		}
		if err := emit(line); err != nil {
			return fetched, err
		}
		fetched++
	}
	return fetched, rows.Err()
}

// primaryKeyOrderTx 返回按表的主键排序的 ORDER BY 子句；没有主键的表不排序。
func primaryKeyOrderTx(ctx context.Context, tx gdb.TX, qualified string) (string, error) {
	value, err := tx.GetValue(`SELECT COALESCE(string_agg(quote_ident(a.attname), ', ' ORDER BY k.ord), '')
		  FROM pg_index i
		 CROSS JOIN LATERAL unnest(i.indkey) WITH ORDINALITY AS k(attnum, ord)
		  JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum
		 WHERE i.indrelid = $1::regclass AND i.indisprimary`, qualified)
	if err != nil {
		return "", err
	}
	if columns := value.String(); columns != "" {
		return " ORDER BY " + columns, nil
	}
	return "", nil
}
