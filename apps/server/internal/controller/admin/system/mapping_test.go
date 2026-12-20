package system

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	adminsystemconfigctrl "vogo/internal/controller/admin/system/config"
	adminsystemrolectrl "vogo/internal/controller/admin/system/role"
	adminsystemuserctrl "vogo/internal/controller/admin/system/user"
	"vogo/internal/library/observability"
	"vogo/internal/model"
)

// 数据库按会话时区返回 timestamptz；*gtime.Time 序列化成不带时区的 "2006-01-02 15:04:05"，
// 浏览器与数据库时区不同时，有效期和锁定截止的回显会差几个小时。接口统一返回 UTC 的 RFC 3339。
func TestUserAndRoleTimesAreUTCRFC3339(t *testing.T) {
	at := gtime.NewFromTime(time.Date(2026, 12, 9, 11, 30, 47, 0, time.FixedZone("", 8*3600)))
	const want = "2026-12-09T03:30:47Z"
	users := adminsystemuserctrl.MapUserListOutput(&model.UserListOutput{Items: []model.UserItem{
		{Id: 9, LastLoginAt: at, ValidFrom: at, ValidUntil: at, LockedUntil: at},
		{Id: 10},
	}})
	roles := adminsystemrolectrl.MapRoleListOutput(&model.RoleListOutput{Items: []model.RoleItem{{Id: 3, ValidFrom: at, ValidUntil: at}, {Id: 4}}})
	workspace, err := adminsystemrolectrl.RoleWorkspaceResponse(&model.RolePermissionWorkspace{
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
	assertJSONTimes(t, "profile", adminsystemuserctrl.MapUserProfile(&model.CurrentUserProfile{LastLoginAt: at, CreatedAt: at}), profileKeys, want)
	assertJSONTimes(t, "profile without times", adminsystemuserctrl.MapUserProfile(&model.CurrentUserProfile{}), profileKeys, "")
	assertJSONTimes(t, "mfa", adminsystemuserctrl.MapMfaStatus(&model.AccountMfaStatus{Enabled: true, EnabledAt: at}), []string{"enabledAt"}, want)
	assertJSONTimes(t, "mfa not enabled", adminsystemuserctrl.MapMfaStatus(&model.AccountMfaStatus{}), []string{"enabledAt"}, "")

	failedAt := observability.Status{Tracing: observability.TracingStatus{Running: true, LastExportError: "refused", LastExportErrorAt: at.Time}}
	assertJSONTimes(t, "tracing", adminsystemconfigctrl.MapObservabilityStatus(context.Background(), &failedAt).Tracing, []string{"lastExportErrorAt"}, want)
	assertJSONTimes(t, "tracing without failure", adminsystemconfigctrl.MapObservabilityStatus(context.Background(), &observability.Status{}).Tracing, []string{"lastExportErrorAt"}, "")
}
