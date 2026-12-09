package relations

import (
	"context"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	recyclecatalog "vogo/internal/library/recyclecatalog"
	"vogo/internal/model/do"
)

// The metadata is a server-owned whitelist shared with backup integrity checks.
// Permanent deletion counts deleted children too: they may still be restored.
//
// activeOnly 为 true 时是删除前的检查：只看强关系、只看未删除的子记录，被拦时提示 relations.dependents_exist，列出引用方
// 和条数；为 false 时是回收站永久删除前的检查：强关系和历史引用都看，回收站里的子记录也算，提示
// relations.purge_dependents_exist。随父记录一起删、一起恢复的从属记录（recyclecatalog.DeletedPermissionRelations）不算
// 引用父记录的数据，但它们会随父记录一起删除或永久删除，所以别的数据引用这些从属记录时同样拦下（ownedReferenceProbes）。
func ValidateDeletedDataReferences(ctx context.Context, tx gdb.TX, table string, id int64, activeOnly bool) error {
	probes, err := deletedDataReferenceProbes(ctx, tx, table, id, activeOnly)
	if err != nil {
		return err
	}
	probes = append(probes, ownedReferenceProbes(ctx, table, id, activeOnly)...)
	blocking, err := lockReferencingRows(ctx, tx, probes, activeOnly)
	if err != nil {
		return err
	}
	if len(blocking) > 0 {
		items, err := referencingItems(ctx, tx, blocking, activeOnly)
		if err != nil {
			return err
		}
		if activeOnly {
			return inputerror.Invalid("relations.dependents_exist", i18n.Params{"items": items})
		}
		return inputerror.Invalid("relations.purge_dependents_exist", i18n.Params{"items": items})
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
			return inputerror.Invalid("relations.post_in_use")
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
		return inputerror.Invalid("relations.dict_type_missing")
	}
	return nil
}

// RestrictDeletedDataChildrenTx is shared by module delete paths. It only
// accepts registered tenant resources and locks the parent before examining
// active independent children. Owned links are handled by their batch policy.
// 从属记录会随父记录一起删除，别的数据以强关系引用它们时同样拦下（见 ValidateDeletedDataReferences），所以要在
// SoftDeletePermissionRelationsTx 连带删除之前调用。
func RestrictDeletedDataChildrenTx(ctx context.Context, tx gdb.TX, table string, id int64) error {
	registered := false
	for _, resource := range recyclecatalog.DeletedDataResources {
		if resource.Table == table && !resource.NoTenant {
			registered = true
			break
		}
	}
	if !registered || id <= 0 || bizctx.TenantID(ctx) == "" {
		return inputerror.Invalid("relations.resource_invalid")
	}
	row, err := tx.Model(table).Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return inputerror.Invalid("relations.record_missing")
	}
	return ValidateDeletedDataReferences(ctx, tx, table, id, true)
}

// ValidateNaturalKeyReferences 改编码只影响按编码引用的记录：生效的记录，以及回收站里没有原父记录 ID、
// 只能按编码恢复的记录。按 ID 引用的记录不受影响，回收站恢复时会改用父记录当前的编码。
func ValidateNaturalKeyReferences(ctx context.Context, tx gdb.TX, table string, id int64) error {
	var probes []referenceProbe
	for _, relation := range TenantOrphanRelations() {
		if relation.ParentTable != table || !relation.TextReference {
			continue
		}
		parent, err := tx.Model(table).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields(relation.ParentColumn).One()
		if err != nil {
			return err
		}
		probes = append(probes, referenceProbe{
			child: relation.ChildTable, values: []any{parent[relation.ParentColumn].String()}, softDelete: relation.ChildSoftDelete,
			condition: "(" + relation.ChildColumn + " = ? AND (deleted_at IS NULL OR delete_parent_id IS NULL))",
		})
	}
	blocking, err := lockReferencingRows(ctx, tx, probes, false)
	if err != nil || len(blocking) == 0 {
		return err
	}
	items, err := referencingItems(ctx, tx, blocking, false)
	if err != nil {
		return err
	}
	return inputerror.Invalid("relations.dependents_exist", i18n.Params{"items": items})
}
