package admin_test

import (
	"reflect"
	"strings"
	"testing"

	"vogo/api/admin/agentmanager"
	"vogo/api/admin/configcenter"
	"vogo/api/admin/content"
	"vogo/api/admin/jobcenter"
	"vogo/api/admin/member"
	"vogo/api/admin/monitor"
	"vogo/api/admin/sms"
	"vogo/api/admin/system"
	"vogo/api/admin/tenant"
)

func TestEditableBinaryStatusesHaveDedicatedAPIs(t *testing.T) {
	tests := []struct {
		req  any
		path string
	}{
		{system.DeptStatusReq{}, "/status"},
		{system.MenuStatusReq{}, "/status"},
		{system.AppConfigStatusReq{}, "/status"},
		{content.CmsCategoryStatusReq{}, "/category/status"},
		{content.CmsPageStatusReq{}, "/page/status"},
		{content.CmsBlockStatusReq{}, "/block/status"},
		{content.CmsDocumentCategoryStatusReq{}, "/doc/category/status"},
		{member.TenantMemberLevelStatusReq{}, "/level/status"},
		{member.TenantMemberGroupStatusReq{}, "/group/status"},
		{member.TenantMemberMenuStatusReq{}, "/menu/status"},
		{configcenter.AppStatusReq{}, "/apps/status"},
		{configcenter.ItemStatusReq{}, "/items/status"},
		{agentmanager.ConfigurationStatusReq{}, "/configurations/status"},
		{jobcenter.TaskAgentConfigurationStatusReq{}, "/agent-configurations/status"},
	}

	for _, test := range tests {
		t.Run(reflect.TypeOf(test.req).Name(), func(t *testing.T) {
			field, ok := reflect.TypeOf(test.req).FieldByName("Meta")
			if !ok {
				t.Fatal("request is missing g.Meta")
			}
			meta := string(field.Tag)
			if !strings.Contains(meta, `path:"`+test.path+`"`) || !strings.Contains(meta, `method:"post"`) {
				t.Fatalf("unexpected route metadata: %s", meta)
			}
		})
	}
}

func TestEditableBinaryStatusRequestsAreBatchNative(t *testing.T) {
	tests := []any{
		agentmanager.ConfigurationStatusReq{},
		agentmanager.CertificateAuthorityStatusReq{},
		agentmanager.NodeStatusReq{},
		agentmanager.RuntimeEnvironmentStatusReq{},
		agentmanager.PlatformRuntimeEnvironmentStatusReq{},
		configcenter.AccessKeyStatusReq{},
		configcenter.AppStatusReq{},
		configcenter.ItemStatusReq{},
		content.CmsBlockStatusReq{},
		content.CmsCategoryStatusReq{},
		content.CmsDocumentCategoryStatusReq{},
		content.CmsPageStatusReq{},
		jobcenter.AlertRuleStatusReq{},
		jobcenter.JobStatusReq{},
		jobcenter.TaskAgentConfigurationStatusReq{},
		member.TenantMemberGroupStatusReq{},
		member.TenantMemberLevelStatusReq{},
		member.TenantMemberMenuStatusReq{},
		member.TenantMemberStatusReq{},
		monitor.AlertRuleStatusReq{},
		monitor.CronStatusReq{},
		sms.TemplateStatusReq{},
		sms.VariableStatusReq{},
		system.AppConfigStatusReq{},
		system.DeptStatusReq{},
		system.DictDataStatusReq{},
		system.DictTypeStatusReq{},
		system.MenuStatusReq{},
		system.PostStatusReq{},
		system.RoleStatusReq{},
		system.UserStatusReq{},
		tenant.TenantPackageStatusReq{},
	}

	for _, req := range tests {
		reqType := reflect.TypeOf(req)
		t.Run(reqType.Name(), func(t *testing.T) {
			ids, ok := reqType.FieldByName("Ids")
			if !ok || ids.Type.Kind() != reflect.Slice {
				t.Fatal("batch status request must expose an Ids slice")
			}
			if _, ok = reqType.FieldByName("Id"); ok {
				t.Fatal("batch-native status request must not retain the legacy Id field")
			}
			if !strings.Contains(ids.Tag.Get("v"), "required") {
				t.Fatal("batch status request must reject an empty selection")
			}
		})
	}
}

func TestTableDeleteRequestsAreBatchNative(t *testing.T) {
	tests := []any{
		agentmanager.CertificateAuthorityDeleteReq{},
		agentmanager.NodeDeleteReq{},
		agentmanager.RuntimeEnvironmentDeleteReq{},
		agentmanager.PlatformRuntimeEnvironmentDeleteReq{},
		configcenter.AccessKeyDeleteReq{},
		configcenter.AppDeleteReq{},
		jobcenter.AlertRuleDeleteReq{},
		jobcenter.JobDeleteReq{},
		monitor.AlertRuleDeleteReq{},
	}

	for _, req := range tests {
		reqType := reflect.TypeOf(req)
		t.Run(reqType.PkgPath()+"/"+reqType.Name(), func(t *testing.T) {
			ids, ok := reqType.FieldByName("Ids")
			if !ok || ids.Type.Kind() != reflect.Slice {
				t.Fatal("batch delete request must expose an Ids slice")
			}
			if _, ok = reqType.FieldByName("Id"); ok {
				t.Fatal("batch-native delete request must not retain the legacy Id field")
			}
			if !strings.Contains(ids.Tag.Get("v"), "required") {
				t.Fatal("batch delete request must reject an empty selection")
			}
		})
	}
}
