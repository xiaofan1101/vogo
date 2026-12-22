package transport

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"vogo-agent-client/logging"
	"vogo-agent-client/protocol"
)

const (
	defaultMaxMessageBytes = int64(4 * 1024 * 1024)
	defaultWriteTimeout    = 10 * time.Second
	// responseSuffix marks a response: its type is the request type plus this suffix.
	responseSuffix = ".result"
)

// IsResponseType reports whether messageType names a response. Call refuses to
// send a request whose type ends with the response suffix.
func IsResponseType(messageType string) bool {
	return strings.HasSuffix(messageType, responseSuffix)
}

type Config struct {
	URL             string
	TenantID        string
	Environment     string
	MachineID       string
	AgentID         string
	AgentType       string
	ProtocolVersion string
	Token           func() (string, error)
	TLSConfig       *tls.Config
	QueueSizes      map[protocol.Channel]int
	ReconnectMin    time.Duration
	ReconnectMax    time.Duration
	PingInterval    time.Duration
	PongTimeout     time.Duration
	WriteTimeout    time.Duration
	MaxMessageBytes int64
	Logger          logging.Logger
	Dialer          *websocket.Dialer
	Jitter          func(time.Duration) time.Duration
}

type Client struct {
	config          Config
	base            *url.URL
	states          map[protocol.Channel]*channelState
	start           sync.Once
	mu              sync.RWMutex
	active          bool
	reconnectCount  atomic.Uint64
	websocketRTTMs  atomic.Int64
	websocketRTTSet atomic.Bool
}

type channelState struct {
	channel   protocol.Channel
	outgoing  chan outbound
	cancel    chan string
	pushes    chan protocol.Envelope
	reconnect chan struct{}
	pending   atomic.Int64
	connected bool
}

type Stats struct {
	ReconnectCount int64
	WebsocketRTTMs *int64
	QueueDepth     int
}

type outbound struct {
	ctx      context.Context
	envelope protocol.Envelope
	result   chan callResult
}

type pendingCall struct {
	expectedType string
	result       chan callResult
	ctx          context.Context
}

type callResult struct {
	payload json.RawMessage
	err     error
}

type readResult struct {
	envelope protocol.Envelope
	err      error
}

type connectionError struct{ cause error }

var errReconnectRequested = errors.New("websocket reconnect requested")

func (e *connectionError) Error() string   { return fmt.Sprintf("websocket transport: %v", e.cause) }
func (e *connectionError) Unwrap() error   { return e.cause }
func (e *connectionError) Permanent() bool { return false }

func New(config Config) (*Client, error) {
	base, err := validateConfig(&config)
	if err != nil {
		return nil, err
	}
	client := &Client{config: config, base: base, states: make(map[protocol.Channel]*channelState, len(protocol.Channels))}
	for _, channel := range protocol.Channels {
		queueSize := config.QueueSizes[channel]
		if queueSize <= 0 {
			queueSize = defaultQueueSize(channel)
		}
		client.states[channel] = &channelState{
			channel: channel, outgoing: make(chan outbound, queueSize), cancel: make(chan string, queueSize),
			pushes: make(chan protocol.Envelope, queueSize), reconnect: make(chan struct{}, 1),
		}
	}
	return client, nil
}

func (c *Client) Start(ctx context.Context) {
	c.start.Do(func() {
		c.mu.Lock()
		c.active = true
		c.mu.Unlock()
		for _, channel := range protocol.Channels {
			state := c.states[channel]
			go state.run(ctx, c)
		}
	})
}

