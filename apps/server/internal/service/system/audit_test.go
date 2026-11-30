package system

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestAuditPayloadJSONSanitizesSensitiveValues(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		payload := auditPayloadJSON(map[string]interface{}{
			"password": "secret",
			"name":     "tenant",
			"token":    "abc",
		})
		t.Assert(payload, `{"name":"tenant","password":"***","token":"***"}`)
	})
}

// 修复前平台审计只脱敏顶层的 password、secret、token 三类键：嵌套对象和数组里的密钥、privateKey 之类的键、
// 带签名参数的链接都会原样写进 platform_audit_log。现在与操作日志共用同一套递归脱敏。
func TestAuditPayloadJSONRedactsNestedSecretsLikeTheOperationLog(t *testing.T) {
	payload := auditPayloadJSON(map[string]any{
		"name": "tenant",
		"gateway": map[string]any{
			"privateKey": "gateway-private-key",
			"options":    map[string]any{"clientSecret": "nested-client-secret"},
		},
		"admins":      []any{map[string]any{"password": "array-password"}},
		"apiV3Key":    "wechat-api-v3-key",
		"downloadUrl": "https://files.example.com/a.zip?X-Amz-Signature=signed-url-signature",
	})
	for _, leaked := range []string{"gateway-private-key", "nested-client-secret", "array-password", "wechat-api-v3-key", "signed-url-signature"} {
		if strings.Contains(payload, leaked) {
			t.Errorf("platform audit must not keep %q: %s", leaked, payload)
		}
	}
	if !strings.Contains(payload, `"name":"tenant"`) {
		t.Errorf("non-sensitive fields must be kept: %s", payload)
	}
}
