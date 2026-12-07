package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	agentlogging "vogo-agent-client/logging"
	wsprotocol "vogo-agent-client/protocol"
	"vogo-agent-client/transport"
	"vogo-task-agent/internal/config"
	"vogo-task-agent/internal/profiling"
	"vogo-task-agent/internal/protocol"
)

type Client struct {
	transport        *transport.Client
	commands         chan protocol.Command
	logger           agentlogging.Logger
	start            sync.Once
	nextRenewalDelay func(time.Time) (time.Duration, error)
	renewCredentials func(context.Context) error
	reconnect        func()
	renewalRetry     time.Duration
}

const (
	messageReportRegister          = "report.register"
	messageReportHeartbeat         = "report.heartbeat"
	messageTaskPoll                = "task.poll"
	messageReportStart             = "report.start"
	messageReportRenew             = "report.renew"
	messageLogAppend               = "log.append"
	messageReportComplete          = "report.complete"
	messageControlAck              = "control.command.ack"
	messageControlCommand          = "control.command"
	messageConfigGet               = "config.get"
	messageDiagnosticReport        = "diagnostic.report"
	messageProfileChunk            = "diagnostic.profile.chunk"
	messageProfileResult           = "diagnostic.profile.result"
	credentialRenewalCheckInterval = time.Hour
	maximumCredentialRenewalRetry  = 5 * time.Minute
)

func New(cfg config.ServerConfig, tenantID, environment, machineID, agentID string, loggers ...agentlogging.Logger) (*Client, error) {
	tlsConfig, err := buildTLSConfig(cfg.TLS)
	if err != nil {
		return nil, err
	}
	reloadCertificate := tlsConfig.GetClientCertificate
	tlsConfig.GetClientCertificate = func(info *tls.CertificateRequestInfo) (*tls.Certificate, error) {
		certificate, loadErr := reloadCertificate(info)
		if loadErr != nil {
			return nil, loadErr
		}
		if len(certificate.Certificate) == 0 {
			return nil, errors.New("reloaded TLS client certificate chain is empty")
		}
		leaf, parseErr := x509.ParseCertificate(certificate.Certificate[0])
		if parseErr != nil {
			return nil, fmt.Errorf("parse reloaded TLS client certificate: %w", parseErr)
		}
		if identityErr := validateCertificateIdentity(leaf, tenantID, environment, machineID, agentID); identityErr != nil {
			return nil, identityErr
		}
		return certificate, nil
	}
	logger := agentlogging.Default()
	if len(loggers) > 0 && loggers[0] != nil {
		logger = loggers[0]
	}
	connection, err := transport.New(transport.Config{
		URL:             cfg.URL,
		TenantID:        tenantID,
		Environment:     environment,
		MachineID:       machineID,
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
		Logger:          logger,
	})
	if err != nil {
		return nil, err
	}
	retry := cfg.ReconnectMin
	if retry < 5*time.Second {
		retry = 5 * time.Second
	}
	client := &Client{
		transport: connection, commands: make(chan protocol.Command, protocol.MaxControlCommands), logger: logger,
		renewalRetry: retry, reconnect: connection.Reconnect,
	}
	client.nextRenewalDelay = func(now time.Time) (time.Duration, error) {
		return nextCredentialRenewalDelay(cfg.TLS, now)
	}
	client.renewCredentials = func(ctx context.Context) error {
		return EnsureCredentials(ctx, cfg, tenantID, environment, machineID, agentID)
	}
	return client, nil
}

