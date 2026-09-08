package service

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
	"vogo/utility"
)

func TestNotificationConsolidationPreservesTenantGrantsPostgres(t *testing.T) {
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		tenant := fmt.Sprintf("merge_%d", f.user)
		if err := setTenantScopeTx(ctx, tx, tenant, "shared"); err != nil {
			return err
		}
		oldRoot, leaf, button, notice, duplicate := utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID()
		for _, row := range []do.AdminMenu{
			{Id: oldRoot, Pid: 0, Name: "SmsCenter", Title: "短信中心", Path: "/sms", Level: 1, TreePath: "0/", Type: 1},
			{Id: leaf, Pid: oldRoot, Name: "SmsTemplate", Title: "短信模板", Path: "/sms/template", Level: 2, TreePath: fmt.Sprintf("0/%d/", oldRoot), Type: 2},
			{Id: button, Pid: leaf, Name: "SmsTemplateManage", AuthCode: "sms:template:manage", Level: 3, TreePath: fmt.Sprintf("0/%d/%d/", oldRoot, leaf), Type: 3},
			{Id: notice, Pid: 0, Name: "NoticeManagement", Path: "/system/notice", Level: 1, TreePath: "0/", Type: 2},
			{Id: duplicate, Pid: 0, Name: "NotificationPublish", Path: "/notification-center/publish", AuthCode: "system:notice:list", Level: 1, TreePath: "0/", Type: 2},
		} {
			row.TenantId = tenant
			row.Status = 1
			if row.Title == nil {
				row.Title = row.Name
			}
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}
		for _, id := range []int64{button, duplicate} {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: utility.GenID(), TenantId: tenant, RoleId: f.role, MenuId: id}).Insert(); err != nil {
				return err
			}
		}
		// Legacy imports allowed a NULL creation timestamp on role associations.
		if _, err := tx.ExecContext(ctx, "UPDATE admin_role_menu SET created_at=NULL WHERE tenant_id=$1 AND role_id=$2", tenant, f.role); err != nil {
			return err
		}
		deletedID, batch := utility.GenID(), utility.GenID()
		deletedAt := gtime.Now()
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: deletedID, TenantId: tenant, Pid: oldRoot, Name: "SmsVariable", Title: "短信变量", Type: 2, Status: 1, Level: 2, TreePath: fmt.Sprintf("0/%d/", oldRoot), Path: "/sms/variable", Component: "#/views/sms/variable/index.vue", DeletedAt: deletedAt, DeleteBatchId: batch}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: utility.GenID(), TenantId: tenant, RoleId: f.oldRole, MenuId: deletedID, DeletedAt: deletedAt, DeleteBatchId: batch}).Insert(); err != nil {
			return err
		}
		for i := 0; i < 2; i++ {
			if err := ConsolidateNotificationMenusTx(ctx, tx, tenant); err != nil {
				return err
			}
		}
		var menus []entity.AdminMenu
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).Where("tenant_id", tenant).Scan(&menus); err != nil {
			return err
		}
		byName := map[string]entity.AdminMenu{}
		for _, m := range menus {
			byName[m.Name] = m
		}
		if byName["SmsCenter"].Id != 0 || byName["NotificationPublish"].Id != 0 {
			return fmt.Errorf("duplicate entry survived")
		}
		if byName["SmsTemplate"].Id != leaf || byName["NoticeManagement"].Id != notice || byName["SmsTemplate"].Path != "/notification-center/templates/sms" {
			return fmt.Errorf("existing menu identity or route lost")
		}
		if byName["SmsTemplateManage"].TreePath != fmt.Sprintf("0/%d/%d/%d/", byName["NotificationCenter"].Id, byName["NotificationTemplateCenter"].Id, leaf) {
			return fmt.Errorf("button ancestry not migrated")
		}
		var grants []entity.AdminRoleMenu
		if err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: tenant, RoleId: f.role}).Scan(&grants); err != nil {
			return err
		}
		granted := map[int64]bool{}
		for _, grant := range grants {
			if grant.CreatedAt != nil {
				return fmt.Errorf("migration replaced a legacy NULL creation time")
			}
			granted[grant.MenuId] = true
		}
		for _, id := range []int64{button, leaf, notice, byName["NotificationCenter"].Id, byName["NotificationTemplateCenter"].Id} {
			if !granted[id] {
				return fmt.Errorf("existing grant missing ancestor %d", id)
			}
		}
		if granted[byName["NotificationChannels"].Id] || len(byName) != 5 {
			return fmt.Errorf("migration created unrelated functionality")
		}
		nonNullBatches, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: tenant, RoleId: f.role}).WhereNotNull("delete_batch_id").Count()
		if err != nil {
			return err
		}
		if nonNullBatches != 0 {
			return fmt.Errorf("migration changed absent deletion batches into zero-valued batches")
		}
		var deleted entity.AdminMenu
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminMenu{TenantId: tenant, Id: deletedID}).Scan(&deleted); err != nil {
			return err
		}
		if deleted.DeletedAt == nil || deleted.DeleteBatchId != batch || deleted.Component != "#/views/notification-center/sms-variable.vue" || deleted.Pid != byName["NotificationTemplateCenter"].Id {
			return fmt.Errorf("restorable menu lost its tombstone or new component")
		}
		count, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: tenant, RoleId: f.oldRole}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("deleted grants were reactivated")
		}
		count, err = dao.AdminRoleMenu.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminRoleMenu{TenantId: tenant, RoleId: f.oldRole, DeleteBatchId: batch}).Count()
		if err != nil {
			return err
		}
		if count != 3 {
			return fmt.Errorf("deleted grant ancestry duplicated or lost: %d", count)
		}
		// Future package synchronization must reuse migrated parent IDs and paths.
		seed := []tenantMenuSeedRow{{Id: 1, Name: "NotificationCenter", Path: "/notification-center", Level: 1, Type: 1, Status: 1}, {Id: 2, Pid: 1, Name: "NotificationTemplateCenter", Path: "/notification-center/templates", Level: 2, Type: 1, Status: 1}, {Id: 3, Pid: 2, Name: "SmsTemplate", Path: "/notification-center/templates/sms", Level: 3, Type: 2, Status: 1}, {Id: 4, Pid: 3, Name: "FixturePreview", Title: "fixture preview", AuthCode: "fixture:sms:preview", Level: 4, Type: 3, Status: 1}}
		if err := TenantPackage().syncTenantMenusTx(ctx, tx, tenant, map[int64]bool{1: true, 2: true, 3: true, 4: true}, seed, false, f.actor); err != nil {
			return err
		}
		var child entity.AdminMenu
		if err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenant, Name: "FixturePreview"}).Scan(&child); err != nil {
			return err
		}
		if child.Pid != leaf || child.TreePath != byName["SmsTemplateManage"].TreePath {
			return fmt.Errorf("package sync lost existing ancestor path")
		}
		return setTenantScopeTx(ctx, tx, consts.DefaultTenantId, "shared")
	})
}

