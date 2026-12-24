package middleware

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/portalread"
)

// 访问太多被拒绝的请求照常返回状态码，但不留给框架逐条打印带堆栈的错误日志；其他错误照常记录。
func TestFloodRejectionsAreNotLeftForTheFrameworkErrorLog(t *testing.T) {
	failures := map[string]error{
		"/limited": inputerror.New(consts.CodeTooManyRequests, "access.too_many_requests"),
		"/busy":    portalread.ErrBusy,
		"/invalid": inputerror.Invalid("content.article_not_found"),
	}
	var mu sync.Mutex
	left := map[string]bool{}
	s := g.Server(fmt.Sprintf("flood-%d", time.Now().UnixNano()))
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Use(ResponseHandler)
	s.BindHookHandler("/*", ghttp.HookAfterOutput, func(r *ghttp.Request) {
		mu.Lock()
		defer mu.Unlock()
		left[r.URL.Path] = r.GetError() != nil
	})
	s.BindHandler("/*", func(r *ghttp.Request) { r.SetError(failures[r.URL.Path]) })
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Shutdown() }()

	for path, want := range map[string]struct {
		status int
		logged bool
	}{
		"/limited": {http.StatusTooManyRequests, false},
		"/busy":    {http.StatusServiceUnavailable, false},
		"/invalid": {http.StatusBadRequest, true},
	} {
		response, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d%s", s.GetListenedPort(), path))
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		mu.Lock()
		if response.StatusCode != want.status || left[path] != want.logged {
			t.Errorf("%s status = %d, left for the framework log = %v, want %+v", path, response.StatusCode, left[path], want)
		}
		mu.Unlock()
	}
}
