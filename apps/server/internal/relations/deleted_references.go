package relations

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	recyclecatalog "vogo/internal/service/system/recycle/catalog"
)

// The metadata is a server-owned whitelist shared with backup integrity checks.
// Permanent deletion counts deleted children too: they may still be restored.
func ValidateDeletedDataReferences(ctx context.Context, tx gdb.TX, table string, id int64, activeOnly bool) error {
	owned := map[string]bool{}
	for _, relation := range recyclecatalog.DeletedPermissionRelations(table) {
		owned[relation.Table+"."+relation.Column] = true
	}
	for _, relation := range TenantOrphanRelations() {
		// Identity tombstones deliberately outlive a hard-deleted account; the purge path nulls this binding.
		if table == "admin_user" && (relation.ChildTable == "admin_external_identity" || relation.ChildTable == "admin_employee") && relation.ChildColumn == "user_id" {
			continue
		}
		if table == "sys_attachment" && relation.ChildTable == "sys_attachment_delete_queue" {
			continue
		}
		if relation.ParentTable != table || owned[relation.ChildTable+"."+relation.ChildColumn] {
			continue
		}
		if activeOnly && !relation.ParentMustBeActive {
			continue
		}
		if activeOnly && (relation.ChildTable == "config_release_message" || relation.ChildTable == "config_instance") {
			continue
		}
		var value any = id
		if relation.TextReference {
			parent, err := tx.Model(table).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields(relation.ParentColumn).One()
			if err != nil {
				return err
			}
			value = parent[relation.ParentColumn].String()
		}
		m := tx.Model(relation.ChildTable).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where(relation.ChildColumn, value).Fields("id").Limit(1).LockUpdate()
		if relation.TextReference {
			// Deleted children with a snapshot are checked by the ID relation.
			// Incomplete snapshots cannot release the natural-key reference.
			m = m.Where("deleted_at IS NULL OR delete_parent_id IS NULL")
		}
		if activeOnly && relation.ChildSoftDelete {
			m = m.WhereNull("deleted_at")
		}
		found, err := m.One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return inputerror.Invalid("仍有依赖该记录的数据，请先处理关联记录")
		}
	}
	if table == "sms_variable" {
		variable, err := dao.SmsVariable.Ctx(ctx).TX(tx).Unscoped().Where(do.SmsVariable{TenantId: bizctx.TenantID(ctx), Id: id}).Fields("code").One()
		if err != nil {
			return err
		}
		query := dao.SmsTemplate.Ctx(ctx).TX(tx).Unscoped().Where(do.SmsTemplate{TenantId: bizctx.TenantID(ctx)}).Where("content ~ ?", `\{\{[[:space:]]*`+regexp.QuoteMeta(variable["code"].String())+`[[:space:]]*\}\}`).Fields("id").Limit(1).LockUpdate()
		if activeOnly {
			query = query.WhereNull("deleted_at")
		}
		found, err := query.One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return inputerror.Invalid("短信变量仍被模板或可恢复模板使用")
		}
	}
	if table == "admin_post" {
		m := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminUser{TenantId: bizctx.TenantID(ctx)}).
			Where("? = ANY(string_to_array(regexp_replace(post_ids, '[[:space:]]', '', 'g'), ','))", strconv.FormatInt(id, 10)).Fields("id").Limit(1).LockUpdate()
		if activeOnly {
			m = m.WhereNull("deleted_at")
		}
		found, err := m.One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return inputerror.Invalid("岗位仍被用户使用，请先调整用户岗位")
		}
	}
	return nil
}

// Used by normal create/edit paths as well as restoration. Locking the parent
// serializes natural-key child writes with parent deletion and renaming.
func LockDictionaryTypeTx(ctx context.Context, tx gdb.TX, dictType string) error {
	row, err := dao.SysDictType.Ctx(ctx).TX(tx).Where("tenant_id", bizctx.TenantID(ctx)).
		Where("type", strings.TrimSpace(dictType)).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return inputerror.Invalid("字典类型不存在或已删除")
	}
	return nil
}

// RestrictDeletedDataChildrenTx is shared by module delete paths. It only
// accepts registered tenant resources and locks the parent before examining
// active independent children. Owned links are handled by their batch policy.
func RestrictDeletedDataChildrenTx(ctx context.Context, tx gdb.TX, table string, id int64) error {
	registered := false
	for _, resource := range recyclecatalog.DeletedDataResources {
		if resource.Table == table && !resource.NoTenant {
			registered = true
			break
		}
	}
	if !registered || id <= 0 || bizctx.TenantID(ctx) == "" {
		return inputerror.Invalid("删除资源无效")
	}
	row, err := tx.Model(table).Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return inputerror.Invalid("记录不存在或已删除")
	}
	return ValidateDeletedDataReferences(ctx, tx, table, id, true)
}

// ValidateNaturalKeyReferences 改编码只影响按编码引用的记录：生效的记录，以及回收站里没有原父记录 ID、
// 只能按编码恢复的记录。按 ID 引用的记录不受影响，回收站恢复时会改用父记录当前的编码。
func ValidateNaturalKeyReferences(ctx context.Context, tx gdb.TX, table string, id int64) error {
	for _, relation := range TenantOrphanRelations() {
		if relation.ParentTable != table || !relation.TextReference {
			continue
		}
		parent, err := tx.Model(table).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields(relation.ParentColumn).One()
		if err != nil {
			return err
		}
		found, err := tx.Model(relation.ChildTable).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).
			Where(relation.ChildColumn, parent[relation.ParentColumn].String()).
			Where("deleted_at IS NULL OR delete_parent_id IS NULL").
			Fields("id").Limit(1).LockUpdate().One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return inputerror.Invalid("仍有依赖该记录的数据，请先处理关联记录")
		}
	}
	return nil
}
