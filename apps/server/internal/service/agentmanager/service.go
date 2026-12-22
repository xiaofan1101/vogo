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
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gorilla/websocket"

	"vogo/internal/consts"
	"vogo/internal/library/clusterevent"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/safelog"
	"vogo/internal/library/servernode"
	agentmodel "vogo/internal/model/agentmanager"
	jobcenterservice "vogo/internal/service/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

const websocketPathPrefix = "/api/v1/agent/ws/"

type Service struct {
	jobCenterSvc *jobcenterservice.Service

	mu                              sync.RWMutex
	gatewaySaveMu                   sync.Mutex
	providers                       map[string]Provider
	registry                        *Registry
	server                          *http.Server
	listener                        net.Listener
	config                          Config
	started                         bool
	gatewayEnabled                  bool
	gatewayInitialized              bool
	gatewayContext                  context.Context
	gatewayStartReason              string
	gatewayListen                   func(string, string) (net.Listener, error)
	gatewayTLSLoader                func(context.Context, Config) (*tls.Config, error)
	gatewayRecordLoader             func(context.Context) (gatewayCertificateRecord, bool, error)
	gatewayCertificate              *tls.Certificate
	gatewayCertificateSource        string
	gatewayCertificateRecordVersion string
	certificateVerifier             func(context.Context, agentmodel.Identity, *x509.Certificate) error
	certificateStateVerifier        func(context.Context, agentmodel.Identity) error
	// reportDone 在网关停止时关闭，结束本节点网关状态和连接目录的定时上报。
	reportDone chan struct{}
}

var agentManager = New()

func Default() *Service { return agentManager }

func New() *Service {
	service := &Service{
		jobCenterSvc: jobcenterservice.Default(),
		providers:    make(map[string]Provider), registry: NewRegistry(),
		gatewayListen: net.Listen,
	}
	service.gatewayTLSLoader = service.loadManagedMutualTLSConfig
	service.gatewayRecordLoader = loadGatewayCertificateRecord
	service.certificateVerifier = service.verifyClientCertificate
	service.certificateStateVerifier = service.verifyClientCertificateState
	return service
}

func (s *Service) RegisterProvider(provider Provider) error {
	if provider == nil || strings.TrimSpace(provider.AgentType()) == "" {
		return gerror.New("Agent Provider 无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gatewayInitialized {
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
		go s.gatewayReportLoop(ctx, nil)
		return nil
	}
	_, gatewayLoadErr := s.gatewayTLSLoader(ctx, config)
	s.mu.Lock()
	if s.gatewayInitialized {
		s.mu.Unlock()
		return gerror.New("Agent Manager 已初始化")
	}
	if len(s.providers) == 0 {
		s.mu.Unlock()
		return gerror.New("Agent Manager 没有已注册的 Provider")
	}
	s.config = config
	s.gatewayEnabled = true
	s.gatewayInitialized = true
	s.gatewayContext = ctx
	s.gatewayStartReason = ""
	reportDone := make(chan struct{})
	s.reportDone = reportDone
	s.mu.Unlock()

	go s.gatewayReportLoop(ctx, reportDone)
	go s.diagnosticMaintenanceLoop(ctx)
	go s.gatewayCertificateRefreshLoop(ctx, gatewayCertificateRefreshInterval)
	go clusterevent.Subscribe(ctx, agentDisconnectChannel, s.handleDisconnectEvent)
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownPeriod())
		defer cancel()
		if stopErr := s.Stop(shutdownCtx); stopErr != nil {
			g.Log().Warningf(context.Background(), "Agent Manager 停止失败 error=%s", agentManagerLogDetail(stopErr))
		}
	}()

	if gatewayLoadErr != nil {
		reason := "certificate_unavailable"
		if errors.Is(gatewayLoadErr, errGatewayCertificateMissing) {
			reason = "certificate_missing"
			g.Log().Warningf(ctx, "Agent Manager 网关等待平台管理员配置服务端 fullchain 证书 error=%s", agentManagerLogDetail(gatewayLoadErr))
		} else {
			g.Log().Errorf(ctx, "Agent Manager 网关证书加载失败，管理端保持可用 error=%s", agentManagerLogDetail(gatewayLoadErr))
		}
		s.setGatewayStartFailure(reason)
		return nil
	}
	if err = s.startGateway(); err != nil {
		g.Log().Errorf(ctx, "Agent Manager 网关启动失败，管理端保持可用 error=%s", agentManagerLogDetail(err))
		return nil
	}
	return nil
}

