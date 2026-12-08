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

// 修复前每收到一次日志通知就推送一次 snapshot，多个 Agent 并行写日志时前端每秒要重新请求十几次详情。
// 修复后同一条推送连接每秒最多推送一次，期间到达的通知合并到下一次推送，最后一批日志不会漏推。
func TestExecutionLogStreamThrottlesSnapshotBursts(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("stop stream")
	events := make(chan struct{}, 1)
	server.BindHandler("GET:/stream", func(r *ghttp.Request) {
		_ = serveExecutionLogStream(r.GetCtx(), r, events, 2500*time.Millisecond, func(context.Context) error { return stop })
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	go func() {
		deadline := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(deadline) {
			select {
			case events <- struct{}{}:
			default:
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	client := http.Client{Timeout: 10 * time.Second}
	response, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/stream", server.GetListenedPort()))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	// 初始一次；1.5 秒的通知风暴在约 1 秒、2 秒处各合并成一次；2.5 秒心跳复核失败后结束。
	if count := strings.Count(string(body), "event: snapshot"); count < 2 || count > 4 {
		t.Fatalf("a 1.5s notification burst produced %d snapshots, want 2..4", count)
	}
}
