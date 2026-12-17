package admin_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"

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
		configcenter.AppStatusReq{},
		configcenter.ItemStatusReq{},
		content.CmsDocumentCategoryStatusReq{},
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
		configcenter.AppDeleteReq{},
		jobcenter.AlertRuleDeleteReq{},
		jobcenter.JobDeleteReq{},
		monitor.AlertRuleDeleteReq{},
		system.OpenAPIDeleteReq{},
		system.OpenAPITokenDeleteReq{},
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

func TestBatchActionSelectionLimits(t *testing.T) {
	all := make([]int64, 101)
	for i := range all {
		all[i] = int64(i + 1)
	}
	ctx := context.Background()
	for _, size := range []int{0, 1, 100, 101} {
		ids := all[:size]
		for _, req := range []any{
			content.CmsArticleStatusReq{Ids: ids, Status: 1},
			content.CmsDocumentStatusReq{Ids: ids, Status: 2},
			system.NoticeInboxDismissReq{Ids: ids},
			system.NoticeStatusReq{Ids: ids, Status: 2},
			member.TenantMemberNoticeStatusReq{Ids: ids, Status: 2},
			monitor.AlertRuleSilenceReq{Ids: ids},
			jobcenter.AlertEventCancelReq{Ids: ids, PendingOnly: true},
			system.QueueCancelReq{Queue: "export_task", Ids: ids, PendingOnly: true},
			system.DeptDeleteReq{Ids: ids},
			system.ExportTaskCancelReq{Ids: ids, PendingOnly: true},
			system.OpenAPIDeleteReq{Ids: ids},
			system.OpenAPITokenDeleteReq{Ids: ids},
			monitor.OnlineKickReq{UserIds: ids},
		} {
			err := g.Validator().Data(req).Run(ctx)
			if (err == nil) != (size >= 1 && size <= 100) {
				t.Errorf("%T selection of %d: unexpected validation result %v", req, size, err)
			}
		}
	}
}
