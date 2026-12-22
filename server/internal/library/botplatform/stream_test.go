package botplatform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func streamFrame(kind, topic, id string, data any) map[string]any {
	raw, _ := json.Marshal(data)
	return map[string]any{"specVersion": "1.0", "type": kind, "headers": map[string]string{"topic": topic, "messageId": id, "contentType": "application/json"}, "data": string(raw)}
}

func robotText(conversationType, conversation, title, sender, text string) map[string]any {
	return map[string]any{"conversationType": conversationType, "conversationId": conversation, "conversationTitle": title, "senderNick": sender, "msgtype": "text", "text": map[string]string{"content": text}}
}

// streamClient 返回连到本机模拟 Stream 服务的客户端；frames 依次推给客户端，acks 收集客户端的应答。
func streamClient(t *testing.T, frames []map[string]any, acks chan<- map[string]any) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("ticket") != "ticket-1" {
			t.Errorf("unexpected ticket %q", r.URL.Query().Get("ticket"))
		}
		connection, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer connection.Close()
		for _, frame := range frames {
			if connection.WriteJSON(frame) != nil {
				return
			}
			var ack map[string]any
			if connection.ReadJSON(&ack) != nil {
				return
			}
			if acks != nil {
				acks <- ack
			}
		}
		_, _, _ = connection.ReadMessage()
	}))
	t.Cleanup(server.Close)
	fake := &fakePlatform{t: t, replies: map[string][]reply{
		"api.dingtalk.com/v1.0/gateway/connections/open": {{code: 200, body: `{"endpoint":"wss://wss-open-connection.dingtalk.com:443/connect","ticket":"ticket-1"}`}},
	}}
	client := fake.client()
	client.dialStream = func(ctx context.Context, _ string) (*websocket.Conn, error) {
		connection, _, err := websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(server.URL, "http")+"/connect?ticket=ticket-1", nil)
		return connection, err
	}
	return client
}

func TestWaitForGroupCode(t *testing.T) {
	config := appCases()[DingTalk].config
	acks := make(chan map[string]any, 10)
	client := streamClient(t, []map[string]any{
		streamFrame("SYSTEM", "ping", "m0", map[string]string{"opaque": "o-1"}),
		streamFrame("CALLBACK", dingTalkRobotTopic, "m1", robotText("2", "cid-other", "别的群", "李四", " 654321 ")),
		streamFrame("CALLBACK", dingTalkRobotTopic, "m2", robotText("1", "cid-private", "", "王五", "123456")),
		streamFrame("CALLBACK", dingTalkRobotTopic, "m3", robotText("2", "cid-1", "运维群", "张三", " 123456\n")),
	}, acks)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	connected := false
	bound, err := client.WaitForGroupCode(ctx, config, "123456", func() { connected = true })
	if err != nil || bound.ID != "cid-1" || bound.Name != "运维群" || bound.Sender != "张三" || !connected {
		t.Fatalf("%+v connected=%v err=%v", bound, connected, err)
	}
	if ping := <-acks; !strings.Contains(ping["data"].(string), "o-1") || ping["headers"].(map[string]any)["messageId"] != "m0" {
		t.Fatalf("ping was not echoed: %+v", ping)
	}
}

func TestWaitForGroupCodeStopsWithTheContext(t *testing.T) {
	client := streamClient(t, nil, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := client.WaitForGroupCode(ctx, appCases()[DingTalk].config, "123456", func() {}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if time.Since(started) > 3*time.Second {
		t.Fatal("did not stop when the context ended")
	}
}

func TestStreamEndpointMustBeDingTalk(t *testing.T) {
	for endpoint, want := range map[string]bool{
		"wss://wss-open-connection.dingtalk.com:443/connect": true, "wss://dingtalk.com.evil.example/connect": false,
		"ws://wss-open-connection.dingtalk.com/connect": false, "wss://evildingtalk.com/connect": false, "wss://a@x.dingtalk.com/connect": false,
	} {
		if _, err := streamAddress(endpoint, "t"); (err == nil) != want {
			t.Errorf("%s: %v", endpoint, err)
		}
	}
}
