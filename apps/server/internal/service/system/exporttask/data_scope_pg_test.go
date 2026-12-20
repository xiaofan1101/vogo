package exporttask

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func isDataScopeChanged(err error) bool {
	return err != nil && strings.Contains(err.Error(), "数据范围已变化")
}

func TestEmployeeExportUsesSelectedDepartmentScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parent, child, err := bizfixture.InsertDeptTree(ctx, tx)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:dept:members", "system:export:create"}); err != nil {
			return err
		}
		if _, err := dao.AdminEmployee.Ctx(ctx).TX(tx).Where(do.AdminEmployee{TenantId: consts.DefaultTenantId, UserId: f.User}).
			Data(do.AdminEmployee{PrimaryDeptId: child, PrimaryMode: "manual"}).Update(); err != nil {
			return err
		}
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, consts.DefaultTenantId, f.Actor); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, consts.DefaultTenantId, "admin", f.Actor)
		if err != nil {
			return err
		}
		source := listSources["employee"]
		for deptOnly, want := range map[bool]int{false: 1, true: 0} {
			query := map[string]any{"deptId": fmt.Sprint(parent), "deptOnly": deptOnly}
			filters, err := source.normalize(query)
			if err != nil {
				return err
			}
			page, err := source.page(ctx, "employee", exportTaskEnvelope{ActorUserId: f.Actor, ActorSessionVersion: version, Filters: filters}, 1, 20)
			if err != nil {
				return err
			}
			if page.total != want || len(page.rows) != want {
				return fmt.Errorf("employee export %v: got %d rows, total %d, want %d", filters, len(page.rows), page.total, want)
			}
		}
		return nil
	})
}

// createExportDepts 建两个部门，并把操作人放进第一个。
func createExportDepts(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (int64, int64, error) {
	dept, otherDept := snowflake.GenID(), snowflake.GenID()
	for _, id := range []int64{dept, otherDept} {
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("导出范围%d", id), Status: 1}).Insert(); err != nil {
			return 0, 0, err
		}
	}
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor, TenantId: consts.DefaultTenantId}).Data(do.AdminUser{DeptId: dept}).Update()
	return dept, otherDept, err
}

// 生成时按导出类型记下数据范围：用户、会员按部门，日志没有部门列，非全部范围只能看本人的记录。
// 生成期间范围被放宽时，快照代表不了文件内容，任务失败重新导出。
func TestExportDataScopeSnapshotFollowsEachExportTypePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		dept, _, err := createExportDepts(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 2, nil); err != nil {
			return err
		}
		byDept := systemaccess.DataScopeCoverage{DeptIds: []int64{dept}}
		for exportType, want := range map[string]systemaccess.DataScopeCoverage{"user": byDept, "member": byDept, "oper_log": {Self: true}, "login_log": {Self: true}} {
			got, err := currentExportDataScope(ctx, exportType)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, want) {
				return fmt.Errorf("%s export snapshot: got %+v, want %+v", exportType, got, want)
			}
		}
		if err := ensureExportDataScopeNotWidened(ctx, "user", byDept); err != nil {
			return fmt.Errorf("an unchanged scope must let the export finish, got %v", err)
		}
		if err := ensureExportDataScopeNotWidened(ctx, "user", systemaccess.DataScopeCoverage{Self: true}); !isDataScopeChanged(err) {
			return fmt.Errorf("a scope widened during the export must fail it, got %v", err)
		}
		return nil
	})
}

// 导出文件记下生成时操作人的数据范围；操作人被降权后，保留期内的旧文件只有当前范围仍覆盖生成时的范围才能下载。
func TestExportDownloadRequiresTheDataScopeItWasBuiltWithPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		dept, otherDept, err := createExportDepts(ctx, tx, f)
		if err != nil {
			return err
		}
		codes := []string{"system:user:export"}
		insert := func(dataScope map[string]any) (int64, error) {
			id := snowflake.GenID()
			query := map[string]any{"actorUserId": f.Actor, "actorSessionVersion": 1, "filters": map[string]any{}, "fieldRefs": []string{"system:user.username"}}
			if dataScope != nil {
				query["dataScope"] = dataScope
			}
			_, err := dao.SysExportTask.Ctx(ctx).TX(tx).Data(do.SysExportTask{Id: id, TenantId: consts.DefaultTenantId, ExportType: "user", Query: gjson.New(query),
				Status: "succeeded", AttachmentId: snowflake.GenID(), FileName: "users.csv", ExpiresAt: gtime.NewFromTime(time.Now().Add(time.Hour)), CreatedBy: f.Actor}).Insert()
			return id, err
		}
		tasks := map[string]map[string]any{
			"all":         {"all": true},
			"ownDept":     {"deptIds": []int64{dept}},
			"twoDepts":    {"deptIds": []int64{dept, otherDept}},
			"self":        {"self": true},
			"noScope":     nil,
			"selfAndDept": {"self": true, "deptIds": []int64{dept}},
		}
		ids := map[string]int64{}
		for name, dataScope := range tasks {
			id, err := insert(dataScope)
			if err != nil {
				return err
			}
			ids[name] = id
		}
		// 夹具里没有真实文件：通过数据范围复核的下载会在打开文件时失败，这里只看是否被数据范围拦下。
		expect := func(scope string, allowed map[string]bool) error {
			for name, id := range ids {
				_, err := New().Download(ctx, id)
				if isDataScopeChanged(err) == allowed[name] {
					return fmt.Errorf("with %s scope, downloading the %q export: allowed=%v, got %v", scope, name, allowed[name], err)
				}
			}
			return nil
		}

		if err := bizfixture.SetActorPermissions(ctx, tx, f, 1, codes); err != nil {
			return err
		}
		if err := expect("all", map[string]bool{"all": true, "ownDept": true, "twoDepts": true, "self": true, "selfAndDept": true}); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 2, codes); err != nil {
			return err
		}
		if err := expect("department", map[string]bool{"ownDept": true}); err != nil {
			return err
		}
		if err := bizfixture.SetActorPermissions(ctx, tx, f, 4, codes); err != nil {
			return err
		}
		return expect("self", map[string]bool{"self": true})
	})
}
