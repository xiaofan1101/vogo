package notification

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
)

// 启用（发布并投递）通知公告单独要求 system:notice:status；只有新增或编辑权限的账号保存时不能直接启用或停用。
func TestNoticeEditRequiresStatusPermissionToChangeStatusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:notice:add", "system:notice:edit"}); err != nil {
			return err
		}
		create := func(status int) error {
			return NewNoticeService().Create(ctx, &model.NoticeCreateInput{Title: "公告", Content: "内容", Type: 1, TargetType: "all", Status: status})
		}
		update := func(id int64, status int) error {
			return NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id, NoticeCreateInput: model.NoticeCreateInput{Title: "公告", Content: "内容", Type: 1, TargetType: "all", Status: status}})
		}
		if err := create(1); err == nil {
			return fmt.Errorf("creating an active notice without system:notice:status succeeded")
		}
		if err := create(2); err != nil {
			return fmt.Errorf("creating a disabled notice must stay allowed: %w", err)
		}
		id, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{CreatedBy: f.Actor}).OrderDesc("id").Value("id")
		if err != nil || id.Int64() == 0 {
			return fmt.Errorf("the disabled notice was not saved (err=%v)", err)
		}
		if err := update(id.Int64(), 1); err == nil {
			return fmt.Errorf("activating a notice through edit without system:notice:status succeeded")
		}
		if err := update(id.Int64(), 2); err != nil {
			return fmt.Errorf("editing a disabled notice must stay allowed: %w", err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:notice:edit", "system:notice:status"}); err != nil {
			return err
		}
		if err := update(id.Int64(), 1); err != nil {
			return fmt.Errorf("an editor with system:notice:status must be able to save and activate: %w", err)
		}
		return nil
	})
}

// 已启用的公告再保存会同步收件人并实时推送，只有编辑权限的账号不能改。
func TestActiveNoticeEditsRequireStatusPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:notice:add", "system:notice:status"}); err != nil {
			return err
		}
		if err := NewNoticeService().Create(ctx, &model.NoticeCreateInput{Title: "已启用", Content: "内容", Type: 1, TargetType: "all", Status: 1}); err != nil {
			return err
		}
		id, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{CreatedBy: f.Actor}).OrderDesc("id").Value("id")
		if err != nil || id.Int64() == 0 {
			return fmt.Errorf("the active notice was not saved (err=%v)", err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:notice:edit"}); err != nil {
			return err
		}
		if err := NewNoticeService().Update(ctx, &model.NoticeUpdateInput{Id: id.Int64(), NoticeCreateInput: model.NoticeCreateInput{Title: "编辑员改写", Content: "改写", Type: 1, TargetType: "all", Status: 1}}); err == nil {
			return fmt.Errorf("an editor without system:notice:status rewrote an active notice")
		}
		title, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{Id: id.Int64()}).Value("title")
		if err != nil || title.String() != "已启用" {
			return fmt.Errorf("the active notice title is %q after a denied save (err=%v)", title.String(), err)
		}
		return nil
	})
}
