package member

import (
	"context"
	"testing"

	"vogo/internal/service/passwordreset"
)

// CaptureMailForTest 只在独立测试进程启动 HTTP 服务前安装，服务退出后还原。
// 仅替换最后的投递步骤，签发、限流、校验和消费验证码仍走正式流程。
func CaptureMailForTest(t testing.TB, receive func(passwordreset.Delivery)) {
	t.Helper()
	if !testing.Testing() {
		panic("test binaries only")
	}
	email, reset := memberEmailCodeDeliver, memberPasswordResetDeliver
	deliver := func(_ context.Context, d passwordreset.Delivery) { receive(d) }
	memberEmailCodeDeliver, memberPasswordResetDeliver = deliver, deliver
	t.Cleanup(func() { memberEmailCodeDeliver, memberPasswordResetDeliver = email, reset })
}
