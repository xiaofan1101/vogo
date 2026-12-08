package backup

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model/do"
	systemopenapi "vogo/internal/service/system/openapi"
)

// Restored publications and credentials never resurrect external access. New
// non-secret locators are created, and operators must enable/rotate them again.
func prepareManagedAPIRestore(ctx context.Context, tables map[string]json.RawMessage) error {
	for _, table := range []string{"open_api_registration", "open_api_token"} {
		raw, ok := tables[table]
		if !ok {
			continue
		}
		rows, err := decodeRestoreRows(raw)
		if err != nil {
			return err
		}
		for _, row := range rows {
			row["status"] = 2
			if table == "open_api_registration" {
				key, err := systemopenapi.NewManagedAPIPublicKey(ctx)
				if err != nil {
					return err
				}
				row["public_key"] = key
			} else {
				_, key, hash, err := systemopenapi.NewManagedAPIToken(ctx)
				if err != nil {
					return err
				}
				row["token_key"] = key
				row["secret_hash"] = hash
				row["last_used_at"] = nil
			}
		}
		data, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		tables[table] = data
	}
	return nil
}
func restoreManagedAPILocatorsTx(ctx context.Context, tx gdb.TX, tenant string, tables map[string]json.RawMessage) error {
	for _, item := range []struct{ table, kind, key string }{{"open_api_registration", "public", "public_key"}, {"open_api_token", "token", "token_key"}} {
		raw, ok := tables[item.table]
		if !ok {
			continue
		}
		if _, err := systemopenapi.ManagedAPILocatorTX(ctx, tx).Where(do.OpenApiAccessLocator{TenantId: tenant, Kind: item.kind}).Delete(); err != nil {
			return err
		}
		rows, err := decodeRestoreRows(raw)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if _, err := systemopenapi.ManagedAPILocatorTX(ctx, tx).Data(do.OpenApiAccessLocator{TenantId: tenant, Kind: item.kind, KeyId: stringFromJSON(row[item.key]), RecordId: restoreInt64(row["id"])}).Insert(); err != nil {
				return err
			}
		}
	}
	return nil
}
