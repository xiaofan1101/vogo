package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	systemaccess "vogo/internal/service/system/access"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertDeptsTx 创建两个顶级部门，返回（本部门，其他部门），并把操作人放到本部门。
func insertDeptsTx(ctx context.Context, tx gdb.TX, actor int64) (int64, int64, error) {
	own, other := snowflake.GenID(), snowflake.GenID()
	for _, id := range []int64{own, other} {
		if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{Id: id, TenantId: consts.DefaultTenantId, Pid: 0, Level: 1, TreePath: "0/", Name: fmt.Sprintf("r7e-dept-%d", id), Status: 1}).Insert(); err != nil {
			return 0, 0, err
		}
	}
	_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: consts.DefaultTenantId, Id: actor}).Data(do.AdminUser{DeptId: own}).Update()
	return own, other, err
}

type openAPIJobFixture struct {
	registration                                           int64
	scriptOther, scriptOwn, httpOwn, httpOther, unassigned int64
}

func prepareOpenAPIJobFixtureTx(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, codes []string) (openAPIJobFixture, error) {
	var fixture openAPIJobFixture
	own, other, err := insertDeptsTx(ctx, tx, f.Actor)
	if err != nil {
		return fixture, err
	}
	environment, err := insertTaskEnvironmentTx(ctx, tx)
	if err != nil {
		return fixture, err
	}
	for _, item := range []struct {
		target  *int64
		handler string
		dept    int64
	}{
		{&fixture.scriptOther, "python", other}, {&fixture.scriptOwn, "python", own},
		{&fixture.httpOwn, "http", own}, {&fixture.httpOther, "http", other}, {&fixture.unassigned, "http", 0},
	} {
		if *item.target, err = insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, DeptID: item.dept, HandlerType: item.handler, APITrigger: true}); err != nil {
			return fixture, err
		}
	}
	existing, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: consts.DefaultTenantId, Code: systemopenapi.OpenAPIJobTrigger}).Fields("id").Value()
	if err != nil {
		return fixture, err
	}
	fixture.registration = existing.Int64()
	return fixture, bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeDept, codes)
}

func publishJobTrigger(ctx context.Context, fixture *openAPIJobFixture, jobID int64) error {
	fields := model.OpenAPIRegistrationCreateInput{Code: systemopenapi.OpenAPIJobTrigger, Name: "r7e public trigger", AuthMode: "public", Status: 1, OpenAPIScope: model.OpenAPIScope{JobId: jobID}}
	var id int64
	var err error
	if fixture.registration == 0 {
		id, err = systemopenapi.New().CreateAPI(ctx, fields)
	} else {
		id, err = systemopenapi.New().UpdateAPI(ctx, model.OpenAPIRegistrationUpdateInput{Id: fixture.registration, OpenAPIRegistrationCreateInput: fields})
	}
	if err == nil {
		fixture.registration = id
	}
	return err
}

// createJobTriggerApp 新建一个授权触发任务、业务范围是 jobID 的自有应用。
func createJobTriggerApp(ctx context.Context, name string, jobID int64) error {
	_, err := systemopenapi.New().CreateApp(ctx, model.OpenAPIAppCreateInput{Name: name, OpenAPIAppGrant: model.OpenAPIAppGrant{
		ApiCodes: []string{systemopenapi.OpenAPIJobTrigger}, OpenAPIScope: model.OpenAPIScope{JobId: jobID},
	}})
	return err
}

// registerJobTrigger 把触发任务注册成启用的 Token 模式接口，给应用授权前要先注册。
func registerJobTrigger(ctx context.Context, fixture *openAPIJobFixture) error {
	fields := model.OpenAPIRegistrationCreateInput{Code: systemopenapi.OpenAPIJobTrigger, Name: "r7e token trigger", AuthMode: "token", Status: 1}
	var err error
	if fixture.registration == 0 {
		fixture.registration, err = systemopenapi.New().CreateAPI(ctx, fields)
		return err
	}
	_, err = systemopenapi.New().UpdateAPI(ctx, model.OpenAPIRegistrationUpdateInput{Id: fixture.registration, OpenAPIRegistrationCreateInput: fields})
	return err
}

var openAPIJobManagerCodes = []string{
	"open-api:api:manage", "open-api:api:publish", "open-api:app:manage", "job-center:job:trigger", "job-center:job:script",
}

// 修复前开放 API 绑定任务只检查任务存在、启用和允许 API 触发：本部门的管理员能把其他部门的脚本任务
// 发布成无需凭据的公开接口；任务选项也列出整个租户的任务。
func TestOpenAPIJobBindingUsesJobTriggerAuthorizationPostgres(t *testing.T) {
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
		if err = registerJobTrigger(ctx, &fixture); err != nil {
			return err
		}
		if err = createJobTriggerApp(ctx, "r7e other", fixture.httpOther); err == nil {
			return errors.New("an app was granted another department's job")
		}
		if err = createJobTriggerApp(ctx, "r7e script", fixture.scriptOwn); err != nil {
			return fmt.Errorf("a script-permitted operator must be able to bind an own script job to an app: %w", err)
		}
		options, err := systemopenapi.New().Options(ctx, "job", "")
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
		// 按任务名称搜索不区分大小写。
		name, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: fixture.httpOwn}).Fields("name").Value()
		if err != nil {
			return err
		}
		found, err := systemopenapi.New().Options(ctx, "job", strings.ToUpper(name.String()))
		if err != nil || len(found) != 1 || found[0].Id != strconv.FormatInt(fixture.httpOwn, 10) {
			return fmt.Errorf("searching for %q in upper case = %+v (err %v), want only the own HTTP job", name, found, err)
		}
		return nil
	})
}

func TestOpenAPIJobBindingRequiresScriptPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		codes := []string{"open-api:api:manage", "open-api:api:publish", "open-api:app:manage", "job-center:job:trigger"}
		fixture, err := prepareOpenAPIJobFixtureTx(ctx, tx, f, codes)
		if err != nil {
			return err
		}
		if err = registerJobTrigger(ctx, &fixture); err != nil {
			return err
		}
		if err = createJobTriggerApp(ctx, "r7e script", fixture.scriptOwn); err == nil {
			return errors.New("an operator without script permission bound a script job to an app")
		}
		options, err := systemopenapi.New().Options(ctx, "job", "")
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
		access := model.OpenAPIAccess{TenantId: consts.DefaultTenantId, Code: systemopenapi.OpenAPIJobTrigger, Key: publicKey.String(), RegistrationId: fixture.registration, Public: true}
		identity := jobmodel.TriggerIdentity{TenantId: consts.DefaultTenantId, JobId: fixture.httpOwn, Status: jobmodel.StatusEnabled, ManagedAccess: &access}
		if _, err = Default().TriggerAPI(ctx, identity, "r7e-public-http", nil); err != nil {
			return fmt.Errorf("the published HTTP job must be triggerable: %w", err)
		}
		if _, err = dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: fixture.httpOwn}).Data(do.JobDefinition{HandlerType: "python"}).Update(); err != nil {
			return err
		}
		if _, err = Default().TriggerAPI(ctx, identity, "r7e-public-shell", nil); err == nil {
			return errors.New("a public credential triggered a script job")
		}
		return nil
	})
}
