package user

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
)

// 备注列是 text，接口限 500 字，但 CSV 导入直接调用服务层写库：导入超长备注后，编辑表单原样提交备注就会被接口拒绝，
// 账号再也改不了。服务层必须与接口同一上限，导入时就拒绝。
func TestUserEditRejectsOverlongRemarkPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		err := Default().Create(ctx, &model.UserCreateInput{
			Username: fmt.Sprintf("remark_%d", f.Actor%1_000_000), Password: "Remark-Test-2026!x", Status: consts.StatusEnabled,
			Remark: strings.Repeat("备", AccountRemarkMaxRunes+1),
		})
		if gerror.Code(err).Code() != consts.CodeParamInvalid || !strings.Contains(fmt.Sprint(err), "备注") {
			return fmt.Errorf("an account remark over %d characters must be rejected as invalid input, got %v", AccountRemarkMaxRunes, err)
		}
		return nil
	})
}
