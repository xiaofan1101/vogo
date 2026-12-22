package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

type AvatarUploadReq struct {
	g.Meta `path:"/avatar/upload" method:"post" tags:"会员管理" summary:"上传会员头像" mime:"multipart/form-data" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#member.avatar_required"`
}

type AvatarUploadRes struct {
	AttachmentId int64  `json:"attachmentId,string"`
	Url          string `json:"url"`
}
