package apisweep

import (
	"context"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"vogo/internal/service/member"
	"vogo/internal/service/passwordreset"
)

// 仅模拟外部服务边界。测试服务仍发起 HTTPS 请求，走正常的发送、签名、验签和持久化流程。
type sweepProviders struct {
	alipay, apple *rsa.PrivateKey
	codes         sync.Map
}

func newSweepProviders(t *testing.T) *sweepProviders {
	p := &sweepProviders{alipay: newRSAKey(), apple: newRSAKey()}
	member.CaptureMailForTest(t, func(d passwordreset.Delivery) {
		if d.TenantID == testTenant && d.Channel == passwordreset.ChannelEmail {
			p.codes.Store(d.Realm+"/"+d.Receiver, d.Code)
		}
	})
	ts := httptest.NewTLSServer(http.HandlerFunc(p.serve))
	t.Cleanup(ts.Close)
	// 从默认 Transport 克隆的受限出站客户端也走该拨号器。只连接本轮的 TLS 监听端口。
	previous := http.DefaultTransport
	tr := previous.(*http.Transport).Clone()
	tr.Proxy = nil
	roots := x509.NewCertPool()
	roots.AddCert(ts.Certificate())
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 5 * time.Second}, Config: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	tr.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		switch addr {
		case "openapi.alipay.com:443", "appleid.apple.com:443", "sms-gateway.apisweep.example:443", "log-forward.example.com:443":
			return dialer.DialContext(ctx, "tcp", ts.Listener.Addr().String())
		}
		return nil, errOutboundBlocked
	}
	http.DefaultTransport = tr
	t.Cleanup(func() { tr.CloseIdleConnections(); http.DefaultTransport = previous })
	return p
}

// 只回答短信和日志测试域名。地址仅提供给出站校验，HTTPS 拨号始终固定在本地测试服务。
func sweepDNS(ctx context.Context, _, _ string) (net.Conn, error) {
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		_ = server.SetDeadline(time.Now().Add(3 * time.Second))
		var length uint16
		if binary.Read(server, binary.BigEndian, &length) != nil {
			return
		}
		raw := make([]byte, length)
		if _, err := io.ReadFull(server, raw); err != nil {
			return
		}
		var msg dnsmessage.Message
		if msg.Unpack(raw) != nil || len(msg.Questions) != 1 {
			return
		}
		q := msg.Questions[0]
		msg.Header = dnsmessage.Header{ID: msg.ID, Response: true, RecursionAvailable: true, RecursionDesired: true}
		msg.Additionals = nil
		switch q.Name.String() {
		case "sms-gateway.apisweep.example.", "log-forward.example.com.":
			if q.Type == dnsmessage.TypeA {
				msg.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, Type: dnsmessage.TypeA}, Body: &dnsmessage.AResource{A: [4]byte{93, 184, 216, 34}}}}
			}
		default:
			msg.RCode = dnsmessage.RCodeNameError
		}
		data, err := msg.Pack()
		if err == nil {
			_, _ = server.Write(append(binary.BigEndian.AppendUint16(nil, uint16(len(data))), data...))
		}
	}()
	return client, nil
}

func (p *sweepProviders) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Method + " " + r.Host + r.URL.Path {
	case "POST sms-gateway.apisweep.example/send":
		var sms struct {
			Phone     string
			Variables map[string]string
		}
		if r.Header.Get("Authorization") != "Bearer "+portalSMSToken || json.NewDecoder(r.Body).Decode(&sms) != nil || sms.Phone == "" || sms.Variables["code"] == "" {
			w.WriteHeader(400)
			return
		}
		p.codes.Store(sms.Phone, sms.Variables["code"])
		_, _ = io.WriteString(w, `{"messageId":"delivered"}`)
	case "POST log-forward.example.com/apisweep":
		var event map[string]any
		if json.NewDecoder(r.Body).Decode(&event) != nil || len(event) == 0 {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "POST openapi.alipay.com/gateway.do":
		if r.FormValue("app_id") != portalAlipayAppID || r.FormValue("method") != "alipay.system.oauth.token" || r.FormValue("code") == "" || r.FormValue("sign") == "" {
			w.WriteHeader(400)
			return
		}
		raw, _ := json.Marshal(map[string]string{"open_id": r.FormValue("code"), "access_token": "fixture"})
		_, _ = fmt.Fprintf(w, `{"alipay_system_oauth_token_response":%s,"sign":%q}`, raw, signRSA2(p.alipay, string(raw)))
	case "GET appleid.apple.com/auth/keys":
		enc := base64.RawURLEncoding
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kid": "sweep", "kty": "RSA", "alg": "RS256", "n": enc.EncodeToString(p.apple.N.Bytes()), "e": enc.EncodeToString(big.NewInt(int64(p.apple.E)).Bytes())}}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (c *caseCtx) deliveredCode(key string) string {
	c.s.t.Helper()
	value, ok := c.env().providers.codes.LoadAndDelete(key)
	if !ok {
		c.s.t.Fatalf("%s 本轮未收到验证码", c.op.key())
	}
	return value.(string)
}

// mustCall 保证准备失败直接定位到实际接口，参数和授权凭据不进入测试日志。
func (c *caseCtx) mustCall(key string, who identity, req request) map[string]any {
	c.s.t.Helper()
	res := c.call(key, who, req)
	if res.Status < 200 || res.Status >= 400 || res.Code != 0 {
		c.s.t.Fatalf("%s 准备 %s 失败 HTTP %d code=%d reason=%s", c.op.key(), key, res.Status, res.Code, res.Reason)
	}
	return dataMap(res.Data)
}
