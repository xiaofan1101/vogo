package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
)

// 执行日志推送每次心跳都复核会话；退出登录、被踢下线或账号失效后服务端结束推送，不会一直挂着。
func TestExecutionLogStreamClosesWhenTheSessionIsNoLongerValid(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	expired := errors.New("会话已过期")
	var checks atomic.Int32
	finished := make(chan error, 1)
	server.BindHandler("GET:/stream", func(r *ghttp.Request) {
		finished <- serveExecutionLogStream(r.GetCtx(), r, make(chan struct{}), 20*time.Millisecond, func(context.Context) error {
			if checks.Add(1) == 1 {
				return nil
			}
			return expired
		})
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/stream", server.GetListenedPort()))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("the stream must end once the session is invalid, got %v", err)
	}
	if text := string(body); strings.Count(text, "event: snapshot") != 2 {
		t.Fatalf("the stream must send the initial snapshot and one heartbeat while the session is valid, got %q", text)
	}
	select {
	case err := <-finished:
		if !errors.Is(err, expired) || checks.Load() != 2 {
			t.Fatalf("the stream must stop at the first failed check, got err=%v checks=%d", err, checks.Load())
		}
	case <-time.After(time.Second):
		t.Fatal("the stream handler did not return")
	}
}
