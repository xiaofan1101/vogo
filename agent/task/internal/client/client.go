// Package client 在公共的网关连接上加 Task Agent 自己的消息：注册、心跳、领任务、续租、日志和完成。
package client

import (
	"context"

	clientconfig "vogo-agent-client/config"
	"vogo-agent-client/gateway"
	"vogo-agent-client/identity"
	"vogo-agent-client/logging"
	wsprotocol "vogo-agent-client/protocol"
	"vogo-task-agent/internal/protocol"
)

const (
	messageReportRegister  = "report.register"
	messageReportHeartbeat = "report.heartbeat"
	messageTaskPoll        = "task.poll"
	messageReportStart     = "report.start"
	messageReportRenew     = "report.renew"
	messageLogAppend       = "log.append"
	messageReportComplete  = "report.complete"
)

type Client struct {
	*gateway.Client
}

func New(cfg clientconfig.ServerConfig, agent identity.Agent, logger logging.Logger) (*Client, error) {
	connection, err := gateway.New(cfg, agent, logger)
	if err != nil {
		return nil, err
	}
	return &Client{Client: connection}, nil
}

func (c *Client) Register(ctx context.Context, request protocol.RegisterRequest) (protocol.RegisterResponse, error) {
	var response protocol.RegisterResponse
	err := c.Call(ctx, wsprotocol.ChannelReport, messageReportRegister, request, &response)
	return response, err
}

func (c *Client) Heartbeat(ctx context.Context, request protocol.HeartbeatRequest) (protocol.HeartbeatResponse, error) {
	var response protocol.HeartbeatResponse
	err := c.Call(ctx, wsprotocol.ChannelReport, messageReportHeartbeat, request, &response)
	return response, err
}

func (c *Client) Pull(ctx context.Context, request protocol.PullRequest) (protocol.PullResponse, error) {
	var response protocol.PullResponse
	err := c.Call(ctx, wsprotocol.ChannelTask, messageTaskPoll, request, &response)
	return response, err
}

func (c *Client) StartTask(ctx context.Context, request protocol.StartRequest) error {
	return c.Call(ctx, wsprotocol.ChannelReport, messageReportStart, request, nil)
}

func (c *Client) Renew(ctx context.Context, request protocol.RenewRequest) (protocol.RenewResponse, error) {
	var response protocol.RenewResponse
	err := c.Call(ctx, wsprotocol.ChannelReport, messageReportRenew, request, &response)
	return response, err
}

func (c *Client) UploadLogs(ctx context.Context, request protocol.LogsRequest) error {
	return c.Call(ctx, wsprotocol.ChannelLog, messageLogAppend, request, nil)
}

func (c *Client) Complete(ctx context.Context, request protocol.CompleteRequest) error {
	return c.Call(ctx, wsprotocol.ChannelReport, messageReportComplete, request, nil)
}
