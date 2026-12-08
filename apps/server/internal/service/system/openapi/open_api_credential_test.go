package openapi

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
)

// tamperCredential 改动凭据的最后一个字符，格式保持合法。
func tamperCredential(value string) string {
	last := byte('0')
	if value[len(value)-1] == '0' {
		last = '1'
	}
	return value[:len(value)-1] + string(last)
}

// 修复前 Token 和 publicKey 只按格式判断，门禁要查库才能认出伪造的凭据，限流只能按来源 IP 计鉴权失败次数并整体拦截，
// 同一出口的合法调用方会被一起拦下；知道别人 Token 的 Key ID 时，改动密钥部分还能消耗对方的凭据额度。
// 凭据带服务端签名后，伪造或改动过的凭据在进程内验签失败，不查库直接拒绝，限流也不把它计到任何凭据名下。
func TestForgedOpenAPICredentialIsRejectedWithoutTheDatabase(t *testing.T) {
	token, _, _, err := NewManagedAPIToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := NewManagedAPIPublicKey(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// 已取消的上下文让任何数据库访问都失败（返回的不是“未获授权”）：只有不查库就拒绝，才会得到“未获授权”。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	code := openAPICatalog[0].Code
	for name, credential := range map[string][2]string{
		"tampered token":      {tamperCredential(token), ""},
		"tampered public key": {"", tamperCredential(publicKey)},
	} {
		if _, _, ok := ManagedAPICredentialLocator(context.Background(), credential[0], credential[1]); ok {
			t.Errorf("%s: the rate limiter must not charge a forged credential to any credential bucket", name)
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, code, credential[0], credential[1]); gerror.Code(err).Code() != consts.CodeNoPermission {
			t.Errorf("%s: a forged credential must be denied before the database lookup, got %v", name, err)
		}
	}
	for name, credential := range map[string][2]string{"token": {token, ""}, "public key": {"", publicKey}} {
		if _, _, ok := ManagedAPICredentialLocator(context.Background(), credential[0], credential[1]); !ok {
			t.Errorf("%s: a genuine credential must be located", name)
		}
	}
}
