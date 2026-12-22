package model

// MemberEmailCodeInput 会员中心更换邮箱时向新邮箱发送验证码；Grant 是更换邮箱的再验证许可，发送时只核对不消费。
type MemberEmailCodeInput struct {
	Auth  MemberPortalAuthenticatedInput
	Grant string
	Email string
}

// MemberEmailCodeOutput 验证码发送结果：多少秒后可以重发、多少秒内有效。
type MemberEmailCodeOutput struct {
	RetryAfter int
	ExpiresIn  int
}

// MemberEmailChangeInput 提交新邮箱收到的验证码；通过后保存邮箱、记为已验证并消费许可。
type MemberEmailChangeInput struct {
	Auth  MemberPortalAuthenticatedInput
	Grant string
	Email string
	Code  string
}

// MemberAccountDeleteInput 会员自助注销：Grant 是注销账号的再验证许可，Username 是会员输入的本人账号。
type MemberAccountDeleteInput struct {
	Auth     MemberPortalAuthenticatedInput
	Grant    string
	Username string
}
