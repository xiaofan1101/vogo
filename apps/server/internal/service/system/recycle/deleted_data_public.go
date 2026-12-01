package recycle

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemservice "vogo/internal/service/system"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
)

func (s *sDeletedData) mutatePublic(ctx context.Context, input *model.DeletedDataMutationInput, action string, preview bool) (*model.DeletedDataPreviewOutput, error) {
	if len(input.Ids) > 0 {
		return nil, inputerror.Invalid("平台资源需要字符串标识")
	}
	keys, err := batchids.NormalizeStrings(input.Keys)
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		if len(key) > 32 {
			return nil, inputerror.Invalid("记录标识无效")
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
			case "tenant_quota":
				fields += ",d.tenant_id,d.quota_value,d.quota_key"
			case "tenant_subscription":
				fields += ",d.tenant_id,d.package_id,d.expire_at,d.start_at,d.status"
			}
			rows, err := deletedDataQuery(ctx, tx, resource, scope).WhereIn("d.id", keys).Fields(fields).Order("d.id ASC").LockUpdate().All()
			if err != nil {
				return err
			}
			if len(rows) != len(keys) {
				return inputerror.Invalid("部分记录不存在、未删除或不在授权范围内")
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
						for _, table := range []string{"tenant", "tenant_order", "tenant_subscription", "tenant_package_sync_record"} {
							// Fixed platform catalog, only reachable with a trusted default-tenant permission.
							found, err := tx.Model("?", gdb.Raw("public."+table)).Unscoped().Where("package_id", row["id"].String()).Fields("id").Limit(1).LockUpdate().One()
							if err != nil {
								return err
							}
							if !found.IsEmpty() {
								return inputerror.Invalid("套餐仍被租户或历史记录引用")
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
						return inputerror.Invalid("记录状态已变化")
					}
				}
				output.Records++
			}
			if preview {
				return errDeletedDataPreview
			}
			// 平台资源（套餐、配额、订阅）的恢复和清除与在租户管理里直接修改一样写平台审计，与数据变更在同一事务里提交。
			for _, row := range rows {
				if err := systemservice.Audit().RecordPlatform(ctx, "deleted_data", action, resource.Table+":"+row["id"].String(), nil, map[string]any{
					"resource": input.Resource, "table": resource.Table, "id": row["id"].String(), "tenantId": row["tenant_id"].String(),
				}); err != nil {
					return err
				}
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
	case "tenant_quota":
		query = `UPDATE public.tenant_quota SET deleted_at=NULL, deleted_by=NULL, updated_by=$1, updated_at=now() WHERE id=$2 AND tenant_id=$3 AND deleted_at IS NOT NULL`
		args = append(args, row["tenant_id"].String())
	case "tenant_subscription":
		query = `UPDATE public.tenant_subscription SET deleted_at=NULL, deleted_by=NULL, updated_by=$1, updated_at=now() WHERE id=$2 AND tenant_id=$3 AND deleted_at IS NOT NULL`
		args = append(args, row["tenant_id"].String())
	default:
		return inputerror.Invalid("该平台资源不允许通用恢复")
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
		return inputerror.Invalid("记录状态已变化")
	}
	if table == "tenant_quota" {
		// 恢复的配额可能是限流倍率：提交后立即失效本进程缓存，与配额编辑一致。
		tenantID := row["tenant_id"].String()
		tenancy.AfterCommit(ctx, func(context.Context) { tenantruntime.Service().InvalidateRateLimitScale(tenantID) })
	}
	return nil
}

func validatePublicDeletedRestorationTx(ctx context.Context, tx gdb.TX, table string, row gdb.Record) error {
	if table == "tenant_package" {
		if row["max_users"].Int64() < 0 || row["max_storage"].Int64() < 0 || row["monthly_price_cents"].Int64() < 0 {
			return inputerror.Invalid("套餐额度或价格无效")
		}
		var ids []int64
		if !row["menu_ids"].IsNil() {
			if err := json.Unmarshal([]byte(row["menu_ids"].String()), &ids); err != nil {
				return inputerror.Invalid("套餐菜单配置无效")
			}
		}
		ids = batchids.UniqueInt64s(ids)
		if len(ids) > 0 {
			menus, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId}).WhereIn("id", ids).Fields("id,auth_code,path").Order("id ASC").LockUpdate().All()
			if err != nil {
				return err
			}
			if len(menus) != len(ids) {
				return inputerror.Invalid("套餐包含不存在或已删除的菜单，请先恢复菜单")
			}
			// 与保存套餐同一个判断：菜单本身或任一上级平台专属都不能恢复进套餐。
			if err := systemservice.EnsurePackageMenuIdsAssignableTx(ctx, tx, ids); err != nil {
				return err
			}
		}
		return nil
	}
	tenant, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: row["tenant_id"].String(), Status: consts.TenantStatusEnabled}).Fields("id,package_id,archive_status").LockUpdate().One()
	if err != nil {
		return err
	}
	if tenant.IsEmpty() || tenant["archive_status"].String() != "active" {
		return inputerror.Invalid("所属租户不可用或已归档")
	}
	if table == "tenant_quota" {
		return tenantruntime.ValidateQuotaValue(row["quota_key"].String(), row["quota_value"].Int64())
	}
	if row["expire_at"].IsNil() || !row["expire_at"].Time().After(time.Now()) || row["start_at"].Time().After(row["expire_at"].Time()) {
		return inputerror.Invalid("订阅已过期或有效期无效")
	}
	if row["status"].String() != "active" {
		return inputerror.Invalid("只能恢复仍在有效期内的活动订阅")
	}
	if tenant["package_id"].String() != row["package_id"].String() {
		return inputerror.Invalid("租户当前套餐已变化，不能恢复旧订阅")
	}
	item, err := dbmodel.PublicTX(ctx, tx, dao.TenantPackage).Where(do.TenantPackage{Id: row["package_id"].String(), Status: 1}).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if item.IsEmpty() {
		return inputerror.Invalid("订阅套餐不存在或已停用")
	}
	return nil
}
