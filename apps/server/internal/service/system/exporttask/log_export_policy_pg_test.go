package exporttask

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 隐藏了登录 IP 的角色不能用 IP 做导出筛选，否则可按导出行数推断出隐藏值；列表接口对同样的筛选也会拒绝。
func TestLogExportRejectsFiltersOnHiddenFieldsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"security:login-log:list", "security:admin-alert:list", "security:oper-log:list", "system:export:create"}); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).
			Where("id IN (?)", dao.AdminUserRole.Ctx(ctx).TX(tx).Fields("role_id").Where(do.AdminUserRole{TenantId: consts.DefaultTenantId, UserId: f.Actor})).
			Data(do.AdminRole{FieldPermissions: gjson.New([]string{"security:login-log.ip:hidden", "security:login-log.alertReason:hidden", "security:oper-log.username:hidden"})}).Update(); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
		if err != nil {
			return err
		}
		envelope := exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version}

		_, err = exportLoginLogPage(ctx, envelope, "", &model.LoginLogListInput{Page: 1, PageSize: 10, Ip: "10.1."})
		if !isFieldDenied(err) {
			return fmt.Errorf("a hidden IP filter must be rejected, got %v", err)
		}
		_, err = exportLoginLogPage(ctx, envelope, "", &model.LoginLogListInput{Page: 1, PageSize: 10, AlertReason: "device"})
		if !isFieldDenied(err) {
			return fmt.Errorf("a hidden alert reason filter must be rejected, got %v", err)
		}
		_, err = exportOperLogPage(ctx, envelope, "", &model.OperLogListInput{Page: 1, PageSize: 10, Username: "adm"})
		if !isFieldDenied(err) {
			return fmt.Errorf("a hidden username filter must be rejected, got %v", err)
		}
		if _, err := exportLoginLogPage(ctx, envelope, "", &model.LoginLogListInput{Page: 1, PageSize: 10}); err != nil {
			return fmt.Errorf("an export without hidden filters must run, got %v", err)
		}
		return nil
	})
}

func isFieldDenied(err error) bool {
	return err != nil && strings.Contains(err.Error(), "无权访问或修改所选字段")
}

// 日志按时间倒序分页导出，导出期间新写入的日志会把后面的页整体后移，造成重复行；没有结束时间时以导出开始时刻为界。
func TestLogExportPagesStopAtTheExportStartPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"security:login-log:list", "system:export:create"}); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
		if err != nil {
			return err
		}
		envelope := exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version}
		username := fmt.Sprintf("snapshot_%d", snowflake.GenID())
		started := time.Now()
		earlier, later := snowflake.GenID(), snowflake.GenID()
		for id, at := range map[int64]time.Time{earlier: started.Add(-time.Minute), later: started.Add(time.Minute)} {
			if _, err := dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{Id: id, TenantId: consts.DefaultTenantId, Username: username, Status: 1, LoginTime: gtime.New(at)}).Insert(); err != nil {
				return err
			}
		}
		result, err := exportLoginLogPage(ctx, envelope, exportSnapshotEnd(started), &model.LoginLogListInput{Page: 1, PageSize: 10, Username: username})
		if err != nil {
			return err
		}
		if result.Total != 1 || len(result.Items) != 1 || result.Items[0].Id != earlier {
			return fmt.Errorf("logs written after the export started must be left out, got total=%d", result.Total)
		}
		return nil
	})
}

func TestLoginLogExportRequiresIndependentAlertPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		const tenant = consts.DefaultTenantId
		_, outside, err := createExportDepts(ctx, tx, f)
		if err != nil {
			return err
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenant, Id: f.User}).Data(do.AdminUser{DeptId: outside}).Update(); err != nil {
			return err
		}
		codes := []string{"security:login-log:list", "system:export:create"}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, codes); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, tenant, f.Actor); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, tenant, "admin", f.Actor)
		if err != nil {
			return err
		}
		username := fmt.Sprintf("alert_export_%d", f.Actor)
		if _, err = dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{TenantId: tenant, Id: snowflake.GenID(), UserId: f.Actor, Username: username, Status: 1, AlertReason: "device", LoginTime: gtime.NewFromTime(time.Now().Add(-time.Minute))}).Insert(); err != nil {
			return err
		}
		if _, err = dao.SysLoginLog.Ctx(ctx).TX(tx).Data(do.SysLoginLog{TenantId: tenant, Id: snowflake.GenID(), UserId: f.User, Username: username + "_outside", Status: 1, AlertReason: "device", LoginTime: gtime.NewFromTime(time.Now().Add(-time.Minute))}).Insert(); err != nil {
			return err
		}
		svc := New()
		input := &model.ExportTaskCreateInput{ExportType: "login_log", Query: map[string]any{"username": username, "alertReason": "device"}, ActorUserId: f.Actor, ActorSessionVersion: version}
		if _, _, err = svc.Preview(ctx, input); err == nil {
			t.Error("preview accepted a restricted alert filter")
		}
		if _, err = svc.Create(ctx, input); err == nil {
			t.Error("created a job using a restricted alert filter")
		}
		e := exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version, Filters: map[string]any{"username": username}}
		checkCSV := func(want bool) error {
			artifact, err := buildExportTaskFile(ctx, "login_log", e)
			if err != nil {
				return err
			}
			defer artifact.Download.Close()
			raw, err := io.ReadAll(artifact.Download)
			if err != nil {
				return err
			}
			text := string(raw)
			if !strings.Contains(text, username) || strings.Contains(text, username+"_outside") || strings.Contains(text, "alert_reason") != want || strings.Contains(text, "device") != want {
				t.Errorf("incorrect alert column or value, expected visible=%t", want)
			}
			e.FieldRefs = artifact.Download.FieldRefs
			return nil
		}
		if err = checkCSV(false); err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, append(codes, "security:admin-alert:list")); err != nil {
			return err
		}
		if count, _, err := svc.Preview(ctx, input); err != nil || count != 1 {
			t.Fatalf("authorized preview: %d %v", count, err)
		}
		if err = checkCSV(true); err != nil {
			return err
		}
		scope, err := currentExportDataScope(ctx, "login_log")
		if err != nil {
			return err
		}
		e.DataScope = &scope
		id := snowflake.GenID()
		if _, err = dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: id, TenantId: tenant, ExportType: "login_log", Query: gjson.New(e), Status: "succeeded", AttachmentId: snowflake.GenID(), FileName: "log.csv", ExpiresAt: gtime.NewFromTime(time.Now().Add(time.Hour)), CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeSelf, append(codes, "security:admin-alert:list")); err != nil {
			return err
		}
		if _, err = svc.Download(ctx, id); !isDataScopeChanged(err) {
			t.Errorf("department export should be denied after narrowing to self, got %v", err)
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, codes); err != nil {
			return err
		}
		e.Filters = input.Query
		failed := snowflake.GenID()
		if _, err = dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: failed, TenantId: tenant, ExportType: "login_log", Query: gjson.New(e), Status: "failed", CreatedBy: f.Actor}).Insert(); err != nil {
			return err
		}
		if err = svc.Retry(ctx, failed, version); !isFieldDenied(err) {
			t.Errorf("retry must recheck reason filter after revocation: %v", err)
		}
		if artifact, err := buildExportTaskFile(ctx, "login_log", e); !isFieldDenied(err) {
			if artifact != nil {
				artifact.Download.Close()
			}
			t.Errorf("worker must recheck reason filter after revocation: %v", err)
		}
		if _, err = svc.Download(ctx, id); !isFieldDenied(err) {
			t.Errorf("file containing alerts should be denied after revocation, got %v", err)
		}
		return nil
	})
}
