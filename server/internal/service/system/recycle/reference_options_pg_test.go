package recycle

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/recyclecatalog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestReferenceOptionsRejectInvalidRequests(t *testing.T) {
	for _, input := range []model.ReferenceOptionsInput{
		{Table: "admin_user", Ids: []string{"1"}, IncludePath: true},
		{Table: "admin_dept", IncludePath: true}, {Table: "admin_dept", Ids: []string{"1"}, Pid: "0", IncludePath: true},
		{Table: "tenant"}, {Table: "sys_log"}, {Table: "admin_user WHERE true"},
		{Table: "admin_user", Pid: "0"}, {Table: "admin_dept", Pid: "-1"},
		{Table: "admin_user", Ids: []string{"0"}}, {Table: "admin_user", Ids: []string{""}},
		{Table: "admin_user", Ids: []string{"17", "1.5"}}, {Table: "admin_user", Ids: []string{"9223372036854775808"}},
		{Table: "admin_user", Keyword: strings.Repeat("文", 65)}, {Table: "admin_user", Ids: strings.Split(strings.Repeat("1,", 100)+"1", ",")},
	} {
		if _, err := parseReferenceQuery(&input); err == nil {
			t.Errorf("invalid reference query accepted: %+v", input)
		}
	}
	if _, err := ReferenceOptions(context.Background(), &model.ReferenceOptionsInput{Table: "admin_user"}); err == nil {
		t.Fatal("missing actor and tenant accepted")
	}
}

func TestReferenceOptionsPermissionsAndScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		role, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeSelf, "system:user:list")
		if err != nil {
			return err
		}
		user, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, role)
		if err != nil {
			return err
		}
		scoped := bizctx.WithValues(ctx, bizctx.Values{UserID: user})
		if _, err := ReferenceOptions(scoped, &model.ReferenceOptionsInput{Table: "admin_dept"}); err == nil {
			return fmt.Errorf("unrelated page permission granted access to departments")
		}
		id := strconv.FormatInt(user, 10)
		input := &model.ReferenceOptionsInput{Table: "admin_user", Ids: []string{id, strconv.FormatInt(f.User, 10)}}
		rows, err := ReferenceOptions(scoped, input)
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].Id != id || rows[0].Fields["username"] == "" || len(rows[0].Fields) != 2 {
			return fmt.Errorf("expected only own ID and identification fields, got %+v", rows)
		}
		rows, err = ReferenceOptions(ctx, input)
		if err != nil {
			return err
		}
		if len(rows) != 2 {
			return fmt.Errorf("unrestricted user should see both users, got %+v", rows)
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: f.User}).Delete(); err != nil {
			return err
		}
		rows, err = ReferenceOptions(ctx, input)
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].Id != id {
			return fmt.Errorf("deleted user visible in ID lookup: %+v", rows)
		}
		return nil
	})
}

func TestReferenceOptionsSiblingCursorPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, _, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		for i := 0; i < 50; i++ {
			id := snowflake.GenID()
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: parent, Name: fmt.Sprint(id), Status: 1}).Insert(); err != nil {
				return err
			}
		}
		input := &model.ReferenceOptionsInput{Table: "admin_dept", Pid: strconv.FormatInt(parent, 10)}
		first, err := ReferenceOptions(ctx, input)
		if err != nil || len(first) != 50 {
			return fmt.Errorf("page 1 size %d: %v", len(first), err)
		}
		input.AfterId = first[49].Id
		last, err := ReferenceOptions(ctx, input)
		if err != nil || len(last) != 1 || last[0].Id == input.AfterId {
			return fmt.Errorf("page 2 %+v: %v", last, err)
		}
		input.AfterId = "-1"
		if _, err := ReferenceOptions(ctx, input); err == nil {
			return fmt.Errorf("accepted negative cursor")
		}
		return nil
	})
}

func TestReferenceOptionsTreeAndKeywordPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		input := &model.ReferenceOptionsInput{Table: "admin_dept", Pid: strconv.FormatInt(parent, 10)}
		rows, err := ReferenceOptions(ctx, input)
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].Id != strconv.FormatInt(child, 10) {
			return fmt.Errorf("unexpected child options %+v", rows)
		}
		byID := &model.ReferenceOptionsInput{Table: "admin_dept", Ids: []string{rows[0].Id}, IncludePath: true}
		found, err := ReferenceOptions(ctx, byID)
		if err != nil || len(found) != 1 || len(found[0].Path) != 2 || found[0].Path[0].Id != input.Pid || found[0].Path[1].Id != rows[0].Id || found[0].Path[0].Fields["name"] == "" {
			return fmt.Errorf("unexpected department path: %+v %v", found, err)
		}
		input.Pid = "0"
		input.Keyword = strconv.FormatInt(parent, 10)
		rows, err = ReferenceOptions(ctx, input)
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].Id != input.Keyword {
			return fmt.Errorf("unexpected root options %+v", rows)
		}
		input.Keyword += "%"
		rows, err = ReferenceOptions(ctx, input)
		if err != nil {
			return err
		}
		if len(rows) != 0 {
			return fmt.Errorf("wildcard was not escaped: %+v", rows)
		}
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{TenantId: consts.DefaultTenantId, Id: parent}).Delete(); err != nil {
			return err
		}
		found, err = ReferenceOptions(ctx, byID)
		if err != nil || len(found) != 1 || len(found[0].Path) != 0 {
			return fmt.Errorf("deleted ancestor exposed: %+v %v", found, err)
		}
		return nil
	})
}

