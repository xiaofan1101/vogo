package agentmanager

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	agentmodel "vogo/internal/model/agentmanager"
)

// countingProvider 记录认证次数：被限流的握手不应走到认证（认证要查数据库、校验证书）。
type countingProvider struct {
	fakeProvider
	calls *atomic.Int32
}

func (p countingProvider) Authenticate(ctx context.Context, bearer, claimedAgentID string) (agentmodel.Identity, error) {
	p.calls.Add(1)
	return p.fakeProvider.Authenticate(ctx, bearer, claimedAgentID)
}

func newAdmissionTestService(t *testing.T, perMinute int) (*Service, *atomic.Int32) {
	t.Helper()
	service := New()
	calls := &atomic.Int32{}
	if err := service.RegisterProvider(countingProvider{calls: calls}); err != nil {
		t.Fatal(err)
	}
	service.enrollmentLimiter = newSourceRateLimiter(perMinute, time.Minute)
	service.connectionLimiter = newSourceRateLimiter(perMinute, time.Minute)
	return service, calls
}

func setAgentHeaders(header http.Header, bearer string) {
	header.Set("X-Agent-Protocol-Version", agentmodel.ProtocolVersion)
	header.Set("X-Agent-Type", agentmodel.AgentTypeTask)
	header.Set("X-Agent-ID", "agent-a")
	header.Set("X-Agent-Machine-ID", "machine-a")
	header.Set("X-Agent-Tenant-ID", "default")
	header.Set("X-Agent-Environment", "env-a")
	header.Set("Authorization", "Bearer "+bearer)
}

// 修复前只有不带票据的接入请求受来源限流，带任意伪造票据的请求不受限制，每次都要解析票据或查询节点凭证。
func TestEnrollmentWithAnyBearerIsRateLimitedBySource(t *testing.T) {
	service, _ := newAdmissionTestService(t, 1)
	var codes []int
	for range 2 {
		request := httptest.NewRequest(http.MethodPost, enrollmentPath, strings.NewReader(`{"name":"a","csrPem":"x"}`))
		request.RemoteAddr = "203.0.113.9:40000"
		setAgentHeaders(request.Header, enrollmentTicketPrefix+"forged")
		recorder := httptest.NewRecorder()
		service.handleEnrollment(recorder, request)
		codes = append(codes, recorder.Code)
	}
	if codes[1] != http.StatusTooManyRequests {
		t.Fatalf("a second enrollment from the same source must be rate limited, got %v", codes)
	}
}

// 修复前长连接握手不限流：网关只请求而不校验客户端证书，任何人带一张自签证书就能让每次握手都走一遍认证。
func TestWebSocketHandshakesAreRateLimitedBeforeAuthentication(t *testing.T) {
	service, calls := newAdmissionTestService(t, 1)
	certificate := &x509.Certificate{Raw: []byte("self-signed")}
	var codes []int
	for range 2 {
		request := httptest.NewRequest(http.MethodGet, websocketPathPrefix+string(agentmodel.ChannelControl), nil)
		request.RemoteAddr = "203.0.113.9:40000"
		request.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{certificate}}
		setAgentHeaders(request.Header, "forged")
		recorder := httptest.NewRecorder()
		service.handleWebSocket(recorder, request)
		codes = append(codes, recorder.Code)
	}
	if codes[1] != http.StatusTooManyRequests || calls.Load() != 1 {
		t.Fatalf("the second handshake must be rejected before authentication, codes=%v authentications=%d", codes, calls.Load())
	}
}

// IPv6 用户通常分到整个 /64，按单个地址限流等于不限流，还能用不同地址占满来源表。
func TestIPv6SourcesAreRateLimitedPerSlash64(t *testing.T) {
	if rateLimitSource("2001:db8:1:2:aaaa::1") != rateLimitSource("2001:db8:1:2:bbbb::2") {
		t.Fatal("addresses in the same /64 must share one allowance")
	}
	if rateLimitSource("2001:db8:1:2::1") == rateLimitSource("2001:db8:1:3::1") {
		t.Fatal("different /64 networks must not share an allowance")
	}
	if rateLimitSource("203.0.113.9") != "203.0.113.9" {
		t.Fatal("IPv4 sources are limited per address")
	}
}

// 修复前网关没有请求体读取时限：接入请求发完请求头后慢慢发请求体，连接和处理协程就一直被占着。
func TestEnrollmentBodyMustArriveWithinTheReadTimeout(t *testing.T) {
	original := enrollmentBodyReadTimeout
	enrollmentBodyReadTimeout = 200 * time.Millisecond
	t.Cleanup(func() { enrollmentBodyReadTimeout = original })
	service, _ := newAdmissionTestService(t, 100)
	server := httptest.NewServer(http.HandlerFunc(service.handleEnrollment))
	t.Cleanup(server.Close)
	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	header := http.Header{}
	setAgentHeaders(header, "")
	var request strings.Builder
	fmt.Fprintf(&request, "POST %s HTTP/1.1\r\nHost: agent\r\nContent-Length: 200\r\n", enrollmentPath)
	_ = header.Write(&request)
	request.WriteString("\r\n{\"name\":")
	if _, err = conn.Write([]byte(request.String())); err != nil {
		t.Fatal(err)
	}
	if err = conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	status, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("the server must stop waiting for a stalled body: %v", err)
	}
	if !strings.Contains(status, "400") {
		t.Fatalf("a stalled body must be rejected, got %q", status)
	}
}
