package devtool

import (
	"database/sql/driver"
	"testing"

	"vogo/internal/consts"
	"vogo/internal/service/devtool/generator"
)

// renderAttachmentReferenceSpecs 生成借用 sys_attachment 表（有 dao）的示例模块 gencheck，把 storage_config_id 在生成配置里
// 指向 parent（列的说明是「引用的记录」），由生成的 init 登记成引用。借用这一列的原因：生成的代码要有 dao 才能编译，
// 现有的表里只有这几列 bigint 的 *_id 列没有手写的引用登记，sys_attachment 又不是手写的引用方，删除被拦的提示里显示的是生成
// 模块自己登记的名称（表注释「示例管理」），能验证 RegisterGeneratedTableName 和生成的翻译。
func renderAttachmentReferenceSpecs(t *testing.T, parent string) []renderedGenerationArtifact {
	t.Helper()
	return renderSample(t, "sys_attachment", "gencheck", [][]driver.Value{
		{"id", "bigint", int64(0), "bigint", "", false, "ID", true, "PRIMARY KEY"},
		{"tenant_id", "character varying", int64(32), "varchar(32)", "'default'::character varying", false, "租户", true, "PRIMARY KEY"},
		{"name", "character varying", int64(255), "varchar(255)", "", false, "名称", false, ""},
		{"url", "character varying", int64(512), "varchar(512)", "", false, "地址", false, ""},
		{"storage_config_id", "bigint", int64(0), "bigint", "0", false, "引用的记录", false, ""},
	}, []generator.GenColumn{
		{Name: "id", Dc: "ID", IsList: true, IsPrimary: true},
		{Name: "name", Dc: "名称", IsEdit: true, IsList: true, Required: true, FormMode: consts.FormModeInput},
		{Name: "url", Dc: "地址", IsEdit: true, Required: true, FormMode: consts.FormModeInput},
		{Name: "storage_config_id", Dc: "引用的记录", IsEdit: true, IsList: true, FormMode: consts.FormModeReference, RefTable: parent},
	})
}