func (c *Client) Call(ctx context.Context, channel protocol.Channel, messageType string, input, output any) error {
	state := c.states[channel]
	if state == nil {
		return fmt.Errorf("unsupported websocket channel %q", channel)
	}
	c.mu.RLock()
	active := c.active
	c.mu.RUnlock()
	if !active {
		return errors.New("websocket client is not started")
	}
	messageType = strings.TrimSpace(messageType)
	if messageType == "" || IsResponseType(messageType) {
		return errors.New("websocket request type is invalid")
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return fmt.Errorf("encode websocket request: %w", err)
	}
	request := outbound{
		ctx: ctx, envelope: protocol.Envelope{ID: requestID(), Type: messageType, Payload: payload},
		result: make(chan callResult, 1),
	}
	select {
	case state.outgoing <- request:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case result := <-request.result:
		if result.err != nil {
			return result.err
		}
		if output == nil {
			return nil
		}
		if len(bytes.TrimSpace(result.payload)) == 0 || bytes.Equal(bytes.TrimSpace(result.payload), []byte("null")) {
			return errors.New("websocket response payload is empty")
		}
		if err := decodeStrict(result.payload, output); err != nil {
			return fmt.Errorf("decode websocket response: %w", err)
		}
		return nil
	case <-ctx.Done():
		select {
		case state.cancel <- request.envelope.ID:
		default:
		}
		return ctx.Err()
	}
}

func (c *Client) Pushes(channel protocol.Channel) <-chan protocol.Envelope {
	state := c.states[channel]
	if state == nil {
		return nil
	}
	return state.pushes
}

func (c *Client) Stats() Stats {
	queueDepth := 0
	for _, state := range c.states {
		queueDepth += len(state.outgoing) + len(state.cancel) + len(state.pushes) + int(state.pending.Load())
	}
	var websocketRTT *int64
	if c.websocketRTTSet.Load() {
		value := c.websocketRTTMs.Load()
		websocketRTT = &value
	}
	return Stats{ReconnectCount: int64(c.reconnectCount.Load()), WebsocketRTTMs: websocketRTT, QueueDepth: queueDepth}
}

// Reconnect closes every purpose-specific connection so the next TLS
// handshake reloads rotated credentials. Queued requests stay in their own
// channel queues and callers already in flight receive a retryable connection
// error; no Agent process restart is required.
func (c *Client) Reconnect() {
	for _, state := range c.states {
		select {
		case state.reconnect <- struct{}{}:
		default:
		}
	}
}

func (s *channelState) run(ctx context.Context, client *Client) {
	backoff := client.config.ReconnectMin
	for ctx.Err() == nil {
		connection, _, err := client.dial(ctx, s.channel)
		if err != nil {
			client.config.Logger.Warn("agent websocket connection failed", "channel", s.channel, "error", err)
			if !waitForReconnect(ctx, s.reconnect, client.config.Jitter(backoff)) {
				return
			}
			backoff = nextBackoff(backoff, client.config.ReconnectMax)
			continue
		}
		if s.connected {
			client.reconnectCount.Add(1)
		}
		s.connected = true
		backoff = client.config.ReconnectMin
		err = s.serve(ctx, connection, client)
		_ = connection.Close()
		if ctx.Err() == nil && err != nil && !errors.Is(err, errReconnectRequested) {
			client.config.Logger.Warn("agent websocket disconnected", "channel", s.channel, "error", err)
		}
	}
}

func (c *Client) dial(ctx context.Context, channel protocol.Channel) (*websocket.Conn, *http.Response, error) {
	target := *c.base
	target.Path = path.Join(strings.TrimRight(c.base.Path, "/"), "/api/v1/agent/ws", string(channel))
	target.RawPath = ""
	target.RawQuery = ""
	target.Fragment = ""
	token, err := c.config.Token()
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(token) == "" {
		return nil, nil, errors.New("bearer token is empty")
	}
	header := make(http.Header)
	header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	header.Set("X-Agent-Tenant-ID", c.config.TenantID)
	header.Set("X-Agent-ID", c.config.AgentID)
	header.Set("X-Agent-Machine-ID", c.config.MachineID)
	header.Set("X-Agent-Type", c.config.AgentType)
	header.Set("X-Agent-Environment", c.config.Environment)
	header.Set("X-Agent-Protocol-Version", c.config.ProtocolVersion)
	return c.config.Dialer.DialContext(ctx, target.String(), header)
}

