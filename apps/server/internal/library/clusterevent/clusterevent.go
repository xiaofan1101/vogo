// Package clusterevent 在 Server 节点之间发通知（Redis 发布订阅），例如「立即断开某个 Agent」「某次执行有新日志」。
//
// 发布订阅不保证送达：订阅端正在重连、Redis 故障时消息会丢。只用来让本该在别的节点上发生的事更快发生，
// 使用方必须另有兜底（如 Agent 网关心跳时复核鉴权、日志页手动刷新），不能用它传递不能丢的数据。
package clusterevent

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/safelog"
	"vogo/utility/snowflake"
)

const (
	// reconnectMinDelay、reconnectMaxDelay 是订阅断开后重连的等待时间，失败一次翻倍。
	reconnectMinDelay = time.Second
	reconnectMaxDelay = 30 * time.Second
)

var errRedisUnavailable = errors.New("clusterevent: redis is not configured")

// Envelope 是一条通知：Origin 是发出它的 Server 节点号，订阅端据此跳过自己发的（发出前已在本节点处理过）。
type Envelope struct {
	Origin  int64           `json:"origin"`
	Payload json.RawMessage `json:"payload"`
}

func defaultRedis() (client *gredis.Redis, err error) {
	defer func() {
		if recover() != nil {
			client, err = nil, errRedisUnavailable
		}
	}()
	return g.Redis(), nil
}

// Publish 把 payload 发给订阅了 channel 的全部 Server 节点（包括本节点，订阅端会跳过）。
func Publish(ctx context.Context, channel string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	message, err := json.Marshal(Envelope{Origin: snowflake.NodeID(), Payload: body})
	if err != nil {
		return err
	}
	client, err := defaultRedis()
	if err != nil {
		return err
	}
	_, err = client.Publish(ctx, channel, string(message))
	return err
}

// Subscribe 订阅 channel，直到 ctx 结束：其他节点发来的通知依次交给 handle（本节点自己发的跳过）；
// 连接断开后按 1～30 秒的退避重连。连续失败只在第一次和恢复时记日志。应在单独的 goroutine 里调用。
func Subscribe(ctx context.Context, channel string, handle func(ctx context.Context, payload json.RawMessage)) {
	delay := reconnectMinDelay
	failing := false
	for ctx.Err() == nil {
		err := receive(ctx, channel, handle, func() {
			delay = reconnectMinDelay
			if failing {
				failing = false
				g.Log().Infof(ctx, "节点间通知已重新订阅 channel=%s", channel)
			}
		})
		if ctx.Err() != nil {
			return
		}
		if !failing {
			failing = true
			g.Log().Warningf(ctx, "节点间通知订阅中断，稍后重连 channel=%s error=%s", channel, safelog.DiagnosticError(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, reconnectMaxDelay)
	}
}

// receive 订阅一次并收消息，直到连接出错；订阅成功时调用 subscribed。
func receive(ctx context.Context, channel string, handle func(context.Context, json.RawMessage), subscribed func()) error {
	client, err := defaultRedis()
	if err != nil {
		return err
	}
	conn, _, err := client.Subscribe(ctx, channel)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	subscribed()
	self := snowflake.NodeID()
	for {
		message, err := conn.ReceiveMessage(ctx)
		if err != nil {
			return err
		}
		var envelope Envelope
		if json.Unmarshal([]byte(message.Payload), &envelope) != nil {
			g.Log().Warningf(ctx, "节点间通知格式不正确，已忽略 channel=%s", channel)
			continue
		}
		if envelope.Origin == self {
			continue
		}
		handle(ctx, envelope.Payload)
	}
}
