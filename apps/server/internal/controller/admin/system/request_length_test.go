package system

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

	v1 "vogo/api/admin/system"
	"vogo/internal/inputerror"
)

// 接口允许的长度不能超过数据库字段，否则超长输入会变成数据库错误而不是明确的提示。
func TestRequestLengthsMatchTheDatabaseColumns(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	valid := map[string]any{
		"user":    &v1.UserEditReq{Status: 1, Username: "a"},
		"profile": &v1.UserProfileUpdateReq{},
		"role":    &v1.RolePermissionSaveReq{RoleProfile: v1.RoleProfile{Name: "a", Code: "a", DataScope: 3, Status: 1}},
		"post":    &v1.PostEditReq{Status: 1, Name: "a", Code: "a"},
		"dept":    &v1.DeptEditReq{Status: 1, Name: "a"},
	}
	for name, req := range valid {
		if err := g.Validator().Data(req).Run(context.Background()); err != nil {
			t.Fatalf("fixture %s must be valid: %v", name, err)
		}
	}
	for name, req := range map[string]any{
		"user username":     &v1.UserEditReq{Status: 1, Username: long(65)},
		"user real name":    &v1.UserEditReq{Status: 1, Username: "a", RealName: long(65)},
		"user avatar":       &v1.UserEditReq{Status: 1, Username: "a", Avatar: long(256)},
		"user email":        &v1.UserEditReq{Status: 1, Username: "a", Email: long(117) + "@example.com"},
		"user phone":        &v1.UserEditReq{Status: 1, Username: "a", Phone: strings.Repeat("1", 21)},
		"user posts":        &v1.UserEditReq{Status: 1, Username: "a", PostIds: long(256)},
		"profile real name": &v1.UserProfileUpdateReq{RealName: long(65)},
		"profile avatar":    &v1.UserProfileUpdateReq{Avatar: long(256)},
		"profile phone":     &v1.UserProfileUpdateReq{Phone: strings.Repeat("1", 21)},
		"role name":         &v1.RolePermissionSaveReq{RoleProfile: v1.RoleProfile{Name: long(65), Code: "a", DataScope: 3, Status: 1}},
		"role code":         &v1.RolePermissionSaveReq{RoleProfile: v1.RoleProfile{Name: "a", Code: long(65), DataScope: 3, Status: 1}},
		"post name":         &v1.PostEditReq{Status: 1, Name: long(65), Code: "a"},
		"post code":         &v1.PostEditReq{Status: 1, Name: "a", Code: long(65)},
		"dept name":         &v1.DeptEditReq{Status: 1, Name: long(65)},
	} {
		// 校验标签写的是编码，按返回给调用方的方式渲染成默认语言的提示再判断。
		err := g.Validator().Data(req).Run(context.Background())
		if err == nil {
			t.Errorf("%s longer than the database column must be rejected", name)
			continue
		}
		if _, message, _ := inputerror.ClientText(context.Background(), err); !strings.Contains(message, "不能超过") {
			t.Errorf("%s longer than the database column must be rejected with a length message, got %q", name, message)
		}
	}
}

// 字典项的字典类型编码和新建字典类型的规则一致，前后带空格或格式不对时直接拒绝，避免写入找不到所属字典的数据。
func TestDictDataTypeCodeMustBeWellFormed(t *testing.T) {
	for _, code := range []string{" my_type", "my_type ", "My_Type", "1type", "type-x"} {
		req := &v1.DictDataEditReq{DictType: code, Label: "a", Value: "1", Status: 1}
		if err := g.Validator().Data(req).Run(context.Background()); err == nil {
			t.Errorf("dictionary type code %q must be rejected", code)
		}
	}
	if err := g.Validator().Data(&v1.DictDataEditReq{DictType: "sys_user_gender", Label: "a", Value: "1", Status: 1}).Run(context.Background()); err != nil {
		t.Fatalf("a well-formed code must pass: %v", err)
	}
}
