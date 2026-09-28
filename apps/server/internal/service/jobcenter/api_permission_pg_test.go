package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	systemservice "vogo/internal/service/system"
	"vogo/utility"
)

func TestTriggerRechecksRoleAfterCredentialAuthenticationPostgres(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	s := JobCenter()
	rollback := errors.New("rollback trigger permission fixtures")
	err := s.withTenant(context.Background(), consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		role, job, env, group, registration, token := utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID(), utility.GenID()
		key := fmt.Sprintf("api-test-%d", token)
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: role, TenantId: consts.DefaultTenantId, Name: "Trigger regression", Code: fmt.Sprintf("trigger-%d", role), Status: 1, ApiPermissions: gjson.New([]string{systemservice.OpenAPIJobTrigger})}).Insert(); err != nil {
			return err
		}
		if _, err := dao.JobDefinition.Ctx(ctx).TX(tx).Data(do.JobDefinition{Id: job, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: env, Code: fmt.Sprintf("trigger-%d", job), Name: "Trigger regression", HandlerType: "http", Status: "enabled", ApiTriggerEnabled: true}).Insert(); err != nil {
			return err
		}
		for _, fixture := range []struct {
			table string
			data  any
		}{
			{dao.AgentRuntimeEnvironment.Table(), do.AgentRuntimeEnvironment{Id: env, TenantId: consts.DefaultTenantId, Code: key, Name: "API test", Status: "enabled"}},
			{dao.OpenApiGroup.Table(), do.OpenApiGroup{Id: group, TenantId: consts.DefaultTenantId, Code: key, Name: "API test", Status: 1}},
			{dao.OpenApiRegistration.Table(), do.OpenApiRegistration{Id: registration, TenantId: consts.DefaultTenantId, Code: systemservice.OpenAPIJobTrigger, Name: "Trigger", GroupId: group, Status: 1, AuthMode: "token", PublicKey: key}},
			{dao.OpenApiToken.Table(), do.OpenApiToken{Id: token, TenantId: consts.DefaultTenantId, TokenKey: key, Name: "test", SecretHash: "unusable-test-hash", RoleId: role, Status: 1, JobId: job}},
		} {
			if _, err := tx.Model(fixture.table).Ctx(ctx).Data(fixture.data).Insert(); err != nil {
				return err
			}
		}
		access := model.OpenAPIAccess{TenantId: consts.DefaultTenantId, TokenId: token, Key: key, Code: systemservice.OpenAPIJobTrigger}
		if _, err := systemservice.RefreshManagedOpenAPIAccessTx(ctx, tx, access, systemservice.OpenAPIJobTrigger); err != nil {
			return err
		}
		identity := jobmodel.TriggerIdentity{TenantId: consts.DefaultTenantId, JobId: job, Status: "enabled", ManagedAccess: &access}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id", role).Data(do.AdminRole{ApiPermissions: gjson.New([]string{})}).Update(); err != nil {
			return err
		}
		if _, err := s.TriggerAPI(ctx, identity, "permission-regression", nil); err == nil {
			return errors.New("cached identity can trigger after revoke")
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id", role).Data(do.AdminRole{ApiPermissions: gjson.New([]string{systemservice.OpenAPIJobTrigger})}).Update(); err != nil {
			return err
		}
		if _, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: consts.DefaultTenantId, Id: token}).Data(do.OpenApiToken{TokenKey: "rotated-test-token"}).Update(); err != nil {
			return err
		}
		if _, err := s.TriggerAPI(ctx, identity, "permission-regression", nil); err == nil {
			return errors.New("rotated credential identity can still trigger")
		}
		count, err := dao.JobExecution.Ctx(ctx).TX(tx).Where("job_id", job).Count()
		if err != nil {
			return err
		}
		if count != 0 {
			return errors.New("denied trigger created executions")
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

func TestTriggerRejectsUnmanagedIdentity(t *testing.T) {
	identity := jobmodel.TriggerIdentity{TenantId: consts.DefaultTenantId, JobId: 1, Status: "enabled"}
	if _, err := JobCenter().TriggerAPI(context.Background(), identity, "unmanaged", nil); err == nil {
		t.Fatal("unmanaged identity bypassed API registration")
	}
}
