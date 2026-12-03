package captcha

import (
	"context"

	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/api/captcha/v1"
	captchaservice "vogo/internal/security/captcha"
)

var Captcha = cCaptcha{}

type cCaptcha struct{}

// issueCaptcha 是签发验证码的实现，测试可替换。
var issueCaptcha = captchaservice.Issue

func (c *cCaptcha) Issue(ctx context.Context, _ *v1.CaptchaReq) (*v1.CaptchaRes, error) {
	challenge, err := issueCaptcha(ctx)
	if err != nil {
		return nil, err
	}
	// 验证码一次性有效，禁止浏览器和中间代理缓存。
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		r.Response.Header().Set("Cache-Control", "no-store")
	}
	return &v1.CaptchaRes{CaptchaId: challenge.ID, Image: challenge.Image}, nil
}
