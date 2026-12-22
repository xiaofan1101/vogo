package clusterevent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

// 真实 Redis 上：其他节点发来的通知交给处理函数，本节点自己发的跳过，格式不对的忽略。
func TestSubscribeDeliversOtherNodesEventsOnRedis(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires the Redis integration service")
	}
	channel := fmt.Sprintf("vogo:test:clusterevent:%d", snowflake.GenID())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	received := make(chan string, 4)
	go Subscribe(ctx, channel, func(_ context.Context, payload json.RawMessage) { received <- string(payload) })

	publish := func(raw string) {
		t.Helper()
		if _, err := g.Redis().Publish(context.Background(), channel, raw); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		// 订阅在另一个 goroutine 里建立，先等到对方能收到再发正式的通知。
		publish(fmt.Sprintf(`{"origin":%d,"payload":"ready"}`, snowflake.NodeID()+1))
		select {
		case <-received:
		case <-time.After(100 * time.Millisecond):
			if time.Now().After(deadline) {
				t.Fatal("the subscription was not established")
			}
			continue
		}
		break
	}
	if err := Publish(context.Background(), channel, "from-self"); err != nil {
		t.Fatal(err)
	}
	publish("not-json")
	publish(fmt.Sprintf(`{"origin":%d,"payload":{"agentId":"agent-a"}}`, snowflake.NodeID()+1))
	select {
	case payload := <-received:
		if payload != `{"agentId":"agent-a"}` {
			t.Fatalf("expected only the other node's event, got %s", payload)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the other node's event was not delivered")
	}
}