func (s *Service) startGateway() error {
	s.mu.Lock()
	if !s.gatewayInitialized || !s.gatewayEnabled {
		s.mu.Unlock()
		return gerror.New("Agent Manager 网关尚未初始化或已禁用")
	}
	if s.started {
		s.mu.Unlock()
		return nil
	}
	if s.gatewayCertificate == nil {
		s.gatewayStartReason = "certificate_missing"
		s.mu.Unlock()
		return errGatewayCertificateMissing
	}
	if s.gatewayContext == nil || s.gatewayContext.Err() != nil {
		s.gatewayStartReason = "gateway_context_closed"
		s.mu.Unlock()
		return gerror.New("Agent Manager 网关生命周期已结束")
	}
	config := s.config
	listener, err := s.gatewayListen("tcp", config.Address)
	if err != nil {
		s.gatewayStartReason = "gateway_start_failed"
		s.mu.Unlock()
		return gerror.Wrap(err, "Agent Manager 监听端口失败")
	}
	tlsConfig := managedMutualTLSConfig(s.gatewayCertificateForHandshake)
	mux := http.NewServeMux()
	mux.HandleFunc(enrollmentPath, s.handleEnrollment)
	mux.HandleFunc(websocketPathPrefix, s.handleWebSocket)
	// IdleTimeout 只管接入请求这类普通 HTTP 请求之间的空闲保持，http.Server 开始服务后不能再改，取网关启动时的读超时；
	// 升级成长连接后按连接建立时的读超时（handleWebSocket）。
	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       currentConnectionTimeouts().read,
		TLSConfig:         tlsConfig,
	}
	s.listener = listener
	s.server = server
	s.started = true
	s.gatewayStartReason = ""
	serveContext := s.gatewayContext
	s.mu.Unlock()

	tlsListener := tls.NewListener(newConnectionLimitListener(listener, maxConnections), tlsConfig)
	go func() {
		serveErr := server.Serve(tlsListener)
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			g.Log().Errorf(serveContext, "Agent Manager WSS 服务异常退出 error=%s", agentManagerLogDetail(serveErr))
			s.markGatewayServeFailure(server)
		}
	}()
	g.Log().Infof(serveContext, "Agent Manager mTLS WebSocket 网关已启动 address=%s protocol=%s", listener.Addr().String(), agentmodel.ProtocolVersion)
	return nil
}

func (s *Service) setGatewayStartFailure(reason string) {
	s.mu.Lock()
	s.gatewayStartReason = strings.TrimSpace(reason)
	s.mu.Unlock()
}

func (s *Service) markGatewayServeFailure(server *http.Server) {
	s.mu.Lock()
	if s.server == server {
		s.started = false
		s.server = nil
		s.listener = nil
		s.gatewayStartReason = "gateway_serve_failed"
	}
	s.mu.Unlock()
}

func (s *Service) Stop(ctx context.Context) error {
	s.mu.Lock()
	if !s.gatewayInitialized && !s.started {
		s.mu.Unlock()
		return nil
	}
	server := s.server
	reportDone := s.reportDone
	s.started = false
	s.gatewayEnabled = false
	s.gatewayInitialized = false
	s.gatewayContext = nil
	s.gatewayStartReason = "gateway_stopped"
	s.server = nil
	s.listener = nil
	s.reportDone = nil
	s.mu.Unlock()
	var shutdownErr error
	if server != nil {
		// 先停止接受新连接：监听关闭后负载均衡的健康检查随之失败，不再把新连接转到这个节点。
		// 已升级成 WebSocket 的长连接不归 http.Server 管，Shutdown 不等它们。
		shutdownErr = server.Shutdown(ctx)
	}
	// 再把已有连接分批断开，这些 Agent 陆续重连到其他节点，不在同一瞬间一起涌过去。
	s.registry.CloseGradually(ctx, connectionDrainPeriod())
	if reportDone != nil {
		close(reportDone)
		if err := errors.Join(clearConnectionDirectory(ctx, snowflake.NodeID()), clearGatewayReport(ctx, snowflake.NodeID())); err != nil {
			g.Log().Warningf(ctx, "Agent 网关状态和连接目录清除失败，等它过期后从管理页消失 node=%d error=%s",
				snowflake.NodeID(), agentManagerLogDetail(err))
		}
	}
	return shutdownErr
}

