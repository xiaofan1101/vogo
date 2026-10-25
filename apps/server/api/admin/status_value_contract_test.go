package admin_test

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"

	"vogo/api/admin/monitor"
	"vogo/api/admin/system"
)

// fieldRejected 报告请求校验是否在指定字段上失败；其余必填字段的错误不影响判断。
func fieldRejected(t *testing.T, req any, field string) bool {
	t.Helper()
	err := gvalid.New().Data(req).Run(context.Background())
	if err == nil {
		return false
	}
	_, ok := err.Maps()[field]
	return ok
}

// 启用 / 停用统一为 1 / 2；0 不是合法状态，编辑接口必须拒绝。
func TestEditRequestsAcceptOnlyEnabledOrDisabledStatus(t *testing.T) {
	requests := map[string]func(status int) any{
		"menu":     func(status int) any { return &system.MenuEditReq{Type: 1, Status: status} },
		"dept":     func(status int) any { return &system.DeptEditReq{Status: status} },
		"post":     func(status int) any { return &system.PostEditReq{Status: status} },
		"dictType": func(status int) any { return &system.DictTypeEditReq{Status: status} },
		"dictData": func(status int) any { return &system.DictDataEditReq{Status: status} },
		"cron":     func(status int) any { return &monitor.CronEditReq{Status: status} },
	}
	for name, build := range requests {
		if !fieldRejected(t, build(0), "status") {
			t.Fatalf("%s edit must reject status 0", name)
		}
		for _, status := range []int{1, 2} {
			if fieldRejected(t, build(status), "status") {
				t.Fatalf("%s edit must accept status %d", name, status)
			}
		}
	}
}

func TestMenuEditAcceptsOnlyServerMenuTypes(t *testing.T) {
	if !fieldRejected(t, &system.MenuEditReq{Type: 0, Status: 1}, "type") {
		t.Fatal("menu edit must reject type 0")
	}
	for _, menuType := range []int{1, 2, 3} {
		if fieldRejected(t, &system.MenuEditReq{Type: menuType, Status: 1}, "type") {
			t.Fatalf("menu edit must accept type %d", menuType)
		}
	}
}

// 后台编辑用户与个人资料使用同样的格式校验。
func TestUserEditValidatesContactAndStatus(t *testing.T) {
	for field, req := range map[string]*system.UserEditReq{
		"email":  {Username: "alice", Email: "not-an-email", Status: 1},
		"phone":  {Username: "alice", Phone: "abc", Status: 1},
		"gender": {Username: "alice", Gender: 3, Status: 1},
		"status": {Username: "alice", Status: 0},
	} {
		if !fieldRejected(t, req, field) {
			t.Fatalf("user edit must reject invalid %s", field)
		}
	}
	if err := gvalid.New().Data(&system.UserEditReq{Username: "alice", Email: "a@b.cn", Phone: "+86 138", Status: 2}).Run(context.Background()); err != nil {
		t.Fatalf("valid user edit rejected: %v", err)
	}
}
