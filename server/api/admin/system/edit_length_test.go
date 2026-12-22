package system_test

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/util/gvalid"

	dictdatav1 "vogo/api/admin/system/dictdata/v1"
	dicttypev1 "vogo/api/admin/system/dicttype/v1"
	menuv1 "vogo/api/admin/system/menu/v1"
	rolev1 "vogo/api/admin/system/role/v1"
	"vogo/internal/library/fieldpolicy"
)

// 编辑表单的长度限制与数据库列一致，超长时提示具体字段，而不是写库失败返回系统内部错误。
func TestEditRequestsRejectValuesLongerThanTheColumns(t *testing.T) {
	ctx := context.Background()
	long := func(n int) string { return strings.Repeat("字", n) }
	for name, req := range map[string]any{
		"dict type name":  dicttypev1.CreateReq{Fields: dicttypev1.Fields{Name: long(65), Type: "demo", Status: 1}},
		"dict data label": dictdatav1.CreateReq{Fields: dictdatav1.Fields{DictType: "demo", Label: long(129), Value: "v", Status: 1}},
		"dict data value": dictdatav1.CreateReq{Fields: dictdatav1.Fields{DictType: "demo", Label: "l", Value: long(129), Status: 1}},
		"dict data class": dictdatav1.CreateReq{Fields: dictdatav1.Fields{DictType: "demo", Label: "l", Value: "v", CssClass: long(129), Status: 1}},
		"menu name":       menuv1.CreateReq{Fields: menuv1.Fields{Name: long(65), Title: "t", Type: 1, Status: 1}},
		"menu title":      menuv1.CreateReq{Fields: menuv1.Fields{Name: "n", Title: long(65), Type: 1, Status: 1}},
		"menu path":       menuv1.CreateReq{Fields: menuv1.Fields{Name: "n", Title: "t", Path: long(256), Type: 1, Status: 1}},
		"menu auth code":  menuv1.CreateReq{Fields: menuv1.Fields{Name: "n", Title: "t", AuthCode: long(129), Type: 1, Status: 1}},
	} {
		if err := gvalid.New().Data(req).Run(ctx); err == nil {
			t.Errorf("%s longer than its column must be rejected", name)
		}
	}
	for name, req := range map[string]any{
		"dict type": dicttypev1.CreateReq{Fields: dicttypev1.Fields{Name: long(64), Type: "demo", Status: 1}},
		"dict data": dictdatav1.CreateReq{Fields: dictdatav1.Fields{DictType: "demo", Label: long(128), Value: long(128), Status: 1}},
		"menu":      menuv1.CreateReq{Fields: menuv1.Fields{Name: long(64), Title: long(64), Path: long(255), AuthCode: long(128), Type: 1, Status: 1}},
	} {
		if err := gvalid.New().Data(req).Run(ctx); err != nil {
			t.Errorf("%s at the column limit must be accepted, got %v", name, err)
		}
	}
}

// 角色的数据范围和状态只有固定几种取值，其他值在入口就要拒绝，不能存进库里变成无法识别的范围。
func TestRoleSaveRejectsUnknownDataScopeAndStatus(t *testing.T) {
	ctx := context.Background()
	valid := rolev1.Fields{Name: "角色", Code: "role", DataScope: 3, Status: 1}
	if err := gvalid.New().Data(rolev1.CreateReq{Fields: valid}).Run(ctx); err != nil {
		t.Fatalf("a valid role must be accepted, got %v", err)
	}
	for name, profile := range map[string]rolev1.Fields{
		"data scope 0": {Name: "角色", Code: "role", DataScope: 0, Status: 1},
		"data scope 9": {Name: "角色", Code: "role", DataScope: 9, Status: 1},
		"status 0":     {Name: "角色", Code: "role", DataScope: 3, Status: 0},
		"status 9":     {Name: "角色", Code: "role", DataScope: 3, Status: 9},
	} {
		if err := gvalid.New().Data(rolev1.CreateReq{Fields: profile}).Run(ctx); err == nil {
			t.Errorf("%s must be rejected", name)
		}
	}
}

// 角色自定义部门和范围预览的部门数在入口就有上限（与服务层 maxRoleDeptIds 一致），超出时不进入逐个校验。
func TestRoleDeptIdsAreCappedAtTheEntry(t *testing.T) {
	ctx := context.Background()
	ids := func(n int) []int64 {
		values := make([]int64, n)
		for i := range values {
			values[i] = int64(i + 1)
		}
		return values
	}
	for _, count := range []int{1000, 1001} {
		save := rolev1.CreateReq{Fields: rolev1.Fields{Name: "角色", Code: "role", DataScope: 3, Status: 1, DeptIds: ids(count)}}
		preview := rolev1.ScopePreviewReq{DataScope: 2, DeptIds: ids(count)}
		for kind, req := range map[string]any{"save": save, "preview": preview} {
			if err := gvalid.New().Data(req).Run(ctx); (err != nil) != (count > 1000) {
				t.Errorf("%s with %d departments: got %v", kind, count, err)
			}
		}
	}
}

// 角色可以给字段目录里的每个字段单独设置权限，字段权限的条数和单项长度上限要容得下整个目录（另加通配符 *）。
func TestRoleFieldPermissionsFitTheWholeCatalog(t *testing.T) {
	codes := []string{"*"}
	for _, resource := range fieldpolicy.Catalog.Resources {
		for _, field := range resource.Fields {
			mode := ""
			for _, allowed := range field.AllowedModes {
				if len(allowed) > len(mode) {
					mode = allowed
				}
			}
			codes = append(codes, resource.Code+"."+field.Code+":"+mode)
		}
	}
	req := rolev1.CreateReq{Fields: rolev1.Fields{Name: "角色", Code: "role", DataScope: 3, Status: 1, FieldPermissions: codes}}
	if err := gvalid.New().Data(req).Run(context.Background()); err != nil {
		t.Fatalf("a role granting every catalog field (%d codes) must pass entry validation: %v", len(codes), err)
	}
}
