package fieldpolicy

import (
	"context"
	"encoding/json"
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
	if Catalog.Routes["POST /admin/role/permissions"].Inputs["name"] != "system:role.name" {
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
	route := Route{Resource: "monitor:oper-log", Outputs: map[string]string{}}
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
