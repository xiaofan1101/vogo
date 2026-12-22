package org

import "strings"

// employeeKeywordCondition 是人员列表的关键字条件（pattern 是 ILIKE 模式）：本地员工按账号的用户名、姓名搜，目录员工按
// 主身份的用户名、姓名搜；操作人看不到的字段不参与，按空串比较（与列表输出一致）。看得到的字段写成 e.id IN 两路并集，
// 各按账号表、身份表上的 trigram 索引找出员工编号再按主键连回；写成「按员工类型取列」的 CASE 表达式时用不上任何索引，
// 大租户 10 万员工每次都要连表扫完（搜不到时约 0.6 秒）。
func employeeKeywordCondition(tenant, pattern string, matchUsername, matchName bool) (string, []any) {
	terms := make([]string, 0, 3)
	args := make([]any, 0, 6)
	var localColumns, identityColumns []string
	if matchUsername {
		localColumns, identityColumns = append(localColumns, "lu.username"), append(identityColumns, "ii.username")
	} else {
		terms, args = append(terms, "'' ILIKE ?"), append(args, pattern)
	}
	if matchName {
		localColumns, identityColumns = append(localColumns, "lu.real_name"), append(identityColumns, "ii.display_name")
	} else {
		terms, args = append(terms, "'' ILIKE ?"), append(args, pattern)
	}
	if len(localColumns) > 0 {
		terms = append(terms, `e.id IN (
			SELECT le.id FROM admin_employee le
			  JOIN admin_user lu ON lu.tenant_id=le.tenant_id AND lu.id=le.user_id AND lu.deleted_at IS NULL
			 WHERE le.tenant_id=? AND le.primary_identity_id IS NULL AND (`+ilikeAny(localColumns)+`)
			UNION ALL
			SELECT ie.id FROM admin_employee ie
			  JOIN admin_external_identity ii ON ii.tenant_id=ie.tenant_id AND ii.id=ie.primary_identity_id AND ii.employee_id=ie.id
			 WHERE ie.tenant_id=? AND (`+ilikeAny(identityColumns)+`))`)
		args = append(args, tenant)
		for range localColumns {
			args = append(args, pattern)
		}
		args = append(args, tenant)
		for range identityColumns {
			args = append(args, pattern)
		}
	}
	return "(" + strings.Join(terms, " OR ") + ")", args
}

func ilikeAny(columns []string) string {
	parts := make([]string, len(columns))
	for index, column := range columns {
		parts[index] = column + " ILIKE ?"
	}
	return strings.Join(parts, " OR ")
}
