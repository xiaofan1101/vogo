package utility

import "context"

const (
	// openAPICredentialSecretKey 是开放接口凭据（Token、publicKey）签名密钥的配置项，门禁和限流用它在进程内验签。
	openAPICredentialSecretKey = "openApi.credentialSecret"
	// repositoryDefaultOpenAPICredentialSecret 是仓库内的开发默认值，生产模式启动时拒绝。
	repositoryDefaultOpenAPICredentialSecret = "vogo-open-api-credential-secret-change-in-production"
)

// OpenAPICredentialSecret 返回开放接口凭据的签名密钥。它独立于 JWT 密钥：更换 JWT 密钥不影响已发出的开放接口凭据；
// 更换这个密钥会让全部 Token 和 publicKey 失效，需要重新生成。
func OpenAPICredentialSecret(ctx context.Context) ([]byte, error) {
	return jwtSigningSecret(ctx, openAPICredentialSecretKey)
}
