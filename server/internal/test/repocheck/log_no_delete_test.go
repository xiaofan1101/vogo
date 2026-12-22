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

// logRoutePrefixes 是各类日志的接口前缀：操作日志、后台和会员登录日志、系统任务日志、短信发送日志，以及按日志对待的记录和流水
// （任务执行记录和日志、任务告警事件、通知投递记录、配置变更记录、身份源同步记录、监控告警事件、积分和资金流水、签到记录）。
var logRoutePrefixes = []string{
	"/api/v1/admin/oper-log/", "/api/v1/admin/login-log/", "/api/v1/admin/member/login-log/",
	"/api/v1/admin/cron/log/", "/api/v1/admin/sms/log/", "/api/v1/admin/job-center/executions",
	"/api/v1/admin/job-center/alert-events", "/api/v1/admin/notification-center/deliveries", "/api/v1/admin/config/changes", "/api/v1/admin/config/security/changes",
	"/api/v1/admin/identity-source/runs", "/api/v1/admin/monitor/alert-incidents/", "/api/v1/admin/member/points-log/",
	"/api/v1/admin/member/balance-log/", "/api/v1/admin/member/checkin/",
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

// 回收站能永久删除记录，日志不能进回收站；consts.LogTables 要列全各类日志和按日志对待的记录、流水。
func TestLogTablesAreNotInTheRecycleBin(t *testing.T) {
	for _, table := range []string{
		"sys_log", "sys_login_log", "tenant_member_login_log", "sys_cron_log", "sms_send_log", "job_log_chunk",
		"job_execution", "job_execution_shard", "job_execution_attempt", "job_alert_event", "monitor_alert_delivery",
		"notification_delivery", "bot_message", "flow_event", "sys_config_change", "tenant_member_identity_event", "admin_identity_sync_run",
		"admin_identity_sync_item", "monitor_alert_incident", "tenant_member_points_log", "tenant_member_balance_log",
		"tenant_member_checkin",
	} {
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
