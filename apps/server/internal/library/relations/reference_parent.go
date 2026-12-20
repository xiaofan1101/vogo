package relations

// 生成时显式登记选定的父级。其他自引用仍参加完整性校验，不决定树的展开方向。
var generatedTreeParents = map[string]string{}

func RegisterGeneratedTreeParent(table, column string) {
	if (column != "pid" && column != "parent_id") || table == "" || TenantRestoreReferenceColumns[table][column] != table || IsArrayReference(table, column) {
		panic("invalid generated tree parent")
	}
	if previous := generatedTreeParents[table]; previous != "" && previous != column {
		panic("conflicting generated tree parent")
	}
	generatedTreeParents[table] = column
}

// ReferenceParentColumn 只认登记过的单值自引用，数组不能用作树形父级。
func ReferenceParentColumn(table string) string {
	if column := generatedTreeParents[table]; column != "" {
		return column
	}
	refs := TenantRestoreReferenceColumns[table]
	for _, column := range []string{"pid", "parent_id"} {
		if table != "" && refs[column] == table && !IsArrayReference(table, column) {
			return column
		}
	}
	return ""
}