// Shutdown 在 Server 进程退出前停止 Agent 网关：先停止接受新连接，再分批断开已有连接，最长用后台的「停止等待」时间。
func (s *Service) Shutdown() {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownPeriod())
	defer cancel()
	if err := s.Stop(ctx); err != nil {
		g.Log().Warningf(context.Background(), "Agent Manager 停止失败 error=%s", agentManagerLogDetail(err))
	}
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

// ConnectionSnapshots 返回一个租户的几个 Agent（agentNodeIDs 是 agent_node.id）在全部 Server 节点上的连接。
func (s *Service) ConnectionSnapshots(ctx context.Context, tenantID string, agentNodeIDs []int64) ([]agentmodel.ConnectionSnapshot, error) {
	scope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	if scope.Scope != systemaccess.DataScopeAll {
		return nil, inputerror.New(consts.CodeNoPermission, "agent.all_data_scope_required")
	}
	// 读全部在线 Server 节点的连接目录（Redis），不是只看处理这次请求的节点；租约过期的节点（已停止或崩溃）不再显示。
	serverNodes, err := servernode.OnlineNodes(ctx)
	if err != nil {
		return nil, err
	}
	tenantID = strings.TrimSpace(tenantID)
	entries, err := readConnectionDirectory(ctx, serverNodes, tenantID, agentNodeIDs)
	if err != nil {
		g.Log().Warningf(ctx, "读取 Agent 连接目录失败 error=%s", agentManagerLogDetail(err))
		return nil, errConnectionDirectoryUnavailable
	}
	return snapshotsFromEntries(entries, tenantID), nil
}

