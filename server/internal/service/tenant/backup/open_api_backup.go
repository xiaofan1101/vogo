package backup

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model/do"
	systemopenapi "vogo/internal/service/system/openapi"
)

// managedAPIRestoreTables 是开放接口的注册和令牌：恢复回来的一律停用，换新的公开访问编号和令牌（密钥不随备份回来），
// 平台的定位表按新编号重建，运维要重新启用、发放。行数随开放接口的配置增长，按批改写。
var managedAPIRestoreTables = map[string]struct{ kind, key string }{
	"open_api_registration": {kind: "public", key: "public_key"},
	"open_api_token":        {kind: "token", key: "token_key"},
}

// rewriteManagedAPIBatch 改写一批开放接口的注册或令牌：停用、换新的公开访问编号或令牌，返回写回的 JSON 数组。
func rewriteManagedAPIBatch(ctx context.Context, table string, batch backupRowBatch) (string, []map[string]interface{}, error) {
	rows, err := decodeRestoreRows(json.RawMessage(batch.jsonArray()))
	if err != nil {
		return "", nil, err
	}
	for _, row := range rows {
		row["status"] = 2
		if table == "open_api_registration" {
			key, err := systemopenapi.NewManagedAPIPublicKey(ctx)
			if err != nil {
				return "", nil, err
			}
			row["public_key"] = key
			continue
		}
		_, key, hash, err := systemopenapi.NewManagedAPIToken(ctx)
		if err != nil {
			return "", nil, err
		}
		row["token_key"] = key
		row["secret_hash"] = hash
		row["last_used_at"] = nil
	}
	raw, err := json.Marshal(rows)
	return string(raw), rows, err
}

// resetManagedAPILocatorsTx 写回一张开放接口表之前删掉平台定位表里这个租户这一类的记录，写回时按新编号重建（insertManagedAPILocatorsTx）。
func resetManagedAPILocatorsTx(ctx context.Context, tx gdb.TX, tenant, table string) error {
	_, err := systemopenapi.ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: tenant, Kind: managedAPIRestoreTables[table].kind}).Delete()
	return err
}

// insertManagedAPILocatorsTx 给一批改写过的注册或令牌建平台定位记录。
func insertManagedAPILocatorsTx(ctx context.Context, tx gdb.TX, tenant, table string, rows []map[string]interface{}) error {
	item := managedAPIRestoreTables[table]
	for _, row := range rows {
		if _, err := systemopenapi.ManagedAPILocatorTX(ctx, tx).Data(do.OpenApiAccessLocator{TenantId: tenant, Kind: item.kind, KeyId: stringFromJSON(row[item.key]), RecordId: restoreInt64(row["id"])}).Insert(); err != nil {
			return err
		}
	}
	return nil
}
