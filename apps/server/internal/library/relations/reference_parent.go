package relations

// ReferenceParentColumn 只认登记过的自引用列，平铺表没有父级。
func ReferenceParentColumn(table string) string {
	refs := TenantRestoreReferenceColumns[table]
	for _, column := range []string{"pid", "parent_id"} {
		if table != "" && refs[column] == table {
			return column
		}
	}
	return ""
}
