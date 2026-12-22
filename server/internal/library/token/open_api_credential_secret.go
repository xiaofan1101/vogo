package token

import (
	"context"

	"vogo/internal/library/envelope"
)

// openAPICredentialSigningPurpose 是开放接口凭据（Token、publicKey）签名子密钥的用途，门禁和限流用这把子密钥在进程内验签。
const openAPICredentialSigningPurpose = "open_api.credential"

// OpenAPICredentialSecret 返回开放接口凭据的签名密钥：配置加密主密钥时系统生成的签名密钥按用途派生的子密钥，不需要人填写。
// 它独立于 JWT 密钥；更换 JWT 密钥或加密主密钥都不影响已发出的凭据，只有重置签名密钥会让全部 Token 和 publicKey 失效。
// 没有配置加密主密钥时返回 envelope.ErrMasterKeyMissing。
func OpenAPICredentialSecret(ctx context.Context) ([]byte, error) {
	return envelope.SigningKey(ctx, openAPICredentialSigningPurpose)
}
