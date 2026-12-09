package agentmanager

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/operlog"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
)

// agentFixture 是平台租户下一套可接入的运行环境：启用的环境、配置和 CA，以及一张未使用的接入票据。
type agentFixture struct {
	service         *Service
	environmentID   int64
	environmentCode string
	configurationID int64
	machineID       string
	token           string
	ticketID        int64
}

func newAgentFixture(t *testing.T) agentFixture {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	f := agentFixture{environmentID: base + 1, configurationID: base + 2, ticketID: base + 4,
		environmentCode: fmt.Sprintf("harden-%d", base), machineID: fmt.Sprintf("machine-%d", base)}
	authorityID := base + 3
	cleanup := func() {
		for _, query := range []string{
			"DELETE FROM public.agent_identity_locator WHERE tenant_id='default' AND runtime_environment_id=$1",
			"DELETE FROM shared.agent_diagnostic_sample WHERE tenant_id='default' AND runtime_environment_id=$1",
			"DELETE FROM shared.agent_node_certificate WHERE tenant_id='default' AND runtime_environment_id=$1",
			"DELETE FROM shared.agent_node WHERE tenant_id='default' AND runtime_environment_id=$1",
			"DELETE FROM shared.agent_enrollment_ticket WHERE tenant_id='default' AND runtime_environment_id=$1",
			"DELETE FROM shared.agent_certificate_authority WHERE tenant_id='default' AND runtime_environment_id=$1",
			"DELETE FROM shared.agent_configuration WHERE tenant_id='default' AND runtime_environment_id=$1",
			"DELETE FROM shared.agent_runtime_environment WHERE tenant_id='default' AND id=$1",
		} {
			_, _ = g.DB().Exec(ctx, query, f.environmentID)
		}
	}
	cleanup()
	t.Cleanup(cleanup)
	ca, caKey := testCertificateAuthority(t)
	caKeyDER, err := x509.MarshalPKCS8PrivateKey(caKey)
	if err != nil {
		t.Fatal(err)
	}
	privateKeyCiphertext, err := sealCAPrivateKey(ctx, "default", authorityID, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: caKeyDER}))
	if err != nil {
		t.Fatal(err)
	}
	expiresAt := time.Now().UTC().Add(30 * time.Minute).Truncate(time.Second)
	token, tokenHash, err := issueEnrollmentTicketToken("default", f.configurationID, f.ticketID, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	f.token = token
	settingsJSON, err := json.Marshal(storeEnrollmentSettings(map[string]any{"diagnosticIntervalSeconds": 30}, authorityID, 17))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.DB().Exec(ctx, `INSERT INTO shared.agent_runtime_environment (id,tenant_id,code,name,status) VALUES($1,'default',$2,'hardening','enabled')`,
		f.environmentID, f.environmentCode); err != nil {
		t.Fatal(err)
	}
	if _, err = g.DB().Exec(ctx, `INSERT INTO shared.agent_configuration
		(id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,settings,status)
		VALUES($1,'default',$2,'task','round_robin','serial',10,$3::jsonb,'enabled')`, f.configurationID, f.environmentID, string(settingsJSON)); err != nil {
		t.Fatal(err)
	}
	f.service = New()
	if err = f.service.withTenant(ctx, "default", func(txCtx context.Context, tx gdb.TX) error {
		_, insertErr := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).Data(do.AgentCertificateAuthority{
			Id: authorityID, TenantId: "default", RuntimeEnvironmentId: f.environmentID, Name: "hardening CA",
			CertificatePem: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw})), PrivateKeyCiphertext: privateKeyCiphertext,
			Fingerprint: x509Fingerprint(ca), SerialNumber: ca.SerialNumber.String(),
			NotBefore: gtime.New(ca.NotBefore), NotAfter: gtime.New(ca.NotAfter), Status: "enabled",
		}).Insert()
		return insertErr
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = g.DB().Exec(ctx, `INSERT INTO shared.agent_enrollment_ticket (id,tenant_id,runtime_environment_id,configuration_id,token_hash,expires_at,status)
		VALUES($1,'default',$2,$3,$4,$5,'issued')`, f.ticketID, f.environmentID, f.configurationID, tokenHash, expiresAt); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f agentFixture) enroll(t *testing.T, token, agentID string, key *ecdsa.PrivateKey) (*agentEnrollmentResult, error) {
	t.Helper()
	return f.service.EnrollAgent(context.Background(), token, "default", f.environmentCode, f.machineID, agentmodel.AgentTypeTask, agentID,
		agentEnrollmentRequest{Name: agentID, CSRPEM: enrollmentCSRPEM(t, key, agentID)})
}

func (f agentFixture) nodeStatus(t *testing.T, agentID string) (int64, string) {
	t.Helper()
	row, err := g.DB().GetOne(context.Background(), "SELECT id,status FROM shared.agent_node WHERE tenant_id='default' AND runtime_environment_id=$1 AND agent_id=$2 AND deleted_at IS NULL",
		f.environmentID, agentID)
	if err != nil {
		t.Fatal(err)
	}
	return row["id"].Int64(), row["status"].String()
}

func newAgentKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// platformAdmin 是初始化数据里的平台超级管理员（全部数据范围、全部权限）。
func platformAdmin() context.Context {
	// 与真实请求一样经过操作日志中间件。
	ctx, _ := operlog.WithRecorder(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1, Username: "admin"}), 0)
	return ctx
}

// 修复前只有“启停节点”权限的账号，能把匿名接入的待审核节点先停用、再启用，节点就变成在线，绕过“批准节点”。
func TestPendingNodeCannotBeActivatedByTogglingItsStatusPostgres(t *testing.T) {
	f := newAgentFixture(t)
	if _, err := f.enroll(t, "", "pending-toggle", newAgentKey(t)); err != nil {
		t.Fatal(err)
	}
	id, status := f.nodeStatus(t, "pending-toggle")
	if status != "pending" {
		t.Fatalf("setup: status=%s", status)
	}
	for _, enabled := range []bool{false, true} {
		if err := f.service.NodeStatus(platformAdmin(), agentmodel.NodeStatusInput{Ids: []int64{id}, Enabled: enabled}); err == nil {
			_, status = f.nodeStatus(t, "pending-toggle")
			t.Fatalf("a pending node must only leave review through approval, enabled=%v moved it to %s", enabled, status)
		}
	}
}

// 修复前删除节点后，已用过的接入票据仍被当作“同一节点重试”，用新私钥建出一个已批准的节点。
func TestConsumedTicketCannotRecreateADeletedNodePostgres(t *testing.T) {
	f := newAgentFixture(t)
	if _, err := f.enroll(t, f.token, "ticket-agent", newAgentKey(t)); err != nil {
		t.Fatal(err)
	}
	id, _ := f.nodeStatus(t, "ticket-agent")
	if err := f.service.NodeDelete(platformAdmin(), []int64{id}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.enroll(t, f.token, "ticket-agent", newAgentKey(t)); err == nil {
		t.Fatal("a consumed ticket must not recreate a deleted node")
	}
	revoked, err := g.DB().GetValue(context.Background(), "SELECT status FROM shared.agent_enrollment_ticket WHERE id=$1", f.ticketID)
	if err != nil {
		t.Fatal(err)
	}
	if revoked.String() != "revoked" {
		t.Fatalf("deleting the node must revoke the ticket it consumed, got %s", revoked.String())
	}
}

// 修复前节点重新接入（含证书自动续期）会把管理员设置的“排空”改回“离线”，节点又能领到任务。
func TestReEnrollmentKeepsADrainingNodeDrainingPostgres(t *testing.T) {
	f := newAgentFixture(t)
	key := newAgentKey(t)
	if _, err := f.enroll(t, f.token, "draining-agent", key); err != nil {
		t.Fatal(err)
	}
	id, _ := f.nodeStatus(t, "draining-agent")
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.agent_node SET status='draining' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.enroll(t, "", "draining-agent", key); err != nil {
		t.Fatal(err)
	}
	if _, status := f.nodeStatus(t, "draining-agent"); status != "draining" {
		t.Fatalf("re-enrollment must keep the node draining, got %s", status)
	}
}

// 修复前只有“下载安装包”权限的账号能签发内置票据：节点免审批接入，并拿到这份配置的全部运行时密钥。
func TestEnrollmentTicketRequiresTheNodeApprovalPermissionPostgres(t *testing.T) {
	f := newAgentFixture(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, fixture bizfixture.Fixture) error {
		if err := bizfixture.SetActorPermissions(ctx, tx, fixture, 1, []string{"agent-manager:configuration:package"}); err != nil {
			return err
		}
		ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: fixture.Actor})
		_, err := f.service.ConfigurationEnrollmentTicket(ctx, f.configurationID, 60)
		if err == nil || !strings.Contains(err.Error(), "批准") {
			return fmt.Errorf("issuing an enrollment ticket must require the node approval permission, got %v", err)
		}
		return nil
	})
}

func (f agentFixture) identity(t *testing.T, agentID string) agentmodel.Identity {
	t.Helper()
	id, status := f.nodeStatus(t, agentID)
	return agentmodel.Identity{TenantId: "default", RuntimeEnvironmentId: f.environmentID, EnvironmentCode: f.environmentCode,
		MachineId: f.machineID, AgentType: agentmodel.AgentTypeTask, AgentId: agentID, AgentRecordId: id, Status: status}
}

func (f agentFixture) diagnosticSampleCount(t *testing.T) int {
	t.Helper()
	count, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.agent_diagnostic_sample WHERE tenant_id='default' AND runtime_environment_id=$1", f.environmentID)
	if err != nil {
		t.Fatal(err)
	}
	return count.Int()
}

