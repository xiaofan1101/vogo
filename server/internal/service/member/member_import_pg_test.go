package member

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 会员账号在租户内已存在（不区分大小写）的行在逐行导入前直接记失败，不再校验密码、不做 bcrypt：
// 密码不合规的行也只提示会员账号已存在，说明没有走到密码处理。
func TestMemberImportRejectsExistingUsernamesBeforeHashingPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		existing := fmt.Sprintf("import_member_%d", snowflake.GenID())
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: existing, Password: "Member-Pass-9274!", Status: 1}); err != nil {
			return err
		}
		fresh := fmt.Sprintf("import_member_fresh_%d", snowflake.GenID())
		csv := strings.Join([]string{
			"username,password",
			strings.ToUpper(existing) + ",weak",
			fresh + ",Member-Pass-9274!",
		}, "\n")
		result, err := NewMemberService().ImportCSV(ctx, strings.NewReader(csv))
		if err != nil {
			return err
		}
		if result.Imported != 1 || result.Failed != 1 || len(result.Errors) != 1 || result.Errors[0] != "第 2 行: 会员账号已存在" {
			return fmt.Errorf("an existing member username must fail before password handling, got %+v", result)
		}
		return nil
	})
}

// 导出的会员文件补上密码后可以原样导入：表头、性别、状态写的是导出人语言的名称，换一种界面语言导入也认得。
func TestMemberCSVExportCanBeImportedBackPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, nil); err != nil {
			return err
		}
		username := fmt.Sprintf("roundtrip_%d", snowflake.GenID())
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: "Member-Pass-9274!", Nickname: "往返", Gender: 2, Status: 2}); err != nil {
			return err
		}
		version, err := systemsession.EnsureAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor)
		if err != nil {
			return err
		}
		download, _, err := NewMemberService().ExportCSV(bizctx.WithValues(ctx, bizctx.Values{Language: string(i18n.ArEG)}),
			model.MemberCSVExportInput{Keyword: username, Status: -1, ActorUserId: f.Actor, ActorSessionVersion: version})
		if err != nil {
			return err
		}
		defer func() { _ = download.Close() }()
		rows, err := csv.NewReader(download).ReadAll()
		if err != nil {
			return err
		}
		columns := systemaccess.ExportFieldColumns["member"]
		column := func(name string) int { return slices.Index(columns, name) }
		if len(rows) != 2 || len(rows[0]) != len(columns) || rows[1][column("status")] == "2" {
			return fmt.Errorf("exported rows = %q", rows)
		}
		rows[1][column("username")], rows[1][column("password")] = username+"_copy", "Member-Pass-9274!"
		var file bytes.Buffer
		if err = csv.NewWriter(&file).WriteAll(rows); err != nil {
			return err
		}
		result, err := NewMemberService().ImportCSV(ctx, &file)
		if err != nil {
			return err
		}
		if result.Imported != 1 || result.Failed != 0 {
			return fmt.Errorf("re-importing an exported member must succeed, got %+v", result)
		}
		var imported entity.TenantMember
		if err = dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username + "_copy"}).Scan(&imported); err != nil {
			return err
		}
		if imported.Nickname != "往返" || imported.Gender != 2 || imported.Status != 2 {
			return fmt.Errorf("imported member lost exported data: %+v", imported)
		}
		return nil
	})
}
