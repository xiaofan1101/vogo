package member

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/model"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 会员账号在租户内已存在（不区分大小写）的行在逐行导入前直接记失败，不再校验密码、不做 bcrypt：
// 密码不合规的行也只提示会员账号已存在，说明没有走到密码处理。
func TestMemberImportRejectsExistingUsernamesBeforeHashingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		existing := fmt.Sprintf("import_member_%d", snowflake.GenID())
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: existing, Password: "Member-Pass-9274!", Status: 1}); err != nil {
			return err
		}
		fresh := fmt.Sprintf("import_member_fresh_%d", snowflake.GenID())
		csv := strings.Join([]string{
			"username,password",
			strings.ToUpper(existing) + ",weak",
			fresh + ",Member-Pass-9274!",
		}, "\n")
		result, err := NewMemberService().ImportCSV(ctx, strings.NewReader(csv))
		if err != nil {
			return err
		}
		if result.Imported != 1 || result.Failed != 1 || len(result.Errors) != 1 || result.Errors[0] != "第 2 行: 会员账号已存在" {
			return fmt.Errorf("an existing member username must fail before password handling, got %+v", result)
		}
		return nil
	})
}
