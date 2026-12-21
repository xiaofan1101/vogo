package fieldpolicy

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestResponseOmissionKeepsIdentityAndOtherResources(t *testing.T) {
	p := New([]string{"system:user.realName:hidden", "member:tenant-member.phone:readonly"})
	v, err := Redact(p, Route{Resource: "system:user", Outputs: map[string]string{"items[].realName": "system:user.realName", "items[].phone": "system:user.phone"}}, map[string]any{"items": []any{map[string]any{"id": "9007199254740993", "realName": "private", "phone": "123", "status": false}}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "private") || strings.Contains(string(b), "phone") || !strings.Contains(string(b), "9007199254740993") || !strings.Contains(string(b), `"status":false`) {
		t.Fatal(string(b))
	}
	if !p.CanView("member:tenant-member", "phone") {
		t.Fatal("same named fields crossed resources")
	}
}
func TestKeywordExcludesOnlyHiddenSources(t *testing.T) {
	ctx := With(context.Background(), New([]string{"cms:article.title:hidden"}), "cms:article")
	got := KeywordSQL(ctx, "(a.title ILIKE ? OR a.summary ILIKE ?)")
	if got != "(NULL ILIKE ? OR a.summary ILIKE ?)" {
		t.Fatal(got)
	}
}

func TestPointsAdjustmentResponseUsesPointsPermission(t *testing.T) {
	route := Catalog.Routes["POST /admin/member/points/adjust"]
	for _, tc := range []struct {
		permission string
		visible    bool
	}{
		{"member:tenant-member.points:hidden", false},
		{"member:tenant-member.balance:hidden", true},
	} {
		result, err := Redact(New([]string{tc.permission}), route, map[string]any{"logId": "9007199254740993", "balance": 25})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(result)
		if strings.Contains(string(raw), `"balance"`) != tc.visible || !strings.Contains(string(raw), `"logId":"9007199254740993"`) {
			t.Fatalf("%s: %s", tc.permission, raw)
		}
	}
}
func TestChangeComparisonDoesNotConfuseZeroOrMissing(t *testing.T) {
	for _, pair := range [][2]any{{json.Number("0"), int64(0)}, {nil, ""}, {"2026-09-07T00:00:00+08:00", "2026-09-06 16:00:00+00"}, {[]any{"12", "13"}, "12,13"}} {
		if !Equivalent(pair[0], pair[1]) {
			t.Fatalf("should equal %#v %#v", pair[0], pair[1])
		}
	}
	if Equivalent(false, true) || Equivalent(0, 1) {
		t.Fatal("changed value accepted")
	}
}
func TestRejectUnknownAndUnsupportedMode(t *testing.T) {
	for _, codes := range [][]string{{"system:user.passwordHash:editable"}, {"fake.fake:hidden"}, {"system:user.phone:hidden", "system:user.phone:editable"}} {
		if Validate(codes) == nil {
			t.Fatalf("accepted %v", codes)
		}
	}
	if err := Validate([]string{"system:user.email:hidden"}); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseHistoryCannotRevealHiddenConfiguration(t *testing.T) {
	p := New([]string{"config-center:item.value:hidden"})
	route := Catalog.Routes["GET /admin/config-center/releases/detail"]
	result, err := Redact(p, route, map[string]any{"release": map[string]any{"id": "42", "title": "release"}, "diff": []any{map[string]any{"key": "public-key", "oldValue": "private-before", "newValue": "private-after"}}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), "private-") || !strings.Contains(string(raw), "public-key") || !strings.Contains(string(raw), `"id":"42"`) {
		t.Fatal(string(raw))
	}
}

func TestAlternateBusinessViewsShareFieldRestrictions(t *testing.T) {
	p := New([]string{"cms:article.title:hidden"})
	if p.CanView("cms:doc", "title") {
		t.Fatal("alternate view bypass: cms:article -> cms:doc")
	}
	for _, code := range []string{"job-center:job.enabled:hidden", "job-center:job.status:hidden"} {
		p := New([]string{code})
		if p.CanView("job-center:job", "status") || p.CanView("job-center:job", "enabled") {
			t.Fatal("status alias bypass")
		}
	}
}

func TestRoleWorkspaceAndAuditLabelsRespectSourceFields(t *testing.T) {
	p := New([]string{"system:role.name:hidden", "system:user.realName:hidden"})
	result, err := Redact(p, Catalog.Routes["GET /admin/role/workspace"], map[string]any{
		"role":  map[string]any{"id": "42", "name": "restricted role", "fieldPermissions": []string{}},
		"menus": []any{map[string]any{"id": "7", "name": "authority catalog"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), "restricted role") || !strings.Contains(string(raw), "authority catalog") {
		t.Fatal(string(raw))
	}
	if p.CanView("cms:article", "createdByName") || p.CanView("system:user", "updatedByName") {
		t.Fatal("audit display names disclosed a hidden source")
	}
	if Catalog.Routes["POST /admin/role/permissions/update"].Inputs["name"] != "system:role.name" {
		t.Fatal("workspace write bypassed ordinary role fields")
	}
}

func TestFieldCodesRejectRetiredArrayProjections(t *testing.T) {
	for _, code := range []string{"system:dept..leaderUserId:hidden", "system:dept.items.leaderUserId:hidden", "system:user..phone:hidden"} {
		if Validate([]string{code}) == nil {
			t.Fatalf("retired field code accepted: %s", code)
		}
	}
	if err := Validate([]string{"system:dept.leaderUserId:hidden"}); err != nil {
		t.Fatal(err)
	}
	p := New([]string{"system:dept.leaderUserId:hidden"})
	if p.CanView("system:dept", "leaderUserId") || p.CanEdit("system:dept", "leaderUserId") {
		t.Fatal("current field restriction ignored")
	}
}

// 看日志的人只要有任何隐藏字段，操作日志里的请求参数、响应和变更前后都不返回：这些内容可能带着他看不到的字段。
func TestOperationLogDropsBodiesAndChangesForRestrictedViewers(t *testing.T) {
	route := Route{Resource: "security:oper-log", Outputs: map[string]string{}}
	row := func() map[string]any {
		return map[string]any{"items": []any{map[string]any{"title": "角色管理 - 权限变更", "requestBody": "{}", "responseBody": "{}", "changeDetail": `[{"after":{"realName":"private"}}]`}}}
	}
	restricted, err := Redact(New([]string{"system:user.realName:hidden"}), route, row())
	if err != nil {
		t.Fatal(err)
	}
	item := restricted.(map[string]any)["items"].([]any)[0].(map[string]any)
	for _, key := range []string{"requestBody", "responseBody", "changeDetail"} {
		if _, ok := item[key]; ok {
			t.Errorf("%s must be dropped for a viewer with hidden fields: %v", key, item)
		}
	}
	if item["title"] != "角色管理 - 权限变更" {
		t.Errorf("other fields must stay: %v", item)
	}
	full, err := Redact(New([]string{"*"}), route, row())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := full.(map[string]any)["items"].([]any)[0].(map[string]any)["changeDetail"]; !ok {
		t.Error("viewers without hidden fields keep the change detail")
	}
}

func TestEveryAdministrativeRouteHasAnExplicitFieldBoundary(t *testing.T) {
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
	for path, methods := range spec.Paths {
		if !strings.Contains(path, "/admin/") {
			continue
		}
		for method := range methods {
			key := strings.ToUpper(method) + " " + strings.TrimPrefix(path, "/api/v1")
			_, registered := Catalog.Routes[key]
			if !registered && Catalog.Exclusions[key] == "" {
				t.Errorf("unclassified field boundary: %s", key)
			}
		}
	}
	for key, route := range Catalog.Routes {
		if _, ok := ResourceFor(route.Resource); !ok {
			t.Errorf("%s has unknown owner", key)
		}
		for _, mapping := range []map[string]string{route.Inputs, route.Outputs, route.Queries} {
			for _, ref := range mapping {
				if _, ok := FieldFor(ref); !ok {
					t.Errorf("%s references unknown field %s", key, ref)
				}
			}
		}
	}
	for _, resource := range Catalog.Resources {
		for _, field := range resource.Fields {
			for _, ref := range field.Sources {
				if _, ok := FieldFor(ref); !ok {
					t.Errorf("%s.%s has unknown source %s", resource.Code, field.Code, ref)
				}
			}
		}
	}
}

func TestSharedReadActionsDoNotChangeRecordOwnership(t *testing.T) {
	for path, owner := range map[string]string{
		"GET /admin/agent-manager/nodes":                   "agent-manager:node",
		"GET /admin/agent-manager/certificate-authorities": "agent-manager:ca",
		"GET /admin/member/level/list":                     "member:level",
		"GET /admin/job-center/jobs/options":               "job-center:job",
		"GET /admin/job-center/alert-events":               "job-center:alert-event",
	} {
		if Catalog.Routes[path].Resource != owner {
			t.Errorf("%s must use %s policy", path, owner)
		}
	}
	p := New([]string{"agent-manager:node.name:hidden", "member:level.name:hidden"})
	for path := range map[string]bool{"GET /admin/agent-manager/nodes": true, "GET /admin/member/level/list": true} {
		value, err := Redact(p, Catalog.Routes[path], map[string]any{"items": []any{map[string]any{"id": "42", "name": "restricted"}}})
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(value)
		if strings.Contains(string(encoded), "restricted") {
			t.Error(string(encoded))
		}
	}
}

func TestRootArrayFieldsUseCanonicalBusinessKeys(t *testing.T) {
	for _, resource := range Catalog.Resources {
		for _, field := range resource.Fields {
			for _, part := range strings.Split(field.Code, ".") {
				if part == "" {
					t.Errorf("transport array produced an empty field segment: %s.%s", resource.Code, field.Code)
				}
			}
		}
	}
	route := Catalog.Routes["GET /admin/dept/list"]
	if route.Outputs["[].leaderUserId"] != "system:dept.leaderUserId" {
		t.Fatalf("list and edit use different leader fields: %v", route.Outputs)
	}
	f, ok := FieldFor("system:dept.leaderUserId")
	if !ok || !f.Output || !f.Writable || f.Column != "leader_user_id" {
		t.Fatalf("canonical leader lost its read/write contract: %+v", f)
	}
	name, ok := FieldFor("system:dept.leaderUserName")
	if !ok || !slices.Contains(name.Sources, "system:dept.leaderUserId") || !slices.Contains(name.Sources, "system:user.realName") {
		t.Fatalf("leader name must inherit the leader and user name restrictions: %+v", name)
	}
}

// 系统配置页由后端定义驱动，没有可按字段授权的列表与表单，不提供字段权限资源。
func TestSystemSettingsHaveNoFieldPermissionResource(t *testing.T) {
	if _, ok := ResourceFor("system:config"); ok {
		t.Fatal("system:config must not be a field permission resource")
	}
}

// 修复前“分片尝试”接口的输出挂在执行本身的同名字段上（job-center:execution.error 等），隐藏了执行详情里尝试的
// 错误信息和 Agent 标识，这个接口照样返回。两处返回的是同一份尝试数据，必须按同一组字段授权。
func TestShardAttemptsUseTheSameFieldsAsExecutionDetailAttempts(t *testing.T) {
	detail := Catalog.Routes["GET /admin/job-center/executions/detail"].Outputs
	attempts := Catalog.Routes["GET /admin/job-center/executions/shard-attempts"].Outputs
	if len(attempts) == 0 {
		t.Fatal("shard attempts route is missing from the field catalog")
	}
	for path, ref := range attempts {
		leaf := strings.TrimPrefix(path, "items[].")
		want := detail["attempts[]."+leaf]
		if want == "" {
			t.Errorf("%s has no counterpart in the execution detail attempts", path)
			continue
		}
		if ref != want {
			t.Errorf("%s maps to %s, want %s like the execution detail", path, ref, want)
		}
	}
}

func TestLoginAlertFieldsFollowSourceLogRestrictions(t *testing.T) {
	for _, tc := range []struct {
		route, resource, time, device string
	}{
		{"GET /admin/login-log/alerts", "security:login-log", "loginTime", "browser"},
		{"GET /admin/member/login-log/alerts", "member:login-log", "createdAt", "userAgent"},
	} {
		route := Catalog.Routes[tc.route]
		policy := New([]string{tc.resource + ".username:hidden", tc.resource + "." + tc.time + ":hidden", tc.resource + "." + tc.device + ":hidden"})
		if err := ValidateQueries(policy, route, map[string]any{"beginTime": "2026-10-01 00:00:00"}); err == nil {
			t.Fatalf("%s allowed a time filter on a hidden login time", tc.route)
		}
		data, err := Redact(policy, route, map[string]any{"accountCount": 1, "items": []map[string]any{{
			"username": "hidden-account", "loginTime": "hidden-date", "browser": "hidden-agent", "os": "Linux", "alertReason": "both",
		}}})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(data)
		result := string(raw)
		if strings.Contains(result, "hidden-") || strings.Contains(result, "accountCount") || !strings.Contains(result, "both") || strings.Contains(result, "Linux") != (tc.device == "browser") {
			t.Fatalf("%s disclosed or over-filtered login details: %s", tc.route, result)
		}
	}
}

func TestLoginAlertCountRequiresAccountID(t *testing.T) {
	for resource, path := range map[string]string{"security:login-log.userId": "GET /admin/login-log/alerts", "member:login-log.memberId": "GET /admin/member/login-log/alerts"} {
		p := New([]string{resource + ":hidden"})
		result, err := Redact(p, Catalog.Routes[path], map[string]any{"accountCount": 1, "items": []map[string]any{{"accountId": "203", "username": "sample"}}})
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(result)
		if strings.Contains(string(data), "accountCount") || strings.Contains(string(data), "accountId") || !strings.Contains(string(data), "sample") {
			t.Errorf("incorrect account field projection for %s: %s", resource, data)
		}
	}
}

// 监控大盘的 hosts[] 是各节点最新的主机样本，和主机趋势的 items[] 是同一种行：字段权限要一样，
// 隐藏了主机字段的角色不能从大盘里看到。
func TestMonitorOverviewHostsFollowTheHostTrendFieldRestrictions(t *testing.T) {
	trend := Catalog.Routes["GET /admin/monitor/hosts/trend"].Outputs
	overview := Catalog.Routes["GET /admin/monitor/overview"]
	mapped := 0
	for path, ref := range trend {
		leaf, ok := strings.CutPrefix(path, "items[].")
		if !ok {
			continue
		}
		mapped++
		if got := overview.Outputs["hosts[]."+leaf]; got != ref {
			t.Errorf("overview hosts[].%s maps to %q, want %q like the host trend", leaf, got, ref)
		}
	}
	if mapped == 0 {
		t.Fatal("host trend route has no host sample fields in the field catalog")
	}
	data, err := Redact(New([]string{"monitor:server.diskPercent:hidden"}), overview, map[string]any{
		"hosts": []any{map[string]any{"instanceId": "node-a", "diskPercent": 97.5, "cpuPercent": 12}},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(data)
	if result := string(raw); strings.Contains(result, "diskPercent") || !strings.Contains(result, "node-a") || !strings.Contains(result, "cpuPercent") {
		t.Fatalf("overview hosts disclosed or over-filtered host fields: %s", result)
	}
}

func TestJobExecutionProjectionsRespectHiddenFields(t *testing.T) {
	hidden := New([]string{"job-center:job.scheduleIssue:hidden"})
	if hidden.CanView("job-center:job", "scheduleIssueAt") {
		t.Fatal("隐藏调度问题时不能暴露未触发的计划时间")
	}
	policy := New([]string{"job-center:execution.status:hidden", "job-center:execution.startedAt:hidden"})
	route := Catalog.Routes["GET /admin/job-center/overview"]
	value, err := Redact(policy, route, map[string]any{"queuedExecutionCount": 5, "todayTimedOutCount": 2, "failureRanking": []string{"private"}, "todayExecutionCount": 10, "trend": []map[string]int{{"total": 2, "abnormal": 2}}})
	if err != nil {
		t.Fatal(err)
	}
	overview := value.(map[string]any)
	if overview["queuedExecutionCount"] != nil || overview["todayTimedOutCount"] != nil || overview["failureRanking"] != nil || overview["todayExecutionCount"] == nil || overview["trend"].([]any)[0].(map[string]any)["abnormal"] != nil {
		t.Fatalf("概览字段过滤错误: %v", overview)
	}
	if policy.CanView("job-center:job", "lastExecutionStatus") || policy.CanView("job-center:job", "lastSuccessAt") || policy.CanView("job-center:execution", "queuedMs") {
		t.Fatal("投影字段绕过来源字段权限")
	}
	for _, key := range []string{"startedFrom", "startedTo"} {
		ref := Catalog.Routes["GET /admin/job-center/executions"].Queries[key]
		if ref == "" || policy.Visible(ref) {
			t.Fatalf("%s 绕过了开始时间权限", key)
		}
	}
}