func (s *Service) handleWebSocket(response http.ResponseWriter, request *http.Request) {
	channel, ok := parseChannel(request.URL.Path)
	if !ok {
		http.NotFound(response, request)
		return
	}
	agentType := strings.TrimSpace(request.Header.Get("X-Agent-Type"))
	agentID := strings.TrimSpace(request.Header.Get("X-Agent-ID"))
	machineID := strings.TrimSpace(request.Header.Get("X-Agent-Machine-ID"))
	tenantID := strings.TrimSpace(request.Header.Get("X-Agent-Tenant-ID"))
	environment := strings.TrimSpace(request.Header.Get("X-Agent-Environment"))
	if request.Header.Get("Origin") != "" {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "browser_origin", nil)
		http.Error(response, "browser origin is not allowed", http.StatusForbidden)
		return
	}
	if request.TLS == nil || len(request.TLS.PeerCertificates) == 0 {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "mtls_certificate_missing", nil)
		http.Error(response, "mutual TLS is required", http.StatusUnauthorized)
		return
	}
	if request.Header.Get("X-Agent-Protocol-Version") != agentmodel.ProtocolVersion {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "protocol_version_mismatch", nil)
		http.Error(response, "agent protocol upgrade required", http.StatusUpgradeRequired)
		return
	}
	if tenantID == "" || !safeEnvelopeIDPattern.MatchString(environment) || !safeEnvelopeIDPattern.MatchString(machineID) ||
		!safeEnvelopeIDPattern.MatchString(agentType) || !safeEnvelopeIDPattern.MatchString(agentID) {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "invalid_agent_identity", nil)
		http.Error(response, "invalid agent identity", http.StatusBadRequest)
		return
	}
	provider := s.provider(agentType)
	if provider == nil {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "unsupported_agent_type", nil)
		http.Error(response, "unsupported agent type", http.StatusBadRequest)
		return
	}
	// 网关只请求、不在 TLS 层校验客户端证书（证书在认证时按租户 CA 校验），任何人都能完成握手；认证前先按来源限流。
	if !allowSourceRate(request.Context(), handshakeRateScope, enrollmentSourceIP(request.RemoteAddr), connectionRatePerMinute()) {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "connection_rate_limited", nil)
		response.Header().Set("Retry-After", "60")
		http.Error(response, "too many agent connections from this source", http.StatusTooManyRequests)
		return
	}
	bearer := parseBearerToken(request.Header.Get("Authorization"))
	if bearer == "" {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "authorization_missing", nil)
		http.Error(response, "agent authorization is required", http.StatusUnauthorized)
		return
	}
	identity, err := provider.Authenticate(request.Context(), bearer, agentID)
	if err != nil {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "authentication_failed", err)
		http.Error(response, "agent authorization failed", http.StatusUnauthorized)
		return
	}
	certificate := request.TLS.PeerCertificates[0]
	if identity.TenantId != tenantID || identity.MachineId != machineID || identity.AgentType != agentType ||
		identity.AgentId != agentID || identity.EnvironmentCode != environment ||
		!certificateMatchesAgent(certificate, identity.TenantId, identity.EnvironmentCode, identity.MachineId, identity.AgentType, identity.AgentId) {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "certificate_identity_mismatch", nil)
		http.Error(response, "client certificate identity mismatch", http.StatusForbidden)
		return
	}
	if s.certificateVerifier == nil {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "certificate_verifier_missing", nil)
		http.Error(response, "client certificate is not trusted", http.StatusForbidden)
		return
	}
	if verifyErr := s.certificateVerifier(request.Context(), identity, certificate); verifyErr != nil {
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "certificate_not_trusted", verifyErr)
		http.Error(response, "client certificate is not trusted", http.StatusForbidden)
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
		logAgentHandshakeFailure(request, channel, agentType, agentID, environment, "websocket_upgrade_failed", err)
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

	// 读写超时和心跳间隔在连接建立时取当前值，整条连接沿用；后台改了之后对新建立的连接生效。
	timeouts := currentConnectionTimeouts()
	socket.SetReadLimit(channelReadLimit(channel))
	if err := socket.SetReadDeadline(time.Now().Add(timeouts.read)); err != nil {
		logAgentConnectionFailure(request.Context(), current, "set_read_deadline_failed", "", err, false)
		return
	}
	socket.SetPongHandler(func(string) error {
		now := time.Now().UTC()
		current.touch(now)
		return socket.SetReadDeadline(now.Add(timeouts.read))
	})
	go s.writeLoop(current, provider, timeouts)
	if channel == agentmodel.ChannelControl {
		go s.controlLoop(current, provider, timeouts)
	}
	s.readLoop(request.Context(), current, provider)
}

