package cmd

import (
	"net"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/security/ratelimit"
)

func stubSiteFile(status int, body string) ghttp.HandlerFunc {
	return func(r *ghttp.Request) {
		r.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		r.Response.WriteStatus(status, body)
	}
}

// robots.txt、sitemap.xml 是路由处理器，先于 404 回退匹配，不会拿到门户入口页；处理器返回的 404（解析不到租户）
// 也要原样返回，不能被回退改写成 200 的入口页。门户的其他深链接仍回退到入口页。
func TestSiteFilesAreServedBeforeThePortalFallback(t *testing.T) {
	const portalHTML = "<!doctype html><title>Portal</title>"
	baseURL := startFrontendTestServerWith(t, portalHTML, false, func(server *ghttp.Server) {
		bindSiteFileRoutes(server, stubSiteFile(http.StatusOK, "User-agent: *\n"), stubSiteFile(http.StatusNotFound, "Not Found"))
	})

	response, body := requestFrontend(t, http.MethodGet, baseURL+robotsPath)
	if response.StatusCode != http.StatusOK || body != "User-agent: *\n" || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("robots.txt: status=%d content-type=%q body=%q", response.StatusCode, response.Header.Get("Content-Type"), body)
	}
	response, body = requestFrontend(t, http.MethodHead, baseURL+robotsPath)
	if response.StatusCode != http.StatusOK || body != "" {
		t.Fatalf("robots.txt HEAD: status=%d body=%q", response.StatusCode, body)
	}
	response, body = requestFrontend(t, http.MethodGet, baseURL+sitemapPath)
	if response.StatusCode != http.StatusNotFound || body != "Not Found" {
		t.Fatalf("sitemap.xml 404 must not fall back to the portal entry: status=%d body=%q", response.StatusCode, body)
	}
	response, body = requestFrontend(t, http.MethodGet, baseURL+"/news/missing")
	if response.StatusCode != http.StatusOK || body != portalHTML {
		t.Fatalf("portal deep link: status=%d body=%q", response.StatusCode, body)
	}
}

// 站点文件不在 /api 下，全局限流按 ratelimit 类别表里的站点文件条目计数：实际绑定的每个站点文件路由都要在表里归入 portal，
// 表里的站点文件条目也都要实际绑定。
func TestBoundSiteFilesMatchTheRateLimitTable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	stub := stubSiteFile(http.StatusOK, "ok")
	bindSiteFileRoutes(server, stub, stub)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })

	bound := map[string]bool{}
	for _, item := range server.GetRoutes() {
		if !item.IsServiceHandler {
			continue
		}
		key := strings.ToUpper(item.Method) + " " + item.Route
		bound[key] = true
		if !ratelimit.IsSiteFileRoute(item.Route) || !isSiteFilePath(item.Route) {
			t.Errorf("%s is bound as a site file but is not registered as one", key)
		}
		if class, listed := ratelimit.Listed(item.Method, item.Route); !listed || class != ratelimit.ClassPortal {
			t.Errorf("%s must be counted as %s, got %q (listed=%t)", key, ratelimit.ClassPortal, class, listed)
		}
	}
	if len(bound) != 4 {
		t.Fatalf("site file routes = %v, want GET and HEAD for robots.txt and sitemap.xml", bound)
	}
	for _, key := range ratelimit.ListedRoutes() {
		if _, route, _ := strings.Cut(key, " "); ratelimit.IsSiteFileRoute(route) && !bound[key] {
			t.Errorf("rate limit class table lists site file %s, which is not bound", key)
		}
	}
}

// cmd.go 用门户控制器的处理器注册站点文件。
func TestCmdBindsThePortalSiteFileHandlers(t *testing.T) {
	source, err := os.ReadFile("cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(source), "bindSiteFileRoutes(s, clientApi.Portal.Robots, clientApi.Portal.Sitemap)") != 1 {
		t.Fatal("cmd.go must bind the portal robots.txt and sitemap.xml handlers exactly once")
	}
}