// 修复前节点可以不停上报诊断数据，每条都写入一行，诊断表随上报速度无限增长。
func TestDiagnosticReportsFasterThanTheConfiguredIntervalAreRejectedPostgres(t *testing.T) {
	f := newAgentFixture(t)
	if _, err := f.enroll(t, f.token, "diagnostic-agent", newAgentKey(t)); err != nil {
		t.Fatal(err)
	}
	identity := f.identity(t, "diagnostic-agent")
	report := agentmodel.DiagnosticReport{UnavailableMetrics: diagnosticOptionalMetrics}
	if err := f.service.AgentDiagnostic(context.Background(), identity, report); err != nil {
		t.Fatal(err)
	}
	if err := f.service.AgentDiagnostic(context.Background(), identity, report); err == nil {
		t.Fatal("a report sent well inside the configured 30-second interval must be rejected")
	}
	if count := f.diagnosticSampleCount(t); count != 1 {
		t.Fatalf("only the first report may be stored, got %d samples", count)
	}
}

// 修复前节点每次带旧版本号拉取配置，服务端都完整解密一次运行时密钥（可能是一次 KMS 调用）。
// 版本号一致的轮询（正常 Agent 每 5 秒一次）只确认版本，不受限制。
func TestFullConfigurationIsResolvedAtMostOncePerIntervalPostgres(t *testing.T) {
	f := newAgentFixture(t)
	if _, err := f.enroll(t, f.token, "config-agent", newAgentKey(t)); err != nil {
		t.Fatal(err)
	}
	identity := f.identity(t, "config-agent")
	first, err := f.service.AgentConfiguration(context.Background(), identity, agentmodel.ConfigGetRequest{})
	if err != nil || !first.Changed {
		t.Fatalf("the first fetch must return the full configuration: %+v %v", first, err)
	}
	if _, err = f.service.AgentConfiguration(context.Background(), identity, agentmodel.ConfigGetRequest{}); err == nil {
		t.Fatal("a second full resolution inside the minimum interval must be rejected")
	}
	for range 3 {
		unchanged, pollErr := f.service.AgentConfiguration(context.Background(), identity, agentmodel.ConfigGetRequest{KnownRevision: first.Revision})
		if pollErr != nil || unchanged.Changed {
			t.Fatalf("a poll with the current revision must stay cheap and allowed: %+v %v", unchanged, pollErr)
		}
	}
}

// 修复前每轮维护每个环境只删 1000 行；节点多、上报间隔短时，产生速度超过清理速度，过期数据越积越多。
func TestDiagnosticCleanupDrainsEveryExpiredBatchPostgres(t *testing.T) {
	f := newAgentFixture(t)
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.agent_diagnostic_sample (id,tenant_id,runtime_environment_id,node_id,agent_type,collected_at)
		SELECT $1::bigint+n,'default',$2,1,'task',now()-interval '40 days' FROM generate_series(1,2500) AS n`, f.environmentID*10, f.environmentID); err != nil {
		t.Fatal(err)
	}
	if err := f.service.cleanupDiagnostics(context.Background(), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if count := f.diagnosticSampleCount(t); count != 0 {
		t.Fatalf("one maintenance run must drain all expired samples, %d left", count)
	}
}

// 修复前平台管理员删除租户的运行环境时，关联数据按操作者所在的平台租户删除，目标租户的 Agent 配置留了下来。
// 删除前的引用检查按目标租户查；用过的接入票据是历史引用，不拦删除。
func TestPlatformEnvironmentDeleteRemovesTheTargetTenantsConfigurationPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	environmentID, configurationID, ticketID := base+1, base+2, base+3
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_enrollment_ticket WHERE tenant_id=$1", tenantID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_configuration WHERE tenant_id=$1", tenantID)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.agent_runtime_environment WHERE tenant_id=$1", tenantID)
	})
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_runtime_environment (id,tenant_id,code,name,status) VALUES($1,$2,'tenant-env','tenant env','enabled')`,
		environmentID, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_configuration
		(id,tenant_id,runtime_environment_id,agent_type,route_strategy,block_strategy,max_concurrency,settings,status)
		VALUES($1,$2,$3,'task','round_robin','serial',10,'{}'::jsonb,'enabled')`, configurationID, tenantID, environmentID); err != nil {
		t.Fatal(err)
	}
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.agent_enrollment_ticket
		(id,tenant_id,runtime_environment_id,configuration_id,token_hash,expires_at,status,used_at,used_machine_id,used_agent_id)
		VALUES($1,$2,$3,$4,repeat('a',64),now()-interval '1 day','consumed',now()-interval '2 days','machine-1','agent-1')`,
		ticketID, tenantID, environmentID, configurationID); err != nil {
		t.Fatal(err)
	}
	if err := New().PlatformRuntimeEnvironmentDelete(platformAdmin(), tenantID, []int64{environmentID}); err != nil {
		t.Fatal(err)
	}
	deleted, err := g.DB().GetValue(ctx, "SELECT deleted_at IS NOT NULL FROM shared.agent_configuration WHERE id=$1", configurationID)
	if err != nil {
		t.Fatal(err)
	}
	if !deleted.Bool() {
		t.Fatal("deleting a tenant's runtime environment must soft-delete that tenant's configuration")
	}
}
