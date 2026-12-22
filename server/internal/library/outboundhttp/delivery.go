package outboundhttp

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"

	"github.com/gogf/gf/v2/errors/gerror"
)

// errBlocked 表示请求被出站策略拦下：地址写法不允许，或域名解析到不放行的地址。
var errBlocked = gerror.New("blocked by the outbound address policy")

// notSentError 标记请求确定没有发出：域名解析失败、被出站策略拦下、连不上、TLS 握手失败。
type notSentError struct{ error }

func (e *notSentError) Unwrap() error { return e.error }

type progressContextKey struct{}

// requestProgress 记录一次 Do（含重定向）进行到哪一步。
type requestProgress struct {
	// tracked 表示请求经过了 NewClient 的传输层，下面的 connected 才可信。
	tracked atomic.Bool
	// connected 表示拿到过可用的连接，之后请求可能已经发出。
	connected atomic.Bool
}

// Do 用 NewClient 创建的客户端发送请求，请求确定没有发出时返回 IsNotSent 为真的错误。发送方据此区分「失败、可以重发」和
// 「结果待确认」。拿到连接之后的断开和超时、看不出有没有发出的，都不算没有发出。
func Do(client *http.Client, request *http.Request) (*http.Response, error) {
	progress := &requestProgress{}
	response, err := client.Do(request.WithContext(context.WithValue(request.Context(), progressContextKey{}, progress)))
	if err != nil && progress.tracked.Load() && !progress.connected.Load() {
		return nil, &notSentError{err}
	}
	return response, err
}

// trackProgress 在传输层登记连接进度，不是由 Do 发起的请求原样返回。
func trackProgress(ctx context.Context) context.Context {
	progress, ok := ctx.Value(progressContextKey{}).(*requestProgress)
	if !ok {
		return ctx
	}
	progress.tracked.Store(true)
	connected := func() { progress.connected.Store(true) }
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn:      func(httptrace.GotConnInfo) { connected() },
		WroteHeaders: connected,
	})
}

// IsNotSent 报告请求是不是确定没有发出。
func IsNotSent(err error) bool {
	var target *notSentError
	return errors.As(err, &target)
}

// IsBlocked 报告请求是不是被出站策略拦下。
func IsBlocked(err error) bool { return errors.Is(err, errBlocked) }

// IsCertificateInvalid 报告是不是对方的 HTTPS 证书验证不通过。
func IsCertificateInvalid(err error) bool {
	var target *tls.CertificateVerificationError
	return errors.As(err, &target)
}

// IsRetryable 报告请求确定没有发出、并且过一会儿再发可能成功。被出站策略拦下和证书验证不通过要先改配置，不算。
func IsRetryable(err error) bool {
	return IsNotSent(err) && !IsBlocked(err) && !IsCertificateInvalid(err)
}
