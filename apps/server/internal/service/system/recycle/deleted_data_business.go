package recycle

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	contentschema "vogo/internal/library/contentschema"
	"vogo/internal/library/inputerror"
	recyclecatalog "vogo/internal/library/recyclecatalog"
	"vogo/internal/library/relations"
	"vogo/internal/model/do"
	contentservice "vogo/internal/service/content"
	systemaccess "vogo/internal/service/system/access"
)

// Module hooks are registered by the owning service at startup. A missing hook
// fails closed: configuration validation cannot be bypassed by a generic API.
var deletedRestoreHooks = map[string]func(context.Context, gdb.TX, gdb.Record) error{}

// DeletedScopeHook 把回收站查询（别名 d）限制在操作人的数据范围内。范围规则由拥有该数据的业务模块注册，
// 回收站不另写一份；列表、恢复和彻底删除都经过同一个 deletedDataQuery。
type DeletedScopeHook func(ctx context.Context, tx gdb.TX, query *gdb.Model, scope systemaccess.DataScopeContext) *gdb.Model

// deletedScopeHooks 的键是必须由业务模块提供数据范围的表；未注册时 deletedDataQuery 不返回任何记录。
var deletedScopeHooks = map[string]DeletedScopeHook{
	"job_definition": nil, "job_dependency": nil, "job_alert_rule": nil, "job_alert_event": nil,
	"job_execution": nil, "job_execution_shard": nil, "job_execution_attempt": nil, "job_log_chunk": nil,
}

func RegisterDeletedScopeHook(table string, hook DeletedScopeHook) {
	registered, owned := deletedScopeHooks[table]
	if !owned {
		panic("unregistered deleted scope resource")
	}
	if hook == nil || registered != nil {
		panic("invalid deleted scope hook registration")
	}
	deletedScopeHooks[table] = hook
}

// applyDeletedScopeHook 返回 handled=false 表示该表的数据范围由回收站的通用规则处理。
func applyDeletedScopeHook(ctx context.Context, tx gdb.TX, query *gdb.Model, table string, scope systemaccess.DataScopeContext) (*gdb.Model, bool) {
	hook, owned := deletedScopeHooks[table]
	if !owned {
		return query, false
	}
	if hook == nil {
		return query.Where("1 = 0"), true
	}
	return hook(ctx, tx, query, scope), true
}

func uniqueDeletedDataColumns(fields []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, field := range fields {
		if !seen[field] {
			seen[field] = true
			result = append(result, field)
		}
	}
	return result
}

func RegisterDeletedRestoreHook(table string, hook func(context.Context, gdb.TX, gdb.Record) error) {
	switch table {
	case "config_app", "config_environment", "config_cluster", "config_namespace", "config_namespace_link", "config_item", "agent_configuration", "job_definition", "job_dependency", "job_alert_rule", "monitor_alert_rule", "tenant_member":
		if hook == nil || deletedRestoreHooks[table] != nil {
			panic("invalid deleted lifecycle hook registration")
		}
		deletedRestoreHooks[table] = hook
	default:
		panic("unregistered deleted lifecycle resource")
	}
}

func deletedDataBlockedReason(resource recyclecatalog.DeletedDataResource, action string) string {
	if action == "restore" {
		return resource.RestoreReason
	}
	return resource.PurgeReason
}

// deletedDataReasonMessage 返回不能恢复或永久删除的业务原因对应的提示编码。
func deletedDataReasonMessage(reason string) string {
	switch reason {
	case "history":
		return "recycle.blocked_history"
	case "credential":
		return "recycle.blocked_credential"
	case "identity":
		return "recycle.blocked_identity"
	case "export":
		return "recycle.blocked_export"
	case "archive":
		return "recycle.blocked_archive"
	default:
		return "recycle.blocked_other"
	}
}

func clearDeletedBusinessRow(ctx context.Context, tx gdb.TX, resource recyclecatalog.DeletedDataResource, id int64) error {
	if resource.NoTenant {
		return inputerror.Invalid("recycle.global_resource_tenant_entry")
	}
	return clearDeletedDataRow(ctx, tx, resource.Query, resource.ClearAudit(ctx), id)
}

func validateDeletedNaturalParentsTx(ctx context.Context, tx gdb.TX, table string, row gdb.Record) error {
	for _, relation := range relations.TenantOrphanRelations() {
		if !relation.TextReference || relation.ChildTable != table {
			continue
		}
		parentID := row["delete_parent_id"].Int64()
		if parentID <= 0 {
			return inputerror.Invalid("recycle.parent_id_missing")
		}
		parent, err := tx.Model(relation.ParentTable).Where("tenant_id", bizctx.TenantID(ctx)).
			Where("id", parentID).Fields("id," + relation.ParentColumn).LockUpdate().One()
		if err != nil {
			return err
		}
		if parent.IsEmpty() {
			return inputerror.Invalid("recycle.parent_missing")
		}
		// The original parent may have been renamed. Use its current natural
		// key, never a replacement parent's reused name.
		var query *gdb.Model
		var data any
		switch table {
		case "sys_dict_data":
			query = dao.SysDictData.Ctx(ctx)
			data = do.SysDictData{DictType: parent[relation.ParentColumn].String()}
		default:
			return inputerror.Invalid("recycle.natural_key_unconfigured")
		}
		if _, err := query.TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", row["id"].Int64()).WhereNotNull("deleted_at").Data(data).Update(); err != nil {
			return err
		}
	}
	return nil
}

func prepareDeletedBusinessRestorationTx(ctx context.Context, tx gdb.TX, resource recyclecatalog.DeletedDataResource, row gdb.Record) error {
	switch resource.Table {
	case "cms_article", "cms_category":
		if row["type"].String() == contentschema.DocumentType {
			parentID := row["category_id"].Int64()
			if resource.Table == "cms_category" {
				parentID = row["pid"].Int64()
			}
			if parentID > 0 {
				return contentservice.ValidateDocumentCategoryTx(ctx, tx, bizctx.TenantID(ctx), parentID, true)
			}
		}
	case "config_app", "config_environment", "config_cluster", "config_namespace", "config_namespace_link", "config_item", "agent_configuration", "job_definition", "job_dependency", "job_alert_rule", "monitor_alert_rule", "tenant_member":
		if hook := deletedRestoreHooks[resource.Table]; hook != nil {
			return hook(ctx, tx, row)
		}
		return inputerror.Invalid("recycle.module_handler_missing")
	case "sys_attachment":
		return restoreDeletedAttachmentTx(ctx, tx, row)
	}
	return nil
}

// SoftDeleteOwnedRelationsTx 由任务中心和 Agent 中心在锁定并校验主记录后调用。tenantID 是主记录所属租户，
// 必须由调用方显式传入：平台管理员操作其他租户的数据时，上下文里的租户是操作者所在的平台租户。
func SoftDeleteOwnedRelationsTx(ctx context.Context, tx gdb.TX, tenantID, table string, id, actor, batch int64) error {
	return relations.SoftDeletePermissionRelationsTx(ctx, tx, tenantID, table, id, actor, batch)
}
