package system

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/i18n"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
)

var errPlatformDictReadDone = errors.New("rollback platform dictionary read scope")

// platformDictTypePrefix 开头的字典编码只给平台用，租户不能新建，也就覆盖不了平台的这些字典。
const platformDictTypePrefix = "sys_"

// withPlatformDictScopeTx 在保存点里切到平台租户读取平台字典；回滚保存点即恢复调用方的租户上下文。
func withPlatformDictScopeTx(ctx context.Context, tx gdb.TX, read func(context.Context, gdb.TX) error) error {
	err := tx.Transaction(ctx, func(ctx context.Context, nested gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, nested, consts.DefaultTenantId); err != nil {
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

// ensureDictTypeCodeAllowed 租户的字典编码不能用平台前缀。内置字典都用这个前缀，
// 租户因此不能用同编码字典覆盖它们、绕开内置字典的限制改值或停用。
func ensureDictTypeCodeAllowed(tenant, dictType string) error {
	if tenant != consts.DefaultTenantId && strings.HasPrefix(dictType, platformDictTypePrefix) {
		return inputerror.Invalid("dict.platform_prefix_reserved", i18n.Params{"prefix": platformDictTypePrefix})
	}
	return nil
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
		return inputerror.Invalid("dict.builtin_item_locked")
	}
	return nil
}

// ensureBuiltinDictItemEditTx 内置字典只能修改字典项的显示：名称、排序、样式和备注。
// 原来属于内置字典的字典项同样受保护，不能改到别的字典下绕开限制。
func ensureBuiltinDictItemEditTx(ctx context.Context, tx gdb.TX, tenant string, id int64, dictType, value string, status int) error {
	var current struct {
		DictType string `json:"dict_type"`
		Value    string `json:"value"`
	}
	if id > 0 {
		if err := dao.SysDictData.Ctx(ctx).TX(tx).Where(do.SysDictData{TenantId: tenant, Id: id}).Fields("dict_type,value").Scan(&current); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
	}
	builtin, err := isBuiltinDictTypeTx(ctx, tx, tenant, dictType)
	if err != nil {
		return err
	}
	if !builtin && current.DictType != "" && current.DictType != dictType {
		if builtin, err = isBuiltinDictTypeTx(ctx, tx, tenant, current.DictType); err != nil {
			return err
		}
	}
	if !builtin {
		return nil
	}
	if id == 0 {
		return inputerror.Invalid("dict.builtin_cannot_add_item")
	}
	if current.DictType != dictType || current.Value != value || status != consts.StatusEnabled {
		return inputerror.Invalid("dict.builtin_item_edit_limited")
	}
	return nil
}

// requireAllRowsAffected 更新的行数少于请求的记录数时，说明有记录已被删除，提示刷新而不是假装成功；key 是翻译表里的编码。
func requireAllRowsAffected(result sql.Result, err error, want int, key string) error {
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(want) {
		return inputerror.Invalid(key)
	}
	return nil
}
