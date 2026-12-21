package admin_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	agentmanagercertificateauthorityv1 "vogo/api/admin/agentmanager/certificateauthority/v1"
	agentmanagerconfigurationv1 "vogo/api/admin/agentmanager/configuration/v1"
	agentmanagerenvironmentv1 "vogo/api/admin/agentmanager/environment/v1"
	agentmanagernodev1 "vogo/api/admin/agentmanager/node/v1"
	agentmanagerplatformenvironmentv1 "vogo/api/admin/agentmanager/platformenvironment/v1"
	configcenterappv1 "vogo/api/admin/configcenter/app/v1"
	configcenteritemv1 "vogo/api/admin/configcenter/item/v1"
	contentarticlev1 "vogo/api/admin/content/article/v1"
	contentcategoryv1 "vogo/api/admin/content/category/v1"
	contentdocv1 "vogo/api/admin/content/doc/v1"
	jobcenteragentconfigurationsv1 "vogo/api/admin/jobcenter/agentconfigurations/v1"
	jobcenteralerteventv1 "vogo/api/admin/jobcenter/alertevent/v1"
	jobcenteralertrulev1 "vogo/api/admin/jobcenter/alertrule/v1"
	jobcenterjobv1 "vogo/api/admin/jobcenter/job/v1"
	membergroupv1 "vogo/api/admin/member/group/v1"
	memberlevelv1 "vogo/api/admin/member/level/v1"
	membermemberv1 "vogo/api/admin/member/member/v1"
	membermenuv1 "vogo/api/admin/member/menu/v1"
	membernoticev1 "vogo/api/admin/member/notice/v1"
	monitoralertrulev1 "vogo/api/admin/monitor/alertrule/v1"
	monitorcronv1 "vogo/api/admin/monitor/cron/v1"
	monitoronlinev1 "vogo/api/admin/monitor/online/v1"
	smstemplatev1 "vogo/api/admin/sms/template/v1"
	systemappsv1 "vogo/api/admin/system/apps/v1"
	systemapptokensv1 "vogo/api/admin/system/apptokens/v1"
	systemdeptv1 "vogo/api/admin/system/dept/v1"
	systemdictdatav1 "vogo/api/admin/system/dictdata/v1"
	systemdicttypev1 "vogo/api/admin/system/dicttype/v1"
	systemexporttaskv1 "vogo/api/admin/system/exporttask/v1"
	systeminboxv1 "vogo/api/admin/system/inbox/v1"
	systemmenuv1 "vogo/api/admin/system/menu/v1"
	systemnoticev1 "vogo/api/admin/system/notice/v1"
	systemopenapiv1 "vogo/api/admin/system/openapi/v1"
	systempostv1 "vogo/api/admin/system/post/v1"
	systemqueuev1 "vogo/api/admin/system/queue/v1"
	systemrolev1 "vogo/api/admin/system/role/v1"
	systemuserv1 "vogo/api/admin/system/user/v1"
	tenantpackagesv1 "vogo/api/admin/tenant/packages/v1"

	"github.com/gogf/gf/v2/frame/g"
)

func TestEditableBinaryStatusesHaveDedicatedAPIs(t *testing.T) {
	tests := []struct {
		req  any
		path string
	}{
		{systemdeptv1.StatusReq{}, "/status"},
		{systemmenuv1.StatusReq{}, "/status"},
		{contentcategoryv1.StatusReq{}, "/doc/category/status"},
		{memberlevelv1.StatusReq{}, "/level/status"},
		{membergroupv1.StatusReq{}, "/group/status"},
		{membermenuv1.StatusReq{}, "/menu/status"},
		{configcenterappv1.StatusReq{}, "/apps/status"},
		{configcenteritemv1.StatusReq{}, "/items/status"},
		{agentmanagerconfigurationv1.StatusReq{}, "/configurations/status"},
		{jobcenteragentconfigurationsv1.StatusReq{}, "/agent-configurations/status"},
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
		agentmanagerconfigurationv1.StatusReq{},
		agentmanagercertificateauthorityv1.StatusReq{},
		agentmanagernodev1.StatusReq{},
		agentmanagerenvironmentv1.StatusReq{},
		agentmanagerplatformenvironmentv1.StatusReq{},
		configcenterappv1.StatusReq{},
		configcenteritemv1.StatusReq{},
		contentcategoryv1.StatusReq{},
		jobcenteralertrulev1.StatusReq{},
		jobcenterjobv1.StatusReq{},
		jobcenteragentconfigurationsv1.StatusReq{},
		membergroupv1.StatusReq{},
		memberlevelv1.StatusReq{},
		membermenuv1.StatusReq{},
		membermemberv1.StatusReq{},
		monitoralertrulev1.StatusReq{},
		monitorcronv1.StatusReq{},
		smstemplatev1.StatusReq{},
		systemdeptv1.StatusReq{},
		systemdictdatav1.StatusReq{},
		systemdicttypev1.StatusReq{},
		systemmenuv1.StatusReq{},
		systempostv1.StatusReq{},
		systemrolev1.StatusReq{},
		systemuserv1.StatusReq{},
		tenantpackagesv1.StatusReq{},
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
		agentmanagercertificateauthorityv1.DeleteReq{},
		agentmanagernodev1.DeleteReq{},
		agentmanagerenvironmentv1.DeleteReq{},
		agentmanagerplatformenvironmentv1.DeleteReq{},
		configcenterappv1.DeleteReq{},
		jobcenteralertrulev1.DeleteReq{},
		jobcenterjobv1.DeleteReq{},
		monitoralertrulev1.DeleteReq{},
		systemopenapiv1.DeleteReq{},
		systemappsv1.DeleteReq{},
		systemapptokensv1.DeleteReq{},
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
			contentarticlev1.StatusReq{Ids: ids, Status: 1},
			contentdocv1.StatusReq{Ids: ids, Status: 2},
			systeminboxv1.DismissReq{Ids: ids},
			systemnoticev1.StatusReq{Ids: ids, Status: 2},
			membernoticev1.StatusReq{Ids: ids, Status: 2},
			monitoralertrulev1.SilenceReq{Ids: ids},
			jobcenteralerteventv1.CancelReq{Ids: ids, PendingOnly: true},
			systemqueuev1.CancelReq{Queue: "export_task", Ids: ids, PendingOnly: true},
			systemdeptv1.DeleteReq{Ids: ids},
			systemexporttaskv1.CancelReq{Ids: ids, PendingOnly: true},
			systemopenapiv1.DeleteReq{Ids: ids},
			systemappsv1.DeleteReq{Ids: ids},
			systemappsv1.StatusReq{Ids: ids, Status: "active"},
			systemapptokensv1.DeleteReq{Ids: ids},
			monitoronlinev1.KickReq{UserIds: ids},
		} {
			err := g.Validator().Data(req).Run(ctx)
			if (err == nil) != (size >= 1 && size <= 100) {
				t.Errorf("%T selection of %d: unexpected validation result %v", req, size, err)
			}
		}
	}
}