func (s *Service) controlLoop(current *connection, provider Provider, timeouts connectionTimeouts) {
	interval := time.Second
	if timeouts.ping < interval {
		interval = timeouts.ping
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	source := provider.OpenControl(current.identity)
	defer source.Close()
	lastSent := make(map[string]time.Time)
	for {
		select {
		case <-current.done:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), timeouts.write)
			items, err := source.Pending(ctx)
			// 有命令要发时才复核凭证：没有命令的周期不为每个空闲 Agent 把令牌、证书各查一遍，
			// 失效的凭证由停用、换证时的断开通知和心跳复核断开。
			if err == nil && hasDueCommand(items, lastSent, time.Now(), timeouts.ping) {
				err = s.reauthenticate(ctx, provider, current.identity)
			}
			cancel()
			if err != nil {
				if credentialRejected(err) {
					g.Log().Warningf(context.Background(), "Agent control 会话认证失效 tenant=%s environment=%s type=%s agent=%s connection=%s code=%d error=%s",
						safeLogValue(current.identity.TenantId), safeLogValue(current.identity.EnvironmentCode), safeLogValue(current.identity.AgentType),
						safeLogValue(current.identity.AgentId), safeLogValue(current.id), gerror.Code(err).Code(), agentManagerLogDetail(err))
					current.close()
					return
				}
				g.Log().Errorf(context.Background(), "Agent control 命令读取失败 tenant=%s environment=%s type=%s agent=%s connection=%s code=%d error=%s",
					safeLogValue(current.identity.TenantId), safeLogValue(current.identity.EnvironmentCode), safeLogValue(current.identity.AgentType),
					safeLogValue(current.identity.AgentId), safeLogValue(current.id), gerror.Code(err).Code(), agentManagerLogDetail(err))
				continue
			}
			now := time.Now()
			active := make(map[string]struct{}, len(items))
			for _, item := range items {
				if item.Channel != agentmodel.ChannelControl || item.Key == "" {
					continue
				}
				active[item.Key] = struct{}{}
				if sentAt, exists := lastSent[item.Key]; exists && now.Sub(sentAt) < timeouts.ping {
					continue
				}
				payload, marshalErr := marshalPayload(item.Payload)
				if marshalErr != nil {
					g.Log().Errorf(context.Background(), "Agent control 命令编码失败 tenant=%s environment=%s type=%s agent=%s connection=%s message=%s key=%s error=%s",
						safeLogValue(current.identity.TenantId), safeLogValue(current.identity.EnvironmentCode), safeLogValue(current.identity.AgentType),
						safeLogValue(current.identity.AgentId), safeLogValue(current.id), safeLogValue(item.Type), safeLogValue(item.Key), agentManagerLogDetail(marshalErr))
					continue
				}
				if enqueueErr := current.enqueue(agentmodel.Envelope{ID: randomID(), Type: item.Type, Payload: payload}); enqueueErr != nil {
					if errors.Is(enqueueErr, errConnectionUnavailable) {
						g.Log().Warningf(context.Background(), "Agent control 连接不可用 tenant=%s environment=%s type=%s agent=%s connection=%s error=%s",
							safeLogValue(current.identity.TenantId), safeLogValue(current.identity.EnvironmentCode), safeLogValue(current.identity.AgentType),
							safeLogValue(current.identity.AgentId), safeLogValue(current.id), agentManagerLogDetail(enqueueErr))
						return
					}
					g.Log().Warningf(context.Background(), "Agent control 推送队列暂满 tenant=%s environment=%s type=%s agent=%s connection=%s message=%s key=%s error=%s",
						safeLogValue(current.identity.TenantId), safeLogValue(current.identity.EnvironmentCode), safeLogValue(current.identity.AgentType),
						safeLogValue(current.identity.AgentId), safeLogValue(current.id), safeLogValue(item.Type), safeLogValue(item.Key), agentManagerLogDetail(enqueueErr))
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

// hasDueCommand 判断这个周期有没有命令要发：没发过，或发出后过了 resendAfter 还没被 Agent 处理掉。
func hasDueCommand(items []agentmodel.Outbound, lastSent map[string]time.Time, now time.Time, resendAfter time.Duration) bool {
	for _, item := range items {
		sentAt, sent := lastSent[item.Key]
		if item.Channel == agentmodel.ChannelControl && item.Key != "" && (!sent || now.Sub(sentAt) >= resendAfter) {
			return true
		}
	}
	return false
}

func (s *Service) readLoop(ctx context.Context, current *connection, provider Provider) {
	for {
		messageType, raw, err := current.ws.ReadMessage()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) || ctx.Err() != nil {
				logAgentConnectionInfo(ctx, current, "read_closed", "", err)
			} else {
				logAgentConnectionFailure(ctx, current, "read_failed", "", err, false)
			}
			return
		}
		if messageType != websocket.TextMessage {
			protocolErr := publicInputError("agent.message_text_json_only")
			logAgentConnectionFailure(ctx, current, "protocol_rejected", "binary", protocolErr, false)
			if enqueueErr := current.enqueue(agentmodel.Envelope{
				ID: randomID(), Type: "protocol.error", Error: safeWireError(protocolErr),
			}); enqueueErr != nil {
				logAgentConnectionFailure(ctx, current, "protocol_error_enqueue_failed", "binary", enqueueErr, false)
			}
			return
		}
		current.touch(time.Now().UTC())
		envelope, diagnosticErr, err := decodeEnvelope(raw)
		if err != nil {
			logAgentConnectionFailure(ctx, current, "envelope_decode_failed", "", diagnosticErr, false)
			if enqueueErr := current.enqueue(agentmodel.Envelope{
				ID: randomID(), Type: "protocol.error", Error: safeWireError(err),
			}); enqueueErr != nil {
				logAgentConnectionFailure(ctx, current, "protocol_error_enqueue_failed", "", enqueueErr, false)
				return
			}
			continue
		}
		if err = validateInboundEnvelope(envelope, current.channel); err != nil {
			logAgentConnectionFailure(ctx, current, "envelope_validation_failed", envelope.Type, err, false)
			response, _ := responseEnvelope(envelope, nil, err)
			if enqueueErr := current.enqueue(response); enqueueErr != nil {
				logAgentConnectionFailure(ctx, current, "validation_response_enqueue_failed", envelope.Type, enqueueErr, false)
				return
			}
			continue
		}
		if err = s.reauthenticate(ctx, provider, current.identity); err != nil {
			logAgentConnectionFailure(ctx, current, "reauthentication_failed", envelope.Type, err, !safeClientCode(gerror.Code(err).Code()))
			response, _ := responseEnvelope(envelope, nil, err)
			if enqueueErr := current.enqueue(response); enqueueErr != nil {
				logAgentConnectionFailure(ctx, current, "reauthentication_response_enqueue_failed", envelope.Type, enqueueErr, false)
				return
			}
			if credentialRejected(err) {
				return
			}
			// 核对时出了内部错误（如数据库暂时连不上）：这条消息不处理，回可重试的报错，连接留着。
			continue
		}
		remoteHost := current.remoteAddr
		if host, _, splitErr := net.SplitHostPort(current.remoteAddr); splitErr == nil {
			remoteHost = host
		}
		payload, handleErr := provider.Handle(ctx, current.identity, Message{
			Channel: current.channel, Type: envelope.Type, Payload: envelope.Payload, RemoteHost: remoteHost,
		})
		if handleErr != nil {
			logAgentConnectionFailure(ctx, current, "message_handle_failed", envelope.Type, handleErr, !safeClientCode(gerror.Code(handleErr).Code()))
		}
		response, responseErr := responseEnvelope(envelope, payload, handleErr)
		if responseErr != nil {
			logAgentConnectionFailure(ctx, current, "response_encode_failed", envelope.Type, responseErr, true)
		}
		if enqueueErr := current.enqueue(response); enqueueErr != nil {
			logAgentConnectionFailure(ctx, current, "response_enqueue_failed", envelope.Type, enqueueErr, false)
			return
		}
	}
}

func (s *Service) writeLoop(c *connection, provider Provider, timeouts connectionTimeouts) {
	ticker := time.NewTicker(timeouts.ping)
	defer ticker.Stop()
	defer c.close()
	for {
		select {
		case <-c.done:
			return
		case envelope := <-c.send:
			if err := c.ws.SetWriteDeadline(time.Now().Add(timeouts.write)); err != nil {
				logAgentConnectionFailure(context.Background(), c, "set_write_deadline_failed", envelope.Type, err, false)
				return
			}
			if err := c.ws.WriteJSON(envelope); err != nil {
				logAgentConnectionFailure(context.Background(), c, "write_failed", envelope.Type, err, false)
				return
			}
		case <-ticker.C:
			validationCtx, cancel := context.WithTimeout(context.Background(), timeouts.write)
			err := s.reauthenticate(validationCtx, provider, c.identity)
			cancel()
			if err != nil {
				logAgentConnectionFailure(context.Background(), c, "ping_reauthentication_failed", "", err, !safeClientCode(gerror.Code(err).Code()))
				if credentialRejected(err) {
					return
				}
				// 核对时出了内部错误：照常发心跳，下一次再核对。
			}
			deadline := time.Now().Add(timeouts.write)
			if err := c.ws.WriteControl(websocket.PingMessage, nil, deadline); err != nil {
				logAgentConnectionFailure(context.Background(), c, "ping_write_failed", "", err, false)
				return
			}
		}
	}
}

func (s *Service) reauthenticate(ctx context.Context, provider Provider, identity agentmodel.Identity) error {
	if err := provider.Reauthenticate(ctx, identity); err != nil {
		return err
	}
	if s.certificateStateVerifier == nil {
		return publicAuthError("agent.certificate_verifier_missing")
	}
	return s.certificateStateVerifier(ctx, identity)
}

// credentialRejected 判断已建立的连接复核失败时要不要断开：凭证或证书确实失效才断。数据库暂时连不上这类内部错误不断开，
// 否则数据库抖一下，全部 Agent 一起掉线、再一起重连，恢复时压力更大。留着连接不会放过已吊销的 Agent：每条消息处理前、
// 每次下发命令前都要复核通过，数据库恢复后的第一次复核就会断开它。
func credentialRejected(err error) bool {
	return safeClientCode(gerror.Code(err).Code())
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
	case agentmodel.ChannelControl, agentmodel.ChannelTask, agentmodel.ChannelReport, agentmodel.ChannelLog, agentmodel.ChannelConfig, agentmodel.ChannelDiagnostic:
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

func decodeEnvelope(raw []byte) (agentmodel.Envelope, error, error) {
	var envelope agentmodel.Envelope
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		return envelope, err, publicInputError("agent.envelope_invalid")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			err = errors.New("multiple JSON objects")
		}
		return envelope, err, publicInputError("agent.envelope_multiple_objects")
	}
	return envelope, nil, nil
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
	case agentmodel.ChannelConfig:
		return 256 * 1024
	case agentmodel.ChannelDiagnostic:
		return 512 * 1024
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
	case agentmodel.ChannelConfig:
		return 8
	case agentmodel.ChannelDiagnostic:
		return 32
	default:
		return 16
	}
}

