package agentmanager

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
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gorilla/websocket"

	"vogo/internal/consts"
	agentmodel "vogo/internal/model/agentmanager"
	coreService "vogo/internal/service"
)

const websocketPathPrefix = "/api/v1/agent/ws/"

type Service struct {
	mu        sync.RWMutex
	providers map[string]Provider
	registry  *Registry
	server    *http.Server
	listener  net.Listener
	config    Config
	started   bool
}

var agentManager = New()

func AgentManager() *Service {
	return agentManager
}

func New() *Service {
	return &Service{providers: make(map[string]Provider), registry: NewRegistry(serverNodeName())}
}

func (s *Service) RegisterProvider(provider Provider) error {
	if provider == nil || strings.TrimSpace(provider.AgentType()) == "" {
		return gerror.New("Agent Provider 无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		return gerror.New("Agent Manager 启动后不能注册 Provider")
	}
	agentType := strings.TrimSpace(provider.AgentType())
	if _, exists := s.providers[agentType]; exists {
		return gerror.Newf("Agent Provider %s 已注册", agentType)
	}
	s.providers[agentType] = provider
	return nil
}

func (s *Service) Start(ctx context.Context) error {
	config, err := loadConfig(ctx)
	if err != nil {
		return err
	}
	if !config.Enabled {
		return nil
	}
	tlsConfig, err := loadMutualTLSConfig(config)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return gerror.New("Agent Manager 已启动")
	}
	if len(s.providers) == 0 {
		s.mu.Unlock()
		return gerror.New("Agent Manager 没有已注册的 Provider")
	}
	listener, err := net.Listen("tcp", config.Address)
	if err != nil {
		s.mu.Unlock()
		return gerror.Wrap(err, "Agent Manager 监听端口失败")
	}
	mux := http.NewServeMux()
	mux.HandleFunc(websocketPathPrefix, s.handleWebSocket)
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       config.ReadTimeout,
		TLSConfig:         tlsConfig,
	}
	s.config = config
	s.listener = listener
	s.server = server
	s.started = true
	s.mu.Unlock()

	tlsListener := tls.NewListener(listener, tlsConfig)
	go func() {
		serveErr := server.Serve(tlsListener)
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			g.Log().Errorf(ctx, "Agent Manager WSS 服务异常退出 errorType=%T", serveErr)
		}
	}()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), config.ShutdownPeriod)
		defer cancel()
		if stopErr := s.Stop(shutdownCtx); stopErr != nil {
			g.Log().Warningf(context.Background(), "Agent Manager 停止失败 errorType=%T", stopErr)
		}
	}()
	g.Log().Infof(ctx, "Agent Manager mTLS WebSocket 网关已启动 address=%s protocol=%s", listener.Addr().String(), agentmodel.ProtocolVersion)
	return nil
}

func (s *Service) Stop(ctx context.Context) error {
	s.mu.Lock()
	if !s.started {
		s.mu.Unlock()
		return nil
	}
	server := s.server
	s.started = false
	s.server = nil
	s.listener = nil
	s.mu.Unlock()
	s.registry.CloseAll()
	if server == nil {
		return nil
	}
	return server.Shutdown(ctx)
}

func (s *Service) Address() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.listener == nil {
		return ""
	}
	return s.listener.Addr().String()
}

func (s *Service) Snapshots(tenantID string) []agentmodel.ConnectionSnapshot {
	return s.registry.Snapshots(strings.TrimSpace(tenantID))
}

func (s *Service) ConnectionSnapshots(ctx context.Context, tenantID string) ([]agentmodel.ConnectionSnapshot, error) {
	scope, err := coreService.Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	if scope.Scope != coreService.DataScopeAll {
		return nil, gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "该操作仅允许全数据范围用户执行")
	}
	return s.Snapshots(tenantID), nil
}

