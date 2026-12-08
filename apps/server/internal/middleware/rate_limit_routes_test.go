package middleware

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"vogo/hack/contract"
	"vogo/internal/security/ratelimit"
	systemopenapi "vogo/internal/service/system/openapi"
)

// boundEndpoints 枚举 internal/router 实际绑定的全部路由（方法 + 完整路由模板），来源与接口契约生成相同。
func boundEndpoints(t *testing.T) []contract.Endpoint {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	spec, err := contract.Generate(root)
	if err != nil {
		t.Fatalf("enumerate bound routes: %v", err)
	}
	if len(spec.Endpoints) < 300 {
		t.Fatalf("route enumeration looks incomplete: %d endpoints", len(spec.Endpoints))
	}
	return spec.Endpoints
}

// 每条已绑定的 /api 路由都有限流类别；后台以外的路由必须在类别表里显式列出；类别表没有指向不存在路由的条目。
func TestEveryBoundRouteHasARateLimitClass(t *testing.T) {
	bound := map[string]bool{}
	for _, endpoint := range boundEndpoints(t) {
		bound[endpoint.Method+" "+endpoint.Path] = true
		if !strings.HasPrefix(endpoint.Path, "/api/") {
			t.Errorf("%s %s is outside /api and would bypass rate limiting", endpoint.Method, endpoint.Path)
			continue
		}
		class := ratelimit.ClassFor(endpoint.Method, endpoint.Path)
		if _, counted := ratelimit.LimitsFor(class, ratelimit.CredentialToken); !counted && class != ratelimit.ClassExempt {
			t.Errorf("%s %s resolves to class %q without limits", endpoint.Method, endpoint.Path, class)
		}
		if _, listed := ratelimit.Listed(endpoint.Method, endpoint.Path); !listed && !ratelimit.IsAdminRoute(endpoint.Path) {
			t.Errorf("%s %s must be listed in the rate limit class table", endpoint.Method, endpoint.Path)
		}
	}
	for _, key := range ratelimit.ListedRoutes() {
		// 站点文件不是接口契约里的路由，由 internal/router 的站点文件契约测试核对它们实际绑定。
		if _, route, _ := strings.Cut(key, " "); ratelimit.IsSiteFileRoute(route) {
			continue
		}
		if !bound[key] {
			t.Errorf("rate limit class table lists %s, which is not bound", key)
		}
	}
}

// 高成本写：导出创建与同步导出、导入、恢复/清除、重置密码、批量操作、任务触发、打包与文件下载，人工逐次触发，额度较低。
// 高成本只读：统计、监控、存储用量、预览、签名链接，页面加载、自动刷新和防抖预览会反复调用，额度按前端调用频率留足。
// 文件管理每次翻页都取的附件用量按普通读计数。
func TestHighCostAdminRoutesAreClassifiedByCostAndFrequency(t *testing.T) {
	for class, keys := range map[ratelimit.Class][]string{
		ratelimit.ClassAdminCostlyWrite: {
			"POST /api/v1/admin/export-task/create",
			"GET /api/v1/admin/config-center/items/export",
			"POST /api/v1/admin/dict-type/export",
			"POST /api/v1/admin/platform/backup/export",
			"GET /api/v1/admin/platform/backup/download",
			"POST /api/v1/admin/user/import",
			"POST /api/v1/admin/member/import",
			"POST /api/v1/admin/dict-type/import",
			"POST /api/v1/admin/config-center/items/import",
			"POST /api/v1/admin/platform/backup/restore",
			"POST /api/v1/admin/user/reset-password",
			"POST /api/v1/admin/member/reset-password",
			"POST /api/v1/admin/user/delete",
			"POST /api/v1/admin/user/status",
			"POST /api/v1/admin/deleted-data/restore",
			"POST /api/v1/admin/deleted-data/purge",
			"POST /api/v1/admin/identity-source/preview",
			"POST /api/v1/admin/job-center/jobs/trigger",
			"POST /api/v1/admin/cron/run",
			"GET /api/v1/admin/attachment/download",
			"POST /api/v1/admin/agent-manager/configurations/package",
		},
		ratelimit.ClassAdminCostlyRead: {
			"POST /api/v1/admin/notification-center/templates/preview",
			"POST /api/v1/admin/sms/preview",
			"POST /api/v1/admin/role/scope-preview",
			"POST /api/v1/admin/deleted-data/preview",
			"GET /api/v1/admin/platform/gen/preview",
			"GET /api/v1/admin/dashboard/stats",
			"GET /api/v1/admin/platform/tenant/stats",
			"GET /api/v1/admin/monitor/info",
			"GET /api/v1/admin/monitor/overview",
			"GET /api/v1/admin/monitor/hosts/trend",
			"GET /api/v1/admin/storage-config/usage",
			"GET /api/v1/admin/attachment/sign-url",
		},
		ratelimit.ClassAdminRead: {
			"GET /api/v1/admin/attachment/usage",
		},
		ratelimit.ClassAdminBulkRead: {
			"GET /api/v1/admin/identity-source/organization-units",
			"GET /api/v1/admin/role/workspace",
		},
		ratelimit.ClassAdminUpload: {
			"POST /api/v1/admin/attachment/upload",
			"POST /api/v1/admin/member/avatar/upload",
			"POST /api/v1/admin/user/avatar/upload",
		},
	} {
		for _, key := range keys {
			method, route, _ := strings.Cut(key, " ")
			if got := ratelimit.ClassFor(method, route); got != class {
				t.Errorf("%s must be %s, got %s", key, class, got)
			}
		}
	}
}

