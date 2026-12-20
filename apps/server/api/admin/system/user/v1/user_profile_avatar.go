package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// ProfileAvatarReq 设置当前账号的头像。
type ProfileAvatarReq struct {
	g.Meta             `path:"/profile/avatar" method:"post" tags:"用户" summary:"设置当前用户头像"`
	AvatarAttachmentId int64 `json:"avatarAttachmentId,string" v:"min:0#user.avatar_attachment_invalid" dc:"刚上传的头像附件；0 表示移除头像"`
}

type ProfileAvatarRes struct{}
