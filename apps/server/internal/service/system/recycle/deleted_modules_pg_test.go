package recycle_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/agentmanager"
	"vogo/internal/service/jobcenter"
	core "vogo/internal/service/system/recycle"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// Exercise the real module registrations and lifecycle entrypoint together.
// All fixtures and preview mutations are rolled back in the test transaction.
func withDeletedModuleFixture(t *testing.T, test func(context.Context, gdb.TX, int64) error) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires PostgreSQL integration database")
	}
	sentinel := errors.New("rollback module restoration fixture")
	err := tenancy.WithTenantContext(context.Background(), consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Fields("id").One()
		if err != nil {
			return err
		}
		if super.IsEmpty() {
			return errors.New("missing default test administrator role")
		}
		actor := snowflake.GenID()
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{Id: actor, TenantId: consts.DefaultTenantId, Username: fmt.Sprintf("deleted_modules_%d", actor), Password: "unusable-test-hash", Status: 1}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: actor, RoleId: super["id"].Int64()}).Insert(); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: actor})
		if err := test(ctx, tx, actor); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("module restoration fixture: %v", err)
	}
}

func TestDeletedAgentEnvironmentRestoresOnlyOwnedBatchDisabledPostgres(t *testing.T) {
	withDeletedModuleFixture(t, func(ctx context.Context, tx gdb.TX, actor int64) error {
		env, config, oldConfig := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		if _, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{Id: env, TenantId: consts.DefaultTenantId, Code: fmt.Sprintf("restore-%d", env), Name: "Restore environment", CreatedBy: actor}).Insert(); err != nil {
			return err
		}
		for _, data := range []do.AgentConfiguration{
			{Id: config, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: env, AgentType: "task", CreatedBy: actor},
			{Id: oldConfig, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: env, AgentType: "gateway", CreatedBy: actor, DeletedAt: gtime.Now()},
		} {
			if _, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(data).Insert(); err != nil {
				return err
			}
		}
		if err := agentmanager.Default().RuntimeEnvironmentDelete(ctx, []int64{env}); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "agent-manager:environment", Ids: []int64{env}}
		if err := core.New().Restore(ctx, input); err != nil {
			return err
		}
		rows, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Where(do.AgentConfiguration{TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: env}).Fields("id,status,revision").All()
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0]["id"].Int64() != config || rows[0]["status"].String() != "disabled" || rows[0]["revision"].Int64() != 2 {
			return errors.New("restored old configuration or reenabled trust/execution")
		}
		ticket := snowflake.GenID()
		if _, err := dao.AgentEnrollmentTicket.Ctx(ctx).TX(tx).Data(do.AgentEnrollmentTicket{Id: ticket, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: env, ConfigurationId: oldConfig, TokenHash: strings.Repeat("a", 64), ExpiresAt: gtime.Now().Add(time.Hour), Status: "issued"}).Insert(); err != nil {
			return err
		}
		if err := core.New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "agent-manager:configuration", Ids: []int64{oldConfig}}); err != nil {
			return err
		}
		credential, err := dao.AgentEnrollmentTicket.Ctx(ctx).TX(tx).Where(do.AgentEnrollmentTicket{TenantId: consts.DefaultTenantId, Id: ticket}).Fields("status").One()
		if err != nil {
			return err
		}
		if credential["status"].String() != "revoked" {
			return errors.New("configuration restoration reactivated an old enrollment ticket")
		}
		return nil
	})
}

