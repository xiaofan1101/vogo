package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// CaptchaReq 获取一张图形验证码。登录失败次数较多时，后台登录和会员登录要求随请求提交验证码。
type CaptchaReq struct {
	g.Meta `path:"/captcha" method:"get" tags:"认证" summary:"获取图形验证码" description:"返回验证码 ID 和 PNG 图片（data URL）。验证码 2 分钟内有效，无论校验对错只能用一次，答案不区分大小写；同一 IP 获取过于频繁会被限流。"`
}

// CaptchaRes 是一张图形验证码。
type CaptchaRes struct {
	CaptchaId string `json:"captchaId" dc:"验证码 ID，随登录请求一起提交"`
	Image     string `json:"image" dc:"验证码图片，data:image/png;base64 格式"`
}
