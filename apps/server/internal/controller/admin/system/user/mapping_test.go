package user

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	userv1 "vogo/api/admin/system/user/v1"
	"vogo/internal/consts"
	"vogo/internal/model"
)

func TestUserMappingPreservesPublicContract(t *testing.T) {
	input := mapUserListInput(&userv1.GetListReq{Page: 2, PageSize: 30, Username: "alice", RealName: "Alice", DeptId: 8, Status: 1})
	if input.Page != 2 || input.PageSize != 30 || input.Username != "alice" || input.RealName != "Alice" || input.DeptId != 8 || input.Status != 1 {
		t.Fatalf("user list input mapping lost fields: %+v", input)
	}

	response := MapUserListOutput(&model.UserListOutput{Items: []model.UserItem{{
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

func TestUserCSVImportRequiresFileWithClientErrorCode(t *testing.T) {
	_, err := NewV1().CSVImport(context.Background(), &userv1.CSVImportReq{})
	if gerror.Code(err).Code() != consts.CodeParamMissing {
		t.Fatalf("expected missing-parameter code, got %v", err)
	}
}
