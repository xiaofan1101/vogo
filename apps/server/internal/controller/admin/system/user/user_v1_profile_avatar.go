package user

import (
	"context"

	"vogo/api/admin/system/user/v1"
)

// ProfileAvatar 设置当前账号的头像。
func (c *ControllerV1) ProfileAvatar(ctx context.Context, req *v1.ProfileAvatarReq) (*v1.ProfileAvatarRes, error) {
	return &v1.ProfileAvatarRes{}, c.userSvc.SetCurrentAvatar(ctx, req.AvatarAttachmentId)
}
