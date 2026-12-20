package captcha

import (
	captchaservice "vogo/internal/library/captcha"
)

// issueCaptcha 是签发验证码的实现，测试可替换。
var issueCaptcha = captchaservice.Issue
