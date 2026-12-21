package user

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestUserImportResolvesDepartmentRoleAndPostByNamePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		rootID, childID, postID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		rootName := fmt.Sprintf("导入总部%d", rootID)
		for _, dept := range []do.AdminDept{
			{Id: rootID, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: rootName, Status: 1},
			{Id: childID, TenantId: consts.DefaultTenantId, Pid: rootID, Level: 2, TreePath: fmt.Sprintf("0/%d/", rootID), Name: "研发", Status: 1},
		} {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(dept).Insert(); err != nil {
				return err
			}
		}
		postCode := fmt.Sprintf("import_post_%d", postID)
		if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{Id: postID, TenantId: consts.DefaultTenantId, Name: "导入岗位", Code: postCode, Status: 1}).Insert(); err != nil {
			return err
		}
		roleCode := fmt.Sprintf("deleted_fixture_%d", f.Role)
		username := fmt.Sprintf("import_%d", postID)
		csv := strings.Join([]string{
			"username,password,real_name,dept,role_codes,post_codes",
			fmt.Sprintf("%s,Passw0rd!x,导入用户,%s/研发,%s,%s", username, rootName, roleCode, postCode),
			fmt.Sprintf("%s_b,Passw0rd!x,导入用户,%s/不存在,%s,", username, rootName, roleCode),
			fmt.Sprintf("%s_c,Passw0rd!x,导入用户,,no_such_role,", username),
		}, "\n")

		result, err := Default().ImportCSV(ctx, strings.NewReader(csv))
		if err != nil {
			return err
		}
		if result.Imported != 1 || result.Failed != 2 || len(result.Errors) != 2 {
			t.Fatalf("import result = %+v", result)
		}
		if !strings.Contains(result.Errors[0], "部门") || !strings.Contains(result.Errors[1], "角色") {
			t.Fatalf("errors must name the unresolved department and role: %v", result.Errors)
		}
		user, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Username: username}).Fields("id,dept_id,post_ids").One()
		if err != nil {
			return err
		}
		if user["dept_id"].Int64() != childID || !strings.Contains(user["post_ids"].String(), fmt.Sprint(postID)) {
			t.Fatalf("imported user = %v", user)
		}
		roles, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: user["id"].Int64(), RoleId: f.Role}).Count()
		if err != nil {
			return err
		}
		if roles != 1 {
			t.Fatal("imported user must receive the role named by its code")
		}
		return nil
	})
}

func TestUserImportHidesInternalErrorsAndRejectsAmbiguousDepartmentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		rootID := snowflake.GenID()
		rootName := fmt.Sprintf("导入歧义%d", rootID)
		for _, dept := range []do.AdminDept{
			{Id: rootID, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: rootName, Status: 1},
			{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, Pid: rootID, Level: 2, TreePath: fmt.Sprintf("0/%d/", rootID), Name: "重名", Status: 1},
			{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, Pid: rootID, Level: 2, TreePath: fmt.Sprintf("0/%d/", rootID), Name: "重名", Status: 1},
		} {
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(dept).Insert(); err != nil {
				return err
			}
		}
		username := fmt.Sprintf("import_safe_%d", rootID)
		csv := strings.Join([]string{
			"username,password,real_name,email,dept",
			fmt.Sprintf("%s_a,Passw0rd!x,导入用户,a@example.com,%s/重名", username, rootName),
			fmt.Sprintf("%s_b,Passw0rd!x,导入用户,not-an-email,", username),
			fmt.Sprintf("%s_c,Passw0rd!x,%s,c@example.com,", username, strings.Repeat("长", 80)),
		}, "\n")
		result, err := Default().ImportCSV(ctx, strings.NewReader(csv))
		if err != nil {
			return err
		}
		if result.Imported != 0 || len(result.Errors) != 3 {
			t.Fatalf("import result = %+v", result)
		}
		if !strings.Contains(result.Errors[0], "不唯一") {
			t.Fatalf("a path shared by two departments must be rejected, got %q", result.Errors[0])
		}
		if !strings.Contains(result.Errors[1], "邮箱") {
			t.Fatalf("a malformed email must be rejected like the edit form does, got %q", result.Errors[1])
		}
		// 超过字段长度的值在写库前就按编辑表单的规则提示，不会变成数据库错误。
		if result.Errors[2] != "第 4 行: 姓名不能超过64个字符" {
			t.Fatalf("a value longer than the column must be rejected before writing, got %q", result.Errors[2])
		}
		return nil
	})
}

