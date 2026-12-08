package member

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility/snowflake"
)

// 头像地址会用租户签名直接下发，不经过附件授权：后台只能引用当前操作人上传的图片，门户没有上传入口，
// 只能保留会员现有头像；引用租户内其他人的私有图片会把它泄露给会员。
func TestMemberAvatarOnlyReferencesOwnUploadsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		image := func(uploader int64) (int64, error) {
			id := snowflake.GenID()
			_, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(do.SysAttachment{Id: id, TenantId: consts.DefaultTenantId, Name: "private.png", Url: "u",
				Size: 128, Ext: "png", MimeType: "image/png", Status: consts.StatusEnabled, CreatedBy: uploader}).Insert()
			return id, err
		}
		othersImage, err := image(f.User)
		if err != nil {
			return err
		}
		ownImage, err := image(f.Actor)
		if err != nil {
			return err
		}
		const rejected = "头像附件不存在或格式无效"
		createMember := func(username string, avatar int64) (int64, error) {
			if err := Member().Edit(ctx, &model.MemberEditInput{Username: username, Password: "Member-Pass-9274!", Status: 1, AvatarAttachmentId: avatar}); err != nil {
				return 0, err
			}
			value, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Fields("id").Value()
			return value.Int64(), err
		}

		if _, err := createMember(fmt.Sprintf("avatar_other_%d", f.User), othersImage); err == nil || !strings.Contains(err.Error(), rejected) {
			return fmt.Errorf("an operator must not use another user's image as a member avatar, got %v", err)
		}
		first, err := createMember(fmt.Sprintf("avatar_first_%d", f.User), ownImage)
		if err != nil {
			return fmt.Errorf("an operator may use the avatar they uploaded: %w", err)
		}
		second, err := createMember(fmt.Sprintf("avatar_second_%d", f.User), ownImage)
		if err != nil {
			return err
		}
		// 另一位管理员早先给 first 上传的头像：编辑其他资料时保持不变仍然允许。
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Id: first}).
			Data(do.TenantMember{AvatarAttachmentId: othersImage}).Update(); err != nil {
			return err
		}
		if err := Member().Edit(ctx, &model.MemberEditInput{Id: first, Username: fmt.Sprintf("avatar_first_%d", f.User), Nickname: "保持头像", Status: 1, AvatarAttachmentId: othersImage}); err != nil {
			return fmt.Errorf("keeping a member's current avatar must stay allowed: %w", err)
		}
		if err := Member().Edit(ctx, &model.MemberEditInput{Id: second, Username: fmt.Sprintf("avatar_second_%d", f.User), Status: 1, AvatarAttachmentId: othersImage}); err == nil || !strings.Contains(err.Error(), rejected) {
			return fmt.Errorf("another member's avatar uploaded by someone else must not be reused, got %v", err)
		}
		// 现有头像的文件被停用后，保留它不是新的引用，编辑其他资料仍然允许。
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Id: othersImage}).
			Data(do.SysAttachment{Status: consts.StatusDisabled}).Update(); err != nil {
			return err
		}
		if err := Member().Edit(ctx, &model.MemberEditInput{Id: first, Username: fmt.Sprintf("avatar_first_%d", f.User), Nickname: "头像文件已停用", Status: 1, AvatarAttachmentId: othersImage}); err != nil {
			return fmt.Errorf("keeping a current avatar whose file was disabled must stay allowed: %w", err)
		}
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Id: othersImage}).
			Data(do.SysAttachment{Status: consts.StatusEnabled}).Update(); err != nil {
			return err
		}

		if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, consts.DefaultTenantId, first); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, systemsession.SessionPrincipalMember, first)
		if err != nil {
			return err
		}
		sessionID := fmt.Sprintf("avatar-session-%d", first)
		key := membersessions.Key(consts.DefaultTenantId, first, sessionID)
		if err := g.Redis().SetEX(ctx, key, `{"v":1,"sid":"`+sessionID+`","method":"password"}`, 60); err != nil {
			return err
		}
		defer func() { _, _ = g.Redis().Del(context.Background(), key) }()
		auth := model.MemberPortalAuthenticatedInput{TenantId: consts.DefaultTenantId, MemberId: first, Username: fmt.Sprintf("avatar_first_%d", f.User), SessionId: sessionID, SessionVersion: version}
		update := func(avatar int64) error {
			return Member().PortalUpdateProfile(ctx, &model.MemberPortalUpdateProfileInput{MemberPortalAuthenticatedInput: auth, Nickname: "门户会员", AvatarAttachmentId: avatar})
		}
		if err := update(ownImage); err == nil || !strings.Contains(err.Error(), rejected) {
			return fmt.Errorf("a member must not point the avatar at an image they did not get through the avatar flow, got %v", err)
		}
		if err := update(othersImage); err != nil {
			return fmt.Errorf("a member keeping the current avatar must succeed: %w", err)
		}
		if err := update(0); err != nil {
			return fmt.Errorf("a member may clear the avatar: %w", err)
		}
		return nil
	})
}
