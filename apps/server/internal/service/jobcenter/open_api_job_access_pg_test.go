package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	systemservice "vogo/internal/service/system"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// insertDeptsTx 创建两个顶级部门，返回（本部门，其他部门），并把操作人放到本部门。
func insertDeptsTx(ctx context.Context, tx gdb.TX, actor int64) (int64, int64, error) {
	own, other := utility.GenID(), utility.GenID()
	for _, id := range []int64{own, other} {
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("r7e-dept-%d", id), Status: 1}).Insert(); err != nil {
			return 0, 0, err
		}
	}
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: actor}).Data(do.AdminUser{DeptId: own}).Update()
	return own, other, err
}

type openAPIJobFixture struct {
	group, registration, role                              int64
	scriptOther, scriptOwn, httpOwn, httpOther, unassigned int64
}

func prepareOpenAPIJobFixtureTx(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, codes []string) (openAPIJobFixture, error) {
	var fixture openAPIJobFixture
	own, other, err := insertDeptsTx(ctx, tx, f.Actor)
	if err != nil {
		return fixture, err
	}
	environment, err := insertTaskEnvironmentTx(ctx, tx, true)
	if err != nil {
		return fixture, err
	}
	for _, item := range []struct {
		target  *int64
		handler string
		dept    int64
	}{
		{&fixture.scriptOther, "shell", other}, {&fixture.scriptOwn, "shell", own},
		{&fixture.httpOwn, "http", own}, {&fixture.httpOther, "http", other}, {&fixture.unassigned, "http", 0},
	} {
		if *item.target, err = insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, DeptID: item.dept, HandlerType: item.handler, APITrigger: true}); err != nil {
			return fixture, err
		}
	}
	fixture.role = utility.GenID()
	if _, err = dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: fixture.role, TenantId: consts.DefaultTenantId, Name: "r7e token role", Code: fmt.Sprintf("r7e-token-%d", fixture.role), Status: 1, ApiPermissions: gjson.New([]string{systemservice.OpenAPIJobTrigger})}).Insert(); err != nil {
		return fixture, err
	}
	// 分组用超级管理员身份创建，之后切换为只有本部门数据范围的操作人。
	if fixture.group, err = systemservice.OpenAPIManagement().SaveGroup(ctx, model.OpenAPIGroupInput{Code: fmt.Sprintf("r7e-%d", fixture.role), Name: "r7e", Status: 1}); err != nil {
		return fixture, err
	}
	existing, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: consts.DefaultTenantId, Code: systemservice.OpenAPIJobTrigger}).Fields("id").Value()
	if err != nil {
		return fixture, err
	}
	fixture.registration = existing.Int64()
	return fixture, bizfixture.SetActorPermissions(ctx, tx, f, systemservice.DataScopeDept, codes)
}

func publishJobTrigger(ctx context.Context, fixture *openAPIJobFixture, jobID int64) error {
	id, err := systemservice.OpenAPIManagement().SaveAPI(ctx, model.OpenAPIRegistrationInput{
		Id: fixture.registration, GroupId: fixture.group, Code: systemservice.OpenAPIJobTrigger, Name: "r7e public trigger",
		AuthMode: "public", Status: 1, OpenAPIScope: model.OpenAPIScope{JobId: jobID, NamespaceScopes: []string{}},
	})
	if err == nil {
		fixture.registration = id
	}
	return err
}

var openAPIJobManagerCodes = []string{
	"open-api:api:manage", "open-api:api:publish", "open-api:token:manage", "job-center:job:trigger", "job-center:job:script",
}

