package user

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 头像地址按附件签名直接下发、不经过附件授权：个人中心和用户管理都只能引用操作人自己上传的图片，
// 保持账号现有的头像不变仍然允许；引用租户里别人的私有图片会把它泄露出去。
func TestUserAvatarOnlyReferencesOwnUploadsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		image := func(uploader int64) (int64, error) {
			id := snowflake.GenID()
			_, err := dao.SysAttachment.Ctx(ctx).TX(tx).Data(do.SysAttachment{Id: id, TenantId: consts.DefaultTenantId, Name: "avatar.png", Url: "u",
				Size: 128, Ext: "png", MimeType: "image/png", Status: consts.StatusEnabled, CreatedBy: uploader}).Insert()
			return id, err
		}
		avatarOf := func(userId int64) (int64, error) {
			value, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: userId}).
				Fields("COALESCE(avatar_attachment_id, 0)").Value()
			return value.Int64(), err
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

		if err := Default().SetCurrentAvatar(ctx, othersImage); err == nil || !strings.Contains(err.Error(), rejected) {
			return fmt.Errorf("another user's image must not become my avatar, got %v", err)
		}
		if err := Default().SetCurrentAvatar(ctx, ownImage); err != nil {
			return fmt.Errorf("the image I uploaded may become my avatar: %w", err)
		}
		if got, err := avatarOf(f.Actor); err != nil || got != ownImage {
			return fmt.Errorf("my avatar = %d, %v; want %d", got, err, ownImage)
		}
		if err := Default().SetCurrentAvatar(ctx, 0); err != nil {
			return err
		}
		if got, err := avatarOf(f.Actor); err != nil || got != 0 {
			return fmt.Errorf("removing my avatar left %d, %v", got, err)
		}

		username := fmt.Sprintf("avatar_user_%d", snowflake.GenID())
		create := &model.UserCreateInput{Username: username, Password: "Avatar-User-9274!", Status: consts.StatusEnabled, AvatarAttachmentId: othersImage}
		if err := Default().Create(ctx, create); err == nil || !strings.Contains(err.Error(), rejected) {
			return fmt.Errorf("an operator must not give a new account another user's image, got %v", err)
		}
		create.AvatarAttachmentId = ownImage
		if err := Default().Create(ctx, create); err != nil {
			return fmt.Errorf("an operator may give a new account the image they uploaded: %w", err)
		}
		created, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: username}).Fields("id").Value()
		if err != nil {
			return err
		}
		// 别人早先给这个账号设置的头像：编辑其他资料时原样提交仍然允许。
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: created.Int64()}).
			Data(do.AdminUser{AvatarAttachmentId: othersImage}).Update(); err != nil {
			return err
		}
		keep := &model.UserUpdateInput{Id: created.Int64(), UserCreateInput: model.UserCreateInput{Username: username, RealName: "保持头像", Status: consts.StatusEnabled, AvatarAttachmentId: othersImage}}
		if err := Default().Update(ctx, keep); err != nil {
			return fmt.Errorf("keeping an account's current avatar must stay allowed: %w", err)
		}
		keep.AvatarAttachmentId = 0
		if err := Default().Update(ctx, keep); err != nil {
			return err
		}
		if got, err := avatarOf(created.Int64()); err != nil || got != 0 {
			return fmt.Errorf("clearing an account's avatar left %d, %v", got, err)
		}
		return nil
	})
}

// 个人中心显示本人的部门、角色和登录时间，只读，不受用户管理的字段权限影响。
func TestCurrentProfileShowsDepartmentRolesAndLoginTimePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		profile, err := Default().GetCurrentProfile(ctx)
		if err != nil {
			return err
		}
		if profile.UserId != f.Actor || len(profile.RoleNames) == 0 || profile.CreatedAt == nil {
			return fmt.Errorf("profile = %+v, want the actor with role names and creation time", profile)
		}
		return nil
	})
}
