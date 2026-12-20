package user

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

// 恢复备份时被自动改名的账号（restore_renamed_from 有值）：用户列表按「恢复时自动改名」筛得出来，列表项带着原账号名和改名时间；
// 点「已处理」或给账号改了账号名后标记清掉，不再出现在筛选里；只改别的资料不清标记。
func TestRestoreRenamedAccountsAreFilteredUntilHandledPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		mark := func() error {
			_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).
				Data(do.AdminUser{RestoreRenamedFrom: "ops", RestoreRenamedAt: gtime.New("2026-12-15T08:00:00Z")}).Update()
			return err
		}
		filtered := func(renamed string) ([]model.UserItem, error) {
			out, err := Default().listTx(ctx, tx, consts.DefaultTenantId, &model.UserListInput{Page: 1, PageSize: 20,
				Filters: fmt.Sprintf(`{"id":"%d","restoreRenamed":"%s"}`, f.User, renamed)})
			if err != nil {
				return nil, err
			}
			return out.Items, nil
		}
		expectFiltered := func(when string, want bool) error {
			marked, err := filtered("true")
			if err != nil {
				return err
			}
			unmarked, err := filtered("false")
			if err != nil {
				return err
			}
			if (len(marked) == 1) != want || (len(unmarked) == 1) == want {
				return fmt.Errorf("%s: the renamed filter must return the account=%v, got renamed=%d not renamed=%d", when, want, len(marked), len(unmarked))
			}
			return nil
		}
		if err := expectFiltered("before the restore rename", false); err != nil {
			return err
		}
		if err := mark(); err != nil {
			return err
		}
		items, err := filtered("true")
		if err != nil {
			return err
		}
		if len(items) != 1 || items[0].RestoreRenamedFrom != "ops" || items[0].RestoreRenamedAt == nil ||
			!items[0].RestoreRenamedAt.Equal(gtime.New("2026-12-15T08:00:00Z")) {
			return fmt.Errorf("the renamed account must be listed with its original username, got %+v", items)
		}

		if err := Default().MarkRestoreRenameHandled(ctx, f.User); err != nil {
			return err
		}
		if err := expectFiltered("after marking it handled", false); err != nil {
			return err
		}
		// 没有标记时再点一次照样成功。
		if err := Default().MarkRestoreRenameHandled(ctx, f.User); err != nil {
			return fmt.Errorf("marking an account without a restore rename must succeed, got %w", err)
		}

		if err := mark(); err != nil {
			return err
		}
		roles, err := systemaccess.RoleIdsForUserTx(ctx, tx, consts.DefaultTenantId, f.User)
		if err != nil {
			return err
		}
		edit := model.UserUpdateInput{Id: f.User, UserCreateInput: model.UserCreateInput{Username: f.Username, RealName: "只改姓名", Status: consts.StatusEnabled, RoleIds: roles}}
		if err := Default().Update(ctx, &edit); err != nil {
			return err
		}
		if err := expectFiltered("after editing other profile fields", true); err != nil {
			return err
		}
		edit.Username = f.Username + "_renamed"
		if err := Default().Update(ctx, &edit); err != nil {
			return err
		}
		return expectFiltered("after giving the account a new username", false)
	})
}