func randomID() string {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		g.Log().Errorf(context.Background(), "Agent Manager 随机消息 ID 生成失败 error=%s", agentManagerLogDetail(err))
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

func agentManagerLogDetail(err error) string {
	return safelog.DiagnosticError(err)
}

func logAgentHandshakeFailure(
	request *http.Request,
	channel agentmodel.Channel,
	agentType string,
	agentID string,
	environment string,
	reason string,
	err error,
) {
	g.Log().Warningf(request.Context(), "Agent WSS 握手失败 traceId=%s environment=%s type=%s agent=%s channel=%s reason=%s code=%d error=%s",
		safeLogValue(request.Header.Get("X-Request-Id")), safeLogValue(environment), safeLogValue(agentType), safeLogValue(agentID),
		channel, safeLogValue(reason), gerror.Code(err).Code(), agentManagerLogDetail(err))
}

func logAgentConnectionFailure(ctx context.Context, current *connection, operation string, messageType string, err error, internal bool) {
	format := "Agent WSS 通道操作失败 tenant=%s environment=%s type=%s agent=%s channel=%s connection=%s operation=%s message=%s code=%d error=%s"
	args := []interface{}{
		safeLogValue(current.identity.TenantId), safeLogValue(current.identity.EnvironmentCode), safeLogValue(current.identity.AgentType),
		safeLogValue(current.identity.AgentId), current.channel, safeLogValue(current.id), safeLogValue(operation), safeLogValue(messageType),
		gerror.Code(err).Code(), agentManagerLogDetail(err),
	}
	if internal {
		g.Log().Errorf(ctx, format, args...)
		return
	}
	g.Log().Warningf(ctx, format, args...)
}

func logAgentConnectionInfo(ctx context.Context, current *connection, operation string, messageType string, err error) {
	g.Log().Infof(ctx, "Agent WSS 通道关闭 tenant=%s environment=%s type=%s agent=%s channel=%s connection=%s operation=%s message=%s error=%s",
		safeLogValue(current.identity.TenantId), safeLogValue(current.identity.EnvironmentCode), safeLogValue(current.identity.AgentType),
		safeLogValue(current.identity.AgentId), current.channel, safeLogValue(current.id), safeLogValue(operation), safeLogValue(messageType), agentManagerLogDetail(err))
}