func TestReferenceOptionsIsolateTenantsAndExportsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		foreign := fmt.Sprintf("reference_%d", snowflake.GenID())
		foreignID := snowflake.GenID()
		if err := pgtest.CreateTenantTx(ctx, tx, foreign); err != nil {
			return err
		}
		if err := tenancy.WithTenantContext(ctx, foreign, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: foreignID, TenantId: foreign, Name: "foreign", Level: 1, TreePath: "0/", Status: 1}).Insert()
			return err
		}); err != nil {
			return err
		}
		if err := tenancy.SetTenantScopeTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		rows, err := ReferenceOptions(ctx, &model.ReferenceOptionsInput{Table: "admin_dept", Ids: []string{fmt.Sprint(foreignID)}})
		if err != nil {
			return err
		}
		if len(rows) != 0 {
			return fmt.Errorf("foreign department was returned by ID")
		}
		file, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "report.csv", "csv")
		if err != nil {
			return err
		}
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Id: file}).Data(do.SysAttachment{DeletedBy: systemattachment.SystemAttachmentDeleterID}).Update(); err != nil {
			return err
		}
		rows, err = ReferenceOptions(ctx, &model.ReferenceOptionsInput{Table: "sys_attachment", Ids: []string{fmt.Sprint(file)}})
		if err != nil {
			return err
		}
		if len(rows) != 0 {
			return fmt.Errorf("system export was returned by ID")
		}
		return nil
	})
}

func TestReferenceOptionsSharedTableAndHiddenFieldsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		role, err := bizfixture.InsertRoleWithMenus(ctx, tx, systemaccess.DataScopeAll, "cms:article:list", "system:user:list")
		if err != nil {
			return err
		}
		if err := bizfixture.SetRoleFieldPermissions(ctx, tx, role, "system:user.realName:hidden"); err != nil {
			return err
		}
		user, err := bizfixture.InsertGrantEffectUser(ctx, tx, 0, role)
		if err != nil {
			return err
		}
		var ids []string
		for _, kind := range []string{consts.CmsArticleType, consts.CmsDocumentType} {
			id := snowflake.GenID()
			if _, err := dao.CmsArticle.Ctx(ctx).TX(tx).Data(do.CmsArticle{Id: id, TenantId: consts.DefaultTenantId, Title: kind, Slug: fmt.Sprint(id), Type: kind}).Insert(); err != nil {
				return err
			}
			ids = append(ids, fmt.Sprint(id))
		}
		scoped := bizctx.WithValues(ctx, bizctx.Values{UserID: user})
		input := &model.ReferenceOptionsInput{Table: "cms_article", Ids: ids}
		rows, err := ReferenceOptions(scoped, input)
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].Id != ids[0] {
			return fmt.Errorf("incorrect shared table scope: %+v", rows)
		}
		rows, err = ReferenceOptions(ctx, input)
		if err != nil {
			return err
		}
		if len(rows) != 2 {
			return fmt.Errorf("expected both permitted resource types: %+v", rows)
		}
		input = &model.ReferenceOptionsInput{Table: "admin_user", Ids: []string{fmt.Sprint(f.User)}}
		rows, err = ReferenceOptions(scoped, input)
		if err != nil {
			return err
		}
		if len(rows) != 1 || len(rows[0].Fields) != 1 || rows[0].Fields["username"] != f.Username {
			return fmt.Errorf("unexpected visible fields: %+v", rows)
		}
		input.Keyword = "删除回归用户"
		rows, err = ReferenceOptions(scoped, input)
		if err != nil {
			return err
		}
		if len(rows) != 0 {
			return fmt.Errorf("a hidden field was searchable")
		}
		return nil
	})
}

func TestReferenceOptionsLocalizedSearchAndLimitsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		// 菜单标题存翻译编码（回收站目录的 TextParams），按查看人的语言搜索和显示。
		var ids []string
		var menus []do.AdminMenu
		for i := 0; i < referenceIDLimit; i++ {
			id := snowflake.GenID()
			ids = append(ids, fmt.Sprint(id))
			menus = append(menus, do.AdminMenu{Id: id, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/",
				Name: fmt.Sprintf("ReferenceSearch%d", id), Title: "common.batch_id_invalid", Type: 1, Status: 1})
		}
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(menus).Insert(); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{Language: "en-US"})
		input := &model.ReferenceOptionsInput{Table: "admin_menu", Keyword: "batch contains"}
		rows, err := ReferenceOptions(ctx, input)
		if err != nil {
			return err
		}
		if len(rows) != referenceSearchLimit || rows[0].Fields["title"] != "The batch contains an invalid ID." {
			return fmt.Errorf("localized search returned %d options or wrong title", len(rows))
		}
		input.Ids = ids
		rows, err = ReferenceOptions(ctx, input)
		if err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return fmt.Errorf("ID lookup returned %d of %d", len(rows), len(ids))
		}
		return nil
	})
}

func TestReferenceOptionsCatalogQueriesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		seen := map[string]bool{}
		for _, r := range recyclecatalog.DeletedDataResources {
			if !r.IsReferenceParent() || seen[r.Table] {
				continue
			}
			seen[r.Table] = true
			if _, err := ReferenceOptions(ctx, &model.ReferenceOptionsInput{Table: r.Table, Keyword: "reference-test"}); err != nil {
				return fmt.Errorf("query %s: %w", r.Table, err)
			}
		}
		return nil
	})
}
