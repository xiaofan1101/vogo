package middleware

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"vogo/internal/security/directory"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
)

func TestCORSAllowsOnlyTrustedCredentialedOrigins(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.BindMiddleware("/*", TraceID, CORS)
	var handled atomic.Int32
	server.BindHandler("/cors", func(r *ghttp.Request) {
		handled.Add(1)
		r.Response.Write("ok")
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
	client := http.Client{Timeout: 3 * time.Second}

	request, err := http.NewRequest(http.MethodGet, baseURL+"/cors", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", baseURL)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if got := response.Header.Get("Access-Control-Allow-Origin"); got != baseURL {
		t.Fatalf("trusted origin response header = %q, want %q", got, baseURL)
	}
	if response.Header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatal("trusted credentialed origin was not enabled")
	}

	request, err = http.NewRequest(http.MethodGet, baseURL+"/cors", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", "https://evil.example")
	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusForbidden || response.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("untrusted origin status=%d allow-origin=%q", response.StatusCode, response.Header.Get("Access-Control-Allow-Origin"))
	}

	beforePreflight := handled.Load()
	request, err = http.NewRequest(http.MethodOptions, baseURL+"/cors", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Origin", baseURL)
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || handled.Load() != beforePreflight {
		t.Fatalf("preflight status=%d handler before=%d after=%d", response.StatusCode, beforePreflight, handled.Load())
	}
}

func TestSAMLACSOriginExceptionIsLimitedToSignedFormRoute(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.BindMiddleware("/*", TraceID, CORS)
	server.BindHandler("/*", func(r *ghttp.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			r.Response.WriteStatus(http.StatusRequestEntityTooLarge)
			return
		}
		r.Response.Write("handled")
	})
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	base := fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
	for _, test := range []struct {
		method, path, media, body string
		status                    int
	}{
		{"POST", directory.SAMLACSPath, "application/x-www-form-urlencoded", "RelayState=value", 200},
		{"POST", directory.SAMLACSPath, "application/json", "{}", 415},
		{"POST", directory.SAMLACSPath + "?RelayState=value", "application/x-www-form-urlencoded", "", 415},
		{"GET", directory.SAMLACSPath, "application/x-www-form-urlencoded", "", 403},
		{"POST", "/api/v1/admin/auth/identity/callback", "application/x-www-form-urlencoded", "", 403},
		{"POST", directory.SAMLACSPath, "application/x-www-form-urlencoded", strings.Repeat("x", 3*directory.MaxSAMLResponse+513), 413},
	} {
		req, _ := http.NewRequest(test.method, base+test.path, strings.NewReader(test.body))
		req.Header.Set("Origin", "https://idp.example")
		req.Header.Set("Content-Type", test.media)
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != test.status || response.Header.Get("Access-Control-Allow-Credentials") != "" || response.Header.Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("route %s %s: status %d want %d", test.method, test.path, response.StatusCode, test.status)
		}
	}
	if got := sanitizeOperationBody("/api/v1/admin/auth/identity/saml/acs", `{"SAMLResponse":"signed-private-assertion","RelayState":"state-private"}`); strings.Contains(got, "private") {
		t.Fatal("SAML fields exposed in audit log")
	}
}
