package attachment

import (
	"errors"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
)

// 打包下载的写出截止时间要落到 GoFrame 响应下面的连接上：客户端不读时，写入在截止时间后失败，
// 处理函数随即返回并释放打包名额。
func TestResponseWriteDeadlineStopsSlowReaders(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	server.BindHandler("GET:/archive", func(r *ghttp.Request) {
		if err := setResponseWriteDeadline(r, time.Now().Add(200*time.Millisecond)); err != nil {
			result <- err
			return
		}
		chunk := make([]byte, 1<<20)
		writer := r.Response.RawWriter()
		for range 1024 {
			if _, err := writer.Write(chunk); err != nil {
				result <- err
				return
			}
		}
		result <- nil
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", server.GetListenedPort()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := fmt.Fprint(conn, "GET /archive HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("writes to a client that stopped reading must fail at the deadline, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a slow reader kept the response open past the write deadline")
	}
}
