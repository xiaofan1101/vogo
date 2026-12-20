package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// AvatarUploadReq 上传头像图片：只保存图片，不改任何账号的头像。
type AvatarUploadReq struct {
	g.Meta `path:"/avatar/upload" method:"post" tags:"用户" summary:"上传头像图片" mime:"multipart/form-data" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#user.avatar_required"`
}

type AvatarUploadRes struct {
	AttachmentId int64  `json:"attachmentId,string"`
	Url          string `json:"url"`
	ExpiresAt    int64  `json:"expiresAt" dc:"访问地址的过期时间（Unix 秒）"`
}