func TestNotificationSMSRequiresCanonicalChannelPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("a", 32))
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		tenant := consts.DefaultTenantId
		if err := NotificationCenter().SaveChannel(ctx, model.NotificationChannelInput{Channel: "sms", Status: 2, Endpoint: "https://example.invalid/sms", Token: "fixture-token"}); err != nil {
			return err
		}
		id := utility.GenID()
		if _, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Data(do.SmsTemplate{Id: id, TenantId: tenant, Code: fmt.Sprintf("merge_%d", id), Name: "fixture", Content: "test", Status: 1}).Insert(); err != nil {
			return err
		}
		in := &model.SmsSendInput{TemplateId: id, Phone: "13800138000", RequestId: fmt.Sprintf("merge_%d", id), Variables: map[string]string{}}
		if _, err := SMS().Send(ctx, in); err == nil || !strings.Contains(err.Error(), "短信渠道") {
			return fmt.Errorf("disabled canonical channel did not reject SMS: %v", err)
		}
		key, err := jobpayload.Key(ctx)
		if err != nil {
			return err
		}
		if _, err = dao.SmsSendLog.Ctx(ctx).TX(tx).Data(do.SmsSendLog{Id: utility.GenID(), TenantId: tenant, RequestId: in.RequestId, TemplateId: id, TemplateCode: "fixture", TemplateSnapshot: "test", PhoneMasked: "138****8000", PhoneHash: hashSMSPhone(key, in.Phone), Variables: gjson.New(in.Variables), Provider: "http", Status: "sent"}).Insert(); err != nil {
			return err
		}
		out, err := SMS().Send(ctx, in)
		if err != nil || out.Status != "sent" {
			return fmt.Errorf("historical idempotent result must survive disabled channel: %v", err)
		}
		return nil
	})
}

