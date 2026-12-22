package user

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 导出的用户文件补上密码后可以原样导入：部门、岗位、角色按导入模板的名称路径和编码导出，
// 防公式注入加上的前缀在导入时去掉；表头、性别、状态写的是导出人语言的名称，换一种界面语言导入也认得。
func TestUserCSVExportCanBeImportedBackPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := consts.DefaultTenantId
		parent, _, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		postId := snowflake.GenID()
		if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{Id: postId, TenantId: tenant, Code: fmt.Sprintf("export_post_%d", postId), Name: "导出岗位", Status: 1}).Insert(); err != nil {
			return err
		}
		const phone = "+86 13800000000"
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.User, TenantId: tenant}).
			Data(do.AdminUser{DeptId: parent, PostIds: strconv.FormatInt(postId, 10), Phone: phone, Gender: 2, Status: 2}).Update(); err != nil {
			return err
		}
		version, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, tenant, f.Actor)
		if err != nil {
			return err
		}
		download, _, err := Default().ExportCSV(bizctx.WithValues(ctx, bizctx.Values{Language: string(i18n.EnUS)}), model.UserCSVExportInput{Username: f.Username, ActorUserId: f.Actor, ActorSessionVersion: version})
		if err != nil {
			return err
		}
		content, err := io.ReadAll(download)
		_ = download.Close()
		if err != nil {
			return err
		}
		rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf")))).ReadAll()
		if err != nil {
			return err
		}
		header := rows[0]
		// 操作人能看全部字段，各列的位置和导出的列一致。
		columns := systemaccess.ExportFieldColumns["user"]
		column := func(name string) int { return slices.Index(columns, name) }
		if len(header) != len(columns) || header[column("username")] != "Username" || header[column("gender")] != "Gender" {
			return fmt.Errorf("exported header = %q", header)
		}
		var exported []string
		for _, row := range rows[1:] {
			if row[column("username")] == f.Username {
				exported = row
			}
		}
		if exported == nil {
			return fmt.Errorf("exported file has no row for %s: %v", f.Username, rows)
		}
		if exported[column("gender")] != "Female" || exported[column("status")] != "Disabled" {
			return fmt.Errorf("exported row = %q", exported)
		}
		copied := slices.Clone(exported)
		copied[column("username")] = f.Username + "_copy"
		copied[column("password")] = "Import-Pass-9271!"
		var buffer bytes.Buffer
		writer := csv.NewWriter(&buffer)
		if err := writer.WriteAll([][]string{header, copied}); err != nil {
			return err
		}
		result, err := Default().ImportCSV(ctx, &buffer)
		if err != nil {
			return err
		}
		if result.Imported != 1 || result.Failed != 0 {
			return fmt.Errorf("re-importing an exported row must succeed, got %+v", result)
		}
		var imported struct {
			Id      int64  `json:"id"`
			DeptId  int64  `json:"dept_id"`
			PostIds string `json:"post_ids"`
			Phone   string `json:"phone"`
			Gender  int    `json:"gender"`
			Status  int    `json:"status"`
		}
		if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Username: f.Username + "_copy"}).Fields("id,dept_id,post_ids,phone,gender,status").Scan(&imported); err != nil {
			return err
		}
		roles, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: tenant, UserId: imported.Id}).Fields("role_id").Array()
		if err != nil {
			return err
		}
		roleIds := gconv.Int64s(roles)
		slices.Sort(roleIds)
		want := []int64{f.Role, f.OldRole}
		slices.Sort(want)
		if imported.DeptId != parent || imported.PostIds != strconv.FormatInt(postId, 10) || imported.Phone != phone || imported.Gender != 2 || imported.Status != 2 || !slices.Equal(roleIds, want) {
			return fmt.Errorf("imported user lost exported data: %+v roles=%v", imported, roleIds)
		}
		return nil
	})
}
