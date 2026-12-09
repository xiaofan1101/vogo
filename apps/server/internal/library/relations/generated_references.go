package relations

import (
	"context"
	"regexp"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
)

// generatedIdentifierPattern 是登记的列名和父表名（与代码生成器的表名校验一致）：它们会拼进引用检查、孤儿巡检和恢复的 SQL。
var generatedIdentifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// RegisterGeneratedReference 登记代码生成器生成的模块的表里引用别的表 ID 的一列（生成配置里的「引用的表」），由生成的 service
// 在 init 里、登记租户表之后调用（之后只读，不加锁）。登记进 TenantRestoreReferenceColumns，与手写的引用一样：跨租户恢复备份时
// 按它改写 ID，删除前的引用检查、回收站恢复前的父记录检查和孤儿数据巡检都按它。生成的引用是强关系（不进
// tenantHistoricalReferences）：父表支持软删除时要求父记录有效。
//
// 已登记的列不能改：父表相同时不变，不同时 panic，生成的模块不能借同名列改掉手写模块或别的生成模块的登记。父表是否允许由生成器
// 在生成前检查；这里不要求父表已在租户表白名单里，生成模块之间 init 的先后不定，引用的生成模块可能还没登记。
func RegisterGeneratedReference(childTable, column, parentTable string) {
	if !tenancy.IsTenantScopedTable(childTable) {
		panic("generated reference table " + childTable + " is not a registered tenant table")
	}
	if !generatedIdentifierPattern.MatchString(column) || !generatedIdentifierPattern.MatchString(parentTable) {
		panic("invalid generated reference " + childTable + "." + column + " -> " + parentTable)
	}
	registered := TenantRestoreReferenceColumns[childTable]
	if parent, ok := registered[column]; ok {
		if parent != parentTable {
			panic("generated reference " + childTable + "." + column + " -> " + parentTable + " conflicts with the registered parent " + parent)
		}
		return
	}
	columns := make(map[string]string, len(registered)+1)
	for name, parent := range registered {
		columns[name] = parent
	}
	columns[column] = parentTable
	TenantRestoreReferenceColumns[childTable] = columns
}

// ReferenceValue 是保存时要写进一个引用列的值；MissingKey 是父记录不在（不存在、属于别的租户或已删除）时的提示编码。
type ReferenceValue struct {
	Column     string
	Value      int64
	MissingKey string
}

// LockReferenceParentsTx 在写入引用列之前逐个锁住父记录（FOR SHARE）并检查它还在；值为 0 表示没有引用，跳过。父表支持软删除、
// 引用是强关系时要求父记录有效。锁与删除父记录时的 FOR UPDATE 互斥：删除先拿到锁时，这里等它提交后看到父记录已删除并报错；
// 这里先拿到锁时，删除等这次写入提交后再做引用检查，能查到新写入的记录。只接受已登记的引用列。
func LockReferenceParentsTx(ctx context.Context, tx gdb.TX, table string, values ...ReferenceValue) error {
	tenantID := bizctx.TenantID(ctx)
	for _, value := range values {
		parent, ok := TenantRestoreReferenceColumns[table][value.Column]
		if !ok || value.MissingKey == "" {
			return gerror.Newf("reference %s.%s is not registered", table, value.Column)
		}
		if value.Value == 0 {
			continue
		}
		if value.Value < 0 || !tenancy.IsTenantScopedTable(parent) {
			return inputerror.Invalid(value.MissingKey)
		}
		m := tx.Model(parent).Ctx(ctx).Unscoped().Where("tenant_id", tenantID).Where("id", value.Value).Fields("id").LockShared()
		if TenantOrphanParentMustBeActive(table, value.Column, parent) {
			m = m.WhereNull("deleted_at")
		}
		found, err := m.One()
		if err != nil {
			return err
		}
		if found.IsEmpty() {
			return inputerror.Invalid(value.MissingKey)
		}
	}
	return nil
}
