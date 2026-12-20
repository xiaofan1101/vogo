package devtool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// generatedReferenceTest 用生成的 config_namespace 模块（renderReferenceSampleSpecs）在测试库里验证只由生成的模块登记的引用
// notification_id → admin_notice：init 把它登记进与手写引用同一份元数据（强关系）；保存时父记录不存在或已删除就报字段的提示；
// 删除被引用的通知前的引用检查（模块删除用的 RestrictDeletedDataChildrenTx）拦下；引用它的记录删除后，删除通知不再被拦，
// 永久删除前的检查仍算回收站里还能恢复的记录。
const generatedReferenceTest = `package devtool_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/relations"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/gencheck"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func messageKey(err error) string {
	message, _ := inputerror.Message(err)
	return message.Key
}

func TestGeneratedReferencesPostgres(t *testing.T) {
	if relations.TenantRestoreReferenceColumns["config_namespace"]["notification_id"] != "admin_notice" {
		t.Fatal("the generated module did not register notification_id")
	}
	strong := false
	for _, relation := range relations.TenantOrphanRelations() {
		if relation.ChildTable == "config_namespace" && relation.ChildColumn == "notification_id" {
			strong = relation.ParentTable == "admin_notice" && relation.ParentMustBeActive && relation.ChildSoftDelete
		}
	}
	if !strong {
		t.Fatal("the generated reference must be a strong relation in the orphan metadata")
	}
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant, name := consts.DefaultTenantId, fmt.Sprintf("genref_%d", f.User)
		appID, environmentID, clusterID, noticeID := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		for _, insert := range []struct {
			model *gdb.Model
			data  any
		}{
			{dao.ConfigApp.Ctx(ctx), do.ConfigApp{Id: appID, TenantId: tenant, AppId: name, Name: name}},
			{dao.ConfigEnvironment.Ctx(ctx), do.ConfigEnvironment{Id: environmentID, TenantId: tenant, AppId: appID, Code: name, Name: name}},
			{dao.ConfigCluster.Ctx(ctx), do.ConfigCluster{Id: clusterID, TenantId: tenant, EnvironmentId: environmentID, Code: name, Name: name}},
			{dao.AdminNotice.Ctx(ctx), do.AdminNotice{Id: noticeID, TenantId: tenant, Title: name}},
		} {
			if _, err := insert.model.TX(tx).Data(insert.data).Insert(); err != nil {
				return err
			}
		}

		missing := "gencheck.generated.config_namespace.notification_id_reference_missing"
		input := model.ConfigNamespaceEditInput{AppId: appID, ClusterId: clusterID, Name: name, NotificationId: noticeID + 1}
		if err := gencheck.ConfigNamespace().Edit(ctx, input); messageKey(err) != missing {
			return fmt.Errorf("a record referencing a missing notice was saved: %v", err)
		}
		input.NotificationId = noticeID
		if err := gencheck.ConfigNamespace().Edit(ctx, input); err != nil {
			return fmt.Errorf("create: %w", err)
		}
		id, err := dao.ConfigNamespace.Ctx(ctx).TX(tx).Where(do.ConfigNamespace{TenantId: tenant, Name: name}).Value("id")
		if err != nil || id.Int64() == 0 {
			return fmt.Errorf("the created record is missing: %v", err)
		}

		if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "admin_notice", noticeID); messageKey(err) != "relations.dependents_exist" {
			return fmt.Errorf("deleting a notice referenced by the generated module was not blocked: %v", err)
		}
		if err := gencheck.ConfigNamespace().Delete(ctx, []int64{id.Int64()}); err != nil {
			return fmt.Errorf("delete: %w", err)
		}
		if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "admin_notice", noticeID); err != nil {
			return fmt.Errorf("a deleted record must not block deleting the notice: %w", err)
		}
		if err := relations.ValidateDeletedDataReferences(ctx, tx, "admin_notice", noticeID, false); messageKey(err) != "relations.purge_dependents_exist" {
			return fmt.Errorf("purging a notice still referenced by a restorable record was not blocked: %v", err)
		}

		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{Id: noticeID, TenantId: tenant}).Delete(); err != nil {
			return err
		}
		input.Name = name + "_b"
		if err := gencheck.ConfigNamespace().Edit(ctx, input); messageKey(err) != missing {
			return errors.New("a record referencing a deleted notice was saved")
		}
		return nil
	})
}
`

// 生成配置里指定的引用列由生成的模块登记，删除前的引用检查、保存前的父记录检查都认它（见 generatedReferenceTest）。
func TestGeneratedReferencesBlockParentDeletionPostgres(t *testing.T) {
	runGeneratedModuleTest(t, renderReferenceSampleSpecs(t), "TestGeneratedReferencesPostgres", generatedReferenceTest)
}

