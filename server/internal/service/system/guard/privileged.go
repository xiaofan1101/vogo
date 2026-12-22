package guard

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	systemaccess "vogo/internal/service/system/access"
)

// 能管理后台账号或改变授权的按钮。只读、导出和普通业务写权限不属于此集合。
var privilegedAccessCodes = []string{
	"system:user:add", "system:user:edit", "system:user:delete", "system:user:import", "system:user:resetPwd", "system:user:lock", "system:user:unlock",
	"system:user:resetMfa", "system:user:forcePasswordChange", "system:user:policy", "system:user:delivery", "system:user:device",
	"system:role:add", "system:role:edit", "system:role:delete", "system:menu:add", "system:menu:edit", "system:menu:delete",
	"system:identity-source:manage", "system:identity-source:mapping", "system:identity-source:sync", "system:identity-source:bind", "tenant:admin-password:reset",
}

func IsPrivilegedAccountTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (bool, error) {
	roles, err := systemaccess.RoleIdsForUserTx(ctx, tx, tenant, id)
	if err != nil || len(roles) == 0 {
		return false, err
	}
	builtins, err := BuiltinRoleIdsByCodeTx(ctx, tx, tenant, builtinAdminRoleCodes)
	if err != nil {
		return false, err
	}
	if intersectsInt64s(roles, builtins) {
		return true, nil
	}
	return systemaccess.UserHasAnyAccessCodeTx(ctx, tx, tenant, id, privilegedAccessCodes)
}

func PrivilegedAccountIdsTx(ctx context.Context, tx gdb.TX, tenant string) ([]int64, error) {
	return systemaccess.UsersWithRolesOrButtonsTx(ctx, tx, tenant, builtinAdminRoleCodes, privilegedAccessCodes)
}
