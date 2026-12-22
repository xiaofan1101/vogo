package exporttask

import (
	"reflect"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/library/fieldpolicy"
	systemaccess "vogo/internal/service/system/access"
)

func TestNormalizeExportTaskQueryUsesPerTypeWhitelist(t *testing.T) {
	query, err := normalizeExportTaskQuery("member", map[string]any{"keyword": " alice ", "groupId": "12", "status": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if query["keyword"] != "alice" || query["groupId"] != int64(12) || query["status"] != 1 {
		t.Fatalf("normalized query=%#v", query)
	}
	if _, err = normalizeExportTaskQuery("member", map[string]any{"tenantId": "other"}); err == nil {
		t.Fatal("tenant selector must never be accepted from an export query")
	}
	if _, err = normalizeExportTaskQuery("unknown", map[string]any{}); err == nil {
		t.Fatal("unknown export type must be rejected")
	}
}

func TestAsyncExportLimitsRemainBounded(t *testing.T) {
	if maxExportTaskRows != 50_000 {
		t.Fatalf("max rows=%d", maxExportTaskRows)
	}
	if exportTaskPageSize < 1 || exportTaskPageSize > 1000 {
		t.Fatalf("page size=%d is not bounded", exportTaskPageSize)
	}
}

// 导出操作日志与列表页一样按模块筛选：只认模块列表里的模块，标题关键字已不再是筛选条件。
func TestOperationLogExportFiltersByKnownModule(t *testing.T) {
	query, err := normalizeExportTaskQuery("oper_log", map[string]any{"module": "role"})
	if err != nil || query["module"] != "role" {
		t.Fatalf("query = %v, err = %v, want the role module kept", query, err)
	}
	if _, err := normalizeExportTaskQuery("oper_log", map[string]any{"module": "no-such-module"}); err == nil {
		t.Fatal("an unknown module must be rejected when the export is created")
	}
	if _, err := normalizeExportTaskQuery("oper_log", map[string]any{"title": "角色"}); err == nil {
		t.Fatal("the title keyword is no longer an operation log filter")
	}
}

func TestExportStatusFilterFollowsEachListPage(t *testing.T) {
	if _, err := normalizeExportTaskQuery("oper_log", map[string]any{"status": 3}); err != nil {
		t.Fatalf("operation logs can be filtered by the pending-confirmation status: %v", err)
	}
	for _, exportType := range []string{"login_log", "user", "member"} {
		if _, err := normalizeExportTaskQuery(exportType, map[string]any{"status": 3}); err == nil {
			t.Fatalf("%s has no status 3", exportType)
		}
	}
}

// 生成时记下的数据范围随任务保存成 JSON，按 ORM 读取 jsonb 的方式读回后部门 ID 不能丢精度；
// 每种导出类型都要有对应的数据范围列。
func TestExportTaskEnvelopeKeepsTheDataScopeSnapshot(t *testing.T) {
	for exportType := range exportTypePermissions {
		if _, ok := exportDataScopeColumns[exportType]; !ok {
			t.Fatalf("export type %q has no data scope columns", exportType)
		}
	}
	scope := systemaccess.DataScopeCoverage{Self: true, DeptIds: []int64{2123562312659898369, 2123562312659898371}}
	stored := gjson.New(exportTaskEnvelope{ActorUserId: 2123562312659898373, ActorSessionVersion: 1, Filters: map[string]any{}, DataScope: &scope}).MustToJson()
	loaded := new(gjson.Json)
	if err := loaded.UnmarshalValue(stored); err != nil {
		t.Fatal(err)
	}
	envelope, err := decodeExportTaskEnvelope(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if envelope.DataScope == nil || !reflect.DeepEqual(*envelope.DataScope, scope) {
		t.Fatalf("the data scope snapshot must survive storage, got %+v from %s", envelope.DataScope, stored)
	}
}

func TestExportPreflightBoundaries(t *testing.T) {
	for _, c := range []struct {
		n                  int
		confirmed, allowed bool
	}{
		{0, false, false}, {1, false, true}, {10_000, false, true}, {10_001, false, false}, {10_001, true, true}, {50_000, true, true}, {50_001, true, false},
	} {
		if (validateExportCount(c.n, c.confirmed) == nil) != c.allowed {
			t.Errorf("unexpected admission: %+v", c)
		}
	}
	q, err := normalizeExportTaskQuery("oper_log", map[string]any{"target": " 42 "})
	if err != nil || q["target"] != "42" {
		t.Errorf("target filter lost: %v %v", q, err)
	}
}

func TestExportPermissionCoverage(t *testing.T) {
	if len(exportTypePermissions) != len(fieldpolicy.ExportResources) {
		t.Fatal("导出业务权限清单和字段资源范围不一致")
	}
	for kind := range fieldpolicy.ExportResources {
		codes := exportTypePermissions[kind]
		if len(codes) == 0 || slices.Contains(codes, "") {
			t.Errorf("%s 缺少业务权限", kind)
		}
	}
	for kind, prefix := range map[string]string{"tenant": "tenant:", "tenant_package": "tenant:package:"} {
		codes := exportTypePermissions[kind]
		if !slices.Contains(codes, prefix+"list") || !slices.Contains(codes, prefix+"export") {
			t.Errorf("%s 需要同时持有列表和导出权限", kind)
		}
	}
}

// 平台专属的列表（租户、套餐、订单、支付、退款、发票、合同）只能在平台租户导出，租户即使有了权限码也不行。
func TestPlatformListsExportOnlyFromThePlatformTenant(t *testing.T) {
	for kind := range platformExportTypes {
		if ensureExportTenantAllowed(consts.DefaultTenantId, kind) != nil {
			t.Errorf("the platform must be able to export %s", kind)
		}
		if ensureExportTenantAllowed("acme", kind) == nil {
			t.Errorf("a tenant must not export %s", kind)
		}
	}
	if ensureExportTenantAllowed("acme", "role") != nil {
		t.Error("a tenant must still export its own lists")
	}
}

// 部门成员导出跟部门成员页面一致：「用户管理」的字段权限隐藏了姓名、部门，导出照样有这些列，按部门筛选也不报无权。
func TestEmployeeExportIgnoresTheUserFieldPolicyLikeItsPage(t *testing.T) {
	policy := fieldpolicy.Policy{"system:user.realName": "hidden", "system:user.deptId": "hidden"}
	resource := fieldpolicy.ExportResources["employee"]
	for _, column := range []string{"id", "username", "realName", "employmentStatus", "sourceName"} {
		if !policy.Visible(systemaccess.FieldColumnRef(resource, column)) {
			t.Errorf("column %s must stay in the employee export", column)
		}
	}
	for key, route := range fieldpolicy.Catalog.Routes {
		if route.Resource == resource {
			t.Errorf("route %s must not put the employee export under a field policy", key)
		}
	}
}