func TestDeletedJobRestorationRevokesAPIAndPreservesDependencyPostgres(t *testing.T) {
	withDeletedModuleFixture(t, func(ctx context.Context, tx gdb.TX, actor int64) error {
		env, config, parent, child, dependency := snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		if _, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{Id: env, TenantId: consts.DefaultTenantId, Code: fmt.Sprintf("job-restore-%d", env), Name: "Job environment", CreatedBy: actor}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(do.AgentConfiguration{Id: config, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: env, AgentType: "task", CreatedBy: actor}).Insert(); err != nil {
			return err
		}
		for _, id := range []int64{parent, child} {
			params := map[string]any{"url": "https://example.com"}
			if _, err := dao.JobDefinition.Ctx(ctx).TX(tx).Data(do.JobDefinition{Id: id, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: env, Code: fmt.Sprintf("restore-job-%d", id), Name: "Restore job", HandlerType: "http", HandlerParams: gjson.New(params), Status: "enabled", ApiTriggerEnabled: true, NextTriggerAt: gtime.Now(), CreatedBy: actor}).Insert(); err != nil {
				return err
			}
		}
		if _, err := dao.JobDependency.Ctx(ctx).TX(tx).Data(do.JobDependency{Id: dependency, TenantId: consts.DefaultTenantId, ParentJobId: parent, ChildJobId: child, CreatedBy: actor}).Insert(); err != nil {
			return err
		}
		if err := jobcenter.Default().JobDelete(ctx, []int64{child}); err != nil {
			return err
		}
		if err := core.New().Restore(ctx, &model.DeletedDataMutationInput{Resource: "job-center:job", Ids: []int64{child}}); err != nil {
			return err
		}
		row, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: child}).Fields("status,api_trigger_enabled,next_trigger_at,version").One()
		if err != nil {
			return err
		}
		if row["status"].String() != "disabled" || row["api_trigger_enabled"].Bool() || !row["next_trigger_at"].IsNil() || row["version"].Int64() != 2 {
			return errors.New("job restoration revived execution or API credentials")
		}
		count, err := dao.JobDependency.Ctx(ctx).TX(tx).Where(do.JobDependency{TenantId: consts.DefaultTenantId, Id: dependency, Status: "enabled"}).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("original dependency identity/status was lost")
		}

		return nil
	})
}

// 恢复 Agent 配置时，如果配置绑定了签发证书的 CA，这个 CA 必须仍在同一运行环境里、并且启用：CA 不存在或已停用时
// 报 agent.deleted_ca_unavailable，配置留在回收站；CA 启用后才能恢复。防的是恢复出一份指向不可用 CA 的配置，
// 之后 Agent 接入时签不出证书，或借旧配置绕开停用 CA 的决定。
func TestDeletedAgentConfigurationRestoreRequiresItsEnabledCAPostgres(t *testing.T) {
	withDeletedModuleFixture(t, func(ctx context.Context, tx gdb.TX, actor int64) error {
		env, config, authority := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		if _, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{Id: env, TenantId: consts.DefaultTenantId, Code: fmt.Sprintf("ca-restore-%d", env), Name: "CA restore environment", CreatedBy: actor}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(do.AgentConfiguration{Id: config, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: env, AgentType: "task", CreatedBy: actor,
			Settings: gjson.New(map[string]any{"__vogoCertificateAuthorityId": fmt.Sprint(authority)}), DeletedAt: gtime.Now()}).Insert(); err != nil {
			return err
		}
		input := &model.DeletedDataMutationInput{Resource: "agent-manager:configuration", Ids: []int64{config}}
		if err := bizfixture.ExpectClientError(core.New().Restore(ctx, input), "agent.deleted_ca_unavailable"); err != nil {
			return fmt.Errorf("restoring a configuration whose CA does not exist: %w", err)
		}
		now := gtime.Now()
		if _, err := dao.AgentCertificateAuthority.Ctx(ctx).TX(tx).Data(do.AgentCertificateAuthority{Id: authority, TenantId: consts.DefaultTenantId, RuntimeEnvironmentId: env, Name: "restore CA",
			CertificatePem: "-----BEGIN CERTIFICATE-----", PrivateKeyCiphertext: gjson.New(map[string]any{"sealed": true}), Fingerprint: fmt.Sprintf("restore-ca-%d", authority),
			NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), Status: "disabled", CreatedBy: actor}).Insert(); err != nil {
			return err
		}
		if err := bizfixture.ExpectClientError(core.New().Restore(ctx, input), "agent.deleted_ca_unavailable"); err != nil {
			return fmt.Errorf("restoring a configuration whose CA is disabled: %w", err)
		}
		deleted, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Unscoped().Where(do.AgentConfiguration{TenantId: consts.DefaultTenantId, Id: config}).Value("deleted_at")
		if err != nil || deleted.IsEmpty() {
			return fmt.Errorf("a rejected restoration revived the configuration (err=%v)", err)
		}
		if _, err := dao.AgentCertificateAuthority.Ctx(ctx).TX(tx).Where(do.AgentCertificateAuthority{TenantId: consts.DefaultTenantId, Id: authority}).Data(do.AgentCertificateAuthority{Status: "enabled"}).Update(); err != nil {
			return err
		}
		if err := core.New().Restore(ctx, input); err != nil {
			return fmt.Errorf("a configuration whose CA is enabled was not restored: %w", err)
		}
		restored, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Where(do.AgentConfiguration{TenantId: consts.DefaultTenantId, Id: config}).Count()
		if err != nil || restored != 1 {
			return fmt.Errorf("the configuration was not restored: %d rows (err=%v)", restored, err)
		}
		return nil
	})
}