func (s *channelState) serve(ctx context.Context, connection *websocket.Conn, client *Client) error {
	config := client.config
	connection.SetReadLimit(config.MaxMessageBytes)
	_ = connection.SetReadDeadline(time.Now().Add(config.PongTimeout))
	var pingSentAt atomic.Int64
	connection.SetPongHandler(func(string) error {
		if started := pingSentAt.Load(); started > 0 {
			rtt := time.Since(time.Unix(0, started)).Milliseconds()
			if rtt < 0 {
				rtt = 0
			}
			client.websocketRTTMs.Store(rtt)
			client.websocketRTTSet.Store(true)
		}
		return connection.SetReadDeadline(time.Now().Add(config.PongTimeout))
	})
	incoming := make(chan readResult, 1)
	readCtx, stopRead := context.WithCancel(ctx)
	defer stopRead()
	go readLoop(readCtx, connection, incoming)
	ticker := time.NewTicker(config.PingInterval)
	defer ticker.Stop()
	pending := make(map[string]pendingCall)
	defer func() {
		failPending(pending, &connectionError{cause: errors.New("connection closed")})
		s.pending.Store(0)
	}()
	for {
		outgoing := (<-chan outbound)(s.outgoing)
		if len(pending) >= cap(s.outgoing) {
			outgoing = nil
		}
		select {
		case <-ctx.Done():
			deadline := time.Now().Add(config.WriteTimeout)
			_ = connection.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "shutdown"), deadline)
			return ctx.Err()
		case <-s.reconnect:
			deadline := time.Now().Add(config.WriteTimeout)
			_ = connection.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseServiceRestart, "credential rotation"), deadline)
			return errReconnectRequested
		case id := <-s.cancel:
			delete(pending, id)
			s.pending.Store(int64(len(pending)))
		case request := <-outgoing:
			if err := request.ctx.Err(); err != nil {
				deliver(request.result, callResult{err: err})
				continue
			}
			if _, exists := pending[request.envelope.ID]; exists {
				deliver(request.result, callResult{err: errors.New("duplicate websocket request ID")})
				continue
			}
			_ = connection.SetWriteDeadline(time.Now().Add(config.WriteTimeout))
			if err := connection.WriteJSON(request.envelope); err != nil {
				deliver(request.result, callResult{err: &connectionError{cause: err}})
				return err
			}
			pending[request.envelope.ID] = pendingCall{
				expectedType: request.envelope.Type + responseSuffix, result: request.result, ctx: request.ctx,
			}
			s.pending.Store(int64(len(pending)))
		case result := <-incoming:
			if result.err != nil {
				return result.err
			}
			call, exists := pending[result.envelope.ID]
			if !exists {
				// A response can race a caller timeout. Response envelopes are never
				// server pushes, so discard the stale result instead of filling the
				// purpose channel's push queue.
				if IsResponseType(result.envelope.Type) {
					continue
				}
				select {
				case s.pushes <- result.envelope:
				case <-ctx.Done():
					return ctx.Err()
				}
				continue
			}
			delete(pending, result.envelope.ID)
			s.pending.Store(int64(len(pending)))
			if result.envelope.Type != call.expectedType {
				deliver(call.result, callResult{err: fmt.Errorf("unexpected websocket response type %q", result.envelope.Type)})
				continue
			}
			if result.envelope.Error != nil {
				deliver(call.result, callResult{err: result.envelope.Error})
				continue
			}
			deliver(call.result, callResult{payload: result.envelope.Payload})
		case <-ticker.C:
			for id, call := range pending {
				if call.ctx.Err() != nil {
					delete(pending, id)
				}
			}
			s.pending.Store(int64(len(pending)))
			deadline := time.Now().Add(config.WriteTimeout)
			pingSentAt.Store(time.Now().UnixNano())
			if err := connection.WriteControl(websocket.PingMessage, nil, deadline); err != nil {
				return err
			}
		}
	}
}