// readOnlyCostlyPOSTs 是高成本只读类里允许的 POST：只渲染模板、模拟编码或计算影响范围，不写数据、不对外发送。
var readOnlyCostlyPOSTs = map[string]bool{
	"POST /api/v1/admin/notification-center/templates/preview": true,
	"POST /api/v1/admin/notification-center/channels/simulate": true,
	"POST /api/v1/admin/sms/preview":                           true,
	"POST /api/v1/admin/role/scope-preview":                    true,
	"POST /api/v1/admin/deleted-data/preview":                  true,
}

// 高成本只读的额度是高成本写的数倍，写接口不能放进这一类：这一类只允许 GET 和登记过的只读 POST。
func TestCostlyReadClassOnlyContainsReadOnlyRoutes(t *testing.T) {
	for _, key := range ratelimit.ListedRoutes() {
		method, route, _ := strings.Cut(key, " ")
		if ratelimit.ClassFor(method, route) != ratelimit.ClassAdminCostlyRead {
			continue
		}
		if method != "GET" && !readOnlyCostlyPOSTs[key] {
			t.Errorf("%s is in %s but is not a GET or a registered read-only POST", key, ratelimit.ClassAdminCostlyRead)
		}
	}
	for key := range readOnlyCostlyPOSTs {
		method, route, _ := strings.Cut(key, " ")
		if class := ratelimit.ClassFor(method, route); class != ratelimit.ClassAdminCostlyRead {
			t.Errorf("read-only POST %s is registered but classified as %s", key, class)
		}
	}
}

