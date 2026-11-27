package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/jobpayload"
	systemservice "vogo/internal/service/system"
	"vogo/internal/tenancy"
	"vogo/utility"
)

func TestManagedAPIJobTriggerIsIdempotentAndRechecksRevocationPostgres(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	t.Setenv("VOGO_JOB_CENTER_AES_KEY", strings.Repeat("a", 32))
	actor, role, job, environment := utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID()
	code := fmt.Sprintf("managed-job-%d", job)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: actor})
	key, err := jobpayload.Key(ctx)
	if err != nil {
		t.Fatal(err)
	}
	params, err := jobpayload.EncryptJSONObject(key, consts.DefaultTenantId, job, jobpayload.PurposeJobHandlerParams, map[string]any{"url": "https://example.invalid"})
	if err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback managed job fixtures")
	err = tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Fields("id").Value()
		if err != nil {
			return err
		}
		for _, fixture := range []struct {
			table string
			data  any
		}{
			{dao.AdminUser.Table(), do.AdminUser{Id: actor, TenantId: consts.DefaultTenantId, Username: code, Password: "unusable", Status: 1}},
			{dao.AdminUserRole.Table(), do.AdminUserRole{Id: utility.GenID(), TenantId: consts.DefaultTenantId, UserId: actor, RoleId: super.Int64()}},
			{dao.AdminRole.Table(), do.AdminRole{Id: role, TenantId: consts.DefaultTenantId, Name: code, Code: code, Status: 1, ApiPermissions: gjson.New([]string{systemservice.OpenAPIJobTrigger})}},
			{dao.AgentRuntimeEnvironment.Table(), do.AgentRuntimeEnvironment{Id: environment, TenantId: consts.DefaultTenantId, Code: code, Name: code, Status: "enabled"}},
			{dao.AgentConfiguration.Table(), do.AgentConfiguration{Id: utility.GenID(), TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: environment, AgentType: "task", RouteStrategy: "round_robin", BlockStrategy: "serial", MaxConcurrency: 1, Status: "enabled"}},
			{dao.JobDefinition.Table(), do.JobDefinition{Id: job, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: environment, Code: code, Name: code, HandlerType: "http", HandlerParams: gjson.New(params), ScheduleType: "none", RouteStrategy: "inherit", BlockStrategy: "inherit", ShardCount: 1, MaxConcurrency: 1, Status: "enabled", ApiTriggerEnabled: true}},
		} {
			if _, err := tx.Model(fixture.table).Ctx(ctx).Data(fixture.data).Insert(); err != nil {
				return err
			}
		}
		group, err := systemservice.OpenAPIManagement().SaveGroup(ctx, model.OpenAPIGroupInput{Code: code, Name: code, Status: 1})
		if err != nil {
			return err
		}
		existing, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: consts.DefaultTenantId, Code: systemservice.OpenAPIJobTrigger}).Fields("id").Value()
		if err != nil {
			return err
		}
		if _, err := systemservice.OpenAPIManagement().SaveAPI(ctx, model.OpenAPIRegistrationInput{Id: existing.Int64(), GroupId: group, Code: systemservice.OpenAPIJobTrigger, Name: "Job trigger", AuthMode: "token", Status: 1}); err != nil {
			return err
		}
		tokenID, token, err := systemservice.OpenAPIManagement().SaveToken(ctx, model.OpenAPITokenInput{Name: code, RoleId: role, Status: 1, OpenAPIScope: model.OpenAPIScope{JobId: job}})
		if err != nil {
			return err
		}
		access, err := systemservice.AuthorizeManagedOpenAPI(ctx, systemservice.OpenAPIJobTrigger, token, "")
		if err != nil {
			return err
		}
		identity, err := JobCenter().ManagedTrigger(systemservice.WithOpenAPIAccess(ctx, access))
		if err != nil {
			return err
		}
		// 用最长的幂等键触发：拼上 "api:" 和任务 ID 后仍写得进 trigger_key 的 varchar(128)。
		longestRequestID := strings.Repeat("键", maxTriggerRequestIdRunes)
		first, err := JobCenter().TriggerAPI(ctx, identity, longestRequestID, nil)
		if err != nil {
			return err
		}
		second, err := JobCenter().TriggerAPI(ctx, identity, longestRequestID, nil)
		if err != nil {
			return err
		}
		if first.ExecutionId == 0 || first.ExecutionId != second.ExecutionId {
			return errors.New("managed trigger lost business idempotency")
		}
		if _, err := systemservice.OpenAPIManagement().RotateToken(ctx, tokenID); err != nil {
			return err
		}
		if _, err := JobCenter().TriggerAPI(ctx, identity, "after-rotation", nil); err == nil {
			return errors.New("old managed identity triggered after token rotation")
		}
		count, err := dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, JobId: job}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("denied or repeated request created another execution")
		}
		return rollback // Nothing becomes visible to a worker or reaches an external endpoint.
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}