// generatedReferenceDeleteTest 是经 overlay 编进本包外部测试包的测试源码：生成的模块 gencheck（renderAttachmentReferenceSpecs）
// 的记录引用用户、角色、菜单、公告或 Agent 配置时，删除被引用的记录（Agent 配置随运行环境一起删除）被拦下，中英文提示列出
// 引用方「示例管理」和条数（已删除的生成记录不算）；把生成模块的记录删掉后照常删除。每次编译只登记一个父表，按测试名选。
const generatedReferenceDeleteTest = `package devtool_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/relations"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/agentmanager"
	"vogo/internal/service/gencheck"
	"vogo/internal/service/notification"
	systemmenu "vogo/internal/service/system/menu"
	systemrole "vogo/internal/service/system/role"
	systemuser "vogo/internal/service/system/user"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// createReference 用生成的模块新增一条引用 parentID 的记录，返回它的 ID。
func createReference(ctx context.Context, tx gdb.TX, parentID int64) (int64, error) {
	name := fmt.Sprintf("genref-%d", snowflake.GenID())
	if err := gencheck.NewSysAttachmentService().Create(ctx, model.SysAttachmentCreateInput{Name: name, Url: "/genref/" + name, StorageConfigId: parentID}); err != nil {
		return 0, fmt.Errorf("create a generated record: %w", err)
	}
	id, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: consts.DefaultTenantId, Name: name}).Value("id")
	return id.Int64(), err
}

// referencedBy 新增一条引用 parentID 的生成记录，再新增一条并用生成的删除删掉（不算），返回留下的那条。
func referencedBy(ctx context.Context, tx gdb.TX, parentID int64) (int64, error) {
	kept, err := createReference(ctx, tx, parentID)
	if err != nil {
		return 0, err
	}
	deleted, err := createReference(ctx, tx, parentID)
	if err != nil {
		return 0, err
	}
	return kept, gencheck.NewSysAttachmentService().Delete(ctx, []int64{deleted})
}

func assertDependents(err error, key string, want map[i18n.Lang]string) error {
	message, ok := inputerror.Message(err)
	if !ok || message.Key != key {
		return fmt.Errorf("deleting a record referenced by the generated module must be blocked with %s, got %v", key, err)
	}
	for lang, text := range want {
		if got := i18n.Text(lang, message.Key, message.Params); got != text {
			return fmt.Errorf("%s message = %q, want %q", lang, got, text)
		}
	}
	return nil
}

var blocked = map[i18n.Lang]string{
	i18n.ZhCN: "仍有数据引用该记录：示例管理 1 条。请先处理这些记录",
	i18n.EnUS: "Other data still references this record: Sys attachment (1). Handle those records first.",
}

// blockedThenAllowed 让生成的记录引用 parentID，检查 remove 被拦、提示正确、parent 还在，删掉生成的记录后 remove 成功。
func blockedThenAllowed(ctx context.Context, tx gdb.TX, parentID int64, parent func(context.Context) *gdb.Model, remove func() error) error {
	reference, err := referencedBy(ctx, tx, parentID)
	if err != nil {
		return err
	}
	if err := assertDependents(remove(), "relations.dependents_exist", blocked); err != nil {
		return err
	}
	if count, err := parent(ctx).TX(tx).Where("tenant_id", consts.DefaultTenantId).Where("id", parentID).Count(); err != nil || count != 1 {
		return fmt.Errorf("the referenced record must stay after a blocked deletion: count=%d err=%v", count, err)
	}
	if err := gencheck.NewSysAttachmentService().Delete(ctx, []int64{reference}); err != nil {
		return fmt.Errorf("delete the generated record: %w", err)
	}
	if err := remove(); err != nil {
		return fmt.Errorf("deleting a record no longer referenced: %w", err)
	}
	return nil
}

func requireParent(t *testing.T, parent string) {
	if got := relations.TenantRestoreReferenceColumns["sys_attachment"]["storage_config_id"]; got != parent {
		t.Fatalf("the generated module registered storage_config_id -> %q, want %s", got, parent)
	}
}

func TestGeneratedReferenceToUserPostgres(t *testing.T) {
	requireParent(t, "admin_user")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		return blockedThenAllowed(ctx, tx, f.User, dao.AdminUser.Ctx, func() error { return systemuser.Default().Delete(ctx, []int64{f.User}) })
	})
}

func TestGeneratedReferenceToRolePostgres(t *testing.T) {
	requireParent(t, "admin_role")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		return blockedThenAllowed(ctx, tx, f.Role, dao.AdminRole.Ctx, func() error { return systemrole.New().Delete(ctx, []int64{f.Role}) })
	})
}

func TestGeneratedReferenceToMenuPostgres(t *testing.T) {
	requireParent(t, "admin_menu")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("GenRef%d", id), Title: "引用检查", Type: 3, AuthCode: fmt.Sprintf("genref:menu:%d", id), Status: 1}).Insert(); err != nil {
			return err
		}
		return blockedThenAllowed(ctx, tx, id, dao.AdminMenu.Ctx, func() error { return systemmenu.New().Delete(ctx, []int64{id}) })
	})
}

func TestGeneratedReferenceToNoticePostgres(t *testing.T) {
	requireParent(t, "admin_notice")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id := snowflake.GenID()
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: id, TenantId: consts.DefaultTenantId, Title: "引用检查", Content: "content", Status: 1, CreatedBy: f.Actor, PublishedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		return blockedThenAllowed(ctx, tx, id, dao.AdminNotice.Ctx, func() error { return notification.NewNoticeService().Delete(ctx, []int64{id}) })
	})
}

// Agent 配置随运行环境一起删除（从属关系）：生成的记录引用配置时，删除运行环境被拦；生成的记录删掉后运行环境照常删除，
// 配置跟着进回收站。回收站里的生成记录仍引用这份配置，永久删除运行环境（连带永久删除配置）前的检查也要拦下。
func TestGeneratedReferenceToOwnedConfigurationPostgres(t *testing.T) {
	requireParent(t, "agent_configuration")
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environmentID, configurationID := snowflake.GenID(), snowflake.GenID()
		if _, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{Id: environmentID, TenantId: consts.DefaultTenantId, Code: fmt.Sprintf("genref-%d", environmentID), Name: "引用检查", Status: "enabled"}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(do.AgentConfiguration{Id: configurationID, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: environmentID, AgentType: "task", Status: "enabled"}).Insert(); err != nil {
			return err
		}
		remove := func() error { return agentmanager.Default().RuntimeEnvironmentDelete(ctx, []int64{environmentID}) }
		if err := blockedThenAllowed(ctx, tx, configurationID, dao.AgentConfiguration.Ctx, remove); err != nil {
			return err
		}
		batch, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Unscoped().Where(do.AgentConfiguration{TenantId: consts.DefaultTenantId, Id: configurationID}).WhereNotNull("deleted_at").Value("delete_batch_id")
		if err != nil || batch.Int64() == 0 {
			return fmt.Errorf("the configuration must be deleted with its environment: batch=%v err=%v", batch, err)
		}
		return assertDependents(relations.ValidateDeletedDataReferences(ctx, tx, "agent_runtime_environment", environmentID, false), "relations.purge_dependents_exist", map[i18n.Lang]string{
			i18n.ZhCN: "仍有数据引用该记录（含回收站里可恢复的记录和保留的历史记录）：示例管理 2 条。不能永久删除",
		})
	})
}
`

// 代码生成的模块在 init 里登记的引用：被它引用的用户、角色、菜单、公告不能删，提示带引用方和条数，生成模块的记录删掉后
// 照常删除；引用随运行环境一起删除的 Agent 配置时，删除运行环境被拦（从属记录被引用）。每个父表编译一次生成的模块。
func TestGeneratedReferencesBlockDeletingTheirParentsPostgres(t *testing.T) {
	for parent, testName := range map[string]string{
		"admin_user":          "TestGeneratedReferenceToUserPostgres",
		"admin_role":          "TestGeneratedReferenceToRolePostgres",
		"admin_menu":          "TestGeneratedReferenceToMenuPostgres",
		"admin_notice":        "TestGeneratedReferenceToNoticePostgres",
		"agent_configuration": "TestGeneratedReferenceToOwnedConfigurationPostgres",
	} {
		t.Run(parent, func(t *testing.T) {
			runGeneratedModuleTest(t, renderAttachmentReferenceSpecs(t, parent), testName, generatedReferenceDeleteTest)
		})
	}
}