// multipartRoutes 从运行时接口文档（与 internal/router 绑定的路由同源生成，go test ./hack/contract 保证一致）取出接受文件上传的路由。
func multipartRoutes(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "router", "admin-openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Paths map[string]map[string]struct {
			RequestBody struct {
				Content map[string]any `json:"content"`
			} `json:"requestBody"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	var routes []string
	for path, operations := range document.Paths {
		for method, operation := range operations {
			if _, ok := operation.RequestBody.Content["multipart/form-data"]; ok {
				routes = append(routes, strings.ToUpper(method)+" "+path)
			}
		}
	}
	if len(routes) == 0 {
		t.Fatal("no multipart upload routes found in the runtime OpenAPI document")
	}
	return routes
}

// 上传类只放文件上传：接受 multipart 文件的后台路由必须归入上传类，或作为导入归入高成本写；上传类里的路由都必须接受文件。
// 大结果只读类只放 GET。
func TestUploadAndBulkReadClassesHoldOnlyTheirRoutes(t *testing.T) {
	uploads := map[string]bool{}
	for _, key := range multipartRoutes(t) {
		uploads[key] = true
		method, route, _ := strings.Cut(key, " ")
		switch class := ratelimit.ClassFor(method, route); {
		case class == ratelimit.ClassAdminUpload:
		case class == ratelimit.ClassAdminCostlyWrite && strings.HasSuffix(route, "/import"):
		default:
			t.Errorf("%s accepts file uploads and must be %s (or %s for imports), got %s", key, ratelimit.ClassAdminUpload, ratelimit.ClassAdminCostlyWrite, class)
		}
	}
	for _, key := range ratelimit.ListedRoutes() {
		method, route, _ := strings.Cut(key, " ")
		switch ratelimit.ClassFor(method, route) {
		case ratelimit.ClassAdminUpload:
			if !uploads[key] {
				t.Errorf("%s is in %s but does not accept a file upload", key, ratelimit.ClassAdminUpload)
			}
		case ratelimit.ClassAdminBulkRead:
			if method != "GET" {
				t.Errorf("%s is in %s but is not a GET", key, ratelimit.ClassAdminBulkRead)
			}
		}
	}
}

// costlyRouteToken 是常见的高成本接口用词。后台路由的任一路径段（按 - 拆开）出现这些词时，必须在类别表里显式归类，
// 新增的导出、导入、预览、统计、触发、下载类接口不会悄悄落进普通读写的额度。
var costlyRouteToken = regexp.MustCompile(`^(export|import|reset|batch|preview|stats|overview|trigger|run|download|sign|archive|sync|test|restore|purge|migrate|retry|simulate|send|execute|clean|clear|reconcile|stream|trend|usage|search|health|readiness|apply|upload|tree)$`)

func TestAdminRoutesThatLookCostlyAreExplicitlyClassified(t *testing.T) {
	for _, endpoint := range boundEndpoints(t) {
		if !ratelimit.IsAdminRoute(endpoint.Path) {
			continue
		}
		if _, listed := ratelimit.Listed(endpoint.Method, endpoint.Path); listed {
			continue
		}
		for _, segment := range strings.Split(strings.TrimPrefix(endpoint.Path, ratelimit.AdminRoutePrefix), "/") {
			for _, token := range strings.Split(segment, "-") {
				if costlyRouteToken.MatchString(token) {
					t.Errorf("%s %s looks high-cost (%q); classify it explicitly in the rate limit class table", endpoint.Method, endpoint.Path, token)
				}
			}
		}
	}
}

// 长连接只在建立时计一次：后台 SSE 归入长连接类；开放接口目录里的接口全部按凭据计数，订阅接口归入开放长轮询类。
func TestLongLivedAndOpenAPIRoutesUseTheirOwnClasses(t *testing.T) {
	for _, endpoint := range boundEndpoints(t) {
		class := ratelimit.ClassFor(endpoint.Method, endpoint.Path)
		if strings.HasSuffix(endpoint.Path, "/stream") && class != ratelimit.ClassAdminStream {
			t.Errorf("%s %s streams events and must be %s, got %s", endpoint.Method, endpoint.Path, ratelimit.ClassAdminStream, class)
		}
		code := systemopenapi.OpenAPICodeForRoute(endpoint.Method, endpoint.Path)
		isOpen := class == ratelimit.ClassOpenAPI || class == ratelimit.ClassOpenStream
		if (code != "") != isOpen {
			t.Errorf("%s %s: open API code %q does not match rate limit class %s", endpoint.Method, endpoint.Path, code, class)
		}
		if code == systemopenapi.OpenAPIConfigSubscribe && class != ratelimit.ClassOpenStream {
			t.Errorf("%s %s is the configuration long poll and must be %s", endpoint.Method, endpoint.Path, ratelimit.ClassOpenStream)
		}
	}
}
