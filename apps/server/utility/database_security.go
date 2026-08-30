package utility

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
)

type databaseRoleSecurity struct {
	Name      string `json:"name"`
	Superuser bool   `json:"superuser"`
	BypassRLS bool   `json:"bypass_rls"`
}

func validateCurrentDatabaseRole(ctx context.Context, mode string) error {
	if !isProductMode(mode) {
		return nil
	}

	var role databaseRoleSecurity
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT current_user AS name,
		       r.rolsuper AS superuser,
		       r.rolbypassrls AS bypass_rls
		  FROM pg_catalog.pg_roles r
		 WHERE r.rolname = current_user
	`).Scan(&role); err != nil {
		return gerror.Wrap(err, "读取 Server 数据库角色权限失败")
	}
	return validateDatabaseRoleForMode(mode, role)
}

func validateDatabaseRoleForMode(mode string, role databaseRoleSecurity) error {
	if !isProductMode(mode) {
		return nil
	}
	if strings.TrimSpace(role.Name) == "" {
		return gerror.New("无法识别 Server 数据库角色")
	}
	if role.Superuser || role.BypassRLS {
		return gerror.Newf("生产模式的 Server 数据库角色 %q 必须是 NOSUPERUSER NOBYPASSRLS", role.Name)
	}
	return nil
}
