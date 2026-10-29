package middleware

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/guid"

	systemconfig "vogo/internal/service/system/config"
)

// 请求体上限来自系统配置：上传接口跟随上传大小上限，其他接口用接口请求大小上限，超出时给出明确提示。
func TestRequestBodyLimitFollowsSystemConfig(t *testing.T) {
	limits := systemconfig.BodyLimits{RequestBytes: 1024, UploadBytes: 4096}
	baseURL := serveBodyLimit(t, func(context.Context) systemconfig.BodyLimits { return limits })

	for _, test := range []struct {
		name    string
		path    string
		size    int
		upload  bool
		allowed bool
	}{
		{name: "small json", path: "/api/v1/admin/user/edit", size: 512, allowed: true},
		{name: "json over the request limit", path: "/api/v1/admin/user/edit", size: 2048},
		{name: "upload over the request limit but within the upload limit", path: "/api/v1/admin/attachment/upload", size: 2048, upload: true, allowed: true},
		{name: "upload over the upload limit", path: "/api/v1/admin/attachment/upload", size: 8192, upload: true},
		{name: "multipart to a non-upload route uses the request limit", path: "/api/v1/admin/user/edit", size: 2048, upload: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			status, body := postBody(t, baseURL+test.path, test.size, test.upload)
			if test.allowed && (status != http.StatusOK || !strings.Contains(body, "read")) {
				t.Fatalf("request within the limit must reach the handler, status=%d body=%s", status, body)
			}
			if !test.allowed && !strings.Contains(body, "请求内容超过") {
				t.Fatalf("request over the limit must be rejected with a clear message, status=%d body=%s", status, body)
			}
		})
	}
}

// 每个带文件字段的接口都要登记为上传接口，否则会按接口请求大小上限拒绝文件。
func TestUploadRoutesCoverEveryFileUpload(t *testing.T) {
	meta := regexp.MustCompile(`path:"([^"]+)"`)
	err := filepath.WalkDir("../../api", func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, block := range strings.Split(string(source), "type ") {
			if !strings.Contains(block, "*ghttp.UploadFile") {
				continue
			}
			match := meta.FindStringSubmatch(block)
			if match == nil {
				return fmt.Errorf("%s: upload request without a route path", path)
			}
			if !uploadRouteSuffixRegistered(match[1]) {
				t.Errorf("%s: upload route %s is not registered as an upload route", path, match[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func uploadRouteSuffixRegistered(suffix string) bool {
	for route := range uploadRoutes {
		if strings.HasSuffix(route, suffix) {
			return true
		}
	}
	return false
}

func serveBodyLimit(t *testing.T, limits func(context.Context) systemconfig.BodyLimits) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := g.Server(guid.S())
	server.SetDumpRouterMap(false)
	server.SetClientMaxBodySize(0)
	if err = server.SetListener(listener); err != nil {
		t.Fatal(err)
	}
	server.BindMiddleware("/*", ResponseHandler, RequestBodyLimit(limits))
	handler := func(r *ghttp.Request) {
		if file := r.GetUploadFile("file"); file != nil {
			r.Response.Write("read ", file.Size)
			return
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			r.SetError(err)
			return
		}
		r.Response.Write("read ", len(data))
	}
	server.BindHandler("POST:/api/v1/admin/user/edit", handler)
	server.BindHandler("POST:/api/v1/admin/attachment/upload", handler)
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
}

func postBody(t *testing.T, url string, size int, upload bool) (int, string) {
	t.Helper()
	var body bytes.Buffer
	contentType := "application/json"
	if upload {
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("file", "data.bin")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write(bytes.Repeat([]byte("a"), size))
		_ = writer.Close()
		contentType = writer.FormDataContentType()
	} else {
		body.WriteString(`{"name":"` + strings.Repeat("a", size) + `"}`)
	}
	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Post(url, contentType, &body)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(data)
}