func (s *Service) handleWebSocket(response http.ResponseWriter, request *http.Request) {
	channel, ok := parseChannel(request.URL.Path)
	if !ok {
		http.NotFound(response, request)
		return
	}
	if request.Header.Get("Origin") != "" {
		http.Error(response, "browser origin is not allowed", http.StatusForbidden)
		return
	}
	if request.TLS == nil || len(request.TLS.VerifiedChains) == 0 || len(request.TLS.PeerCertificates) == 0 {
		http.Error(response, "mutual TLS is required", http.StatusUnauthorized)
		return
	}
	if request.Header.Get("X-Agent-Protocol-Version") != agentmodel.ProtocolVersion {
		http.Error(response, "agent protocol upgrade required", http.StatusUpgradeRequired)
		return
	}
	agentType := strings.TrimSpace(request.Header.Get("X-Agent-Type"))
	agentID := strings.TrimSpace(request.Header.Get("X-Agent-ID"))
	if !safeEnvelopeIDPattern.MatchString(agentType) || !safeEnvelopeIDPattern.MatchString(agentID) {
		http.Error(response, "invalid agent identity", http.StatusBadRequest)
		return
	}
	provider := s.provider(agentType)
	if provider == nil {
		http.Error(response, "unsupported agent type", http.StatusBadRequest)
		return
	}
	bearer := parseBearerToken(request.Header.Get("Authorization"))
	if bearer == "" {
		http.Error(response, "agent authorization is required", http.StatusUnauthorized)
		return
	}
	identity, err := provider.Authenticate(request.Context(), bearer, agentID)
	if err != nil {
		g.Log().Warningf(request.Context(), "Agent WSS 认证失败 type=%s agent=%s code=%d", safeLogValue(agentType), safeLogValue(agentID), gerror.Code(err).Code())
		http.Error(response, "agent authorization failed", http.StatusUnauthorized)
		return
	}
	certificate := request.TLS.PeerCertificates[0]
	if identity.AgentType != agentType || identity.AgentId != agentID ||
		!certificateMatchesAgent(certificate, identity.TenantId, identity.AgentType, identity.AgentId) {
		http.Error(response, "client certificate identity mismatch", http.StatusForbidden)
		return
	}
	identity.CertificateSubject = certificateSubject(certificate)
	identity.CertificateFingerprint = certificateFingerprint(certificate)

	upgrader := websocket.Upgrader{
		ReadBufferSize: 4096, WriteBufferSize: 4096,
		EnableCompression: false,
		CheckOrigin:       func(r *http.Request) bool { return r.Header.Get("Origin") == "" },
	}
	socket, err := upgrader.Upgrade(response, request, nil)
	if err != nil {
		return
	}
	current := newConnection(socket, identity, channel, randomID(), request.RemoteAddr, channelQueueSize(channel))
	if replaced := s.registry.Put(current); replaced != nil {
		replaced.close()
	}
	defer func() {
		s.registry.Remove(identity, channel, current.id)
		current.close()
	}()

	s.mu.RLock()
	config := s.config
	s.mu.RUnlock()
	socket.SetReadLimit(channelReadLimit(channel))
	_ = socket.SetReadDeadline(time.Now().Add(config.ReadTimeout))
	socket.SetPongHandler(func(string) error {
		now := time.Now().UTC()
		current.touch(now)
		return socket.SetReadDeadline(now.Add(config.ReadTimeout))
	})
	go current.writeLoop(config, provider)
	if channel == agentmodel.ChannelControl {
		go s.controlLoop(current, provider, config)
	}
	s.readLoop(request.Context(), current, provider)
}

