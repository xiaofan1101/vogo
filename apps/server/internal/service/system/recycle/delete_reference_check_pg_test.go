package recycle

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/relations"
	"vogo/internal/model/do"
	notificationservice "vogo/internal/service/notification"
	systemmenu "vogo/internal/service/system/menu"
	systemrole "vogo/internal/service/system/role"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 模块删除前的引用检查：还有未删除的数据以强关系引用要删的记录时拦下，提示按请求语言列出引用方的名称和条数（只数当前租户、
// 未删除的子记录）；只有历史引用时照常删除。
//
// 用户、角色、菜单、公告在手写模块里没有会走到这项检查的强关系（从属关系随它们一起删除，部门负责人、下级菜单另有专门提示），
// 被引用的场景来自代码生成的模块。这里把文章和文档、文章和文档分类两张表的修改人列（bigint）登记成模拟的生成引用，结束后还原。
func registerTestReferences(t *testing.T, parent string) {
	t.Helper()
	for _, child := range []string{"cms_article", "cms_category"} {
		previous := relations.TenantRestoreReferenceColumns[child]
		relations.RegisterGeneratedReference(child, "updated_by", parent)
		t.Cleanup(func() { relations.TenantRestoreReferenceColumns[child] = previous })
	}
}

// insertReferencingRows 建 articles 篇引用 parentID 的文章和 categories 个分类，再各建一条已删除的：已删除的不算。
func insertReferencingRows(ctx context.Context, tx gdb.TX, parentID int64, articles, categories int) error {
	for index := range articles + 1 {
		id := snowflake.GenID()
		if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).Data(do.CmsArticle{Id: id, TenantId: consts.DefaultTenantId, Title: "引用检查", Slug: fmt.Sprintf("refcheck-%d", id), UpdatedBy: parentID}).Insert(); err != nil {
			return err
		}
		if index == articles {
			if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).Where(do.CmsArticle{Id: id, TenantId: consts.DefaultTenantId}).Delete(); err != nil {
				return err
			}
		}
	}
	for index := range categories + 1 {
		id := snowflake.GenID()
		if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{Id: id, TenantId: consts.DefaultTenantId, Name: "引用检查", Slug: fmt.Sprintf("refcheck-%d", id), UpdatedBy: parentID}).Insert(); err != nil {
			return err
		}
		if index == categories {
			if _, err := dao.CmsCategory.Ctx(ctx).TX(tx).Where(do.CmsCategory{Id: id, TenantId: consts.DefaultTenantId}).Delete(); err != nil {
				return err
			}
		}
	}
	return nil
}

// assertDependentsMessage 检查删除被拦，提示的中英文都列出引用方和条数（1 篇文章和文档、2 个分类）。
func assertDependentsMessage(err error) error {
	message, ok := inputerror.Message(err)
	if !ok || message.Key != "relations.dependents_exist" {
		return fmt.Errorf("deleting a referenced record must be blocked with relations.dependents_exist, got %v", err)
	}
	for lang, want := range map[i18n.Lang]string{
		i18n.ZhCN: "仍有数据引用该记录：文章和文档 1 条；文章和文档分类 2 条。请先处理这些记录",
		i18n.EnUS: "Other data still references this record: articles and documents (1); article and document categories (2). Handle those records first.",
	} {
		if got := i18n.Text(lang, message.Key, message.Params); got != want {
			return fmt.Errorf("%s message = %q, want %q", lang, got, want)
		}
	}
	return nil
}

func assertActive(ctx context.Context, tx gdb.TX, model func(context.Context) *gdb.Model, id int64) error {
	count, err := model(ctx).TX(tx).Where("tenant_id", consts.DefaultTenantId).Where("id", id).Count()
	if err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("record %d must stay active after a blocked deletion", id)
	}
	return nil
}

func TestDeletingReferencedUserPostgres(t *testing.T) {
	registerTestReferences(t, "admin_user")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := insertReferencingRows(ctx, tx, f.User, 1, 2); err != nil {
			return err
		}
		if err := assertDependentsMessage(systemuser.User().Delete(ctx, []int64{f.User})); err != nil {
			return err
		}
		return assertActive(ctx, tx, dao.AdminUser.Ctx, f.User)
	})
}

func TestDeletingReferencedRolePostgres(t *testing.T) {
	registerTestReferences(t, "admin_role")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := insertReferencingRows(ctx, tx, f.Role, 1, 2); err != nil {
			return err
		}
		if err := assertDependentsMessage(systemrole.Role().Delete(ctx, []int64{f.Role})); err != nil {
			return err
		}
		return assertActive(ctx, tx, dao.AdminRole.Ctx, f.Role)
	})
}

// 菜单逐个删除、下级先删：上下级一起删除时，同一批里的下级不算引用；被别的数据引用的菜单照样拦下。
func TestDeletingReferencedMenuPostgres(t *testing.T) {
	registerTestReferences(t, "admin_menu")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, referenced := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for _, menu := range []do.AdminMenu{
			{Id: parent, Pid: 0, Name: fmt.Sprintf("RefParent%d", parent), Path: fmt.Sprintf("/refcheck-%d", parent), Type: 1},
			{Id: child, Pid: parent, Name: fmt.Sprintf("RefChild%d", child), Type: 3, AuthCode: fmt.Sprintf("refcheck:child:%d", child)},
			{Id: referenced, Pid: 0, Name: fmt.Sprintf("RefMenu%d", referenced), Type: 3, AuthCode: fmt.Sprintf("refcheck:menu:%d", referenced)},
		} {
			menu.TenantId, menu.Title, menu.Status = consts.DefaultTenantId, "引用检查", 1
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(menu).Insert(); err != nil {
				return err
			}
		}
		if err := systemmenu.Menu().Delete(ctx, []int64{parent, child}); err != nil {
			return fmt.Errorf("deleting a parent menu together with its child: %w", err)
		}
		if err := insertReferencingRows(ctx, tx, referenced, 1, 2); err != nil {
			return err
		}
		if err := assertDependentsMessage(systemmenu.Menu().Delete(ctx, []int64{referenced})); err != nil {
			return err
		}
		return assertActive(ctx, tx, dao.AdminMenu.Ctx, referenced)
	})
}

func TestDeletingReferencedNoticePostgres(t *testing.T) {
	registerTestReferences(t, "admin_notice")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: id, TenantId: consts.DefaultTenantId, Title: "引用检查", Content: "content", Status: 1, CreatedBy: f.Actor, PublishedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		if err := insertReferencingRows(ctx, tx, id, 1, 2); err != nil {
			return err
		}
		if err := assertDependentsMessage(notificationservice.Notice().Delete(ctx, []int64{id})); err != nil {
			return err
		}
		return assertActive(ctx, tx, dao.AdminNotice.Ctx, id)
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
		if err := systemuser.User().Delete(ctx, []int64{f.User}); err != nil {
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
