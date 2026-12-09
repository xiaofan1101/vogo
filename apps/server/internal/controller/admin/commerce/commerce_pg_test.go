package commerce

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	commerceservice "vogo/internal/service/commerce"
	"vogo/internal/test/pgtest"
)

// lockedBuffer 收集服务器协程写的日志。
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// 支付宝、微信支付的官方回调处理失败时，给渠道的只有失败应答（渠道据此重试），原始报错必须带着渠道名写进服务器日志，
// 否则回调一直失败也查不出原因。这里用测试库里未启用、未配置密钥的渠道让回调失败，日志里要有与服务层同样的报错。
func TestOfficialPaymentCallbacksLogOriginalServerErrorPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	logs := &lockedBuffer{}
	previousWriter := g.Log().GetWriter()
	g.Log().SetWriter(logs)
	t.Cleanup(func() { g.Log().SetWriter(previousWriter) })
	baseURL := servePaymentCallbacks(t)
	ctx := context.Background()
	for _, test := range []struct {
		provider, path string
		serviceErr     error
	}{
		{"alipay", "/payment/alipay/callback", commerceservice.Commerce().AlipayCallback(ctx, map[string]string{})},
		{"wechatpay", "/payment/wechat-pay/callback", commerceservice.Commerce().WechatPayCallback(ctx, http.Header{}, nil)},
	} {
		t.Run(test.provider, func(t *testing.T) {
			if test.serviceErr == nil {
				t.Fatal("the fixture callback must fail in the service")
			}
			response, err := (&http.Client{Timeout: 5 * time.Second}).Post(baseURL+test.path, "application/json", strings.NewReader("{}"))
			if err != nil {
				t.Fatal(err)
			}
			_ = response.Body.Close()
			if response.StatusCode != http.StatusBadRequest {
				t.Errorf("failed callback status = %d, want %d", response.StatusCode, http.StatusBadRequest)
			}
			if !loggedCallbackError(logs.String(), test.provider, test.serviceErr.Error()) {
				t.Errorf("callback failure was not logged with provider=%s and %q; logs:\n%s", test.provider, test.serviceErr.Error(), logs.String())
			}
		})
	}
}

// loggedCallbackError 判断日志里是否有一行同时带渠道名和原始报错。
func loggedCallbackError(logs, provider, original string) bool {
	for _, line := range strings.Split(logs, "\n") {
		if strings.Contains(line, "provider="+provider) && strings.Contains(line, original) {
			return true
		}
	}
	return false
}

// servePaymentCallbacks 按正式路由挂上两个官方回调，返回服务地址。
func servePaymentCallbacks(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.Group("/payment", func(group *ghttp.RouterGroup) {
		group.Bind(Commerce.AlipayCallback)
		group.Bind(Commerce.WechatPayCallback)
	})
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
}
