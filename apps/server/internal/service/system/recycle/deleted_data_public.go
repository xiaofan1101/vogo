package recycle

import (
	"context"
	"encoding/json"
	"errors"
	"sort"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
)

func (s *sDeletedData) mutatePublic(ctx context.Context, input *model.DeletedDataMutationInput, action string, preview bool) (*model.DeletedDataPreviewOutput, error) {
	if !preview {
		if err := operlog.Require(ctx); err != nil {
			return nil, err
		}
	}
	if len(input.Ids) > 0 {
		return nil, inputerror.Invalid("recycle.platform_string_id_required")
	}
	keys, err := batchids.NormalizeStrings(input.Keys)
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		if len(key) > 32 {
			return nil, inputerror.Invalid("recycle.record_id_invalid")
		}
	}
	sort.Strings(keys)
	output := &model.DeletedDataPreviewOutput{}
	err = tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		return tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			resource, err := authorizeDeletedData(ctx, input.Resource, action)
			if err != nil {
				return err
			}
			if reason := deletedDataBlockedReason(resource, action); reason != "" {
				return inputerror.Invalid(deletedDataReasonMessage(reason))
			}
			scope, err := currentDeletedDataScopeTx(ctx, tx)
			if err != nil {
				return err
			}
			fields := "d.id"
			switch resource.Table {
			case "tenant_package":
				fields += ",d.max_users,d.max_storage,d.monthly_price_cents,d.menu_ids"
			}
			rows, err := deletedDataQuery(ctx, tx, resource, scope).WhereIn("d.id", keys).Fields(fields).Order("d.id ASC").LockUpdate().All()
			if err != nil {
				return err
			}
			if len(rows) != len(keys) {
				return inputerror.Invalid("recycle.records_unavailable")
			}
			for _, row := range rows {
				if action == "restore" {
					if err := validatePublicDeletedRestorationTx(ctx, tx, resource.Table, row); err != nil {
						return err
					}
					if err := restorePublicDeletedRowTx(ctx, tx, resource.Table, row); err != nil {
						return err
					}
				} else {
					if resource.Table == "tenant_package" {
						for _, table := range []string{"tenant", "tenant_order"} {
							// Fixed platform catalog, only reachable with a trusted default-tenant permission.
							found, err := tx.Model("?", gdb.Raw("public."+table)).Unscoped().Where("package_id", row["id"].String()).Fields("id").Limit(1).LockUpdate().One()
							if err != nil {
								return err
							}
							if !found.IsEmpty() {
								return inputerror.Invalid("recycle.plan_in_use")
							}
						}
					}
					root := resource.Query(ctx).TX(tx).Unscoped().Where("id", row["id"].String()).WhereNotNull("deleted_at")
					if resource.Table != "tenant_package" {
						root = root.Where("tenant_id", row["tenant_id"].String())
					}
					result, err := root.Delete()
					if err != nil {
						return err
					}
					n, err := result.RowsAffected()
					if err != nil {
						return err
					}
					if n != 1 {
						return inputerror.Invalid("recycle.record_changed")
					}
				}
				output.Records++
			}
			if preview {
				return errDeletedDataPreview
			}
			// 平台资源（套餐、配额、订阅）的恢复和清除与在租户管理里直接修改一样交给操作日志，每条数据一个操作对象。
			for _, row := range rows {
				operlog.Record(ctx, "deleted_data", action, resource.Table+":"+row["id"].String(), nil, map[string]any{
					"resource": input.Resource, "table": resource.Table, "id": row["id"].String(), "tenantId": row["tenant_id"].String(),
				})
			}
			return nil
		})
	})
	if preview && errors.Is(err, errDeletedDataPreview) {
		return output, nil
	}
	return output, deletedDataDBError(err)
}

// Keep these cross-schema updates literal and parameterized. GoFrame 2.10's
// struct update metadata lookup misquotes qualified PostgreSQL table names.
func restorePublicDeletedRowTx(ctx context.Context, tx gdb.TX, table string, row gdb.Record) error {
	var query string
	args := []any{bizctx.UserID(ctx), row["id"].String()}
	switch table {
	case "tenant_package":
		query = `UPDATE public.tenant_package SET deleted_at=NULL, deleted_by=NULL, updated_by=$1, updated_at=now(), status=2 WHERE id=$2 AND deleted_at IS NOT NULL`
	default:
		return inputerror.Invalid("recycle.platform_restore_unsupported")
	}
	result, err := tx.Ctx(ctx).Exec(query, args...)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return inputerror.Invalid("recycle.record_changed")
	}
	return nil
}

func validatePublicDeletedRestorationTx(ctx context.Context, tx gdb.TX, table string, row gdb.Record) error {
	if table == "tenant_package" {
		if row["max_users"].Int64() < 0 || row["max_storage"].Int64() < 0 || row["monthly_price_cents"].Int64() < 0 {
			return inputerror.Invalid("recycle.plan_quota_invalid")
		}
		var ids []int64
		if !row["menu_ids"].IsNil() {
			if err := json.Unmarshal([]byte(row["menu_ids"].String()), &ids); err != nil {
				return inputerror.Invalid("recycle.plan_menus_invalid")
			}
		}
		ids = batchids.UniqueInt64s(ids)
		if len(ids) > 0 {
			menus, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId}).WhereIn("id", ids).Fields("id,auth_code,path").Order("id ASC").LockUpdate().All()
			if err != nil {
				return err
			}
			if len(menus) != len(ids) {
				return inputerror.Invalid("recycle.plan_menus_deleted")
			}
			// 与保存套餐同一个判断：菜单本身或任一上级平台专属都不能恢复进套餐。
			if err := systemaccess.EnsurePackageMenuIdsAssignableTx(ctx, tx, ids); err != nil {
				return err
			}
		}
		return nil
	}
	return inputerror.Invalid("recycle.platform_restore_unsupported")
}
