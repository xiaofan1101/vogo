package v1

import (
	"reflect"
	"strings"
	"testing"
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
		{LoginRes{}, []string{"UserId"}},
		{GetUserInfoRes{}, []string{"UserId"}},
		{UserItem{}, []string{"Id", "DeptId"}},
		{RoleItem{}, []string{"Id"}},
		{DeptItem{}, []string{"Id", "Pid"}},
		{MenuItem{}, []string{"Id", "Pid"}},
		{MenuListItem{}, []string{"Id", "Pid"}},
		{PostItem{}, []string{"Id"}},
		{DictTypeItem{}, []string{"Id"}},
		{DictDataItem{}, []string{"Id"}},
		{ConfigItem{}, []string{"Id"}},
		{AttachmentItem{}, []string{"Id", "CreatedBy"}},
		{AttachmentUploadRes{}, []string{"Id"}},
		{AppItem{}, []string{"Id"}},
		{CronItem{}, []string{"Id"}},
		{NoticeItem{}, []string{"Id"}},
		{OperLogItem{}, []string{"Id", "UserId"}},
		{LoginLogItem{}, []string{"Id"}},
		{TenantMemberItem{}, []string{"Id", "LevelId"}},
		{TenantMemberLevelItem{}, []string{"Id"}},
		{TenantMemberPointsLogItem{}, []string{"Id", "MemberId"}},
		{TenantMemberLoginLogItem{}, []string{"Id", "MemberId"}},
		{CmsCategoryItem{}, []string{"Id", "Pid"}},
		{CmsArticleItem{}, []string{"Id", "CategoryId"}},
		{CmsBlockItem{}, []string{"Id"}},
		{OpsCronLogItem{}, []string{"Id"}},
		{OnlineItem{}, []string{"UserId"}},
		{TenantBackupItem{}, []string{"CreatedBy"}},
		{PlatformAuditItem{}, []string{"ActorId"}},
		{TenantRenewRecordItem{}, []string{"OperatorId"}},
		{PortalMemberLoginRes{}, []string{"MemberId"}},
		{PortalMemberProfileRes{}, []string{"Id", "LevelId"}},
		{CommerceInvoiceItem{}, []string{"AttachmentId"}},
		{CommerceContractItem{}, []string{"AttachmentId"}},
		{RuleSetItem{}, []string{"Id"}},
		{RuleItem{}, []string{"Id", "SetId"}},
		{RuleActionItem{}, []string{"Id", "RuleId"}},
		{RuleEditRes{}, []string{"Id"}},
		{DataIntegrationFieldTemplateItem{}, []string{"Id"}},
		{DataIntegrationFieldTemplateEditRes{}, []string{"Id"}},
		{RuleActionDefinition{}, []string{"Id"}},
		{RuleActionEditRes{}, []string{"Id"}},
		{RuleLogItem{}, []string{"Id", "RuleId"}},
		{RuleIngestLogItem{}, []string{"Id", "SourceId"}},
		{RuleOutputLogItem{}, []string{"Id", "SinkId"}},
		{RuleEventQueueItem{}, []string{"Id"}},
		{RuleIngestRes{}, []string{"EventId"}},
		{SecurityEventItem{}, []string{"Id", "UserId", "MatchedRuleId", "HandledBy"}},
		{SecurityBlockIpItem{}, []string{"Id"}},
		{SecurityBlockIpEditRes{}, []string{"Id"}},
	} {
		for _, field := range item.fields {
			assertJSONStringTag(item.target, field)
		}
	}

	for _, item := range []struct {
		target any
		fields []string
	}{
		{RoleItem{}, []string{"DeptIds"}},
		{RoleMenuIdsRes{}, []string{"MenuIds"}},
		{UserItem{}, []string{"RoleIds", "DeptScopeIds"}},
		{RuleIngestRes{}, []string{"RuleIds"}},
	} {
		for _, field := range item.fields {
			assertStringSlice(item.target, field)
		}
	}
}
