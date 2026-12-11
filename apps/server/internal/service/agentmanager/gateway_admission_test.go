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
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	agentmodel "vogo/internal/model/agentmanager"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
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

// useAgentRateLimits 把后台的每分钟接入请求上限和每分钟连接握手上限都设为 perMinute，测试结束后恢复。
func useAgentRateLimits(t *testing.T, perMinute int) {
	t.Helper()
	value := strconv.Itoa(perMinute)
	t.Cleanup(systemconfig.SetPlatformRuntimeValuesForTest(context.Background(), map[string]string{
		systemconfig.AgentEnrollmentRatePerMinuteKey: value,
		systemconfig.AgentConnectionRatePerMinuteKey: value,
	}))
}

func newAdmissionTestService(t *testing.T, perMinute int) (*Service, *atomic.Int32) {
	t.Helper()
	useAgentRateLimits(t, perMinute)
	service := New()
	calls := &atomic.Int32{}
	if err := service.RegisterProvider(countingProvider{calls: calls}); err != nil {
		t.Fatal(err)
	}
	return service, calls
}

// testSource 返回本次测试独用的来源地址（一个随机的 IPv6 /64）：限流计数在所有网关实例间共享，
// 测试之间不能共用来源。
func testSource() string {
	return fmt.Sprintf("[2001:db8:%x:%x::9]:40000", snowflake.GenID()%0xffff, time.Now().UnixNano()%0xffff)
}

// forgedHandshake 用自签证书和伪造的令牌从 source 发起一次 control 通道握手，返回响应状态码。
func forgedHandshake(service *Service, source string) int {
	request := httptest.NewRequest(http.MethodGet, websocketPathPrefix+string(agentmodel.ChannelControl), nil)
	request.RemoteAddr = source
	request.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{{Raw: []byte("self-signed")}}}
	setAgentHeaders(request.Header, "forged")
	recorder := httptest.NewRecorder()
	service.handleWebSocket(recorder, request)
	return recorder.Code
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
	source := testSource()
	var codes []int
	for range 2 {
		request := httptest.NewRequest(http.MethodPost, enrollmentPath, strings.NewReader(`{"name":"a","csrPem":"x"}`))
		request.RemoteAddr = source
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
	source := testSource()
	codes := []int{forgedHandshake(service, source), forgedHandshake(service, source)}
	if codes[1] != http.StatusTooManyRequests || calls.Load() != 1 {
		t.Fatalf("the second handshake must be rejected before authentication, codes=%v authentications=%d", codes, calls.Load())
	}
}

// 多个 Server 节点都开网关时，同一来源在各节点的握手合起来计数：换一个节点不能多拿一份额度。
func TestHandshakeAllowanceIsSharedAcrossGatewayInstances(t *testing.T) {
	first, firstCalls := newAdmissionTestService(t, 1)
	second, secondCalls := newAdmissionTestService(t, 1)
	source := testSource()
	if code := forgedHandshake(first, source); code == http.StatusTooManyRequests {
		t.Fatalf("the first handshake must pass the limit, code=%d", code)
	}
	if code := forgedHandshake(second, source); code != http.StatusTooManyRequests || secondCalls.Load() != 0 {
		t.Fatalf("another gateway must see the same allowance, code=%d authentications=%d", code, secondCalls.Load())
	}
	if firstCalls.Load() != 1 {
		t.Fatalf("only the admitted handshake must be authenticated, got %d", firstCalls.Load())
	}
}

// 握手上限在后台改了以后不用重启：同一个网关、同一来源、同一分钟内，调大后接着放行，调小后接着拒绝。
func TestHandshakeRateLimitFollowsPlatformSettingWithoutRestart(t *testing.T) {
	service, calls := newAdmissionTestService(t, 1)
	source := testSource()
	if codes := []int{forgedHandshake(service, source), forgedHandshake(service, source)}; codes[1] != http.StatusTooManyRequests {
		t.Fatalf("the second handshake must hit the limit of 1, codes=%v", codes)
	}

	useAgentRateLimits(t, 3)
	if code := forgedHandshake(service, source); code == http.StatusTooManyRequests || calls.Load() != 2 {
		t.Fatalf("a raised limit must admit the next handshake without a restart, code=%d authentications=%d", code, calls.Load())
	}

	useAgentRateLimits(t, 2)
	if code := forgedHandshake(service, source); code != http.StatusTooManyRequests || calls.Load() != 2 {
		t.Fatalf("a lowered limit must reject the next handshake without a restart, code=%d authentications=%d", code, calls.Load())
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