func readLoop(ctx context.Context, connection *websocket.Conn, output chan<- readResult) {
	for {
		messageType, reader, err := connection.NextReader()
		if err != nil {
			sendReadResult(ctx, output, readResult{err: err})
			return
		}
		if messageType != websocket.TextMessage {
			sendReadResult(ctx, output, readResult{err: errors.New("websocket server message must be text JSON")})
			return
		}
		var envelope protocol.Envelope
		decoder := json.NewDecoder(reader)
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&envelope); err == nil {
			var trailing any
			if trailingErr := decoder.Decode(&trailing); !errors.Is(trailingErr, io.EOF) {
				if trailingErr == nil {
					err = errors.New("websocket envelope contains trailing JSON")
				} else {
					err = trailingErr
				}
			}
		}
		if err != nil {
			sendReadResult(ctx, output, readResult{err: fmt.Errorf("decode websocket envelope: %w", err)})
			return
		}
		if strings.TrimSpace(envelope.ID) == "" || strings.TrimSpace(envelope.Type) == "" {
			sendReadResult(ctx, output, readResult{err: errors.New("websocket envelope identity is empty")})
			return
		}
		if !sendReadResult(ctx, output, readResult{envelope: envelope}) {
			return
		}
	}
}

func sendReadResult(ctx context.Context, output chan<- readResult, result readResult) bool {
	select {
	case output <- result:
		return true
	case <-ctx.Done():
		return false
	}
}

