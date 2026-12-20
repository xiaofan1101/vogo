package member

import (
	"context"

	"vogo/api/admin/member/member/v1"
)

func (c *ControllerV1) AvatarUpload(ctx context.Context, req *v1.AvatarUploadReq) (*v1.AvatarUploadRes, error) {
	output, err := c.memberSvc.UploadAvatar(ctx, mapMemberAvatarUploadInput(req))
	if err != nil {
		return nil, err
	}
	return &v1.AvatarUploadRes{AttachmentId: output.AttachmentId, Url: output.URL}, nil
}
