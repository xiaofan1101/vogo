package user

import (
	"context"
	"mime/multipart"

	"vogo/api/admin/system/user/v1"
)

// AvatarUpload 上传头像图片；个人中心和用户管理都先上传，再分别设置或保存。
func (c *ControllerV1) AvatarUpload(ctx context.Context, req *v1.AvatarUploadReq) (*v1.AvatarUploadRes, error) {
	var file *multipart.FileHeader
	if req.File != nil {
		file = req.File.FileHeader
	}
	output, err := c.userSvc.UploadAvatar(ctx, file)
	if err != nil {
		return nil, err
	}
	return &v1.AvatarUploadRes{AttachmentId: output.AttachmentId, Url: output.URL, ExpiresAt: output.ExpiresAt}, nil
}
