package relations

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/lib/pq"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
)

// generatedIdentifierPattern 是登记的列名和父表名（与代码生成器的表名校验一致）：它们会拼进引用检查、孤儿巡检和恢复的 SQL。
var generatedIdentifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// RegisterGeneratedReference 登记代码生成器生成的模块的表里引用别的表 ID 的一列（生成配置里的「引用的表」），由生成的 service
// 在 init 里、登记租户表之后调用（之后只读，不加锁）。登记进 TenantRestoreReferenceColumns，与手写的引用一样：删除前的引用检查、
// 回收站恢复前的父记录检查和孤儿数据巡检都按它。生成的引用是强关系（不进
// tenantHistoricalReferences）：父表支持软删除时要求父记录有效。
//
// 已登记的列不能改：父表相同时不变，不同时 panic，生成的模块不能借同名列改掉手写模块或别的生成模块的登记。父表是否允许由生成器
// 在生成前检查；这里不要求父表已在租户表白名单里，生成模块之间 init 的先后不定，引用的生成模块可能还没登记。
func RegisterGeneratedReference(childTable, column, parentTable string) {
	registerGeneratedReference(childTable, column, parentTable, false)
}

// 数组和单值引用共用父表登记、强关系和软删除规则。额外标记只决定如何读写该列。
var generatedArrayReferences = map[string]bool{}

// RegisterGeneratedArrayReference 登记 jsonb 字符串数组中的引用，生成模块在 init 中调用。
func RegisterGeneratedArrayReference(childTable, column, parentTable string) {
	registerGeneratedReference(childTable, column, parentTable, true)
}

func IsArrayReference(table, column string) bool {
	return TenantRestoreReferenceColumns[table][column] != "" && generatedArrayReferences[table+"."+column]
}

func registerGeneratedReference(childTable, column, parentTable string, array bool) {
	if !tenancy.IsTenantScopedTable(childTable) {
		panic("generated reference table " + childTable + " is not a registered tenant table")
	}
	if !generatedIdentifierPattern.MatchString(column) || !generatedIdentifierPattern.MatchString(parentTable) {
		panic("invalid generated reference " + childTable + "." + column + " -> " + parentTable)
	}
	registered := TenantRestoreReferenceColumns[childTable]
	if parent, ok := registered[column]; ok {
		if parent != parentTable || array != IsArrayReference(childTable, column) {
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
	generatedArrayReferences[childTable+"."+column] = array
}

// ReferenceValue 是保存时要写进一个引用列的值；MissingKey 是父记录不在（不存在、属于别的租户或已删除）时的提示编码。
type ReferenceValue struct {
	Column     string
	Value      int64
	Array      []string
	MissingKey string
}

// IDs 返回要锁定的编号。非规范编号（例如 "001"）不能被按 id::text 探测的删除检查找到，因此拒绝。
func (v ReferenceValue) IDs() ([]int64, error) {
	if v.Value < 0 || (v.Value > 0 && v.Array != nil) {
		return nil, inputerror.Invalid(v.MissingKey)
	}
	if v.Value > 0 {
		return []int64{v.Value}, nil
	}
	ids := make([]int64, 0, len(v.Array))
	for _, text := range v.Array {
		id, err := strconv.ParseInt(text, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != text {
			return nil, inputerror.Invalid(v.MissingKey)
		}
		ids = append(ids, id)
	}
	return ids, nil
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
		if IsArrayReference(table, value.Column) && value.Value != 0 || !IsArrayReference(table, value.Column) && value.Array != nil {
			return inputerror.Invalid(value.MissingKey)
		}
		ids, err := value.IDs()
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			continue
		}
		if !tenancy.IsTenantScopedTable(parent) {
			return inputerror.Invalid(value.MissingKey)
		}
		m := tx.Model(parent).Ctx(ctx).Unscoped().Where("tenant_id", tenantID).WhereIn("id", ids)
		if TenantOrphanParentMustBeActive(table, value.Column, parent) {
			m = m.WhereNull("deleted_at")
		}
		found, err := m.OrderAsc("id").LockShared().Array("id")
		if err != nil {
			return err
		}
		if len(found) != len(ids) {
			return inputerror.Invalid(value.MissingKey)
		}
	}
	return nil
}

// BoundReferenceIDsTx 读出记录现在各引用列里的编号（新建、记录不存在时为空）。表名、列名要是生成代码登记过的引用，
// 列可能是编号、编号数组或 jsonb 数组，统一转成 jsonb 再取。修改记录时据此只检查这次新选的值。
func BoundReferenceIDsTx(ctx context.Context, tx gdb.TX, table string, recordID int64, columns []string) (map[int64]bool, error) {
	parts := make([]string, 0, len(columns))
	for _, column := range columns {
		if _, ok := TenantRestoreReferenceColumns[table][column]; !ok {
			return nil, gerror.Newf("reference %s.%s is not registered", table, column)
		}
		parts = append(parts, "to_jsonb("+pq.QuoteIdentifier(column)+")")
	}
	bound := map[int64]bool{}
	if recordID <= 0 || len(parts) == 0 {
		return bound, nil
	}
	value, err := tx.Ctx(ctx).GetValue("SELECT jsonb_build_array("+strings.Join(parts, ", ")+") FROM "+pq.QuoteIdentifier(table)+
		" WHERE tenant_id = $1 AND id = $2", bizctx.TenantID(ctx), recordID)
	if err != nil {
		return nil, err
	}
	for _, item := range gjson.New(value.String()).Array() {
		elements, ok := item.([]any)
		if !ok {
			elements = []any{item}
		}
		for _, element := range elements {
			if id, err := strconv.ParseInt(gconv.String(element), 10, 64); err == nil && id > 0 {
				bound[id] = true
			}
		}
	}
	return bound, nil
}
