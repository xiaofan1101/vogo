package relations

import (
	"context"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/lib/pq"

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

// ReferenceIDCondition 返回登记列按编号探测的条件。标识符只能来自内部登记；jsonb 包含运算可用 GIN 索引。
func ReferenceIDCondition(table, column string) string {
	if IsArrayReference(table, column) {
		return `"` + column + `"` + " @> jsonb_build_array(?::text)"
	}
	return `"` + column + `"` + " = ?"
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
		probe := referenceProbe{child: relation.ChildTable, condition: ReferenceIDCondition(relation.ChildTable, relation.ChildColumn), values: []any{id}, softDelete: relation.ChildSoftDelete}
		if relation.TextReference {
			parent, err := tx.Model(table).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("id", id).Fields(relation.ParentColumn).One()
			if err != nil {
				return nil, err
			}
			probe.values = []any{parent[relation.ParentColumn].String()}
			// Deleted children with a snapshot are checked by the ID relation.
			// Incomplete snapshots cannot release the natural-key reference.
			probe.condition = `("` + relation.ChildColumn + `" = ? AND (deleted_at IS NULL OR delete_parent_id IS NULL))`
		}
		probes = append(probes, probe)
	}
	return probes, nil
}

// ownedReferenceProbes 查从属记录被别的数据引用：删除父记录会连带软删除它还有效的从属记录，永久删除父记录会连带物理删除
// 它的全部从属记录（recyclecatalog.DeletedPermissionRelations），引用这些从属记录的数据同样要先处理。从属记录之间的引用
// （同一个父记录的从属表互相引用）、从属记录自己指向父记录的列和父记录自己引用从属记录都不算。
func ownedReferenceProbes(ctx context.Context, tx gdb.TX, table string, id int64, activeOnly bool) ([]referenceProbe, error) {
	owned := recyclecatalog.DeletedPermissionRelations(table)
	ownedTables := map[string]bool{}
	for _, relation := range owned {
		ownedTables[relation.Table] = true
	}
	var probes []referenceProbe
	for _, ownedRelation := range owned {
		referencing := ownedReferencingRelations(ownedRelation.Table, ownedTables, activeOnly)
		if len(referencing) == 0 {
			continue
		}
		ids, err := ownedRecordIDs(ctx, tx, ownedRelation.Table, ownedRelation.Column, id, activeOnly)
		if err != nil {
			return nil, err
		}
		// 没有从属记录时也就没有引用它们的数据。
		if len(ids) == 0 {
			continue
		}
		scalarIDs := "{" + strings.Join(ids, ",") + "}"
		var arrayIDs any
		for _, relation := range referencing {
			probe := referenceProbe{
				child: relation.ChildTable, condition: `"` + relation.ChildColumn + `"` + " = ANY(?::bigint[])",
				values: []any{scalarIDs}, softDelete: relation.ChildSoftDelete,
			}
			if relation.ArrayReference {
				// 直接绑定 jsonb[]，让规划器按实际元素估算选择率。子查询构造的数组在 LIMIT 1 下容易触发全表扫描。
				if arrayIDs == nil {
					arrays := make(pq.StringArray, len(ids))
					for i, value := range ids {
						arrays[i] = `["` + value + `"]`
					}
					arrayIDs, err = arrays.Value()
					if err != nil {
						return nil, err
					}
				}
				probe.condition = `"` + relation.ChildColumn + `" @> ANY(?::jsonb[])`
				probe.values[0] = arrayIDs
			}
			if relation.ChildTable == table {
				probe.condition = "(" + probe.condition + " AND id <> ?)"
				probe.values = append(probe.values, id)
			}
			probes = append(probes, probe)
		}
	}
	return probes, nil
}

// ownedReferencingRelations 是以强关系（永久删除时含历史引用）引用从属表 ownedTable 的登记，不含同一个父记录的从属表之间、
// 从属表自己的从属记录指向它的引用。
func ownedReferencingRelations(ownedTable string, ownedTables map[string]bool, activeOnly bool) []TenantOrphanRelation {
	nested := map[string]bool{}
	for _, relation := range recyclecatalog.DeletedPermissionRelations(ownedTable) {
		nested[relation.Table+"."+relation.Column] = true
	}
	var referencing []TenantOrphanRelation
	for _, relation := range TenantOrphanRelations() {
		if relation.ParentTable != ownedTable || relation.TextReference || ownedTables[relation.ChildTable] ||
			nested[relation.ChildTable+"."+relation.ChildColumn] || !referenceProbeApplies(relation, activeOnly) {
			continue
		}
		referencing = append(referencing, relation)
	}
	return referencing
}

// ownedRecordIDs 是随父记录一起删除的从属记录的十进制 ID，没有从属记录时为空；activeOnly 时只算
// 未删除的。先查出 ID、再按 ID 查引用，不写成「引用列 IN (查从属记录的子查询)」：子查询的结果规划时不知道，规划器只能按引用列
// 的平均分布估每个 ID 命中多少行，引用列的取值很集中时（例如子表大部分行都引用同一条记录）估成每个 ID 命中几乎整个子表，
// 加上 LIMIT 1 就选全表扫描（1000 万档实测 200 万行的子表一个都没命中时 0.3–0.6 秒）。ID 作为参数传进去，规划器按实际的值估，
// 走子表引用列上的索引（同样的数据不到 1 毫秒）。
func ownedRecordIDs(ctx context.Context, tx gdb.TX, table, column string, id int64, activeOnly bool) ([]string, error) {
	m := tx.Model(table).Ctx(ctx).Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where(column, id)
	if activeOnly && tenantSoftDeleteTables[table] {
		m = m.WhereNull("deleted_at")
	}
	values, err := m.Array("id")
	if err != nil || len(values) == 0 {
		return nil, err
	}
	ids := make([]string, 0, len(values))
	for _, value := range values {
		ids = append(ids, strconv.FormatInt(value.Int64(), 10))
	}
	return ids, nil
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
