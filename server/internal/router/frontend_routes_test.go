package router

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gres"
	"github.com/gogf/gf/v2/util/guid"

	"vogo/internal/middleware"
)

func TestFrontendRootWithoutPortalReturnsNotFound(t *testing.T) {
	baseURL := startFrontendTestServer(t, "", false)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		t.Run(method, func(t *testing.T) {
			response, _ := requestFrontend(t, method, baseURL+"/")
			if response.StatusCode != http.StatusNotFound || response.Header.Get("Location") != "" {
				t.Fatalf("empty portal root: status=%d location=%q, want 404", response.StatusCode, response.Header.Get("Location"))
			}
		})
	}
	response, body := requestFrontend(t, http.MethodGet, baseURL+"/admin/")
	if response.StatusCode != http.StatusOK || body != "<!doctype html><title>Admin</title>" {
		t.Fatalf("admin entry: status=%d body=%q", response.StatusCode, body)
	}
	response, _ = requestFrontend(t, http.MethodGet, baseURL+"/api/v1/missing")
	if response.StatusCode != http.StatusNotFound || response.Header.Get("Location") != "" {
		t.Fatalf("missing API: status=%d location=%q", response.StatusCode, response.Header.Get("Location"))
	}
}

func TestFrontendRootServesDeployedPortal(t *testing.T) {
	const portalHTML = "<!doctype html><title>Portal</title>"
	for _, embedded := range []bool{false, true} {
		t.Run(fmt.Sprintf("embedded=%t", embedded), func(t *testing.T) {
			baseURL := startFrontendTestServer(t, portalHTML, embedded)
			response, body := requestFrontend(t, http.MethodGet, baseURL+"/")
			if response.StatusCode != http.StatusOK || body != portalHTML || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") {
				t.Fatalf("portal entry: status=%d content-type=%q body=%q", response.StatusCode, response.Header.Get("Content-Type"), body)
			}
			response, body = requestFrontend(t, http.MethodHead, baseURL+"/")
			if response.StatusCode != http.StatusOK || body != "" {
				t.Fatalf("portal HEAD: status=%d body=%q", response.StatusCode, body)
			}
		})
	}
}

// 官网和后台都是前端路由：直接打开或刷新深链接时，服务端要按 HTML 返回入口页。404 状态处理在全局中间件之后执行，
// ResponseHandler 已经写入 404 的 JSON 信封，回退时必须清掉；缺失的静态资源和接口仍返回 404。
func TestFrontendDeepLinksServeTheEntryPage(t *testing.T) {
	const portalHTML = "<!doctype html><title>Portal</title>"
	for _, embedded := range []bool{false, true} {
		t.Run(fmt.Sprintf("embedded=%t", embedded), func(t *testing.T) {
			baseURL := startFrontendTestServer(t, portalHTML, embedded)
			for path, want := range map[string]string{
				"/news/1":               portalHTML,
				"/docs/getting-started": portalHTML,
				"/admin/system/user":    "<!doctype html><title>Admin</title>",
			} {
				response, body := requestFrontend(t, http.MethodGet, baseURL+path)
				if response.StatusCode != http.StatusOK || body != want || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") ||
					response.Header.Get("Cache-Control") != "no-cache" {
					t.Fatalf("%s: status=%d content-type=%q cache-control=%q body=%q", path, response.StatusCode,
						response.Header.Get("Content-Type"), response.Header.Get("Cache-Control"), body)
				}
			}
			for _, path := range []string{"/assets/missing-1a2b3c.js", "/admin/assets/missing.css"} {
				response, body := requestFrontend(t, http.MethodGet, baseURL+path)
				if response.StatusCode != http.StatusNotFound || strings.Contains(body, "<title>") {
					t.Fatalf("missing asset %s: status=%d body=%q", path, response.StatusCode, body)
				}
			}
			response, body := requestFrontend(t, http.MethodGet, baseURL+"/api/v1/missing")
			if response.StatusCode != http.StatusNotFound || !json.Valid([]byte(body)) {
				t.Fatalf("missing API: status=%d body=%q, want a JSON 404", response.StatusCode, body)
			}
		})
	}
}

func startFrontendTestServer(t *testing.T, portalHTML string, embedded bool) string {
	t.Helper()
	return startFrontendTestServerWith(t, portalHTML, embedded, nil)
}

// startFrontendTestServerWith 在启动前用 bind 绑定额外的路由（如站点文件）。
func startFrontendTestServerWith(t *testing.T, portalHTML string, embedded bool, bind func(*ghttp.Server)) string {
	t.Helper()
	root := t.TempDir()
	portalRoot, adminRoot := filepath.Join(root, "portal"), filepath.Join(root, "admin")
	for _, directory := range []string{portalRoot, adminRoot} {
		if err := os.Mkdir(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if portalHTML != "" {
		if err := os.WriteFile(filepath.Join(portalRoot, "index.html"), []byte(portalHTML), 0o644); err != nil {
			t.Fatal(err)
		}
		if embedded {
			indexPath := filepath.Join(portalRoot, "index.html")
			packed, err := gres.PackWithOption(indexPath, gres.Option{Prefix: portalRoot})
			if err != nil {
				t.Fatal(err)
			}
			if err := gres.Add(string(packed)); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(indexPath); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(adminRoot, "index.html"), []byte("<!doctype html><title>Admin</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(portalRoot, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(portalRoot, "assets", "app-1a2b3c.js"), []byte("export {}"), 0o644); err != nil {
		t.Fatal(err)
	}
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
	bindSecurityHeaders(server)
	bindFrontendRoutes(server, portalRoot, adminRoot)
	if bind != nil {
		bind(server)
	}
	server.Use(middleware.ResponseHandler)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
}

func requestFrontend(t *testing.T, method, url string) (*http.Response, string) {
	t.Helper()
	client := http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	request, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(body)
}

// 启动时 AddStaticPath 要求门户和后台的静态目录存在；仓库用 .gitkeep 保留这两个目录，构建时再放入前端产物。
func TestFrontendStaticResourceDirectoriesExist(t *testing.T) {
	for _, dir := range []string{"portal", "admin"} {
		info, err := os.Stat(filepath.Join("..", "..", "resource", "public", dir))
		if err != nil || !info.IsDir() {
			t.Fatalf("resource/public/%s must exist: %v", dir, err)
		}
	}
}