// 修复前开放 API 绑定任务只检查任务存在、启用和允许 API 触发：本部门的管理员能把其他部门的脚本任务
// 发布成无需凭据的公开接口；任务选项也列出整个租户的任务。
func TestOpenAPIJobBindingUsesJobTriggerAuthorizationPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fixture, err := prepareOpenAPIJobFixtureTx(ctx, tx, f, openAPIJobManagerCodes)
		if err != nil {
			return err
		}
		for name, jobID := range map[string]int64{
			"another department's script job": fixture.scriptOther,
			"another department's HTTP job":   fixture.httpOther,
			"an unassigned job":               fixture.unassigned,
			"an own script job":               fixture.scriptOwn,
		} {
			if err = publishJobTrigger(ctx, &fixture, jobID); err == nil {
				return fmt.Errorf("%s was published as a public trigger", name)
			}
		}
		if err = publishJobTrigger(ctx, &fixture, fixture.httpOwn); err != nil {
			return fmt.Errorf("an own HTTP job must be publishable: %w", err)
		}
		if _, _, err = systemservice.OpenAPIManagement().SaveToken(ctx, model.OpenAPITokenInput{Name: "r7e other", RoleId: fixture.role, Status: 1, OpenAPIScope: model.OpenAPIScope{JobId: fixture.httpOther, NamespaceScopes: []string{}}}); err == nil {
			return errors.New("a token was issued for another department's job")
		}
		if _, _, err = systemservice.OpenAPIManagement().SaveToken(ctx, model.OpenAPITokenInput{Name: "r7e script", RoleId: fixture.role, Status: 1, OpenAPIScope: model.OpenAPIScope{JobId: fixture.scriptOwn, NamespaceScopes: []string{}}}); err != nil {
			return fmt.Errorf("a script-permitted operator must be able to bind an own script job to a token: %w", err)
		}
		options, err := systemservice.OpenAPIManagement().Options(ctx, "job", "", 0)
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(options))
		for _, option := range options {
			ids = append(ids, option.Id)
		}
		for _, hidden := range []int64{fixture.scriptOther, fixture.httpOther, fixture.unassigned} {
			if slices.Contains(ids, strconv.FormatInt(hidden, 10)) {
				return fmt.Errorf("job options leaked job %d outside the operator's data scope", hidden)
			}
		}
		for _, visible := range []int64{fixture.httpOwn, fixture.scriptOwn} {
			if !slices.Contains(ids, strconv.FormatInt(visible, 10)) {
				return fmt.Errorf("job options are missing own job %d", visible)
			}
		}
		return nil
	})
}

func TestOpenAPIJobBindingRequiresScriptPermissionPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		codes := []string{"open-api:api:manage", "open-api:api:publish", "open-api:token:manage", "job-center:job:trigger"}
		fixture, err := prepareOpenAPIJobFixtureTx(ctx, tx, f, codes)
		if err != nil {
			return err
		}
		if _, _, err = systemservice.OpenAPIManagement().SaveToken(ctx, model.OpenAPITokenInput{Name: "r7e script", RoleId: fixture.role, Status: 1, OpenAPIScope: model.OpenAPIScope{JobId: fixture.scriptOwn, NamespaceScopes: []string{}}}); err == nil {
			return errors.New("an operator without script permission bound a script job to a token")
		}
		options, err := systemservice.OpenAPIManagement().Options(ctx, "job", "", 0)
		if err != nil {
			return err
		}
		for _, option := range options {
			if option.Id == strconv.FormatInt(fixture.scriptOwn, 10) {
				return errors.New("job options offered a script job to an operator without script permission")
			}
		}
		return nil
	})
}

// 公开接口发布后任务被改成脚本类型时，调用时复核必须拒绝公开凭据。
func TestPublicTriggerRejectsJobThatBecameScriptPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		fixture, err := prepareOpenAPIJobFixtureTx(ctx, tx, f, openAPIJobManagerCodes)
		if err != nil {
			return err
		}
		if err = publishJobTrigger(ctx, &fixture, fixture.httpOwn); err != nil {
			return err
		}
		publicKey, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: consts.DefaultTenantId, Id: fixture.registration}).Fields("public_key").Value()
		if err != nil {
			return err
		}
		access := model.OpenAPIAccess{TenantId: consts.DefaultTenantId, Code: systemservice.OpenAPIJobTrigger, Key: publicKey.String(), RegistrationId: fixture.registration, Public: true}
		identity := jobmodel.TriggerIdentity{TenantId: consts.DefaultTenantId, JobId: fixture.httpOwn, Status: jobmodel.StatusEnabled, ManagedAccess: &access}
		if _, err = JobCenter().TriggerAPI(ctx, identity, "r7e-public-http", nil); err != nil {
			return fmt.Errorf("the published HTTP job must be triggerable: %w", err)
		}
		if _, err = dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: fixture.httpOwn}).Data(do.JobDefinition{HandlerType: "shell"}).Update(); err != nil {
			return err
		}
		if _, err = JobCenter().TriggerAPI(ctx, identity, "r7e-public-shell", nil); err == nil {
			return errors.New("a public credential triggered a script job")
		}
		return nil
	})
}
