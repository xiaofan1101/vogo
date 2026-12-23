package member

import (
	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/pgmodel"
)

// 以会员为主体的流水列表（积分流水、资金流水、签到记录）共用的查询写法。这几张子表都很大、都没有软删除列，
// 列表要连会员表取用户名，只列会员未删除或已不存在的记录。
//
// 分页分两步：先只在子表上按条件取出这一页的编号（memberChildPageIDs），再按编号连会员表取这一页的用户名
// （memberChildPageModel）。直接连表分页时，翻到深页要跳过的上万行每行都要回表读一次会员（1000 万档实测
// 第 999 页约 1.3 秒）；分两步后第一步只读子表的索引和已删除会员的小索引，约 20 毫秒。

// memberChildListModel 是流水列表按条件筛选、计数和取这一页编号的查询。会员表仍然连上，供按用户名筛选引用；
// 不引用会员表的列时 PostgreSQL 会去掉这次连表（会员表按 (tenant_id, id) 唯一）。
// 会员已删除的记录用 NOT EXISTS 排除，只查 idx_tenant_member_deleted_id（已删除的会员），与原来连表后要求
// 「会员未删除」筛出的是同一批记录：会员未删除或会员行已不存在的照常列出。Unscoped 只是不让 GoFrame 在 WHERE
// 里给连表补 m.deleted_at IS NULL（补了就不能去掉连表，每行都要读会员表）；子表本身没有软删除列。
func memberChildListModel(model *gdb.Model, alias, tenantID string) *gdb.Model {
	return memberChildJoinModel(model, alias, tenantID).
		Where("NOT EXISTS (SELECT 1 FROM tenant_member deleted_member WHERE deleted_member.tenant_id=" + alias + ".tenant_id" +
			" AND deleted_member.id=" + alias + ".member_id AND deleted_member.deleted_at IS NOT NULL)")
}

// memberChildPageIDs 按 order 取出这一页记录的编号；model 是 memberChildListModel 加上筛选条件后的查询。
func memberChildPageIDs(model *gdb.Model, alias, order string, page pgmodel.ListPage) ([]int64, error) {
	keys, err := pgmodel.LargePageKeys(model, alias+".id", order, page)
	if err != nil {
		return nil, err
	}
	values, err := keys.Array()
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		ids = append(ids, value.Int64())
	}
	return ids, nil
}

// memberChildPageModel 按编号取这一页的记录并连会员表取用户名；调用方再按与 memberChildPageIDs 相同的 order 排序。
// 这些编号已按筛选条件和数据范围选出，会员都未删除或已不存在，这里不再重复条件。
func memberChildPageModel(model *gdb.Model, alias, tenantID string, ids []int64) *gdb.Model {
	return memberChildJoinModel(model, alias, tenantID).WhereIn(alias+".id", ids)
}

func memberChildJoinModel(model *gdb.Model, alias, tenantID string) *gdb.Model {
	return model.As(alias).
		LeftJoin("tenant_member m", "m.id="+alias+".member_id AND m.tenant_id="+alias+".tenant_id").
		Unscoped().
		Where(alias+".tenant_id", tenantID)
}