// 保存生成配置时，导入时推断并写入引用表，显式引用控件必须指定父表，推断不出的拒绝并报出列名；表里后加的引用候选列不在
// 配置里时预览拒绝，同步字段后按推断补上，预览出的 service 登记推断出的引用，不登记标为「不是引用」的列。
func TestGenConfigResolvesReferenceTablesPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: snowflake.GenID()})
	table := fmt.Sprintf("genref_%d", snowflake.GenID())
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.admin_menu WHERE tenant_id='" + tenant + "'",
			"DELETE FROM shared.gen_codes WHERE tenant_id='" + tenant + "'",
			"DROP TABLE IF EXISTS shared." + table,
		} {
			if _, err := g.DB().Exec(context.Background(), query); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}
	})
	statements := standardTenantTableSQL(table)
	statements[0] = strings.Replace(statements[0], "    created_by bigint,",
		"    dept_id bigint DEFAULT 0 NOT NULL,\n    vendor_id bigint DEFAULT 0 NOT NULL,\n    created_by bigint,", 1)
	for _, statement := range statements {
		if _, err := g.DB().Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	useInitSQL(t, strings.Join(statements, "\n")+"\n")
	inTenant := func(fn func(ctx context.Context) error) error {
		return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, _ gdb.TX) error { return fn(ctx) })
	}
	save := func(columns string) (int64, error) {
		var id int64
		err := inTenant(func(ctx context.Context) error {
			output, err := Gen().Edit(ctx, model.GenCodesEditInput{GenType: consts.GenTypeCrud, TableName: table, TableComment: "引用探针",
				ModuleName: "genref", BusinessName: "genref", SchemaName: "shared", Options: probeGenOptions, MasterColumns: columns})
			if err == nil {
				id = output.Id
			}
			return err
		})
		return id, err
	}
	unresolved := func(err error) string {
		if message, ok := inputerror.Message(err); ok && message.Key == "devtool.reference_unresolved" {
			return fmt.Sprint(message.Params["columns"])
		}
		return fmt.Sprintf("unexpected %v", err)
	}

	if _, err := save(""); unresolved(err) != "vendor_id" {
		t.Fatalf("saving inferred settings with vendor_id unresolved: %s", unresolved(err))
	}
	info, err := genTableColumns(ctx, "shared", table)
	if err != nil {
		t.Fatal(err)
	}
	columns := InferColumns(table, info.Columns, consts.GenTypeCrud)
	for _, column := range columns {
		switch column["name"] {
		case "dept_id":
			if column["formMode"] != consts.FormModeReference || column["refTable"] != "admin_dept" {
				t.Fatalf("expected a configured reference: %v", column)
			}
		case "vendor_id":
			column["refTable"] = generator.RefTableNone
		}
	}
	raw, err := json.Marshal(columns)
	if err != nil {
		t.Fatal(err)
	}
	id, err := save(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	var stored []generator.GenColumn
	if err := inTenant(func(ctx context.Context) error {
		value, err := dao.GenCodes.Ctx(ctx).Where(do.GenCodes{Id: id, TenantId: tenant}).Value("master_columns")
		if err != nil {
			return err
		}
		return json.Unmarshal([]byte(value.String()), &stored)
	}); err != nil {
		t.Fatal(err)
	}
	for _, column := range stored {
		if want := map[string]string{"dept_id": "admin_dept", "vendor_id": "-"}[column.Name]; want != "" && column.RefTable != want {
			t.Errorf("stored %s refTable = %q, want %q", column.Name, column.RefTable, want)
		}
	}

	if _, err := g.DB().Exec(context.Background(), "ALTER TABLE shared."+table+" ADD COLUMN admin_post_id bigint DEFAULT 0 NOT NULL"); err != nil {
		t.Fatal(err)
	}
	if _, err := Gen().Preview(ctx, id); unresolved(err) != "admin_post_id" {
		t.Fatalf("previewing with a reference column missing from the settings: %s", unresolved(err))
	}
	if err := inTenant(func(ctx context.Context) error { return Gen().SyncColumns(ctx, model.GenSyncColumnsInput{Id: id}) }); err != nil {
		t.Fatal(err)
	}
	preview, err := Gen().Preview(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range preview.Files {
		if file.Name != "service.go" {
			continue
		}
		for _, want := range []string{
			`relations.RegisterGeneratedReference("` + table + `", "dept_id", "admin_dept")`,
			`relations.RegisterGeneratedReference("` + table + `", "admin_post_id", "admin_post")`,
		} {
			if !strings.Contains(file.Content, want) {
				t.Errorf("the preview must register %s:\n%s", want, file.Content)
			}
		}
		if strings.Contains(file.Content, `"vendor_id", "`) {
			t.Errorf("a column marked as not a reference was registered:\n%s", file.Content)
		}
		return
	}
	t.Fatal("the preview has no service.go")
}

// 字段配置「引用的表」的选项只列数据库里存在、支持回收站的租户业务表，标签带表注释；日志表、平台表和平台专用的
// 生成配置表不在里面。
func TestReferenceTableOptionsListRecycleBinTenantTablesPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	options, err := genReferenceTableOptions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]string{}
	for _, option := range options {
		labels[option.Value] = option.Label
	}
	if !strings.HasPrefix(labels["admin_dept"], "admin_dept (") || labels["cms_category"] == "" {
		t.Errorf("recycle bin tenant tables must be listed with their comments, got %v", labels)
	}
	for _, table := range []string{"sys_log", "tenant_order", "gen_codes", "auth_session_version"} {
		if _, listed := labels[table]; listed {
			t.Errorf("%s must not be offered as a referenced table", table)
		}
	}
}
