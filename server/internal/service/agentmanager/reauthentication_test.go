package agentmanager

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	agentmodel "vogo/internal/model/agentmanager"
)

// reauthProvider 的复核结果可以随时换：nil 是通过，其他是失败原因。
type reauthProvider struct {
	fakeProvider
	result atomic.Pointer[error]
}

func (p *reauthProvider) set(err error) { p.result.Store(&err) }

func (p *reauthProvider) Reauthenticate(context.Context, agentmodel.Identity) error {
	if err := p.result.Load(); err != nil {
		return *err
	}
	return nil
}

var errAgentDatabaseDown = errors.New("dial tcp: connection refused")

// dialReauthConnection 建一条真实的 WebSocket 连接，Server 端跑读写循环，返回 Agent 端的连接。
func dialReauthConnection(t *testing.T, provider Provider) *websocket.Conn {
	t.Helper()
	service := New()
	service.certificateStateVerifier = func(context.Context, agentmodel.Identity) error { return nil }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		socket, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		identity := agentmodel.Identity{TenantId: "tenant-a", AgentType: agentmodel.AgentTypeTask, AgentId: "agent-a"}
		current := newConnection(socket, identity, agentmodel.ChannelReport, "report-a", r.RemoteAddr, 4)
		go service.writeLoop(current, provider, connectionTimeouts{read: 5 * time.Second, write: time.Second, ping: 20 * time.Millisecond})
		service.readLoop(r.Context(), current, provider)
		current.close()
	}))
	t.Cleanup(server.Close)
	client, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if err := client.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return client
}

// 数据库暂时连不上时心跳照发、连接不断；凭证确实失效时才断。
// 修复前任何复核错误都断开连接，数据库抖一下全部 Agent 一起掉线。
func TestPingKeepsTheConnectionThroughAnInternalReauthenticationError(t *testing.T) {
	provider := &reauthProvider{}
	provider.set(errAgentDatabaseDown)
	client := dialReauthConnection(t, provider)
	pings := 0
	client.SetPingHandler(func(string) error {
		if pings++; pings == 3 {
			provider.set(publicAuthError("agent.credential_invalidated"))
		}
		return nil
	})

	_, _, err := client.ReadMessage()

	if pings < 3 {
		t.Fatalf("pings must go on while the database is down, got %d before %v", pings, err)
	}
	if err == nil || strings.Contains(err.Error(), "timeout") {
		t.Fatalf("a revoked credential must close the connection, got %v", err)
	}
}

// 复核出内部错误时，这条消息不处理、回报错，连接留着；恢复后同一条连接接着用；凭证失效后断开。
func TestMessageIsRefusedButTheConnectionStaysOnAnInternalReauthenticationError(t *testing.T) {
	provider := &reauthProvider{}
	provider.set(errAgentDatabaseDown)
	client := dialReauthConnection(t, provider)
	send := func(id string) agentmodel.Envelope {
		t.Helper()
		if err := client.WriteJSON(agentmodel.Envelope{ID: id, Type: agentmodel.MessageHeartbeat, Payload: []byte(`{}`)}); err != nil {
			t.Fatal(err)
		}
		var response agentmodel.Envelope
		if err := client.ReadJSON(&response); err != nil {
			t.Fatalf("message %s got no response: %v", id, err)
		}
		return response
	}

	if response := send("during-outage"); response.Error == nil || strings.Contains(string(response.Error.Message), "refused") {
		t.Fatalf("a message that cannot be authenticated must be refused without leaking the cause, got %+v", response.Error)
	}
	provider.set(nil)
	if response := send("after-recovery"); response.Error != nil {
		t.Fatalf("the same connection must work again after the outage, got %+v", response.Error)
	}

	provider.set(publicAuthError("agent.credential_invalidated"))
	_ = client.WriteJSON(agentmodel.Envelope{ID: "revoked", Type: agentmodel.MessageHeartbeat, Payload: []byte(`{}`)})
	for {
		var response agentmodel.Envelope
		if err := client.ReadJSON(&response); err != nil {
			if strings.Contains(err.Error(), "timeout") {
				t.Fatal("a revoked credential must close the connection")
			}
			return
		}
		if response.Error == nil {
			t.Fatalf("a revoked Agent must not get its message handled, got %+v", response)
		}
	}
}
