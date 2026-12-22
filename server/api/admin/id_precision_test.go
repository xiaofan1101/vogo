package admin_test

import (
	"reflect"
	"strings"
	"testing"
	commercecontractv1 "vogo/api/admin/commerce/contract/v1"
	commerceinvoicev1 "vogo/api/admin/commerce/invoice/v1"
	commonapi "vogo/api/admin/common"
	commonattachmentv1 "vogo/api/admin/common/attachment/v1"
	commonauthv1 "vogo/api/admin/common/auth/v1"
	contentapi "vogo/api/admin/content"
	contentcategoryv1 "vogo/api/admin/content/category/v1"
	contentdocv1 "vogo/api/admin/content/doc/v1"
	memberlevelv1 "vogo/api/admin/member/level/v1"
	memberloginlogv1 "vogo/api/admin/member/loginlog/v1"
	membermemberv1 "vogo/api/admin/member/member/v1"
	memberpointslogv1 "vogo/api/admin/member/pointslog/v1"
	monitorcronv1 "vogo/api/admin/monitor/cron/v1"
	monitorcronlogv1 "vogo/api/admin/monitor/cronlog/v1"
	monitorloginlogv1 "vogo/api/admin/monitor/loginlog/v1"
	monitoronlinev1 "vogo/api/admin/monitor/online/v1"
	monitoroperlogv1 "vogo/api/admin/monitor/operlog/v1"
	systemdeptv1 "vogo/api/admin/system/dept/v1"
	systemdictdatav1 "vogo/api/admin/system/dictdata/v1"
	systemdicttypev1 "vogo/api/admin/system/dicttype/v1"
	systemmenuv1 "vogo/api/admin/system/menu/v1"
	systemnavigationv1 "vogo/api/admin/system/navigation/v1"
	systemnoticev1 "vogo/api/admin/system/notice/v1"
	systempostv1 "vogo/api/admin/system/post/v1"
	systemrolev1 "vogo/api/admin/system/role/v1"
	systemuserv1 "vogo/api/admin/system/user/v1"
	tenantbackupv1 "vogo/api/admin/tenant/backup/v1"
	tenantrenewrecordsv1 "vogo/api/admin/tenant/renewrecords/v1"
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
		{commonauthv1.LoginRes{}, []string{"UserId"}},
		{commonapi.AuditInfo{}, []string{"CreatedBy", "UpdatedBy"}},
		{systemuserv1.GetUserInfoRes{}, []string{"UserId"}},
		{systemuserv1.Item{}, []string{"Id", "DeptId"}},
		{systemrolev1.Item{}, []string{"Id"}},
		{systemdeptv1.Item{}, []string{"Id", "Pid"}},
		{systemnavigationv1.MenuItem{}, []string{"Id", "Pid"}},
		{systemmenuv1.ListItem{}, []string{"Id", "Pid"}},
		{systempostv1.Item{}, []string{"Id"}},
		{systemdicttypev1.Item{}, []string{"Id"}},
		{systemdictdatav1.Item{}, []string{"Id"}},
		{commonattachmentv1.Item{}, []string{"Id", "CreatedBy"}},
		{commonattachmentv1.UploadRes{}, []string{"Id"}},
		{monitorcronv1.Item{}, []string{"Id"}},
		{systemnoticev1.Item{}, []string{"Id"}},
		{monitoroperlogv1.Item{}, []string{"Id", "UserId"}},
		{monitorloginlogv1.Item{}, []string{"Id"}},
		{membermemberv1.Item{}, []string{"Id", "LevelId"}},
		{memberlevelv1.Item{}, []string{"Id"}},
		{memberpointslogv1.Item{}, []string{"Id", "MemberId"}},
		{memberloginlogv1.Item{}, []string{"Id", "MemberId"}},
		{contentcategoryv1.Item{}, []string{"Id", "Pid"}},
		{contentapi.CmsArticleItem{}, []string{"Id"}},
		{contentdocv1.Item{}, []string{"CategoryId"}},
		{monitorcronlogv1.Item{}, []string{"Id"}},
		{monitoronlinev1.Item{}, []string{"UserId"}},
		{tenantbackupv1.Item{}, []string{"CreatedBy"}},
		{monitoroperlogv1.TenantActivityItem{}, []string{"Id"}},
		{tenantrenewrecordsv1.Item{}, []string{"OperatorId"}},
		{commerceinvoicev1.Item{}, []string{"AttachmentId"}},
		{commercecontractv1.Item{}, []string{"AttachmentId"}},
	} {
		for _, field := range item.fields {
			assertJSONStringTag(item.target, field)
		}
	}

	for _, item := range []struct {
		target any
		fields []string
	}{
		{systemrolev1.Item{}, []string{"DeptIds"}},
		{systemrolev1.WorkspaceRes{}, []string{"MenuIds"}},
		{systemuserv1.Item{}, []string{"RoleIds", "DeptScopeIds"}},
	} {
		for _, field := range item.fields {
			assertStringSlice(item.target, field)
		}
	}
}
