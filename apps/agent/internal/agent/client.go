package agent

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"vogo-agent/internal/protocol"
)

type Client struct {
	config Config
	dialer *websocket.Dialer
}

func NewClient(config Config) *Client {
	return &Client{
		config: config,
		dialer: websocket.DefaultDialer,
	}
}

func (c *Client) Run(ctx context.Context) error {
	header := http.Header{}
	header.Set("X-Agent-Token", c.config.Token)
	conn, _, err := c.dialer.DialContext(ctx, c.config.ServerURL, header)
	if err != nil {
		return fmt.Errorf("连接 rule server 失败: %w", err)
	}
	defer conn.Close()

	slots := protocol.SlotStatus{Total: c.config.Slots, Available: c.config.Slots}
	if err := conn.WriteJSON(protocol.NewHelloEnvelope(
		c.config.AgentId,
		c.config.Hostname,
		c.config.Capabilities,
		slots,
		Version,
	)); err != nil {
		return fmt.Errorf("发送 agent hello 失败: %w", err)
	}

	readErr := make(chan error, 1)
	go func() {
		for {
			var envelope protocol.Envelope
			if err := conn.ReadJSON(&envelope); err != nil {
				readErr <- err
				return
			}
		}
	}()

	heartbeatTicker := time.NewTicker(10 * time.Second)
	defer heartbeatTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-readErr:
			return fmt.Errorf("读取 server 消息失败: %w", err)
		case <-heartbeatTicker.C:
			if err := conn.WriteJSON(protocol.NewHeartbeatEnvelope(
				c.config.AgentId,
				slots,
				protocol.RuntimeMetrics{},
				time.Now(),
			)); err != nil {
				return fmt.Errorf("发送 agent heartbeat 失败: %w", err)
			}
		}
	}
}
