package system

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/library/observability"
	"vogo/internal/model"
)

func TestUserMappingPreservesPublicContract(t *testing.T) {
	input := mapUserListInput(&v1.UserListReq{Page: 2, PageSize: 30, Username: "alice", RealName: "Alice", DeptId: 8, Status: 1})
	if input.Page != 2 || input.PageSize != 30 || input.Username != "alice" || input.RealName != "Alice" || input.DeptId != 8 || input.Status != 1 {
		t.Fatalf("user list input mapping lost fields: %+v", input)
	}

	response := mapUserListOutput(&model.UserListOutput{Items: []model.UserItem{{
		AuditInfo: model.AuditInfo{CreatedAt: gtime.NewFromStr("2026-08-30T00:00:00Z")},
		Id:        9, Username: "alice", RealName: "Alice", DeptId: 8, DeptName: "Ops",
		RoleIds: []string{"3"}, DeptScopeIds: []string{"8"}, IsPlatformSuperAdmin: true,
		Status: 1,
	}}, Total: 1})
	if response.Total != 1 || len(response.Items) != 1 {
		t.Fatalf("unexpected user response: %+v", response)
	}
	item := response.Items[0]
	if item.Id != 9 || item.Username != "alice" || item.DeptName != "Ops" || len(item.RoleIds) != 1 || item.RoleIds[0] != "3" || len(item.DeptScopeIds) != 1 || !item.IsPlatformSuperAdmin {
		t.Fatalf("user output mapping lost fields: %+v", item)
	}
}

// 数据库按会话时区返回 timestamptz；*gtime.Time 序列化成不带时区的 "2006-01-02 15:04:05"，
// 浏览器与数据库时区不同时，有效期和锁定截止的回显会差几个小时。接口统一返回 UTC 的 RFC 3339。
func TestUserAndRoleTimesAreUTCRFC3339(t *testing.T) {
	at := gtime.NewFromTime(time.Date(2026, 12, 9, 11, 30, 47, 0, time.FixedZone("", 8*3600)))
	const want = "2026-12-09T03:30:47Z"
	users := mapUserListOutput(&model.UserListOutput{Items: []model.UserItem{
		{Id: 9, LastLoginAt: at, ValidFrom: at, ValidUntil: at, LockedUntil: at},
		{Id: 10},
	}})
	roles := mapRoleListOutput(&model.RoleListOutput{Items: []model.RoleItem{{Id: 3, ValidFrom: at, ValidUntil: at}, {Id: 4}}})
	workspace, err := roleWorkspaceResponse(&model.RolePermissionWorkspace{
		Snapshot: model.RolePermissionSnapshot{Role: model.RoleItem{Id: 3, ValidFrom: at, ValidUntil: at}},
	})
	if err != nil {
		t.Fatal(err)
	}
	userKeys := []string{"lastLoginAt", "validFrom", "validUntil", "lockedUntil"}
	roleKeys := []string{"validFrom", "validUntil"}
	for _, check := range []struct {
		name  string
		item  any
		keys  []string
		value string
	}{
		{"user", users.Items[0], userKeys, want},
		{"user without times", users.Items[1], userKeys, ""},
		{"role", roles.Items[0], roleKeys, want},
		{"role without times", roles.Items[1], roleKeys, ""},
		{"workspace role", workspace.Role, roleKeys, want},
	} {
		raw, err := json.Marshal(check.item)
		if err != nil {
			t.Fatal(err)
		}
		var document map[string]any
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatal(err)
		}
		for _, key := range check.keys {
			if document[key] != check.value {
				t.Errorf("%s %s = %#v, want %q", check.name, key, document[key], check.value)
			}
		}
	}
}

// assertJSONTimes 把响应序列化成 JSON，检查给定字段都是 want（时间按 UTC 的 RFC 3339 返回，没有值时为空字符串）。
func assertJSONTimes(t *testing.T, name string, value any, keys []string, want string) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if document[key] != want {
			t.Errorf("%s %s = %#v, want %q", name, key, document[key], want)
		}
	}
}

func TestProfileMfaAndTracingTimesAreUTCRFC3339(t *testing.T) {
	at := gtime.NewFromTime(time.Date(2026, 12, 9, 11, 30, 47, 0, time.FixedZone("", 8*3600)))
	const want = "2026-12-09T03:30:47Z"
	profileKeys := []string{"lastLoginAt", "createdAt"}
	assertJSONTimes(t, "profile", mapUserProfile(&model.CurrentUserProfile{LastLoginAt: at, CreatedAt: at}), profileKeys, want)
	assertJSONTimes(t, "profile without times", mapUserProfile(&model.CurrentUserProfile{}), profileKeys, "")
	assertJSONTimes(t, "mfa", mapMfaStatus(&model.AccountMfaStatus{Enabled: true, EnabledAt: at}), []string{"enabledAt"}, want)
	assertJSONTimes(t, "mfa not enabled", mapMfaStatus(&model.AccountMfaStatus{}), []string{"enabledAt"}, "")

	failedAt := observability.Status{Tracing: observability.TracingStatus{Running: true, LastExportError: "refused", LastExportErrorAt: at.Time}}
	assertJSONTimes(t, "tracing", mapObservabilityStatus(context.Background(), &failedAt).Tracing, []string{"lastExportErrorAt"}, want)
	assertJSONTimes(t, "tracing without failure", mapObservabilityStatus(context.Background(), &observability.Status{}).Tracing, []string{"lastExportErrorAt"}, "")
}

func TestMenuMappingPreservesNestedTree(t *testing.T) {
	items := mapMenuItems([]model.MenuItem{{
		Id: 1, Name: "Root", Path: "/root", Meta: model.MenuMeta{Title: "Root", Icon: "root", Order: 10},
		Children: []model.MenuItem{{Id: 2, Pid: 1, Name: "Child", Path: "/root/child", Meta: model.MenuMeta{Title: "Child", AuthCode: "child:list"}}},
	}})
	if len(items) != 1 || len(items[0].Children) != 1 {
		t.Fatalf("menu tree structure was lost: %+v", items)
	}
	if items[0].Meta.Icon != "root" || items[0].Meta.Order != 10 || items[0].Children[0].Meta.AuthCode != "child:list" {
		t.Fatalf("menu metadata was lost: %+v", items)
	}
}

func TestUserCSVImportRequiresFileWithClientErrorCode(t *testing.T) {
	_, err := User.ImportCSV(context.Background(), &v1.UserCSVImportReq{})
	if gerror.Code(err).Code() != consts.CodeParamMissing {
		t.Fatalf("expected missing-parameter code, got %v", err)
	}
}

func TestMenuListMarksPlatformOnlyMenus(t *testing.T) {
	items := mapMenuListItems([]model.MenuListItem{{
		Id: 1, Path: "/system", Children: []model.MenuListItem{{Id: 2, Pid: 1, Path: "/system/cron", PlatformOnly: true}},
	}})
	if items[0].PlatformOnly || !items[0].Children[0].PlatformOnly {
		t.Fatalf("menu list must expose which menus cannot be granted to tenants: %+v", items)
	}
}
