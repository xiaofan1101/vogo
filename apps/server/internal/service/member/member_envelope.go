package member

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/security/envelope"
	"vogo/internal/security/safelog"
)

// 会员认证的签名用途：每个用途从平台签名密钥派生各自的子密钥，一个用途的校验值不能拿到别的用途上用。
const (
	// memberPhoneHashPurpose 是登录手机号的查找哈希（手机号身份和短信挑战的 phone_hash）。
	memberPhoneHashPurpose = "member.phone_hash"
	// memberSMSCodePurpose 是短信验证码的校验值（短信挑战的 code_mac）。
	memberSMSCodePurpose = "member.sms_code"
	// memberRoutePurpose 是 Redis 里第三方授权路由定位信息的校验值。
	memberRoutePurpose = "member.auth_route"
	// memberAppleGrantPurpose 是 Apple 共享授权的第三方账号摘要（platform_member_oauth_grant.subject_hash）。
	memberAppleGrantPurpose = "member.apple_grant"
	// memberUpstreamEventPurpose 是第三方撤销事件水位的第三方账号摘要（tenant_member_identity_event.result_code）。
	memberUpstreamEventPurpose = "member.upstream_event"
)

// memberKeyVersionBytes 是手机号哈希子密钥标识取子密钥 SHA-256 的前几个字节。
const memberKeyVersionBytes = 8

func init() {
	for _, field := range []envelope.Field{
		{Table: "public.platform_member_oauth_app", Column: "credentials_cipher", Platform: true},
		{Table: "public.platform_member_oauth_grant", Column: "credential_cipher", Platform: true},
		{Table: "shared.tenant_member_oauth_provider", Column: "credentials_cipher"},
		{Table: "shared.tenant_member_identity", Column: "credential_cipher"},
		{Table: "shared.tenant_member_oauth_flow", Column: "private_cipher"},
		{Table: "shared.tenant_member_oauth_revoke_task", Column: "credential_cipher"},
		{Table: "shared.tenant_member_phone_identity", Column: "phone_cipher"},
		{Table: "shared.tenant_member_sms_challenge", Column: "phone_cipher"},
	} {
		envelope.RegisterField(field)
	}
}

// memberEnvelopeError 处理加解密和签名的报错：未配置主密钥时原样返回，提示去配置；
// 其余（主密钥不可用、信封损坏或绑定不符）记日志后统一报会员认证暂不可用。
func memberEnvelopeError(ctx context.Context, err error) error {
	if errors.Is(err, envelope.ErrMasterKeyMissing) {
		return err
	}
	g.Log().Warningf(ctx, "会员认证加解密或签名失败 error=%s", safelog.DiagnosticError(err))
	return memberAuthError("member_auth.member_auth_unavailable")
}

// memberMAC 用某个用途的签名子密钥对若干字段算 HMAC-SHA256（十六进制 64 位），同样输入得到同样结果。
func memberMAC(ctx context.Context, purpose string, fields ...string) (string, error) {
	value, err := envelope.MAC(ctx, purpose, fields...)
	if err != nil {
		return "", memberEnvelopeError(ctx, err)
	}
	return value, nil
}

// memberPhoneHash 是登录手机号的查找哈希，按租户区分：同一号码在不同租户的哈希不同。
func memberPhoneHash(ctx context.Context, tenant, phone string) (string, error) {
	return memberMAC(ctx, memberPhoneHashPurpose, tenant, phone)
}

// memberPhoneKeyVersion 返回当前手机号哈希子密钥的标识：子密钥 SHA-256 的前 8 字节（十六进制），
// 写进手机号身份的 hash_key_version 和短信挑战的 key_version。签名密钥配置后不变，标识也不变；
// 签名密钥一旦不同（例如换了一套环境的配置），旧哈希按标识能认出来，进行中的短信挑战直接作废。
func memberPhoneKeyVersion(ctx context.Context) (string, error) {
	key, err := envelope.SigningKey(ctx, memberPhoneHashPurpose)
	if err != nil {
		return "", memberEnvelopeError(ctx, err)
	}
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:memberKeyVersionBytes]), nil
}
