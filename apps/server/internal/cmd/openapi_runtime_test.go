package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gmode"
	"github.com/gogf/gf/v2/util/guid"
)

func TestRuntimeOpenAPIUsesTheGeneratedContractAsItsSingleSource(t *testing.T) {
	runtimeSpec, err := os.ReadFile("admin-openapi.json")
	if err != nil {
		t.Fatalf("read runtime OpenAPI artifact: %v", err)
	}
	generatedSpec, err := os.ReadFile("../../../../docs/generated/admin-openapi.json")
	if err != nil {
		t.Fatalf("read generated OpenAPI artifact: %v", err)
	}
	if !json.Valid(runtimeSpec) || !bytes.Equal(runtimeSpec, generatedSpec) {
		t.Fatal("runtime /api.json artifact must exactly match docs/generated/admin-openapi.json")
	}
	cmdSource, err := os.ReadFile("cmd.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(cmdSource, []byte("bindAPIReference(s)")) {
		t.Fatal("server does not bind the generated runtime API reference")
	}
}

// 生产模式不对匿名请求公开接口清单；开发模式的文档页只加载固定版本、带 SRI 校验的 Redoc 脚本。
func TestAPIReferenceIsOnlyServedOutsideProductionMode(t *testing.T) {
	for mode, wantStatus := range map[string]int{
		gmode.PRODUCT: http.StatusNotFound, "Production": http.StatusNotFound,
		gmode.DEVELOP: http.StatusOK, gmode.TESTING: http.StatusOK,
	} {
		base := startAPIReferenceServer(t, mode)
		for _, path := range []string{openAPIPath, swaggerPath} {
			status, body := getAPIReference(t, base+path)
			if status != wantStatus {
				t.Fatalf("mode %s: GET %s = %d, want %d", mode, path, status, wantStatus)
			}
			if status == http.StatusOK && path == swaggerPath {
				for _, expected := range []string{`src="` + redocScriptURL + `"`, `integrity="` + redocScriptIntegrity + `"`, `crossorigin="anonymous"`} {
					if !strings.Contains(body, expected) {
						t.Fatalf("the API reference page must load a pinned, integrity-checked Redoc script, missing %s in %s", expected, body)
					}
				}
			}
		}
	}
	if strings.Contains(apiReferenceHTML, "latest") || !strings.HasPrefix(redocScriptIntegrity, "sha256-") || !strings.Contains(redocScriptURL, "@2.5.4/") {
		t.Fatal("the Redoc script must be pinned to an exact version with its sha256 integrity")
	}
}

func startAPIReferenceServer(t *testing.T, mode string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	if err := server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	bindAPIReferenceForMode(server, mode)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return "http://" + listener.Addr().String()
}

func getAPIReference(t *testing.T, target string) (int, string) {
	t.Helper()
	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}