func (s *Service) controlLoop(current *connection, provider Provider, config Config) {
	interval := time.Second
	if config.PingInterval < interval {
		interval = config.PingInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	lastSent := make(map[string]time.Time)
	for {
		select {
		case <-current.done:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), config.WriteTimeout)
			items, err := provider.Control(ctx, current.identity)
			cancel()
			if err != nil {
				if safeClientCode(gerror.Code(err).Code()) {
					current.close()
					return
				}
				g.Log().Warningf(context.Background(), "Agent control 命令读取失败 type=%s agent=%s code=%d",
					safeLogValue(current.identity.AgentType), safeLogValue(current.identity.AgentId), gerror.Code(err).Code())
				continue
			}
			now := time.Now()
			active := make(map[string]struct{}, len(items))
			for _, item := range items {
				if item.Channel != agentmodel.ChannelControl || item.Key == "" {
					continue
				}
				active[item.Key] = struct{}{}
				if sentAt, exists := lastSent[item.Key]; exists && now.Sub(sentAt) < config.PingInterval {
					continue
				}
				payload, marshalErr := marshalPayload(item.Payload)
				if marshalErr != nil {
					continue
				}
				if enqueueErr := current.enqueue(agentmodel.Envelope{ID: randomID(), Type: item.Type, Payload: payload}); enqueueErr != nil {
					if errors.Is(enqueueErr, errConnectionUnavailable) {
						return
					}
					// A slow socket must not permanently stop the independent command
					// pump. Only successfully queued keys enter the resend window; the
					// remaining commands are retried on the next control tick.
					break
				}
				lastSent[item.Key] = now
			}
			for key := range lastSent {
				if _, exists := active[key]; !exists {
					delete(lastSent, key)
				}
			}
		}
	}
}

func (s *Service) readLoop(ctx context.Context, current *connection, provider Provider) {
	for {
		messageType, raw, err := current.ws.ReadMessage()
		if err != nil {
			return
		}
		if messageType != websocket.TextMessage {
			_ = current.enqueue(agentmodel.Envelope{
				ID: randomID(), Type: "protocol.error", Error: safeWireError(publicInputError("只支持文本 JSON 消息")),
			})
			return
		}
		current.touch(time.Now().UTC())
		envelope, err := decodeEnvelope(raw)
		if err != nil {
			_ = current.enqueue(agentmodel.Envelope{
				ID: randomID(), Type: "protocol.error", Error: safeWireError(err),
			})
			continue
		}
		if err = validateInboundEnvelope(envelope, current.channel); err != nil {
			if enqueueErr := current.enqueue(responseEnvelope(envelope, nil, err)); enqueueErr != nil {
				return
			}
			continue
		}
		if err = provider.Reauthenticate(ctx, current.identity); err != nil {
			_ = current.enqueue(responseEnvelope(envelope, nil, err))
			return
		}
		remoteHost := current.remoteAddr
		if host, _, splitErr := net.SplitHostPort(current.remoteAddr); splitErr == nil {
			remoteHost = host
		}
		payload, outbound, handleErr := provider.Handle(ctx, current.identity, Message{
			Channel: current.channel, Type: envelope.Type, Payload: envelope.Payload, RemoteHost: remoteHost,
		})
		if handleErr != nil && !safeClientCode(gerror.Code(handleErr).Code()) {
			g.Log().Errorf(ctx, "Agent WSS 消息处理失败 type=%s agent=%s channel=%s message=%s code=%d",
				safeLogValue(current.identity.AgentType), safeLogValue(current.identity.AgentId), current.channel,
				safeLogValue(envelope.Type), gerror.Code(handleErr).Code())
		}
		if enqueueErr := current.enqueue(responseEnvelope(envelope, payload, handleErr)); enqueueErr != nil {
			return
		}
		if handleErr == nil {
			s.sendOutbound(ctx, current.identity, outbound)
		}
	}
}

func (s *Service) sendOutbound(ctx context.Context, identity agentmodel.Identity, items []agentmodel.Outbound) {
	for _, item := range items {
		payload, err := marshalPayload(item.Payload)
		if err != nil {
			g.Log().Errorf(ctx, "Agent WSS 推送编码失败 type=%s agent=%s channel=%s", safeLogValue(identity.AgentType), safeLogValue(identity.AgentId), item.Channel)
			continue
		}
		envelope := agentmodel.Envelope{ID: randomID(), Type: item.Type, Payload: payload}
		if err = s.registry.Send(identity, item.Channel, envelope); err != nil && !errors.Is(err, errConnectionUnavailable) {
			g.Log().Warningf(ctx, "Agent WSS 推送队列不可用 type=%s agent=%s channel=%s", safeLogValue(identity.AgentType), safeLogValue(identity.AgentId), item.Channel)
		}
	}
}

