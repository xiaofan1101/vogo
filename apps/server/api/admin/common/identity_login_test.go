package common_test

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	authv1 "vogo/api/admin/common/auth/v1"
)

// 企业目录密码登录的用户名与登录日志的 username 列（varchar(64)）对齐：超长的失败记不进日志，就永远不会触发失败锁定。
func TestIdentityPasswordUsernameFitsTheLoginLog(t *testing.T) {
	for _, tc := range []struct {
		name     string
		username string
		valid    bool
	}{
		{"ascii at limit", strings.Repeat("a", 64), true},
		{"multibyte at limit", strings.Repeat("张", 64), true},
		{"over limit", strings.Repeat("a", 65), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := g.Validator().Data(authv1.IdentityPasswordReq{Id: 1, Username: tc.username, Password: "secret"}).Run(context.Background())
			if (err == nil) != tc.valid {
				t.Fatalf("validation result: %v", err)
			}
		})
	}
}
