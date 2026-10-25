package system

import (
	"context"
	"errors"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
)

var errPlatformDictReadDone = errors.New("rollback platform dictionary read scope")

// withPlatformDictScopeTx 在保存点里切到平台租户读取平台字典；回滚保存点即恢复调用方的租户上下文。
func withPlatformDictScopeTx(ctx context.Context, tx gdb.TX, read func(context.Context, gdb.TX) error) error {
	err := tx.Transaction(ctx, func(ctx context.Context, nested gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, nested, consts.DefaultTenantId, "shared"); err != nil {
			return err
		}
		if err := read(ctx, nested); err != nil {
			return err
		}
		return errPlatformDictReadDone
	})
	if errors.Is(err, errPlatformDictReadDone) {
		return nil
	}
	return err
}

// isBuiltinDictTypeTx 判断租户内该编码的字典类型是否为系统内置字典。
func isBuiltinDictTypeTx(ctx context.Context, tx gdb.TX, tenant, dictType string) (bool, error) {
	value, err := dao.SysDictType.Ctx(ctx).TX(tx).Where(do.SysDictType{TenantId: tenant, Type: dictType}).Fields("is_builtin").Value()
	if err != nil {
		return false, err
	}
	return value.Bool(), nil
}

// ensureDictItemsNotBuiltinTx 内置字典的字典项被页面按固定值使用，不能删除或停用。
func ensureDictItemsNotBuiltinTx(ctx context.Context, tx gdb.TX, tenant string, ids []int64) error {
	count, err := dao.SysDictData.Ctx(ctx).TX(tx).As("d").
		InnerJoin("sys_dict_type t", "t.tenant_id=d.tenant_id AND t.type=d.dict_type AND t.deleted_at IS NULL").
		Where("d.tenant_id", tenant).WhereIn("d.id", ids).Where("t.is_builtin", true).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("系统内置字典的字典项不能删除或停用")
	}
	return nil
}

// ensureBuiltinDictItemEditTx 内置字典只能修改字典项的显示：名称、排序、样式和备注。
func ensureBuiltinDictItemEditTx(ctx context.Context, tx gdb.TX, tenant string, id int64, dictType, value string, status int) error {
	builtin, err := isBuiltinDictTypeTx(ctx, tx, tenant, dictType)
	if err != nil || !builtin {
		return err
	}
	if id == 0 {
		return inputerror.Invalid("系统内置字典不能新增字典项")
	}
	var current struct {
		DictType string `json:"dict_type"`
		Value    string `json:"value"`
	}
	if err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: tenant, Id: id}).Fields("dict_type,value").Scan(&current); err != nil {
		return err
	}
	if current.DictType != dictType || current.Value != value || status != consts.StatusEnabled {
		return inputerror.Invalid("系统内置字典的字典项只能修改显示名称、排序和样式")
	}
	return nil
}