func (c *connection) writeLoop(config Config, provider Provider) {
	ticker := time.NewTicker(config.PingInterval)
	defer ticker.Stop()
	defer c.close()
	for {
		select {
		case <-c.done:
			return
		case envelope := <-c.send:
			if err := c.ws.SetWriteDeadline(time.Now().Add(config.WriteTimeout)); err != nil {
				return
			}
			if err := c.ws.WriteJSON(envelope); err != nil {
				return
			}
		case <-ticker.C:
			validationCtx, cancel := context.WithTimeout(context.Background(), config.WriteTimeout)
			err := provider.Reauthenticate(validationCtx, c.identity)
			cancel()
			if err != nil {
				return
			}
			deadline := time.Now().Add(config.WriteTimeout)
			if err := c.ws.WriteControl(websocket.PingMessage, nil, deadline); err != nil {
				return
			}
		}
	}
}

func (s *Service) provider(agentType string) Provider {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.providers[agentType]
}

func parseChannel(requestPath string) (agentmodel.Channel, bool) {
	if !strings.HasPrefix(requestPath, websocketPathPrefix) {
		return "", false
	}
	value := strings.TrimPrefix(requestPath, websocketPathPrefix)
	if strings.Contains(value, "/") {
		return "", false
	}
	channel := agentmodel.Channel(value)
	switch channel {
	case agentmodel.ChannelControl, agentmodel.ChannelTask, agentmodel.ChannelReport, agentmodel.ChannelLog:
		return channel, true
	default:
		return "", false
	}
}

func parseBearerToken(authorization string) string {
	parts := strings.Fields(strings.TrimSpace(authorization))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

func decodeEnvelope(raw []byte) (agentmodel.Envelope, error) {
	var envelope agentmodel.Envelope
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		return envelope, publicInputError("消息 Envelope 格式无效")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return envelope, publicInputError("消息 Envelope 只能包含一个 JSON 对象")
	}
	return envelope, nil
}

func channelReadLimit(channel agentmodel.Channel) int64 {
	switch channel {
	case agentmodel.ChannelControl:
		return 64 * 1024
	case agentmodel.ChannelTask:
		return 256 * 1024
	case agentmodel.ChannelReport:
		return 2 * 1024 * 1024
	case agentmodel.ChannelLog:
		return 4 * 1024 * 1024
	default:
		return 64 * 1024
	}
}

func channelQueueSize(channel agentmodel.Channel) int {
	switch channel {
	case agentmodel.ChannelControl:
		// A task Agent can run up to 1000 attempts. Keep enough room for one
		// cancellation per attempt plus drain/resume without coupling control
		// delivery to the report channel or closing a healthy control socket.
		return 1024
	case agentmodel.ChannelTask:
		return 32
	case agentmodel.ChannelReport:
		return 64
	case agentmodel.ChannelLog:
		return 16
	default:
		return 16
	}
}

func randomID() string {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(raw)
}

func certificateSubject(certificate *x509.Certificate) string {
	if certificate == nil {
		return ""
	}
	if commonName := strings.TrimSpace(certificate.Subject.CommonName); commonName != "" {
		return commonName
	}
	if len(certificate.URIs) > 0 && certificate.URIs[0] != nil {
		return certificate.URIs[0].String()
	}
	return "verified-client-certificate"
}

func safeLogValue(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 128 {
		value = value[:128]
	}
	var result strings.Builder
	for _, character := range value {
		if (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') || strings.ContainsRune("._:-", character) {
			result.WriteRune(character)
		} else {
			result.WriteByte('_')
		}
	}
	return result.String()
}

func serverNodeName() string {
	if value := strings.TrimSpace(os.Getenv("SERVER_INSTANCE_ID")); value != "" {
		return safeLogValue(value)
	}
	hostname, _ := os.Hostname()
	return fmt.Sprintf("%s-%d", safeLogValue(hostname), os.Getpid())
}