func validateConfig(config *Config) (*url.URL, error) {
	base, err := url.Parse(strings.TrimSpace(config.URL))
	if err != nil || base.Host == "" || base.Scheme != "wss" {
		return nil, errors.New("agent gateway URL must be an absolute wss URL")
	}
	if err := protocol.ValidateAgentID(config.AgentID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(config.TenantID) == "" || strings.TrimSpace(config.Environment) == "" ||
		strings.TrimSpace(config.AgentType) == "" || strings.TrimSpace(config.ProtocolVersion) == "" {
		return nil, errors.New("agent tenant, environment, type and protocol version are required")
	}
	if err := protocol.ValidateAgentID(config.MachineID); err != nil {
		return nil, fmt.Errorf("invalid machine ID: %w", err)
	}
	if config.Token == nil {
		return nil, errors.New("bearer token provider is required")
	}
	if config.TLSConfig == nil || config.TLSConfig.RootCAs == nil || len(config.TLSConfig.Certificates) == 0 {
		return nil, errors.New("mTLS root CA, client certificate and private key are required")
	}
	if len(config.TLSConfig.Certificates[0].Certificate) == 0 {
		return nil, errors.New("mTLS client certificate chain is empty")
	}
	leaf, err := x509.ParseCertificate(config.TLSConfig.Certificates[0].Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("parse mTLS client certificate: %w", err)
	}
	if !certificateMatchesAgent(leaf, config.TenantID, config.Environment, config.MachineID, config.AgentType, config.AgentID) {
		return nil, errors.New("mTLS client certificate must use tenant, environment and type-bound Vogo SPIFFE identity for the agent")
	}
	if config.TLSConfig.InsecureSkipVerify {
		return nil, errors.New("mTLS server verification cannot be disabled")
	}
	if config.TLSConfig.MinVersion < tls.VersionTLS13 {
		config.TLSConfig.MinVersion = tls.VersionTLS13
	}
	if config.ReconnectMin <= 0 {
		config.ReconnectMin = 100 * time.Millisecond
	}
	if config.ReconnectMax < config.ReconnectMin {
		config.ReconnectMax = 5 * time.Second
	}
	if config.PingInterval <= 0 {
		config.PingInterval = 20 * time.Second
	}
	if config.PongTimeout <= config.PingInterval {
		config.PongTimeout = 60 * time.Second
	}
	if config.WriteTimeout <= 0 {
		config.WriteTimeout = defaultWriteTimeout
	}
	if config.MaxMessageBytes <= 0 {
		config.MaxMessageBytes = defaultMaxMessageBytes
	}
	if config.Logger == nil {
		config.Logger = logging.Default()
	}
	if config.Dialer == nil {
		dialer := *websocket.DefaultDialer
		config.Dialer = &dialer
	} else {
		dialer := *config.Dialer
		config.Dialer = &dialer
	}
	config.Dialer.TLSClientConfig = config.TLSConfig.Clone()
	if config.Dialer.HandshakeTimeout <= 0 {
		config.Dialer.HandshakeTimeout = config.WriteTimeout
	}
	if config.Jitter == nil {
		config.Jitter = boundedJitter
	}
	return base, nil
}

func certificateMatchesAgent(certificate *x509.Certificate, tenantID, environment, machineID, agentType, agentID string) bool {
	tenantID = strings.TrimSpace(tenantID)
	environment = strings.TrimSpace(environment)
	machineID = strings.TrimSpace(machineID)
	agentType = strings.TrimSpace(agentType)
	agentID = strings.TrimSpace(agentID)
	if certificate == nil || tenantID == "" || environment == "" || machineID == "" || agentType == "" || agentID == "" {
		return false
	}
	for _, uri := range certificate.URIs {
		if uri == nil || uri.Scheme != "spiffe" || uri.Host != "vogo" {
			continue
		}
		segments := strings.Split(strings.Trim(uri.Path, "/"), "/")
		if len(segments) == 9 && segments[0] == "tenant" && segments[1] == tenantID && segments[2] == "environment" &&
			segments[3] == environment && segments[4] == "machine" && segments[5] == machineID &&
			segments[6] == "agent" && segments[7] == agentType && segments[8] == agentID {
			return true
		}
	}
	return false
}

func defaultQueueSize(channel protocol.Channel) int {
	switch channel {
	case protocol.ChannelControl:
		// Task Agents support 1000 concurrent attempts plus one drain/resume
		// command. Generic consumers may override this per channel, but the
		// default must not let a valid control burst block response processing.
		return 1024
	case protocol.ChannelTask:
		return 32
	case protocol.ChannelReport:
		return 128
	case protocol.ChannelLog:
		return 16
	case protocol.ChannelConfig:
		return 8
	case protocol.ChannelDiagnostic:
		return 32
	default:
		return 16
	}
}

func failPending(pending map[string]pendingCall, err error) {
	for id, call := range pending {
		deliver(call.result, callResult{err: err})
		delete(pending, id)
	}
}

func deliver(target chan<- callResult, result callResult) {
	select {
	case target <- result:
	default:
	}
}

func decodeStrict(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("trailing JSON value")
		}
		return err
	}
	return nil
}

// DecodeStrict decodes exactly one JSON value. It is exposed so concrete Agent
// implementations can validate server-pushed payloads with the same rules as
// RPC responses.
func DecodeStrict(raw []byte, target any) error {
	return decodeStrict(raw, target)
}

func requestID() string {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(raw)
}

func waitForReconnect(ctx context.Context, reconnect <-chan struct{}, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-reconnect:
		return true
	case <-timer.C:
		return true
	}
}

func nextBackoff(current, maximum time.Duration) time.Duration {
	if current >= maximum {
		return maximum
	}
	next := current * 2
	if next > maximum {
		return maximum
	}
	return next
}

// boundedJitter returns a cryptographically randomized delay in [0.5x, 1.0x]
// so large Agent fleets do not reconnect in lockstep after a gateway restart.
func boundedJitter(delay time.Duration) time.Duration {
	if delay <= time.Nanosecond {
		return delay
	}
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return delay
	}
	var value uint64
	for _, item := range raw {
		value = value<<8 | uint64(item)
	}
	half := delay / 2
	span := uint64(delay - half)
	return half + time.Duration(value%span)
}