func TestNotificationConsolidationPackagesAndConfigurationPostgres(t *testing.T) {
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("a", 32))
	withDeletedDataFixture(t, func(ctx context.Context, tx gdb.TX, f deletedDataFixture) error {
		tenant := consts.DefaultTenantId
		in := model.NotificationChannelInput{Channel: "sms", Status: 2, Endpoint: "https://example.invalid/canonical", Token: "canonical-secret"}
		if err := NotificationCenter().SaveChannel(ctx, in); err != nil {
			return err
		}
		// A legacy HTTP flag must never overwrite an existing encrypted channel.
		if _, err := dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{TenantId: tenant, Key: "sms.provider"}).Delete(); err != nil {
			return err
		}
		if _, err := dao.SysConfig.Ctx(ctx).TX(tx).Data(do.SysConfig{Id: utility.GenID(), TenantId: tenant, GroupName: "sms", Name: "旧配置", Key: "sms.provider", Value: "http", Type: "select", Status: 1}).Insert(); err != nil {
			return err
		}
		id := fmt.Sprintf("merge_%d", f.user)
		if _, err := dao.TenantPackage.Ctx(ctx).TX(tx).Data(do.TenantPackage{Id: id, Name: id, Code: id, MenuIds: gjson.New([]int64{1601, 210}), Status: 1, Version: 1}).Insert(); err != nil {
			return err
		}
		for i := 0; i < 2; i++ {
			if err := ConsolidateNotificationMenusTx(ctx, tx, tenant); err != nil {
				return err
			}
		}
		var pkg entity.TenantPackage
		if err := dao.TenantPackage.Ctx(ctx).TX(tx).Where("id", id).Scan(&pkg); err != nil {
			return err
		}
		ids := pkg.MenuIds.MustToJsonString()
		if ids != "[1601,1906,1900,210]" || pkg.Version != 2 {
			return fmt.Errorf("package closure lost or repeatedly changed: %s version %d", ids, pkg.Version)
		}
		_, config, err := notificationChannelTx(ctx, tx, tenant, "sms")
		if err != nil {
			return err
		}
		if config.Status != 2 || config.Endpoint != in.Endpoint || config.Token != in.Token {
			return fmt.Errorf("canonical SMS config overwritten")
		}
		count, err := dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{TenantId: tenant, Key: "sms.provider"}).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("legacy SMS setting remains active")
		}
		return nil
	})
}

func TestNotificationMenuBusinessKeySurvivesConsolidation(t *testing.T) {
	old := tenantMenuSeedRow{Name: "SmsTemplate", Path: "/sms/template"}
	updated := tenantMenuSeedRow{Name: "SmsTemplate", Path: "/notification-center/templates/sms"}
	if tenantMenuBusinessKey(old) != tenantMenuBusinessKey(updated) {
		t.Fatal("route change would create a duplicate tenant menu")
	}
	page := tenantMenuSeedRow{Name: "NotificationTemplates", AuthCode: "notification:template:list"}
	button := tenantMenuSeedRow{Name: "NotificationTemplateList", AuthCode: "notification:template:list"}
	if tenantMenuBusinessKey(page) == tenantMenuBusinessKey(button) {
		t.Fatal("page and permission button must retain separate identities")
	}
}
