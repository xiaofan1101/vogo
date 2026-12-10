package relations

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	recyclecatalog "vogo/internal/library/recyclecatalog"
)

// referenceProbe 是一条要检查的引用：子表里引用要删除的记录的条件和占位符的值（父记录的 ID、按编码引用时的编码，或查从属
// 记录的子查询的参数）。
type referenceProbe struct {
	child      string
	condition  string
	values     []any
	softDelete bool
}

// model 查子表里引用要删除的记录的行；onlyActive 时不算已软删除的子记录。
func (p referenceProbe) model(ctx context.Context, tx gdb.TX, onlyActive bool) *gdb.Model {
	m := tx.Model(p.child).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where(p.condition, p.values...)
	if onlyActive && p.softDelete {
		m = m.WhereNull("deleted_at")
	}
	return m
}

// referenceProbeApplies 是直接引用和从属记录被引用共用的跳过规则：删除时只看强关系（父表不支持软删除、要物理删除时也是），
// 配置实例由模块自己清掉。
func referenceProbeApplies(relation TenantOrphanRelation, activeOnly bool) bool {
	if activeOnly && relation.Historical {
		return false
	}
	return !(activeOnly && relation.ChildTable == "config_instance")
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
		if relation.ParentTable != table || owned[relation.ChildTable+"."+relation.ChildColumn] || !referenceProbeApplies(relation, activeOnly) {
			continue
		}
		probe := referenceProbe{child: relation.ChildTable, condition: relation.ChildColumn + " = ?", values: []any{id}, softDelete: relation.ChildSoftDelete}
		if relation.TextReference {
			parent, err := tx.Model(table).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields(relation.ParentColumn).One()
			if err != nil {
				return nil, err
			}
			probe.values = []any{parent[relation.ParentColumn].String()}
			// Deleted children with a snapshot are checked by the ID relation.
			// Incomplete snapshots cannot release the natural-key reference.
			probe.condition = "(" + relation.ChildColumn + " = ? AND (deleted_at IS NULL OR delete_parent_id IS NULL))"
		}
		probes = append(probes, probe)
	}
	return probes, nil
}

// ownedReferenceProbes 查从属记录被别的数据引用：删除父记录会连带软删除它还有效的从属记录，永久删除父记录会连带物理删除
// 它的全部从属记录（recyclecatalog.DeletedPermissionRelations），引用这些从属记录的数据同样要先处理。从属记录之间的引用
// （同一个父记录的从属表互相引用）、从属记录自己指向父记录的列和父记录自己引用从属记录都不算。
func ownedReferenceProbes(ctx context.Context, table string, id int64, activeOnly bool) []referenceProbe {
	owned := recyclecatalog.DeletedPermissionRelations(table)
	ownedTables := map[string]bool{}
	for _, relation := range owned {
		ownedTables[relation.Table] = true
	}
	var probes []referenceProbe
	for _, ownedRelation := range owned {
		rows := "SELECT id FROM " + ownedRelation.Table + " WHERE tenant_id = ? AND " + ownedRelation.Column + " = ?"
		if activeOnly && tenantSoftDeleteTables[ownedRelation.Table] {
			rows += " AND deleted_at IS NULL"
		}
		nested := map[string]bool{}
		for _, relation := range recyclecatalog.DeletedPermissionRelations(ownedRelation.Table) {
			nested[relation.Table+"."+relation.Column] = true
		}
		for _, relation := range TenantOrphanRelations() {
			if relation.ParentTable != ownedRelation.Table || relation.TextReference || ownedTables[relation.ChildTable] ||
				nested[relation.ChildTable+"."+relation.ChildColumn] || !referenceProbeApplies(relation, activeOnly) {
				continue
			}
			probe := referenceProbe{
				child: relation.ChildTable, condition: relation.ChildColumn + " IN (" + rows + ")",
				values: []any{bizctx.TenantID(ctx), id}, softDelete: relation.ChildSoftDelete,
			}
			if relation.ChildTable == table {
				probe.condition = "(" + probe.condition + " AND id <> ?)"
				probe.values = append(probe.values, id)
			}
			probes = append(probes, probe)
		}
	}
	return probes
}

// lockReferencingRows 逐条引用锁住一行引用要删除的记录的子记录，返回还有子记录的引用。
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

// referencingItems 是提示里的引用方：按子表数当前租户里引用要删除的记录（含连带删除的从属记录）的行（一行有几列都引用到时
// 只算一次），按名称合并成「名称 条数」。onlyActive 时不算已软删除的子记录。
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
		var values []any
		for _, probe := range byChild[child] {
			conditions = append(conditions, probe.condition)
			values = append(values, probe.values...)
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
