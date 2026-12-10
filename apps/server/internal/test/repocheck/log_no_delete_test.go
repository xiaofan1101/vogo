package repocheck

import (
	"encoding/json"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/library/recyclecatalog"
)

// 日志谁都删不掉：没有删除、清空日志的接口，回收站里也没有日志。接口清单取自 Server 实际注册的路由
// （router/admin-openapi.json，由 TestGeneratedFilesAreCurrent 保证是最新的）。

// logRoutePrefixes 是各类日志的接口前缀：操作日志、后台和会员登录日志、系统任务日志、短信发送日志、任务中心执行日志。
var logRoutePrefixes = []string{
	"/api/v1/admin/oper-log/", "/api/v1/admin/login-log/", "/api/v1/admin/member/login-log/",
	"/api/v1/admin/cron/log/", "/api/v1/admin/sms/log/", "/api/v1/admin/job-center/executions/logs",
}

// readOnlyLogRoutePrefixes 是只能查看的日志：操作日志和登录日志除了查看没有别的操作。系统任务日志可以重试、确认结果，
// 不在这里，但同样不能删除。
var readOnlyLogRoutePrefixes = []string{"/api/v1/admin/oper-log/", "/api/v1/admin/login-log/", "/api/v1/admin/member/login-log/"}

var deletionActions = []string{"delete", "batch-delete", "clean", "clear", "purge", "remove", "truncate"}

func TestLogsHaveNoDeleteRoutes(t *testing.T) {
	found := map[string]bool{}
	for route, operations := range adminOpenAPIPaths(t) {
		prefix := matchingPrefix(route, logRoutePrefixes)
		if prefix == "" {
			continue
		}
		found[prefix] = true
		if slices.Contains(deletionActions, path.Base(route)) {
			t.Errorf("logs must not be deletable, but %s is registered", route)
		}
		if matchingPrefix(route, readOnlyLogRoutePrefixes) == "" {
			continue
		}
		for method := range operations {
			if method := strings.ToUpper(method); isHTTPMethod(method) && method != http.MethodGet {
				t.Errorf("operation and login logs must be read-only, but %s %s is registered", method, route)
			}
		}
	}
	for _, prefix := range logRoutePrefixes {
		if !found[prefix] {
			t.Errorf("no route found under %s; the log route prefixes are out of date", prefix)
		}
	}
}

// 回收站能永久删除记录，日志不能进回收站；consts.LogTables 要列全六类日志。
func TestLogTablesAreNotInTheRecycleBin(t *testing.T) {
	for _, table := range []string{"sys_log", "sys_login_log", "tenant_member_login_log", "sys_cron_log", "sms_send_log", "job_log_chunk"} {
		if !slices.Contains(consts.LogTables, table) {
			t.Errorf("consts.LogTables must list %s", table)
		}
	}
	for key, resource := range recyclecatalog.DeletedDataResources {
		if slices.Contains(consts.LogTables, resource.Table) {
			t.Errorf("recycle bin resource %s holds the log table %s; logs must not be deletable", key, resource.Table)
		}
	}
}

func adminOpenAPIPaths(t *testing.T) map[string]map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile("../../router/admin-openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err = json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	return spec.Paths
}

func matchingPrefix(route string, prefixes []string) string {
	for _, prefix := range prefixes {
		if strings.HasPrefix(route, prefix) {
			return prefix
		}
	}
	return ""
}

func isHTTPMethod(method string) bool {
	return slices.Contains([]string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodOptions, http.MethodTrace}, method)
}
