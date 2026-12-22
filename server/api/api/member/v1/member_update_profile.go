package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type UpdateProfileReq struct {
	g.Meta             `path:"/member/profile/update" method:"post" tags:"会员中心" summary:"更新会员资料（邮箱在账号安全里用验证码更换）" auth:"memberSession"`
	Nickname           string `json:"nickname" v:"max-length:100#member.nickname_too_long"`
	RealName           string `json:"realName" v:"max-length:100#member.name_too_long"`
	AvatarAttachmentId int64  `json:"avatarAttachmentId"`
	Gender             int    `json:"gender" v:"in:0,1,2#member.gender_value_invalid"`
	Birthday           string `json:"birthday" v:"length:0,10#member.birthday_invalid"`
}

type UpdateProfileRes struct{}
