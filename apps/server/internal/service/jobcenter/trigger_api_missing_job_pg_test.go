package jobcenter

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/internal/test/bizfixture"
)

// 开放接口发布后任务被删除，再调用触发接口按「接口未开放或未获授权」拒绝，不能把数据库的「没有行」交给接口报 500。
func TestTriggerAPIReportsDeletedJobPostgres(t *testing.T) {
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
		if _, err = dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: fixture.httpOwn}).Delete(); err != nil {
			return err
		}
		access := model.OpenAPIAccess{TenantId: consts.DefaultTenantId, Code: systemopenapi.OpenAPIJobTrigger, Key: publicKey.String(), RegistrationId: fixture.registration, Public: true}
		identity := jobmodel.TriggerIdentity{TenantId: consts.DefaultTenantId, JobId: fixture.httpOwn, Status: jobmodel.StatusEnabled, ManagedAccess: &access}
		_, err = JobCenter().TriggerAPI(ctx, identity, "deleted-job", nil)
		return bizfixture.ExpectClientError(err, "openapi.not_open")
	})
}
