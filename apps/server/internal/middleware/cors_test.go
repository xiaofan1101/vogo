package middleware

import (
	"fmt"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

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
