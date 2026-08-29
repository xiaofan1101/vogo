package agentmanager

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/testutil/pgtest"
)

func TestCertificateAuthorityReferenceGuardQueriesEnabledReferences(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	environmentID, authorityID, configurationID, nodeID, certificateID := base+1, base+2, base+3, base+4, base+5
	cleanupCertificateAuthorityGuardFixtures(t, ctx, environmentID, authorityID, configurationID, nodeID, certificateID)
	t.Cleanup(func() {
		cleanupCertificateAuthorityGuardFixtures(t, ctx, environmentID, authorityID, configurationID, nodeID, certificateID)
	})

	service := New()
	var configurationErr, bothErr, certificateErr, unusedErr error
	err := service.withTenant(ctx, "default", func(txCtx context.Context, tx gdb.TX) error {
		if _, insertErr := tx.ExecContext(txCtx, `INSERT INTO agent_runtime_environment
			(id,tenant_id,code,name,status) VALUES($1,'default',$2,'CA guard integration','enabled')`,
			environmentID, fmt.Sprintf("ca-guard-%d", environmentID)); insertErr != nil {
			return insertErr
		}
		if _, insertErr := tx.ExecContext(txCtx, `INSERT INTO agent_certificate_authority
			(id,tenant_id,runtime_environment_id,name,certificate_pem,private_key_ciphertext,fingerprint,not_before,not_after,status)
			VALUES($1,'default',$2,$3,'test','{}'::jsonb,$4,NOW()-INTERVAL '1 day',NOW()+INTERVAL '1 day','enabled')`,
			authorityID, environmentID, fmt.Sprintf("ca-guard-%d", authorityID), fmt.Sprintf("ca-guard-%d", authorityID)); insertErr != nil {
			return insertErr
		}
		settings := fmt.Sprintf(`{"%s":"%d"}`, certificateAuthorityIDSetting, authorityID)
		if _, insertErr := tx.ExecContext(txCtx, `INSERT INTO agent_configuration
			(id,tenant_id,runtime_environment_id,agent_type,settings,status)
			VALUES($1,'default',$2,'task',$3::jsonb,'enabled')`, configurationID, environmentID, settings); insertErr != nil {
			return insertErr
		}
		configurationErr = ensureCertificateAuthorityCanDeactivate(txCtx, tx, "default", authorityID)

		if _, insertErr := tx.ExecContext(txCtx, `INSERT INTO agent_node
			(id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,token_id,secret_hash,status)
			VALUES($1,'default',$2,$3,'task',$4,$5,$6,'offline')`, nodeID, environmentID,
			fmt.Sprintf("machine-%d", nodeID), fmt.Sprintf("agent-%d", nodeID), fmt.Sprintf("token-%d", nodeID), strings.Repeat("a", 64)); insertErr != nil {
			return insertErr
		}
		if _, insertErr := tx.ExecContext(txCtx, `INSERT INTO agent_node_certificate
			(id,tenant_id,runtime_environment_id,node_id,certificate_authority_id,certificate_pem,fingerprint,serial_number,not_before,not_after,status)
			VALUES($1,'default',$2,$3,$4,'test',$5,$6,NOW()-INTERVAL '1 day',NOW()+INTERVAL '1 day','enabled')`,
			certificateID, environmentID, nodeID, authorityID, fmt.Sprintf("node-cert-%d", certificateID), fmt.Sprintf("serial-%d", certificateID)); insertErr != nil {
			return insertErr
		}
		bothErr = ensureCertificateAuthorityCanDeactivate(txCtx, tx, "default", authorityID)
		if _, updateErr := tx.ExecContext(txCtx, "UPDATE agent_configuration SET status='disabled' WHERE id=$1", configurationID); updateErr != nil {
			return updateErr
		}
		certificateErr = ensureCertificateAuthorityCanDeactivate(txCtx, tx, "default", authorityID)
		if _, updateErr := tx.ExecContext(txCtx, "UPDATE agent_node_certificate SET status='revoked' WHERE id=$1", certificateID); updateErr != nil {
			return updateErr
		}
		unusedErr = ensureCertificateAuthorityCanDeactivate(txCtx, tx, "default", authorityID)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, result := range map[string]struct {
		err  error
		want string
	}{
		"configuration": {err: configurationErr, want: "Agent 配置"},
		"both":          {err: bothErr, want: "Agent 节点证书"},
		"certificate":   {err: certificateErr, want: "Agent 节点证书"},
	} {
		if result.err == nil || !strings.Contains(result.err.Error(), result.want) {
			t.Fatalf("%s reference error = %v, want %q", name, result.err, result.want)
		}
	}
	if unusedErr != nil {
		t.Fatalf("unused CA was rejected: %v", unusedErr)
	}
}

func TestCertificateAuthorityRowLockClosesConfigurationBindingRace(t *testing.T) {
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	environmentID, authorityID, configurationID := base+11, base+12, base+13
	cleanupCertificateAuthorityGuardFixtures(t, ctx, environmentID, authorityID, configurationID, 0, 0)
	t.Cleanup(func() {
		cleanupCertificateAuthorityGuardFixtures(t, ctx, environmentID, authorityID, configurationID, 0, 0)
	})
	service := New()
	if err := service.withTenant(ctx, "default", func(txCtx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(txCtx, `INSERT INTO agent_runtime_environment
			(id,tenant_id,code,name,status) VALUES($1,'default',$2,'CA lock integration','enabled')`,
			environmentID, fmt.Sprintf("ca-lock-%d", environmentID)); err != nil {
			return err
		}
		_, err := tx.ExecContext(txCtx, `INSERT INTO agent_certificate_authority
			(id,tenant_id,runtime_environment_id,name,certificate_pem,private_key_ciphertext,fingerprint,not_before,not_after,status)
			VALUES($1,'default',$2,$3,'test','{}'::jsonb,$4,NOW()-INTERVAL '1 day',NOW()+INTERVAL '1 day','enabled')`,
			authorityID, environmentID, fmt.Sprintf("ca-lock-%d", authorityID), fmt.Sprintf("ca-lock-%d", authorityID))
		return err
	}); err != nil {
		t.Fatal(err)
	}

	producerPID := make(chan int, 1)
	producerResult := make(chan error, 1)
	err := service.withTenant(ctx, "default", func(txCtx context.Context, tx gdb.TX) error {
		var authority entity.AgentCertificateAuthority
		if scanErr := normalizeOptionalScan(tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: authorityID, TenantId: "default", Status: "enabled"}).
			Where("deleted_at IS NULL").LockUpdate().Scan(&authority)); scanErr != nil {
			return scanErr
		}
		if authority.Id == 0 {
			return fmt.Errorf("CA fixture is missing")
		}

		go func() {
			producerResult <- service.withTenant(ctx, "default", func(producerCtx context.Context, producerTX gdb.TX) error {
				var session struct {
					PID int `json:"pid"`
				}
				if scanErr := producerTX.Raw("SELECT pg_backend_pid() AS pid").Scan(&session); scanErr != nil {
					return scanErr
				}
				producerPID <- session.PID
				var candidate entity.AgentCertificateAuthority
				if scanErr := normalizeOptionalScan(producerTX.Model(dao.AgentCertificateAuthority.Table()).Ctx(producerCtx).
					Where(do.AgentCertificateAuthority{Id: authorityID, TenantId: "default", Status: "enabled"}).
					Where("deleted_at IS NULL").LockUpdate().Scan(&candidate)); scanErr != nil {
					return scanErr
				}
				if candidate.Id == 0 {
					return nil
				}
				settings := fmt.Sprintf(`{"%s":"%d"}`, certificateAuthorityIDSetting, authorityID)
				_, insertErr := producerTX.ExecContext(producerCtx, `INSERT INTO agent_configuration
					(id,tenant_id,runtime_environment_id,agent_type,settings,status)
					VALUES($1,'default',$2,'task',$3::jsonb,'enabled')`, configurationID, environmentID, settings)
				return insertErr
			})
		}()

		pid := <-producerPID
		deadline := time.Now().Add(3 * time.Second)
		blocked := false
		for time.Now().Before(deadline) {
			var state struct {
				WaitEventType string `json:"wait_event_type"`
			}
			if scanErr := g.DB().Ctx(ctx).Raw("SELECT COALESCE(wait_event_type,'') AS wait_event_type FROM pg_stat_activity WHERE pid=$1", pid).Scan(&state); scanErr != nil {
				return scanErr
			}
			if state.WaitEventType == "Lock" {
				blocked = true
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !blocked {
			return fmt.Errorf("configuration binding did not block on the CA row lock")
		}
		if guardErr := ensureCertificateAuthorityCanDeactivate(txCtx, tx, "default", authorityID); guardErr != nil {
			return guardErr
		}
		_, updateErr := tx.Model(dao.AgentCertificateAuthority.Table()).Ctx(txCtx).
			Where(do.AgentCertificateAuthority{Id: authorityID, TenantId: "default"}).
			Data(do.AgentCertificateAuthority{Status: "disabled"}).Update()
		return updateErr
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-producerResult:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("configuration binding did not resume after CA deactivation committed")
	}
	var count int
	if err = g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM shared.agent_configuration WHERE tenant_id='default' AND id=$1", configurationID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("configuration was bound after the CA was disabled")
	}
}

func cleanupCertificateAuthorityGuardFixtures(t *testing.T, ctx context.Context, environmentID, authorityID, configurationID, nodeID, certificateID int64) {
	t.Helper()
	for _, query := range []struct {
		sql string
		id  int64
	}{
		{sql: "DELETE FROM shared.agent_node_certificate WHERE tenant_id='default' AND id=$1", id: certificateID},
		{sql: "DELETE FROM shared.agent_node WHERE tenant_id='default' AND id=$1", id: nodeID},
		{sql: "DELETE FROM shared.agent_configuration WHERE tenant_id='default' AND id=$1", id: configurationID},
		{sql: "DELETE FROM shared.agent_certificate_authority WHERE tenant_id='default' AND id=$1", id: authorityID},
		{sql: "DELETE FROM shared.agent_runtime_environment WHERE tenant_id='default' AND id=$1", id: environmentID},
	} {
		if query.id <= 0 {
			continue
		}
		if _, err := g.DB().Exec(ctx, query.sql, query.id); err != nil {
			t.Errorf("cleanup CA guard fixture: %v", err)
		}
	}
}
