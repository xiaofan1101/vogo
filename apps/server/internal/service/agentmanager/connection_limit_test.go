package agentmanager

import (
	"context"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	systemconfig "vogo/internal/service/system/config"
)

// useMaxConnections 把后台的最大连接数设为 limit，测试结束后恢复。
func useMaxConnections(t *testing.T, limit int) {
	t.Helper()
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(context.Background(), map[string]string{
		systemconfig.AgentMaxConnectionsKey: strconv.Itoa(limit),
	}))
}

// 最大连接数在后台改了以后不用重启：调大后排队的连接被接受；调小后已有连接不断开，新连接等连接数降到上限以下。
func TestMaxConnectionsFollowsPlatformSettingWithoutRestart(t *testing.T) {
	useMaxConnections(t, 1)
	base, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listener := newConnectionLimitListener(base, maxConnections)
	t.Cleanup(func() { _ = listener.Close() })
	accepted := make(chan net.Conn, 4)
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			accepted <- conn
		}
	}()
	dial := func() net.Conn {
		t.Helper()
		conn, dialErr := net.Dial("tcp", base.Addr().String())
		if dialErr != nil {
			t.Fatal(dialErr)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	waitAccepted := func(reason string) net.Conn {
		t.Helper()
		select {
		case conn := <-accepted:
			return conn
		case <-time.After(connectionLimitRecheckInterval + 2*time.Second):
			t.Fatalf("connection was not accepted: %s", reason)
			return nil
		}
	}
	expectQueued := func(reason string) {
		t.Helper()
		select {
		case <-accepted:
			t.Fatalf("connection was accepted beyond the limit: %s", reason)
		case <-time.After(200 * time.Millisecond):
		}
	}

	firstClient := dial()
	first := waitAccepted("first connection under the limit of 1")
	dial()
	expectQueued("second connection at the limit of 1")

	useMaxConnections(t, 2)
	second := waitAccepted("queued connection after raising the limit to 2")

	useMaxConnections(t, 1)
	dial()
	expectQueued("third connection after lowering the limit to 1 with 2 open")
	if _, err = firstClient.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err = first.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err = io.ReadFull(first, make([]byte, 1)); err != nil {
		t.Fatalf("lowering the limit must not drop open connections: %v", err)
	}

	_ = first.Close()
	expectQueued("one connection still open at the limit of 1")
	_ = second.Close()
	_ = waitAccepted("queued connection after open connections fell below the limit").Close()
}
