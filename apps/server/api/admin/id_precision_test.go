package admin_test

import (
	"reflect"
	"strings"
	"testing"

	"vogo/api/admin/commerce"
	"vogo/api/admin/common"
	"vogo/api/admin/content"
	"vogo/api/admin/member"
	"vogo/api/admin/monitor"
	"vogo/api/admin/platform"
	"vogo/api/admin/system"
	"vogo/api/admin/tenant"
)

func TestAdminApiResponseIDsDoNotSerializeAsJSONNumbers(t *testing.T) {
	assertJSONStringTag := func(target any, fieldName string) {
		t.Helper()
		field, ok := reflect.TypeOf(target).FieldByName(fieldName)
		if !ok {
			t.Fatalf("%T.%s does not exist", target, fieldName)
		}
		if !strings.Contains(string(field.Tag.Get("json")), ",string") {
			t.Fatalf("%T.%s should use json string tag, got %q", target, fieldName, field.Tag.Get("json"))
		}
	}
	assertStringSlice := func(target any, fieldName string) {
		t.Helper()
		field, ok := reflect.TypeOf(target).FieldByName(fieldName)
		if !ok {
			t.Fatalf("%T.%s does not exist", target, fieldName)
		}
		if field.Type.Kind() != reflect.Slice || field.Type.Elem().Kind() != reflect.String {
			t.Fatalf("%T.%s should be []string, got %s", target, fieldName, field.Type)
		}
	}

	for _, item := range []struct {
		target any
		fields []string
	}{
		{common.LoginRes{}, []string{"UserId"}},
		{common.AuditInfo{}, []string{"CreatedBy", "UpdatedBy"}},
		{system.GetUserInfoRes{}, []string{"UserId"}},
		{system.UserItem{}, []string{"Id", "DeptId"}},
		{system.RoleItem{}, []string{"Id"}},
		{system.DeptItem{}, []string{"Id", "Pid"}},
		{system.MenuItem{}, []string{"Id", "Pid"}},
		{system.MenuListItem{}, []string{"Id", "Pid"}},
		{system.PostItem{}, []string{"Id"}},
		{system.DictTypeItem{}, []string{"Id"}},
		{system.DictDataItem{}, []string{"Id"}},
		{system.ConfigItem{}, []string{"Id"}},
		{common.AttachmentItem{}, []string{"Id", "CreatedBy"}},
		{common.AttachmentUploadRes{}, []string{"Id"}},
		{monitor.CronItem{}, []string{"Id"}},
		{system.NoticeItem{}, []string{"Id"}},
		{monitor.OperLogItem{}, []string{"Id", "UserId"}},
		{monitor.LoginLogItem{}, []string{"Id"}},
		{member.TenantMemberItem{}, []string{"Id", "LevelId"}},
		{member.TenantMemberLevelItem{}, []string{"Id"}},
		{member.TenantMemberPointsLogItem{}, []string{"Id", "MemberId"}},
		{member.TenantMemberLoginLogItem{}, []string{"Id", "MemberId"}},
		{content.CmsCategoryItem{}, []string{"Id", "Pid"}},
		{content.CmsArticleItem{}, []string{"Id", "CategoryId"}},
		{content.CmsPageItem{}, []string{"Id"}},
		{content.CmsBlockItem{}, []string{"Id"}},
		{monitor.CronLogItem{}, []string{"Id"}},
		{monitor.OnlineItem{}, []string{"UserId"}},
		{tenant.TenantBackupItem{}, []string{"CreatedBy"}},
		{platform.PlatformAuditItem{}, []string{"ActorId"}},
		{tenant.TenantRenewRecordItem{}, []string{"OperatorId"}},
		{content.PortalMemberLoginRes{}, []string{"MemberId"}},
		{content.PortalMemberProfileRes{}, []string{"Id", "LevelId"}},
		{commerce.CommerceInvoiceItem{}, []string{"AttachmentId"}},
		{commerce.CommerceContractItem{}, []string{"AttachmentId"}},
	} {
		for _, field := range item.fields {
			assertJSONStringTag(item.target, field)
		}
	}

	for _, item := range []struct {
		target any
		fields []string
	}{
		{system.RoleItem{}, []string{"DeptIds"}},
		{system.RoleMenuIdsRes{}, []string{"MenuIds"}},
		{system.UserItem{}, []string{"RoleIds", "DeptScopeIds"}},
	} {
		for _, field := range item.fields {
			assertStringSlice(item.target, field)
		}
	}
}
