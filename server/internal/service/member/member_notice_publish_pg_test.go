package member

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

// 发布会员通知单独要求 member:notice:publish；只有新增或编辑权限的账号保存时不能直接发布或撤回。
func TestMemberNoticeSaveRequiresPublishPermissionToChangeStatusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"member:notice:add", "member:notice:edit"}); err != nil {
			return err
		}
		create := func(status int) (int64, error) {
			return NewMemberService().NoticeCreate(ctx, &model.MemberNoticeCreateInput{Title: "通知", Content: "内容", TargetType: "all", Status: status})
		}
		update := func(id int64, status int) (int64, error) {
			return NewMemberService().NoticeUpdate(ctx, &model.MemberNoticeUpdateInput{Id: id, MemberNoticeCreateInput: model.MemberNoticeCreateInput{Title: "通知", Content: "内容", TargetType: "all", Status: status}})
		}
		if _, err := create(1); err == nil {
			return fmt.Errorf("creating a published member notice without member:notice:publish succeeded")
		}
		draftID, err := create(2)
		if err != nil {
			return fmt.Errorf("creating an unpublished member notice must stay allowed: %w", err)
		}
		if _, err := update(draftID, 1); err == nil {
			return fmt.Errorf("publishing a member notice through save without member:notice:publish succeeded")
		}
		if _, err := update(draftID, 2); err != nil {
			return fmt.Errorf("editing an unpublished member notice must stay allowed: %w", err)
		}
		status, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{Id: draftID}).Value("status")
		if err != nil || status.Int() != 2 {
			return fmt.Errorf("the notice status is %d after denied saves (err=%v)", status.Int(), err)
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"member:notice:edit", "member:notice:publish"}); err != nil {
			return err
		}
		if _, err := update(draftID, 1); err != nil {
			return fmt.Errorf("an editor with member:notice:publish must be able to save and publish: %w", err)
		}
		return nil
	})
}

// 已发布的会员通知再保存会按新的接收对象同步收件人并刷新发布时间，只有编辑权限的账号不能改。
func TestPublishedMemberNoticeEditsRequirePublishPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"member:notice:add", "member:notice:publish"}); err != nil {
			return err
		}
		id, err := NewMemberService().NoticeCreate(ctx, &model.MemberNoticeCreateInput{Title: "已发布", Content: "内容", TargetType: "all", Status: 1})
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"member:notice:edit"}); err != nil {
			return err
		}
		if _, err := NewMemberService().NoticeUpdate(ctx, &model.MemberNoticeUpdateInput{Id: id, MemberNoticeCreateInput: model.MemberNoticeCreateInput{Title: "编辑员改写", Content: "改写", TargetType: "all", Status: 1}}); err == nil {
			return fmt.Errorf("an editor without member:notice:publish rewrote a published member notice")
		}
		title, err := dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{Id: id}).Value("title")
		if err != nil || title.String() != "已发布" {
			return fmt.Errorf("the published notice title is %q after a denied save (err=%v)", title.String(), err)
		}
		return nil
	})
}