// 用户名在租户内已存在的行在逐行导入前直接记失败，不再校验密码、不做 bcrypt：
// 密码不合规的行也只提示用户名已存在，说明没有走到密码处理。
func TestUserImportRejectsExistingUsernamesBeforeHashingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fresh := fmt.Sprintf("import_fresh_%d", snowflake.GenID())
		csv := strings.Join([]string{
			"username,password",
			f.Username + ",weak",
			fresh + ",Passw0rd!x",
		}, "\n")
		result, err := Default().ImportCSV(ctx, strings.NewReader(csv))
		if err != nil {
			return err
		}
		if result.Imported != 1 || result.Failed != 1 || len(result.Errors) != 1 || result.Errors[0] != "第 2 行: 用户名已存在" {
			return fmt.Errorf("an existing username must fail before password handling, got %+v", result)
		}
		return nil
	})
}

// 导入只按操作人在部门树里看得到的部门解析：范围外的部门与不存在的部门给出同一条提示，
// 不能用导入逐个试探部门名称是否存在。
func TestUserImportTreatsInvisibleDepartmentsAsMissingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 用没有下级的部门：本部门范围只含这个部门本身。
		_, inside, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		_, outside, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorDept(ctx, tx, f, inside); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, []string{"system:user:import", "system:user:edit"}); err != nil {
			return err
		}
		names, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: consts.DefaultTenantId}).WhereIn("id", []int64{inside, outside}).Fields("id,name").All()
		if err != nil {
			return err
		}
		nameOf := map[int64]string{}
		for _, row := range names {
			nameOf[row["id"].Int64()] = row["name"].String()
		}
		missing := fmt.Sprintf("不存在的部门%d", snowflake.GenID())
		username := fmt.Sprintf("import_scope_%d", inside)
		csv := strings.Join([]string{
			"username,password,real_name,dept",
			fmt.Sprintf("%s_a,Passw0rd!x,导入用户,%s", username, nameOf[outside]),
			fmt.Sprintf("%s_b,Passw0rd!x,导入用户,%s", username, missing),
			fmt.Sprintf("%s_c,Passw0rd!x,导入用户,%s", username, nameOf[inside]),
		}, "\n")
		result, err := Default().ImportCSV(ctx, strings.NewReader(csv))
		if err != nil {
			return err
		}
		if result.Imported != 1 || len(result.Errors) != 2 {
			return fmt.Errorf("only the visible department may be imported, got %+v", result)
		}
		invisible := strings.Replace(strings.TrimPrefix(result.Errors[0], "第 2 行: "), nameOf[outside], "{dept}", 1)
		absent := strings.Replace(strings.TrimPrefix(result.Errors[1], "第 3 行: "), missing, "{dept}", 1)
		if invisible != absent {
			return fmt.Errorf("an invisible department must be reported exactly like a missing one, got %q and %q", result.Errors[0], result.Errors[1])
		}
		return nil
	})
}

// 用户名区分大小写，和数据库唯一约束、单个新增账号一致：同一个文件里的 Alice 和 alice 都能导入，完全相同的第二行报重复。
func TestUserImportTreatsUsernamesCaseSensitivelyPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		username := fmt.Sprintf("Import_%d", snowflake.GenID())
		csv := strings.Join([]string{
			"username,password,real_name",
			username + ",Passw0rd!x,大写",
			strings.ToLower(username) + ",Passw0rd!x,小写",
			username + ",Passw0rd!x,重复",
		}, "\n")
		result, err := Default().ImportCSV(ctx, strings.NewReader(csv))
		if err != nil {
			return err
		}
		if result.Imported != 2 || result.Failed != 1 {
			t.Fatalf("import result = %+v, want the two spellings imported and the exact repeat refused", result)
		}
		return nil
	})
}
