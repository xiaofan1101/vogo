package system

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/model"
)

func TestUserMappingPreservesPublicContract(t *testing.T) {
	input := mapUserListInput(&v1.UserListReq{Page: 2, PageSize: 30, Username: "alice", RealName: "Alice", DeptId: 8, Status: 1})
	if input.Page != 2 || input.PageSize != 30 || input.Username != "alice" || input.RealName != "Alice" || input.DeptId != 8 || input.Status != 1 {
		t.Fatalf("user list input mapping lost fields: %+v", input)
	}

	response := mapUserListOutput(&model.UserListOutput{Items: []model.UserItem{{
		AuditInfo: model.AuditInfo{CreatedAt: "2026-08-30"},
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
