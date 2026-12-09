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
// relations.purge_dependents_exist。随父记录一起删、一起恢复的从属关系（recyclecatalog.DeletedPermissionRelations）不算。
func ValidateDeletedDataReferences(ctx context.Context, tx gdb.TX, table string, id int64, activeOnly bool) error {
	probes, err := deletedDataReferenceProbes(ctx, tx, table, id, activeOnly)
	if err != nil {
		return err
	}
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

// referenceProbe 是一条要检查的引用：子表里引用父记录的条件（一个占位符，值是父记录的 ID 或按编码引用时的编码）。
type referenceProbe struct {
	child      string
	condition  string
	value      any
	softDelete bool
}

// model 查子表里引用父记录的行；onlyActive 时不算已软删除的子记录。
func (p referenceProbe) model(ctx context.Context, tx gdb.TX, onlyActive bool) *gdb.Model {
	m := tx.Model(p.child).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where(p.condition, p.value)
	if onlyActive && p.softDelete {
		m = m.WhereNull("deleted_at")
	}
	return m
}

func deletedDataReferenceProbes(ctx context.Context, tx gdb.TX, table string, id int64, activeOnly bool) ([]referenceProbe, error) {
	owned := map[string]bool{}
	for _, relation := range recyclecatalog.DeletedPermissionRelations(table) {
		owned[relation.Table+"."+relation.Column] = true
	}
	var probes []referenceProbe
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
		if activeOnly && relation.ChildTable == "config_instance" {
			continue
		}
		probe := referenceProbe{child: relation.ChildTable, condition: relation.ChildColumn + " = ?", value: id, softDelete: relation.ChildSoftDelete}
		if relation.TextReference {
			parent, err := tx.Model(table).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields(relation.ParentColumn).One()
			if err != nil {
				return nil, err
			}
			probe.value = parent[relation.ParentColumn].String()
			// Deleted children with a snapshot are checked by the ID relation.
			// Incomplete snapshots cannot release the natural-key reference.
			probe.condition = "(" + relation.ChildColumn + " = ? AND (deleted_at IS NULL OR delete_parent_id IS NULL))"
		}
		probes = append(probes, probe)
	}
	return probes, nil
}

// lockReferencingRows 逐条引用锁住一行引用父记录的子记录，返回还有子记录的引用。
func lockReferencingRows(ctx context.Context, tx gdb.TX, probes []referenceProbe, onlyActive bool) ([]referenceProbe, error) {
	var blocking []referenceProbe
	for _, probe := range probes {
		found, err := probe.model(ctx, tx, onlyActive).Fields("id").Limit(1).LockUpdate().One()
		if err != nil {
			return nil, err
		}
		if !found.IsEmpty() {
			blocking = append(blocking, probe)
		}
	}
	return blocking, nil
}

// referencingItems 是提示里的引用方：按子表数当前租户里引用父记录的行（一张子表有几列引用同一父记录时，同一行只算一次），
// 按名称合并成「名称 条数」。onlyActive 时不算已软删除的子记录。
func referencingItems(ctx context.Context, tx gdb.TX, blocking []referenceProbe, onlyActive bool) (i18n.List, error) {
	var children []string
	byChild := map[string][]referenceProbe{}
	for _, probe := range blocking {
		if _, seen := byChild[probe.child]; !seen {
			children = append(children, probe.child)
		}
		byChild[probe.child] = append(byChild[probe.child], probe)
	}
	var names []i18n.Message
	counts := map[string]int{}
	for _, child := range children {
		conditions := make([]string, 0, len(byChild[child]))
		values := make([]any, 0, len(byChild[child]))
		for _, probe := range byChild[child] {
			conditions = append(conditions, probe.condition)
			values = append(values, probe.value)
		}
		m := tx.Model(child).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("("+strings.Join(conditions, " OR ")+")", values...)
		if onlyActive && byChild[child][0].softDelete {
			m = m.WhereNull("deleted_at")
		}
		count, err := m.Count()
		if err != nil {
			return nil, err
		}
		name := referenceTableName(child)
		if _, seen := counts[name.Key]; !seen {
			names = append(names, name)
		}
		counts[name.Key] += count
	}
	items := make(i18n.List, 0, len(names))
	for _, name := range names {
		items = append(items, i18n.M("relations.dependent_item", i18n.Params{"name": name, "count": counts[name.Key]}))
	}
	return items, nil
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
			child: relation.ChildTable, value: parent[relation.ParentColumn].String(), softDelete: relation.ChildSoftDelete,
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
