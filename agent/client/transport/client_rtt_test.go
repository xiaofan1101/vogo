package transport

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	wsprotocol "vogo-agent-client/protocol"
)

const (
	pollMessage     = "task.poll"
	longPollMessage = "task.long_poll"
)

// The gateway handles one message at a time per connection, so a Ping that
// arrives during a task long poll is only answered once the poll returns.
func TestStatsRTTExcludesTaskLongPollWait(t *testing.T) {
	const (
		pingInterval = 300 * time.Millisecond
		pollWait     = 550 * time.Millisecond
		maxRTT       = 150 * time.Millisecond
	)
	client := startHeartbeatClient(t, pingInterval, 5*time.Second, func(connection *websocket.Conn, _ wsprotocol.Channel) {
		serveSerially(connection, pollWait)
	})

	callTask(t, client, longPollMessage)
	// The gateway reads the delayed Ping before this request, so its Pong has
	// already been processed when the response arrives.
	callTask(t, client, pollMessage)

	if rtt := waitForRTT(t, client, 0); rtt >= maxRTT {
		t.Fatalf("rtt=%s includes the task long poll wait, want below %s", rtt, maxRTT)
	}
}

func TestStatsRTTReportsSlowConnection(t *testing.T) {
	const pingInterval = 200 * time.Millisecond
	for name, latency := range map[string]time.Duration{
		"latency below the ping interval": 120 * time.Millisecond,
		"latency above the ping interval": 500 * time.Millisecond,
	} {
		t.Run(name, func(t *testing.T) {
			client := startHeartbeatClient(t, pingInterval, 5*time.Second, func(connection *websocket.Conn, _ wsprotocol.Channel) {
				connection.SetPingHandler(func(payload string) error {
					time.AfterFunc(latency, func() {
						_ = connection.WriteControl(websocket.PongMessage, []byte(payload), time.Now().Add(time.Second))
					})
					return nil
				})
				serveSerially(connection, 0)
			})

			waitForRTT(t, client, latency)
		})
	}
}

func TestPongTimeoutAppliesToEveryChannel(t *testing.T) {
	const (
		pingInterval = 50 * time.Millisecond
		pongTimeout  = 500 * time.Millisecond
	)

	t.Run("answered pings keep every channel connected", func(t *testing.T) {
		client := startHeartbeatClient(t, pingInterval, pongTimeout, func(connection *websocket.Conn, _ wsprotocol.Channel) {
			serveSerially(connection, 0)
		})

		time.Sleep(3 * pongTimeout)

		if count := client.Stats().ReconnectCount; count != 0 {
			t.Fatalf("reconnect count=%d want=0 while pings are answered", count)
		}
	})

	for _, channel := range wsprotocol.Channels {
		t.Run("unanswered pings reconnect "+string(channel), func(t *testing.T) {
			t.Parallel()
			client := startHeartbeatClient(t, pingInterval, pongTimeout, func(connection *websocket.Conn, current wsprotocol.Channel) {
				if current == channel {
					connection.SetPingHandler(func(string) error { return nil })
				}
				serveSerially(connection, 0)
			})

			deadline := time.Now().Add(10 * pongTimeout)
			for client.Stats().ReconnectCount == 0 {
				if time.Now().After(deadline) {
					t.Fatalf("channel %s did not reconnect after missing pongs", channel)
				}
				time.Sleep(5 * time.Millisecond)
			}
		})
	}
}

// serveSerially answers requests like the gateway read loop: the next frame,
// Ping included, is not read before the current request is finished.
func serveSerially(connection *websocket.Conn, longPollWait time.Duration) {
	for {
		var envelope wsprotocol.Envelope
		if err := connection.ReadJSON(&envelope); err != nil {
			return
		}
		if envelope.Type == longPollMessage {
			time.Sleep(longPollWait)
		}
		if err := connection.WriteJSON(wsprotocol.Envelope{
			ID: envelope.ID, Type: envelope.Type + responseSuffix, Payload: json.RawMessage(`{}`),
		}); err != nil {
			return
		}
	}
}

func startHeartbeatClient(t *testing.T, pingInterval, pongTimeout time.Duration, serve func(*websocket.Conn, wsprotocol.Channel)) *Client {
	t.Helper()
	pki := newTestPKI(t)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		connection, err := upgrader.Upgrade(response, request, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		serve(connection, wsprotocol.Channel(strings.TrimPrefix(request.URL.Path, "/api/v1/agent/ws/")))
	}))
	server.TLS = &tls.Config{
		Certificates: []tls.Certificate{pki.serverCertificate}, ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs: pki.caPool, MinVersion: tls.VersionTLS13,
	}
	server.StartTLS()
	t.Cleanup(server.Close)
	client, err := New(Config{
		URL: "wss" + strings.TrimPrefix(server.URL, "https"), TenantID: "tenant-a", Environment: "default",
		MachineID: "machine-a", AgentID: "agent-a", AgentType: "task", ProtocolVersion: wsprotocol.Version,
		Token: func() (string, error) { return "secret", nil },
		TLSConfig: &tls.Config{
			RootCAs: pki.caPool, Certificates: []tls.Certificate{pki.clientCertificate}, ServerName: "localhost", MinVersion: tls.VersionTLS13,
		},
		ReconnectMin: 10 * time.Millisecond, ReconnectMax: 50 * time.Millisecond,
		PingInterval: pingInterval, PongTimeout: pongTimeout,
		Logger: &testLogger{}, Jitter: func(delay time.Duration) time.Duration { return delay },
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	client.Start(ctx)
	return client
}

func callTask(t *testing.T, client *Client, messageType string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Call(ctx, wsprotocol.ChannelTask, messageType, struct{}{}, nil); err != nil {
		t.Fatalf("call %s: %v", messageType, err)
	}
}

// waitForRTT returns the first reported RTT that is at least minimum.
func waitForRTT(t *testing.T, client *Client, minimum time.Duration) time.Duration {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var last *int64
	for time.Now().Before(deadline) {
		if last = client.Stats().WebsocketRTTMs; last != nil {
			if rtt := time.Duration(*last) * time.Millisecond; rtt >= minimum {
				return rtt
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	if last == nil {
		t.Fatal("rtt was never reported")
	}
	t.Fatalf("rtt=%dms never reached %s", *last, minimum)
	return 0
}
