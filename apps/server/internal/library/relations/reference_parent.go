package relations

// ReferenceParentColumn 只认登记过的单值自引用，数组不能用作树形父级。
func ReferenceParentColumn(table string) string {
	refs := TenantRestoreReferenceColumns[table]
	for _, column := range []string{"pid", "parent_id"} {
		if table != "" && refs[column] == table && !IsArrayReference(table, column) {
			return column
		}
	}
	return ""
}
