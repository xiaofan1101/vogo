package agentmanager

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 证书到期前 30 天、7 天各提醒一次：每天重复执行不重复发，进入 7 天内再发一条，换了新证书（到期时间变了）按新的算；
// 还早的、已过期的、停用的 CA 不提醒。
func TestExpiringCertificateRemindersPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		now := time.Now().UTC().Truncate(time.Second)
		environment, err := insertListEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		insert := func(notAfter time.Time, status string) (int64, error) {
			id := snowflake.GenID()
			_, err := tx.ExecContext(ctx, `INSERT INTO agent_certificate_authority
				(id,tenant_id,runtime_environment_id,name,certificate_pem,private_key_ciphertext,fingerprint,not_before,not_after,status)
				VALUES ($1,'default',$2,$3,'pem','{}'::jsonb,$3,$4,$5,$6)`,
				id, environment, fmt.Sprintf("ca-%d", id), now.AddDate(-1, 0, 0), notAfter, status)
			return id, err
		}
		expiring, err := insert(now.AddDate(0, 0, 20), "enabled")
		if err != nil {
			return err
		}
		for _, other := range []struct {
			notAfter time.Time
			status   string
		}{{now.AddDate(0, 0, 60), "enabled"}, {now.AddDate(0, 0, -1), "enabled"}, {now.AddDate(0, 0, 5), "disabled"}} {
			if _, err = insert(other.notAfter, other.status); err != nil {
				return err
			}
		}
		service := New()
		service.gatewayRecordLoader = func(context.Context) (gatewayCertificateRecord, bool, error) {
			return gatewayCertificateRecord{NotAfter: now.AddDate(0, 0, 3).Format(time.RFC3339Nano)}, true, nil
		}
		run := func(at time.Time) error {
			if err := service.notifyExpiringGatewayCertificate(ctx, at); err != nil {
				return err
			}
			return service.notifyExpiringAuthorities(ctx, consts.DefaultTenantId, at)
		}
		sent := func() (string, error) {
			rows, err := tx.Ctx(ctx).Raw(`SELECT DISTINCT regexp_replace(source_key, ':[0-9]+$', '') AS source FROM admin_notice
				WHERE tenant_id='default' AND (source_key LIKE 'agent-ca-expiry:%' OR source_key LIKE 'agent-gateway-certificate-expiry:%') ORDER BY 1`).All()
			if err != nil {
				return "", err
			}
			sources := make([]string, 0, len(rows))
			for _, row := range rows {
				sources = append(sources, row["source"].String())
			}
			return strings.Join(sources, " "), nil
		}
		caSource := func(days int, notAfter time.Time) string {
			return fmt.Sprintf("agent-ca-expiry:%dd:%d:%d", days, expiring, notAfter.Unix())
		}
		gateway := fmt.Sprintf("agent-gateway-certificate-expiry:7d:%d", now.AddDate(0, 0, 3).Unix())

		for _, step := range []struct {
			name string
			at   time.Time
			want string
		}{
			{"first day", now, caSource(30, now.AddDate(0, 0, 20)) + " " + gateway},
			{"next day", now.AddDate(0, 0, 1), caSource(30, now.AddDate(0, 0, 20)) + " " + gateway},
			{"last week", now.AddDate(0, 0, 14), caSource(30, now.AddDate(0, 0, 20)) + " " + caSource(7, now.AddDate(0, 0, 20)) + " " + gateway},
		} {
			if err = run(step.at); err != nil {
				return fmt.Errorf("%s: %w", step.name, err)
			}
			got, err := sent()
			if err != nil {
				return err
			}
			if got != step.want {
				return fmt.Errorf("%s: reminders %q, want %q", step.name, got, step.want)
			}
		}

		renewed := now.AddDate(0, 0, 40)
		if _, err = tx.ExecContext(ctx, `UPDATE agent_certificate_authority SET not_after=$2 WHERE tenant_id='default' AND id=$1`, expiring, renewed); err != nil {
			return err
		}
		if err = run(now.AddDate(0, 0, 14)); err != nil {
			return err
		}
		got, err := sent()
		if err != nil {
			return err
		}
		if !strings.Contains(got, caSource(30, renewed)) {
			return fmt.Errorf("a renewed CA must be reminded by its new expiry, got %q", got)
		}
		return nil
	})
}