func (c *Client) Start(ctx context.Context) {
	c.start.Do(func() {
		c.transport.Start(ctx)
		go c.mapCommands(ctx)
		go c.credentialRenewalLoop(ctx)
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
			command := c.decodeControlEnvelope(envelope)
			select {
			case c.commands <- command:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (c *Client) decodeControlEnvelope(envelope wsprotocol.Envelope) protocol.Command {
	commandID := strings.TrimSpace(envelope.ID)
	var identity struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(envelope.Payload, &identity); err == nil && strings.TrimSpace(identity.ID) != "" {
		commandID = strings.TrimSpace(identity.ID)
	}
	failure := func(message string, err error) protocol.Command {
		c.logger.Error(message, "envelopeId", logIdentifier(envelope.ID), "messageType", envelope.Type, "error", err)
		return protocol.Command{ID: commandID, ValidationError: "invalid control command"}
	}
	if envelope.Type != messageControlCommand {
		return failure("reject unexpected control message", fmt.Errorf("unexpected control message type %q", envelope.Type))
	}
	var command protocol.Command
	if err := decodeStrict(envelope.Payload, &command); err != nil {
		return failure("decode control command failed", err)
	}
	if strings.TrimSpace(command.ID) == "" || strings.TrimSpace(command.Type) == "" {
		return failure("validate control command failed", errors.New("control command id and type are required"))
	}
	if command.Type == protocol.CommandCancel && strings.TrimSpace(command.AttemptID) == "" {
		return failure("validate control command failed", errors.New("cancel command attempt id is required"))
	}
	if command.Type == protocol.CommandProfile {
		if err := profiling.ValidateRequest(command.ProfileTypes, command.Seconds); err != nil {
			return failure("validate control command failed", err)
		}
	}
	return command
}

func (c *Client) credentialRenewalLoop(ctx context.Context) {
	if c.nextRenewalDelay == nil || c.renewCredentials == nil || c.reconnect == nil {
		return
	}
	retry := c.renewalRetry
	if retry <= 0 {
		retry = 5 * time.Second
	}
	for ctx.Err() == nil {
		delay, err := c.nextRenewalDelay(time.Now().UTC())
		if err != nil {
			c.logger.Error("inspect Agent certificate renewal deadline failed", "error", err)
			if !waitContext(ctx, retry) {
				return
			}
			retry = nextCredentialRenewalRetry(retry)
			continue
		}
		if delay > credentialRenewalCheckInterval {
			if !waitContext(ctx, credentialRenewalCheckInterval) {
				return
			}
			continue
		}
		if delay > 0 && !waitContext(ctx, delay) {
			return
		}
		if err = c.renewCredentials(ctx); err != nil {
			c.logger.Error("renew Agent certificate failed", "error", err)
			if !waitContext(ctx, retry) {
				return
			}
			retry = nextCredentialRenewalRetry(retry)
			continue
		}
		retry = c.renewalRetry
		c.logger.Info("Agent certificate renewed; reconnecting purpose channels")
		c.reconnect()
	}
}

func nextCredentialRenewalRetry(current time.Duration) time.Duration {
	if current <= 0 {
		return 5 * time.Second
	}
	next := current * 2
	if next > maximumCredentialRenewalRetry {
		return maximumCredentialRenewalRetry
	}
	return next
}

func waitContext(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func logIdentifier(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 128 {
		return value[:128] + "..."
	}
	return value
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

// UploadProfileChunk 回传剖析文件的一片。
func (c *Client) UploadProfileChunk(ctx context.Context, chunk protocol.DiagnosticProfileChunk) error {
	return c.transport.Call(ctx, wsprotocol.ChannelDiagnostic, messageProfileChunk, chunk, nil)
}

// ReportProfileResult 报告一次采集的结果。
func (c *Client) ReportProfileResult(ctx context.Context, result protocol.DiagnosticProfileResult) error {
	return c.transport.Call(ctx, wsprotocol.ChannelDiagnostic, messageProfileResult, result, nil)
}

func (c *Client) TransportStats() protocol.TransportStats {
	stats := c.transport.Stats()
	return protocol.TransportStats{
		ReconnectCount: stats.ReconnectCount, WebsocketRTTMs: stats.WebsocketRTTMs,
		QueueDepth: stats.QueueDepth + len(c.commands),
	}
}

func buildTLSConfig(cfg config.TLSConfig) (*tls.Config, error) {
	if len(cfg.CAPEM) == 0 || strings.TrimSpace(cfg.CertFile) == "" || strings.TrimSpace(cfg.KeyFile) == "" {
		return nil, errors.New("embedded Server CA, certFile and keyFile are required for mTLS")
	}
	result, err := buildServerTLSConfig(cfg)
	if err != nil {
		return nil, err
	}
	certificate, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return nil, fmt.Errorf("load TLS client certificate: %w", err)
	}
	result.Certificates = []tls.Certificate{certificate}
	result.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		rotated, loadErr := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
		if loadErr != nil {
			return nil, fmt.Errorf("reload TLS client certificate: %w", loadErr)
		}
		return &rotated, nil
	}
	return result, nil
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
