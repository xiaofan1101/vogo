package backup

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/tenancy"
)

// dropLogRestore 让恢复不改动日志和按日志对待的记录、流水（consts.LogTables）：日志谁都删不掉，同租户恢复保留租户现有的，
// 备份里的不再写一遍。恢复成新租户时日志和记录不带过去（那是原租户的记录），流水（consts.LedgerTables）随会员一起复制，
// 新租户会员的积分、余额才和流水对得上。备份文件里照样有这些数据，可随备份查阅。
func dropLogRestore(tables map[string]json.RawMessage, sameTenant bool) {
	for _, table := range consts.LogTables {
		if !sameTenant && slices.Contains(consts.LedgerTables, table) {
			continue
		}
		delete(tables, table)
	}
}

// captureMemberWalletsTx 读出租户会员当前的积分和余额（JSON 数组）。同租户恢复不回滚流水，积分和余额也不能回滚，
// 否则和流水对不上；恢复会员表之后用 restoreMemberWalletsTx 写回。
func captureMemberWalletsTx(ctx context.Context, tx gdb.TX, tenantID string) (string, error) {
	table, err := tenancy.TenantQualifiedTable("tenant_member")
	if err != nil {
		return "", err
	}
	value, err := tx.Ctx(ctx).Raw(`SELECT COALESCE(jsonb_agg(jsonb_build_object('id',id,'points',points,'balance',balance)),'[]'::jsonb)::text
		FROM `+table+` WHERE tenant_id=$1`, tenantID).Value()
	if err != nil {
		return "", err
	}
	return value.String(), nil
}

// restoreMemberWalletsTx 把恢复前的积分和余额写回恢复后的会员。备份之后新建的会员恢复后不在了，他们的流水照样保留。
func restoreMemberWalletsTx(ctx context.Context, tx gdb.TX, tenantID, wallets string) error {
	table, err := tenancy.TenantQualifiedTable("tenant_member")
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE `+table+` m SET points=w.points, balance=w.balance
		FROM jsonb_to_recordset($2::jsonb) AS w(id bigint, points bigint, balance bigint)
		WHERE m.tenant_id=$1 AND m.id=w.id`, tenantID, wallets)
	return err
}
