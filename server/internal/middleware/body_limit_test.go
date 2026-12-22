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

// 请求体上限来自系统配置：上传接口跟随上传大小上限并留出表单余量，其他接口用接口请求大小上限；
// 超出时不管是否声明长度，都提示配置的上限。
func TestRequestBodyLimitFollowsSystemConfig(t *testing.T) {
	limits := systemconfig.BodyLimits{RequestBytes: 1024, UploadBytes: 1 << 20}
	baseURL := serveBodyLimit(t, func(context.Context) systemconfig.BodyLimits { return limits })
	const uploadLimitMessage = "请求内容超过 1 MB 上限"

	for _, test := range []struct {
		name    string
		path    string
		size    int
		upload  bool
		chunked bool
		allowed bool
		message string
	}{
		{name: "small json", path: "/api/v1/admin/user/create", size: 512, allowed: true},
		{name: "json over the request limit", path: "/api/v1/admin/user/create", size: 2048, message: "请求内容超过"},
		{name: "upload over the request limit but within the upload limit", path: "/api/v1/admin/attachment/upload", size: 2048, upload: true, allowed: true},
		{name: "upload of exactly the upload limit", path: "/api/v1/admin/attachment/upload", size: 1 << 20, upload: true, allowed: true},
		{name: "upload over the upload limit", path: "/api/v1/admin/attachment/upload", size: 2<<20 + 64<<10, upload: true, message: uploadLimitMessage},
		{name: "multipart to a non-upload route uses the request limit", path: "/api/v1/admin/user/create", size: 2048, upload: true, message: "请求内容超过"},
		{name: "chunked upload of exactly the upload limit", path: "/api/v1/admin/attachment/upload", size: 1 << 20, upload: true, chunked: true, allowed: true},
		{name: "chunked upload over the upload limit", path: "/api/v1/admin/attachment/upload", size: 2<<20 + 64<<10, upload: true, chunked: true, message: uploadLimitMessage},
		{name: "chunked json over the request limit", path: "/api/v1/admin/user/create", size: 2048, chunked: true, message: "请求内容超过"},
		// 大文件的分片接口按一片（8 MB）限制，不跟随更小的上传大小上限。
		{name: "a full chunk above the upload limit", path: "/api/v1/admin/attachment/chunk/upload", size: 8 << 20, upload: true, allowed: true},
		{name: "a chunk over one chunk", path: "/api/v1/admin/attachment/chunk/upload", size: 9<<20 + 64<<10, upload: true, message: "请求内容超过 8 MB 上限"},
	} {
		t.Run(test.name, func(t *testing.T) {
			status, body := postBody(t, baseURL+test.path, test.size, test.upload, test.chunked)
			if test.allowed && (status != http.StatusOK || !strings.Contains(body, "read")) {
				t.Fatalf("request within the limit must reach the handler, status=%d body=%s", status, body)
			}
			if !test.allowed && (status != http.StatusRequestEntityTooLarge || !strings.Contains(body, test.message)) {
				t.Fatalf("request over the limit must be rejected with %q, status=%d body=%s", test.message, status, body)
			}
		})
	}
}

func TestCSVBodyLimitUsesLowerOfImportAndPlatformLimits(t *testing.T) {
	for _, platform := range []int{1, 100} {
		limit := min(platform, 5)
		baseURL := serveBodyLimit(t, func(context.Context) systemconfig.BodyLimits {
			return systemconfig.BodyLimits{RequestBytes: 1024, UploadBytes: int64(platform) << 20}
		})
		for _, resource := range []string{"user", "member"} {
			url := baseURL + "/api/v1/admin/" + resource + "/import"
			t.Run(fmt.Sprintf("%s-%dMB", resource, platform), func(t *testing.T) {
				if status, body := postBody(t, url, limit<<20, true, false); status != http.StatusOK || !strings.Contains(body, "read") {
					t.Fatalf("exact file limit must allow multipart overhead: %d %s", status, body)
				}
				for _, chunked := range []bool{false, true} {
					status, body := postBody(t, url, limit<<20+multipartOverheadBytes+1, true, chunked)
					if status != http.StatusRequestEntityTooLarge || !strings.Contains(body, fmt.Sprintf("请求内容超过 %d MB 上限", limit)) {
						t.Fatalf("oversized import reached handler (chunked=%v): %d %s", chunked, status, body)
					}
				}
			})
		}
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

// uploadRouteSuffixRegistered 确认普通上传、CSV 导入和分片上传都已登记。
func uploadRouteSuffixRegistered(suffix string) bool {
	for _, routes := range []map[string]bool{uploadRoutes, csvImportRoutes, chunkUploadRoutes} {
		for route := range routes {
			if strings.HasSuffix(route, suffix) {
				return true
			}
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
	server.BindHandler("POST:/api/v1/admin/user/create", handler)
	server.BindHandler("POST:/api/v1/admin/user/import", handler)
	server.BindHandler("POST:/api/v1/admin/member/import", handler)
	server.BindHandler("POST:/api/v1/admin/attachment/upload", handler)
	server.BindHandler("POST:/api/v1/admin/attachment/chunk/upload", handler)
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Shutdown() })
	return fmt.Sprintf("http://127.0.0.1:%d", server.GetListenedPort())
}

// chunked 为真时不声明长度，模拟分块传输的请求。
func postBody(t *testing.T, url string, size int, upload, chunked bool) (int, string) {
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
	var reader io.Reader = &body
	if chunked {
		reader = io.MultiReader(&body)
	}
	response, err := client.Post(url, contentType, reader)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(data)
}
