package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/testutil/bizfixture"
)

// 编码重复时提示具体原因，不能撞唯一索引后返回系统内部错误。
func TestRoleCodeDuplicatesAreReportedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		code := fmt.Sprintf("deleted_fixture_%d", f.Role)
		err := Role().Edit(ctx, &model.RoleEditInput{Name: "重复编码", Code: code, DataScope: systemaccess.DataScopeSelf, Status: 1})
		if err == nil || !strings.Contains(err.Error(), "角色编码已存在") {
			return fmt.Errorf("a duplicate role code must be reported, got %v", err)
		}
		err = Role().Edit(ctx, &model.RoleEditInput{Id: f.OldRole, Name: "改成重复编码", Code: code, DataScope: systemaccess.DataScopeSelf, Status: 1})
		if err == nil || !strings.Contains(err.Error(), "角色编码已存在") {
			return fmt.Errorf("renaming a role to an existing code must be reported, got %v", err)
		}
		return nil
	})
}
