package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

type ProfileUpdateReq struct {
	g.Meta       `path:"/profile" method:"post" tags:"用户" summary:"更新当前用户资料"`
	OperatorCode string `json:"operatorCode" v:"max-length:6#auth.mfa_code_incorrect" dc:"操作人验证器的 6 位动态码"`
	RealName     string `json:"realName" v:"max-length:64#user.real_name_too_long"`
	Email        string `json:"email" v:"email|max-length:128#common.email_invalid|user.email_too_long"`
	Phone        string `json:"phone" v:"regex:^[0-9+() -]*$|max-length:20#common.phone_invalid|user.phone_too_long"`
	Gender       int    `json:"gender" v:"in:0,1,2#user.gender_invalid"`
}

type ProfileUpdateRes struct{}
