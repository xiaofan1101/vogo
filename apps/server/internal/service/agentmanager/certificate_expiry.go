package agentmanager

import (
	"context"
	"crypto/tls"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/service/notification/inbox"
)

const (
	// 证书到期前提醒两次，与开放接口 Token 的到期提醒同样的天数。
	certificateRemindEarlyDays = 30
	certificateRemindLateDays  = 7
)

// certificateReminder 是一条到期提醒：sourceKey 区分同一张证书的两次提醒，同一个接收人每次只收到一条。
type certificateReminder struct {
	sourceKey string
	text      inbox.SystemText
}

// NotifyExpiringCertificatesCron 是每天的 Agent 证书到期提醒：客户端 CA 发给所属租户的管理员，网关服务端证书发给平台管理员。
// 到期前 30 天、7 天各发一条站内信；换成新证书后到期时间变了，按新证书重新算。
func NotifyExpiringCertificatesCron(ctx context.Context) error {
	return Default().notifyExpiringCertificates(ctx, time.Now().UTC())
}

func (s *Service) notifyExpiringCertificates(ctx context.Context, now time.Time) error {
	failed := 0
	if err := s.notifyExpiringGatewayCertificate(ctx, now); err != nil {
		failed++
		g.Log().Errorf(ctx, "Agent 网关证书到期提醒失败 error=%s", agentManagerLogDetail(err))
	}
	scopes, err := tenancy.ListWritableTenantScopes(ctx, true)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		if err := s.notifyExpiringAuthorities(ctx, scope.Id, now); err != nil {
			failed++
			g.Log().Errorf(ctx, "Agent 客户端 CA 到期提醒失败 tenant=%s error=%s", safeLogValue(scope.Id), agentManagerLogDetail(err))
		}
	}
	if failed > 0 {
		return inputerror.Internal("agent.certificate_reminder_failed", i18n.Params{"count": failed})
	}
	return nil
}

func (s *Service) notifyExpiringGatewayCertificate(ctx context.Context, now time.Time) error {
	notAfter, err := s.gatewayCertificateNotAfter(ctx)
	if err != nil {
		return err
	}
	days := certificateRemindDays(notAfter, now)
	if days == 0 {
		return nil
	}
	return deliverCertificateReminders(ctx, consts.DefaultTenantId, now, []certificateReminder{{
		sourceKey: fmt.Sprintf("agent-gateway-certificate-expiry:%dd:%d", days, notAfter.Unix()),
		text: inbox.SystemText{
			TitleKey: "agent.inbox_gateway_certificate_expiry_title", ContentKey: "agent.inbox_gateway_certificate_expiry_content",
			Params: i18n.Params{"expireAt": formatExpiryText(notAfter)},
		},
	}})
}

// gatewayCertificateNotAfter 是网关服务端证书的到期时间：后台上传过的以数据库里的为准，否则用本节点从文件加载的那张；
// 都没有时返回零值。
func (s *Service) gatewayCertificateNotAfter(ctx context.Context) (time.Time, error) {
	record, exists, err := s.gatewayRecordLoader(ctx)
	if err != nil {
		return time.Time{}, err
	}
	if exists {
		return time.Parse(time.RFC3339Nano, record.NotAfter)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return certificateNotAfter(s.gatewayCertificate), nil
}

func certificateNotAfter(certificate *tls.Certificate) time.Time {
	if certificate == nil || certificate.Leaf == nil {
		return time.Time{}
	}
	return certificate.Leaf.NotAfter
}

func (s *Service) notifyExpiringAuthorities(ctx context.Context, tenantID string, now time.Time) error {
	var rows []struct {
		Id              int64       `json:"id"`
		Name            string      `json:"name"`
		EnvironmentName string      `json:"environment_name"`
		NotAfter        *gtime.Time `json:"not_after"`
	}
	if err := s.withTenant(ctx, tenantID, func(txCtx context.Context, tx gdb.TX) error {
		return dao.AgentCertificateAuthority.Ctx(txCtx).TX(tx).As("ca").
			InnerJoin(dao.AgentRuntimeEnvironment.Table()+" e", "e.tenant_id=ca.tenant_id AND e.id=ca.runtime_environment_id AND e.deleted_at IS NULL").
			Fields("ca.id,ca.name,ca.not_after,e.name AS environment_name").
			Where("ca.tenant_id", tenantID).Where("ca.status", "enabled").
			WhereGT("ca.not_after", now).WhereLTE("ca.not_after", now.AddDate(0, 0, certificateRemindEarlyDays)).
			OrderAsc("ca.id").Scan(&rows)
	}); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	reminders := make([]certificateReminder, 0, len(rows))
	for _, row := range rows {
		notAfter := row.NotAfter.Time
		reminders = append(reminders, certificateReminder{
			sourceKey: fmt.Sprintf("agent-ca-expiry:%dd:%d:%d", certificateRemindDays(notAfter, now), row.Id, notAfter.Unix()),
			text: inbox.SystemText{
				TitleKey: "agent.inbox_ca_expiry_title", ContentKey: "agent.inbox_ca_expiry_content",
				Params: i18n.Params{"name": row.Name, "environment": row.EnvironmentName, "expireAt": formatExpiryText(notAfter)},
			},
		})
	}
	return deliverCertificateReminders(ctx, tenantID, now, reminders)
}

// certificateRemindDays 返回这张证书现在处在哪一次提醒：7 天内到期为 7，30 天内为 30；还早、已过期或没有证书时为 0。
func certificateRemindDays(notAfter, now time.Time) int {
	switch {
	case !notAfter.After(now):
		return 0
	case !notAfter.After(now.AddDate(0, 0, certificateRemindLateDays)):
		return certificateRemindLateDays
	case !notAfter.After(now.AddDate(0, 0, certificateRemindEarlyDays)):
		return certificateRemindEarlyDays
	default:
		return 0
	}
}

// deliverCertificateReminders 给租户的管理员（平台租户是平台管理员）各写一条站内信；同一条提醒重复执行不重复写。
func deliverCertificateReminders(ctx context.Context, tenantID string, now time.Time, reminders []certificateReminder) error {
	if len(reminders) == 0 {
		return nil
	}
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: tenantID})
	return tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		codes := []string{consts.RoleCodeTenantAdmin}
		if tenantID == consts.DefaultTenantId {
			codes = []string{consts.RoleCodePlatformSuperAdmin, consts.RoleCodePlatformAdmin}
		}
		userIDs, err := inbox.ActiveBuiltinRoleUsers(ctx, tx, tenantID, codes, now).Fields("u.id").Array()
		if err != nil {
			return err
		}
		if len(userIDs) == 0 {
			return gerror.New("租户没有可用的管理员接收人")
		}
		for _, reminder := range reminders {
			for _, userID := range userIDs {
				key := fmt.Sprintf("%s:%d", reminder.sourceKey, userID.Int64())
				if err := inbox.RecordSystemTx(ctx, tx, tenantID, "system", key, userID.Int64(), reminder.text); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// formatExpiryText 是提醒里的到期时间，统一按 UTC 显示。
func formatExpiryText(value time.Time) string {
	return value.UTC().Format("2006-01-02 15:04 UTC")
}
