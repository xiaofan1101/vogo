package recycle

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/relations"
	contentservice "vogo/internal/service/content"
	contentschema "vogo/internal/service/content/schema"
	smsservice "vogo/internal/service/sms"
	systemservice "vogo/internal/service/system"
	recyclecatalog "vogo/internal/service/system/recycle/catalog"
)

// Module hooks are registered by the owning service at startup. A missing hook
// fails closed: configuration validation cannot be bypassed by a generic API.
var deletedRestoreHooks = map[string]func(context.Context, gdb.TX, gdb.Record) error{}

// DeletedScopeHook 把回收站查询（别名 d）限制在操作人的数据范围内。范围规则由拥有该数据的业务模块注册，
// 回收站不另写一份；列表、恢复和彻底删除都经过同一个 deletedDataQuery。
type DeletedScopeHook func(ctx context.Context, tx gdb.TX, query *gdb.Model, scope systemservice.DataScopeContext) *gdb.Model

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
func applyDeletedScopeHook(ctx context.Context, tx gdb.TX, query *gdb.Model, table string, scope systemservice.DataScopeContext) (*gdb.Model, bool) {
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

func deletedDataReasonMessage(reason string) string {
	switch reason {
	case "history":
		return "历史记录保留原状态，请使用该模块的历史保留和维护流程"
	case "credential":
		return "凭证撤销不可逆，请通过原模块重新签发或注册；身份记录保留追溯"
	case "identity":
		return "会员身份永久保留，不能物理删除或复用 user_id"
	case "export":
		return "导出文件受有效期和清理任务管理，请重新生成导出"
	case "archive":
		return "请通过租户备份恢复或归档清理流程处理"
	default:
		return "该记录不能执行此操作"
	}
}

func clearDeletedBusinessRow(ctx context.Context, tx gdb.TX, resource recyclecatalog.DeletedDataResource, id int64) error {
	if resource.NoTenant {
		return inputerror.Invalid("全局资源不能使用租户恢复入口")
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
			return inputerror.Invalid("历史记录缺少原父记录 ID，无法确认恢复归属，请从备份恢复或重新配置")
		}
		parent, err := tx.Model(relation.ParentTable).Where("tenant_id", bizctx.TenantID(ctx)).
			Where("id", parentID).Fields("id," + relation.ParentColumn).LockUpdate().One()
		if err != nil {
			return err
		}
		if parent.IsEmpty() {
			return inputerror.Invalid("原字典类型或所属页面不存在，请先恢复依赖")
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
			return inputerror.Invalid("未配置的自然键关联")
		}
		if _, err := query.TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", row["id"].Int64()).WhereNotNull("deleted_at").Data(data).Update(); err != nil {
			return err
		}
	}
	return nil
}

func prepareDeletedBusinessRestorationTx(ctx context.Context, tx gdb.TX, resource recyclecatalog.DeletedDataResource, row gdb.Record) error {
	switch resource.Table {
	case "sms_template":
		return smsservice.ValidateSmsTemplateVariablesTx(ctx, tx, bizctx.TenantID(ctx), row["content"].String(), false)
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
		return inputerror.Invalid("所属业务模块的恢复处理器尚未加载")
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
