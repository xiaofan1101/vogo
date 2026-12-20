package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// UpdateReq 保存加密主密钥；password、code 是当前账号的密码和两步验证码（开了两步验证才填）。
type UpdateReq struct {
	g.Meta              `path:"/encryption/update" method:"post" tags:"Server中心" summary:"修改加密主密钥" transaction:"service"`
	Mode                string `json:"mode" v:"required|in:kms,local#encryption.mode_invalid|encryption.mode_invalid"`
	Provider            string `json:"provider" v:"max-length:16#encryption.provider_invalid"`
	Region              string `json:"region" v:"max-length:256#encryption.field_too_long"`
	KeyId               string `json:"keyId" v:"max-length:512#encryption.field_too_long"`
	KeyVersion          string `json:"keyVersion" v:"max-length:128#encryption.field_too_long"`
	Endpoint            string `json:"endpoint" v:"max-length:512#encryption.field_too_long"`
	Fingerprint         string `json:"fingerprint" v:"max-length:16#encryption.fingerprint_invalid"`
	ReuseSeconds        int64  `json:"reuseSeconds"`
	MaxUses             int64  `json:"maxUses"`
	CacheInitialSeconds int64  `json:"cacheInitialSeconds"`
	CacheExtendSeconds  int64  `json:"cacheExtendSeconds"`
	CacheMaxAgeSeconds  int64  `json:"cacheMaxAgeSeconds"`
	CacheMaxEntries     int    `json:"cacheMaxEntries"`
	// ResetSigningKey 只在签名密钥解不开（原主密钥找不回来）时使用：生成新的签名密钥，原来的手机号摘要、恢复码等随之失效。
	ResetSigningKey bool   `json:"resetSigningKey"`
	Password        string `json:"password" v:"required|max-length:128#user.current_password_required|auth.password_input_too_long"`
	Code            string `json:"code" v:"max-length:16#auth.mfa_code_format_invalid"`
}

// UpdateRes 保存加密主密钥响应
type UpdateRes struct{}
