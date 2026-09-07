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
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	coreservice "vogo/internal/service"
	"vogo/utility"
)

func TestTriggerRechecksRoleAfterCredentialAuthenticationPostgres(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	s := JobCenter()
	rollback := errors.New("rollback trigger permission fixtures")
	err := s.withTenant(context.Background(), consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		role, job := utility.GenID(), utility.GenID()
		credential, err := GenerateCredential(TriggerTokenPrefix)
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{Id: role, TenantId: consts.DefaultTenantId, Name: "Trigger regression", Code: fmt.Sprintf("trigger-%d", role), Status: 1, ApiPermissions: gjson.New([]string{coreservice.OpenAPIJobTrigger})}).Insert(); err != nil {
			return err
		}
		if _, err := dao.JobDefinition.Ctx(ctx).TX(tx).Data(do.JobDefinition{Id: job, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: utility.GenID(), Code: fmt.Sprintf("trigger-%d", job), Name: "Trigger regression", HandlerType: "http", Status: "enabled", ApiRoleId: role, ApiTriggerEnabled: true, ApiTokenId: credential.TokenID, ApiTokenHash: credential.SecretHash}).Insert(); err != nil {
			return err
		}
		if _, err := dbmodel.PublicTX(ctx, tx, dao.JobTriggerIdentityLocator).Data(do.JobTriggerIdentityLocator{TokenId: credential.TokenID, TenantId: consts.DefaultTenantId, JobId: job, Status: "active"}).Insert(); err != nil {
			return err
		}
		identity, err := s.AuthenticateTrigger(ctx, credential.Token)
		if err != nil {
			return err
		}
		if identity.JobId != job {
			return errors.New("bound credential resolved wrong task")
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id", role).Data(do.AdminRole{ApiPermissions: gjson.New([]string{})}).Update(); err != nil {
			return err
		}
		if _, err := s.AuthenticateTrigger(ctx, credential.Token); err == nil {
			return errors.New("revoked role still authenticates")
		}
		if _, err := s.TriggerAPI(ctx, identity, "permission-regression", nil); err == nil {
			return errors.New("cached identity can trigger after revoke")
		}
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Where("id", role).Data(do.AdminRole{ApiPermissions: gjson.New([]string{coreservice.OpenAPIJobTrigger})}).Update(); err != nil {
			return err
		}
		if _, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where("id", job).Data(do.JobDefinition{ApiTokenId: "rotated-test-token"}).Update(); err != nil {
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
