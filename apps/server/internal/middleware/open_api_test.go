package middleware

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestManagedAPIBoundaryDeniesUndeclaredAndAnonymousRoutes(t *testing.T) {
	// 门禁拒绝凭据时会记一次鉴权失败；换成桩计数，不写共享 Redis。
	useRateStore(t, &stubRateStore{})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.Use(CORS, ResponseHandler, OpenAPIGuard)
	called := false
	for _, path := range []string{"/api/v1/unregistered", "/api/v2/new-api", "/api/v1/configs/{appId}/{cluster}/{namespace}"} {
		server.BindHandler("GET:"+path, func(r *ghttp.Request) { called = true; r.Response.Write("must not execute") })
	}
	server.BindHandler("GET:/api/v1/health", func(r *ghttp.Request) { r.Response.Write("healthy") })
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	base := "http://" + listener.Addr().String()
	client := http.Client{Timeout: time.Second * 3}
	for _, path := range []string{"/api/v1/unregistered", "/api/v2/new-api", "/api/v1/configs/test/default/application"} {
		req, _ := http.NewRequest("GET", base+path, nil)
		req.Header.Set("Cookie", "admin_token=not-an-api-token")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("%s status=%d", path, res.StatusCode)
		}
	}
	if called {
		t.Fatal("denied request executed handler")
	}
	res, err := client.Get(base + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal("first-party health endpoint blocked")
	}
	req, _ := http.NewRequest("OPTIONS", base+"/api/v1/configs/test/default/application", nil)
	req.Header.Set("Origin", "https://external.example")
	req.Header.Set("Access-Control-Request-Method", "GET")
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 204 || res.Header.Get("Access-Control-Allow-Origin") != "*" || res.Header.Get("Access-Control-Allow-Credentials") == "true" {
		t.Fatal("managed API preflight must allow explicit token callers without ambient credentials")
	}
}
