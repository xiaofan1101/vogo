package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	wsprotocol "vogo-agent-client/protocol"
	"vogo-agent-client/transport"
	"vogo-task-agent/internal/config"
	"vogo-task-agent/internal/protocol"
)

type Client struct {
	transport *transport.Client
	commands  chan protocol.Command
	start     sync.Once
}

const (
	messageReportRegister   = "report.register"
	messageReportHeartbeat  = "report.heartbeat"
	messageTaskPoll         = "task.poll"
	messageReportStart      = "report.start"
	messageReportRenew      = "report.renew"
	messageLogAppend        = "log.append"
	messageReportComplete   = "report.complete"
	messageControlAck       = "control.command.ack"
	messageControlCommand   = "control.command"
	messageConfigGet        = "config.get"
	messageDiagnosticReport = "diagnostic.report"
)

func New(cfg config.ServerConfig, environment, agentID string) (*Client, error) {
	tlsConfig, err := buildTLSConfig(cfg.TLS)
	if err != nil {
		return nil, err
	}
	connection, err := transport.New(transport.Config{
		URL:             cfg.URL,
		Environment:     environment,
		AgentID:         agentID,
		AgentType:       "task",
		ProtocolVersion: protocol.Version,
		Token:           serverTokenProvider(cfg),
		TLSConfig:       tlsConfig,
		QueueSizes: map[wsprotocol.Channel]int{
			wsprotocol.ChannelControl: protocol.MaxControlCommands,
		},
		ReconnectMin:    cfg.ReconnectMin,
		ReconnectMax:    cfg.ReconnectMax,
		PingInterval:    cfg.PingInterval,
		PongTimeout:     cfg.PongTimeout,
		WriteTimeout:    cfg.WriteTimeout,
		MaxMessageBytes: cfg.MaxMessageBytes,
	})
	if err != nil {
		return nil, err
	}
	return &Client{transport: connection, commands: make(chan protocol.Command, protocol.MaxControlCommands)}, nil
}

func (c *Client) Start(ctx context.Context) {
	c.start.Do(func() {
		c.transport.Start(ctx)
		go c.mapCommands(ctx)
	})
}

func (c *Client) Commands() <-chan protocol.Command {
	return c.commands
}

func (c *Client) mapCommands(ctx context.Context) {
	defer close(c.commands)
	for {
		select {
		case <-ctx.Done():
			return
		case envelope := <-c.transport.Pushes(wsprotocol.ChannelControl):
			if envelope.Type != messageControlCommand {
				continue
			}
			var command protocol.Command
			if err := decodeStrict(envelope.Payload, &command); err != nil {
				continue
			}
			select {
			case c.commands <- command:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (c *Client) Register(ctx context.Context, request protocol.RegisterRequest) (protocol.RegisterResponse, error) {
	var response protocol.RegisterResponse
	err := c.transport.Call(ctx, wsprotocol.ChannelReport, messageReportRegister, request, &response)
	return response, err
}

func (c *Client) Heartbeat(ctx context.Context, request protocol.HeartbeatRequest) (protocol.HeartbeatResponse, error) {
	var response protocol.HeartbeatResponse
	err := c.transport.Call(ctx, wsprotocol.ChannelReport, messageReportHeartbeat, request, &response)
	return response, err
}

func (c *Client) Pull(ctx context.Context, request protocol.PullRequest) (protocol.PullResponse, error) {
	var response protocol.PullResponse
	err := c.transport.Call(ctx, wsprotocol.ChannelTask, messageTaskPoll, request, &response)
	return response, err
}

func (c *Client) StartTask(ctx context.Context, request protocol.StartRequest) error {
	return c.transport.Call(ctx, wsprotocol.ChannelReport, messageReportStart, request, nil)
}

func (c *Client) Renew(ctx context.Context, request protocol.RenewRequest) (protocol.RenewResponse, error) {
	var response protocol.RenewResponse
	err := c.transport.Call(ctx, wsprotocol.ChannelReport, messageReportRenew, request, &response)
	return response, err
}

func (c *Client) UploadLogs(ctx context.Context, request protocol.LogsRequest) error {
	return c.transport.Call(ctx, wsprotocol.ChannelLog, messageLogAppend, request, nil)
}

func (c *Client) Complete(ctx context.Context, request protocol.CompleteRequest) error {
	return c.transport.Call(ctx, wsprotocol.ChannelReport, messageReportComplete, request, nil)
}

func (c *Client) AckCommand(ctx context.Context, request protocol.CommandAckRequest) error {
	return c.transport.Call(ctx, wsprotocol.ChannelControl, messageControlAck, request, nil)
}

func (c *Client) GetConfiguration(ctx context.Context, request protocol.ConfigGetRequest) (protocol.ConfigGetResponse, error) {
	var response protocol.ConfigGetResponse
	err := c.transport.Call(ctx, wsprotocol.ChannelConfig, messageConfigGet, request, &response)
	return response, err
}

func (c *Client) ReportDiagnostic(ctx context.Context, report protocol.DiagnosticReport) error {
	return c.transport.Call(ctx, wsprotocol.ChannelDiagnostic, messageDiagnosticReport, report, nil)
}

func (c *Client) TransportStats() protocol.TransportStats {
	stats := c.transport.Stats()
	return protocol.TransportStats{ReconnectCount: stats.ReconnectCount, WebsocketRTTMs: stats.WebsocketRTTMs}
}

func buildTLSConfig(cfg config.TLSConfig) (*tls.Config, error) {
	if strings.TrimSpace(cfg.CAFile) == "" || strings.TrimSpace(cfg.CertFile) == "" || strings.TrimSpace(cfg.KeyFile) == "" {
		return nil, errors.New("mTLS caFile, certFile and keyFile are required")
	}
	raw, err := os.ReadFile(cfg.CAFile)
	if err != nil {
		return nil, fmt.Errorf("read TLS CA file: %w", err)
	}
	rootCAs := x509.NewCertPool()
	if !rootCAs.AppendCertsFromPEM(raw) {
		return nil, errors.New("TLS CA file contains no certificates")
	}
	certificate, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load TLS client certificate: %w", err)
	}
	return &tls.Config{
		MinVersion: tls.VersionTLS13, ServerName: strings.TrimSpace(cfg.ServerName),
		RootCAs: rootCAs, Certificates: []tls.Certificate{certificate},
	}, nil
}

func serverTokenProvider(cfg config.ServerConfig) func() (string, error) {
	inline := strings.TrimSpace(cfg.BearerToken)
	path := strings.TrimSpace(cfg.BearerTokenFile)
	return func() (string, error) {
		if path == "" {
			if inline == "" {
				return "", errors.New("bearer token is empty")
			}
			return inline, nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read bearer token file: %w", err)
		}
		token := strings.TrimSpace(string(raw))
		if token == "" {
			return "", errors.New("bearer token file is empty")
		}
		return token, nil
	}
}

func decodeStrict(raw []byte, target any) error {
	return transport.DecodeStrict(raw, target)
}
