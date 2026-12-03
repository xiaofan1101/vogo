package clientip

import (
	"crypto/tls"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveTrustedProxyChain(t *testing.T) {
	r, err := New([]string{"10.0.0.0/24", "2001:db8:1::/64"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ name, peer, xff, want string }{
		{"direct spoof", "192.0.2.1:1", "203.0.113.9", "192.0.2.1"},
		{"trusted proxy", "10.0.0.1:1", "192.0.2.1", "192.0.2.1"},
		{"multiple trusted hops", "10.0.0.1:1", "192.0.2.1, 10.0.0.2", "192.0.2.1"},
		{"ignore spoofed left", "10.0.0.1:1", "203.0.113.9, 192.0.2.1", "192.0.2.1"},
		{"malformed chain", "10.0.0.1:1", "unknown, 192.0.2.1", "10.0.0.1"},
		{"empty hop", "10.0.0.1:1", ", 192.0.2.1", "10.0.0.1"},
		{"oversized", "10.0.0.1:1", strings.Repeat("192.0.2.1,", 40), "10.0.0.1"},
		{"IPv6", "[2001:db8:1::2]:1", "2001:db8:2::3", "2001:db8:2::3"},
		{"mapped peer", "[::ffff:10.0.0.1]:1", "192.0.2.1", "192.0.2.1"},
		{"no header", "10.0.0.1:1", "", "10.0.0.1"},
		{"invalid peer", "bad", "192.0.2.1", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://local", nil)
			req.RemoteAddr = tt.peer
			req.Header.Set("X-Forwarded-For", tt.xff)
			req.Header.Set("X-Real-IP", "203.0.113.100")
			req.Header.Set("Forwarded", "for=203.0.113.101")
			if got := r.Resolve(req); got != tt.want {
				t.Fatalf("got %q want %q", got, tt.want)
			}
		})
	}
}

func TestInvalidProxyConfiguration(t *testing.T) {
	for _, cidr := range []string{"*", "10.0.0.1", "0.0.0.0/0", "::/0", "bad/24", "::ffff:10.0.0.0/120"} {
		if _, err := New([]string{cidr}); err == nil {
			t.Errorf("accepted unsafe CIDR %q", cidr)
		}
	}
}

// 协议只信任直连 TLS 或可信代理写入的 X-Forwarded-Proto：直连客户端伪造的转发头不生效。
func TestSchemeTrustsForwardedProtoOnlyFromTrustedProxies(t *testing.T) {
	r, err := New([]string{"10.0.0.0/24"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, peer string
		proto      []string
		tls        bool
		want       string
	}{
		{name: "plain direct", peer: "192.0.2.1:1", want: "http"},
		{name: "direct TLS", peer: "192.0.2.1:1", tls: true, want: "https"},
		{name: "direct spoof", peer: "192.0.2.1:1", proto: []string{"https"}, want: "http"},
		{name: "trusted proxy https", peer: "10.0.0.1:1", proto: []string{"https"}, want: "https"},
		{name: "trusted proxy case", peer: "10.0.0.1:1", proto: []string{"HTTPS"}, want: "https"},
		{name: "trusted proxy http", peer: "10.0.0.1:1", proto: []string{"http"}, want: "http"},
		{name: "trusted proxy without header", peer: "10.0.0.1:1", want: "http"},
		{name: "trusted proxy appended", peer: "10.0.0.1:1", proto: []string{"https, http"}, want: "http"},
		{name: "trusted proxy last header", peer: "10.0.0.1:1", proto: []string{"http", "https"}, want: "https"},
		{name: "trusted proxy unknown", peer: "10.0.0.1:1", proto: []string{"wss"}, want: "http"},
		{name: "invalid peer", peer: "bad", proto: []string{"https"}, want: "http"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://local", nil)
			req.RemoteAddr = tt.peer
			for _, value := range tt.proto {
				req.Header.Add("X-Forwarded-Proto", value)
			}
			if tt.tls {
				req.TLS = &tls.ConnectionState{}
			}
			if got := r.Scheme(req); got != tt.want {
				t.Fatalf("got %q want %q", got, tt.want)
			}
		})
	}
	var unconfigured *Resolver
	req := httptest.NewRequest("GET", "http://local", nil)
	req.RemoteAddr = "10.0.0.1:1"
	req.Header.Set("X-Forwarded-Proto", "https")
	if got := unconfigured.Scheme(req); got != "http" {
		t.Fatalf("an unconfigured resolver must ignore forwarding headers, got %q", got)
	}
}

func TestDefaultTrustsNoHeaders(t *testing.T) {
	r, _ := New(nil)
	req := httptest.NewRequest("GET", "http://local", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	req.Header.Set("X-Forwarded-For", "192.0.2.1")
	if got := r.Resolve(req); got != "127.0.0.1" {
		t.Fatal(got)
	}
}
