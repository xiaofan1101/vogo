package admin_test

import (
	"context"
	"testing"
	monitorcronv1 "vogo/api/admin/monitor/cron/v1"
	systemdeptv1 "vogo/api/admin/system/dept/v1"
	systemdictdatav1 "vogo/api/admin/system/dictdata/v1"
	systemdicttypev1 "vogo/api/admin/system/dicttype/v1"
	systemmenuv1 "vogo/api/admin/system/menu/v1"
	systempostv1 "vogo/api/admin/system/post/v1"
	systemuserv1 "vogo/api/admin/system/user/v1"

	"github.com/gogf/gf/v2/util/gvalid"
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
		"menu": func(status int) any {
			return &systemmenuv1.CreateReq{Fields: systemmenuv1.Fields{Type: 1, Status: status}}
		},
		"dept": func(status int) any { return &systemdeptv1.CreateReq{Fields: systemdeptv1.Fields{Status: status}} },
		"post": func(status int) any { return &systempostv1.CreateReq{Fields: systempostv1.Fields{Status: status}} },
		"dictType": func(status int) any {
			return &systemdicttypev1.CreateReq{Fields: systemdicttypev1.Fields{Status: status}}
		},
		"dictData": func(status int) any {
			return &systemdictdatav1.CreateReq{Fields: systemdictdatav1.Fields{Status: status}}
		},
		"cron": func(status int) any { return &monitorcronv1.CreateReq{Fields: monitorcronv1.Fields{Status: status}} },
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
	if !fieldRejected(t, &systemmenuv1.CreateReq{Fields: systemmenuv1.Fields{Type: 0, Status: 1}}, "type") {
		t.Fatal("menu edit must reject type 0")
	}
	for _, menuType := range []int{1, 2, 3} {
		if fieldRejected(t, &systemmenuv1.CreateReq{Fields: systemmenuv1.Fields{Type: menuType, Status: 1}}, "type") {
			t.Fatalf("menu edit must accept type %d", menuType)
		}
	}
}

// 后台编辑用户与个人资料使用同样的格式校验。
func TestUserEditValidatesContactAndStatus(t *testing.T) {
	for field, req := range map[string]*systemuserv1.Fields{
		"email":  {Username: "alice", Email: "not-an-email", Status: 1},
		"phone":  {Username: "alice", Phone: "abc", Status: 1},
		"gender": {Username: "alice", Gender: 3, Status: 1},
		"status": {Username: "alice", Status: 0},
	} {
		if !fieldRejected(t, req, field) {
			t.Fatalf("user edit must reject invalid %s", field)
		}
	}
	if err := gvalid.New().Data(&systemuserv1.CreateReq{Fields: systemuserv1.Fields{Username: "alice", Email: "a@b.cn", Phone: "+86 138", Status: 2}}).Run(context.Background()); err != nil {
		t.Fatalf("valid user edit rejected: %v", err)
	}
}
