package service

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model/do"
)

// Module hooks are registered by the owning service at startup. A missing hook
// fails closed: configuration validation cannot be bypassed by a generic API.
var deletedRestoreHooks = map[string]func(context.Context, gdb.TX, gdb.Record) error{}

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
	case "config_app", "config_environment", "config_cluster", "config_namespace", "config_namespace_link", "config_item", "agent_configuration", "job_definition", "job_dependency", "job_alert_rule":
		if hook == nil || deletedRestoreHooks[table] != nil {
			panic("invalid deleted lifecycle hook registration")
		}
		deletedRestoreHooks[table] = hook
	default:
		panic("unregistered deleted lifecycle resource")
	}
}

func deletedDataBlockedReason(resource deletedDataResource, action string) string {
	if action == "restore" {
		return resource.restoreReason
	}
	return resource.purgeReason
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

func clearDeletedBusinessRow(ctx context.Context, tx gdb.TX, resource deletedDataResource, id int64) error {
	if !resource.noTenant {
		return clearDeletedDataRow(ctx, tx, resource.query, resource.clearAudit(ctx), id)
	}
	if resource.table != "app_config" {
		return deletedDataInputError("全局资源不能使用租户恢复入口")
	}
	// Fixed shared schema: avoid GoFrame 2.10's qualified-table metadata
	// conversion on struct writes, as with platform restoration.
	result, err := tx.Ctx(ctx).Exec(`UPDATE shared.app_config SET deleted_at=NULL, deleted_by=NULL, updated_by=$1, updated_at=now() WHERE id=$2 AND deleted_at IS NOT NULL`, bizctx.UserID(ctx), id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return deletedDataInputError("记录状态已变化，请刷新")
	}
	return nil
}

func validateDeletedNaturalParentsTx(ctx context.Context, tx gdb.TX, table string, row gdb.Record) error {
	for _, relation := range tenantOrphanRelations() {
		if !relation.TextReference || relation.ChildTable != table {
			continue
		}
		parentID := row["delete_parent_id"].Int64()
		if parentID <= 0 {
			return deletedDataInputError("历史记录缺少原父记录 ID，无法确认恢复归属，请从备份恢复或重新配置")
		}
		parent, err := tx.Model(relation.ParentTable).Where("tenant_id", bizctx.TenantID(ctx)).
			Where("id", parentID).Fields("id," + relation.ParentColumn).LockUpdate().One()
		if err != nil {
			return err
		}
		if parent.IsEmpty() {
			return deletedDataInputError("原字典类型或所属页面不存在，请先恢复依赖")
		}
		// The original parent may have been renamed. Use its current natural
		// key, never a replacement parent's reused name.
		var query *gdb.Model
		var data any
		switch table {
		case "sys_dict_data":
			query = dao.SysDictData.Ctx(ctx)
			data = do.SysDictData{DictType: parent[relation.ParentColumn].String()}
		case "cms_block":
			query = dao.CmsBlock.Ctx(ctx)
			data = do.CmsBlock{PageSlug: parent[relation.ParentColumn].String()}
		default:
			return deletedDataInputError("未配置的自然键关联")
		}
		if _, err := query.TX(tx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", row["id"].Int64()).WhereNotNull("deleted_at").Data(data).Update(); err != nil {
			return err
		}
	}
	return nil
}

func prepareDeletedBusinessRestorationTx(ctx context.Context, tx gdb.TX, resource deletedDataResource, row gdb.Record) error {
	switch resource.table {
	case "sys_config":
		if row["key"].String() == "system.timezone" {
			if _, err := time.LoadLocation(row["value"].String()); err != nil {
				return deletedDataInputError("配置中的时区无效")
			}
		}
	case "sms_template":
		return validateSmsTemplateVariablesTx(ctx, tx, bizctx.TenantID(ctx), row["content"].String(), false)
	case "cms_article", "cms_category":
		if row["type"].String() == cmsDocumentType {
			parentID := row["category_id"].Int64()
			if resource.table == "cms_category" {
				parentID = row["pid"].Int64()
			}
			if parentID > 0 {
				return validateDocumentCategoryTx(ctx, tx, bizctx.TenantID(ctx), parentID, true)
			}
		}
	case "config_app", "config_environment", "config_cluster", "config_namespace", "config_namespace_link", "config_item", "agent_configuration", "job_definition", "job_dependency", "job_alert_rule":
		if hook := deletedRestoreHooks[resource.table]; hook != nil {
			return hook(ctx, tx, row)
		}
		return deletedDataInputError("所属业务模块的恢复处理器尚未加载")
	case "sys_attachment":
		return restoreDeletedAttachmentTx(ctx, tx, row)
	}
	return nil
}

// Used by normal create/edit paths as well as restoration. Locking the parent
// serializes natural-key child writes with parent deletion and renaming.
func lockDictionaryTypeTx(ctx context.Context, tx gdb.TX, dictType string) error {
	row, err := dao.SysDictType.Ctx(ctx).TX(tx).Where("tenant_id", bizctx.TenantID(ctx)).
		Where("type", strings.TrimSpace(dictType)).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return deletedDataInputError("字典类型不存在或已删除")
	}
	return nil
}

// RestrictDeletedDataChildrenTx is shared by module delete paths. It only
// accepts registered tenant resources and locks the parent before examining
// active independent children. Owned links are handled by their batch policy.
func RestrictDeletedDataChildrenTx(ctx context.Context, tx gdb.TX, table string, id int64) error {
	registered := false
	for _, resource := range deletedDataResources {
		if resource.table == table && !resource.noTenant {
			registered = true
			break
		}
	}
	if !registered || id <= 0 || bizctx.TenantID(ctx) == "" {
		return deletedDataInputError("删除资源无效")
	}
	row, err := tx.Model(table).Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return deletedDataInputError("记录不存在或已删除")
	}
	return validateDeletedDataReferences(ctx, tx, table, id, true)
}

// SoftDeleteOwnedRelationsTx is used by the owning task and agent modules
// after they have locked and validated their main record.
func SoftDeleteOwnedRelationsTx(ctx context.Context, tx gdb.TX, table string, id, actor, batch int64) error {
	return softDeletePermissionRelationsTx(ctx, tx, bizctx.TenantID(ctx), table, id, actor, batch)
}
