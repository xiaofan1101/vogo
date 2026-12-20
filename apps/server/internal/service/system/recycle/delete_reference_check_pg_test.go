package recycle

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemmenu "vogo/internal/service/system/menu"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 模块删除前的引用检查。被强关系引用时删除被拦、提示列出引用方和条数，由代码生成的模块真实登记的引用验证（用户、角色、
// 菜单、公告和随运行环境一起删除的 Agent 配置），见 devtool 的 TestGeneratedReferencesBlockDeletingTheirParentsPostgres；
// 这里是不需要引用登记的两条。

// 菜单逐个删除、下级先删：上下级一起删除时，同一批里还没删的下级不算引用父菜单。
func TestDeletingParentAndChildMenusTogetherPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child := snowflake.GenID(), snowflake.GenID()
		for _, menu := range []do.AdminMenu{
			{Id: parent, Pid: 0, Name: fmt.Sprintf("RefParent%d", parent), Path: fmt.Sprintf("/refcheck-%d", parent), Type: 1},
			{Id: child, Pid: parent, Name: fmt.Sprintf("RefChild%d", child), Type: 3, AuthCode: fmt.Sprintf("refcheck:child:%d", child)},
		} {
			menu.TenantId, menu.Title, menu.Status = consts.DefaultTenantId, "引用检查", 1
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(menu).Insert(); err != nil {
				return err
			}
		}
		if err := systemmenu.New().Delete(ctx, []int64{parent, child}); err != nil {
			return fmt.Errorf("deleting a parent menu together with its child: %w", err)
		}
		active, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId}).WhereIn("id", []int64{parent, child}).Count()
		if err != nil {
			return err
		}
		if active != 0 {
			return fmt.Errorf("%d menus are still active", active)
		}
		return nil
	})
}

// 登录日志、公告收件记录是历史引用：用户照常删除，这些记录保留。
func TestDeletingUserWithOnlyHistoricalReferencesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		logID, noticeID, receiptID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: logID, TenantId: consts.DefaultTenantId, UserId: f.User, Username: f.Username}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: noticeID, TenantId: consts.DefaultTenantId, Title: "历史引用", Content: "content", Status: 1, CreatedBy: f.Actor, PublishedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Data(do.AdminNoticeRecipient{Id: receiptID, TenantId: consts.DefaultTenantId, NoticeId: noticeID, UserId: f.User}).Insert(); err != nil {
			return err
		}
		if err := systemuser.Default().Delete(ctx, []int64{f.User}); err != nil {
			return fmt.Errorf("a user with only historical references must be deleted: %w", err)
		}
		active, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		logs, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Where(do.SysLoginLog{Id: logID, TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		receipts, err := dao.AdminNoticeRecipient.Ctx(ctx).TX(tx).Where(do.AdminNoticeRecipient{Id: receiptID, TenantId: consts.DefaultTenantId}).Count()
		if err != nil {
			return err
		}
		if active != 0 || logs != 1 || receipts != 1 {
			return fmt.Errorf("user active=%d, login logs=%d, notice receipts=%d; want the user deleted and the history kept", active, logs, receipts)
		}
		return nil
	})
}
