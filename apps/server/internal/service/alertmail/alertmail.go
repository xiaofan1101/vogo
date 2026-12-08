// Package alertmail 管理经平台 SMTP 发件账户（jobCenter.alert.smtp.*）发出的告警邮件。
// 任务中心告警和系统监控告警共用这个发件账户，收件人限制和租户每小时发信额度在这里统一实现：
// 邮件只能发给本租户启用用户的邮箱，一个租户每小时最多发出 MaxTenantEmailsPerHour 封（两个模块合计）。
package alertmail

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/model/do"
)

const (
	// MaxTenantEmailsPerHour 是单个租户每小时经平台 SMTP 发出的告警邮件上限，任务中心告警、监控告警和监控测试邮件合计。
	// 一条规则对一个接收人在最短冷却（60 秒）下每小时最多 60 封，100 封留出少量余量；超出的邮件取消并记录原因，
	// 避免平台发件账户被单个租户用来刷信。
	MaxTenantEmailsPerHour = 100
	// BudgetWindow 是统计租户邮件发送量的滑动窗口。
	BudgetWindow = time.Hour

	// BudgetExceededReason 和 ReceiverInvalidReason 是写入被取消的投递记录的原因编码（没有参数），
	// 读出时按查看人的语言渲染。
	BudgetExceededReason  = "notification.alert_email_budget_exceeded"
	ReceiverInvalidReason = "notification.alert_email_receiver_dropped"
)

// Normalize 是比较告警邮箱时使用的规范形式。
func Normalize(receiver string) string {
	return strings.ToLower(strings.TrimSpace(receiver))
}

// EnabledTenantUserEmailsTx 返回 receivers 中属于本租户启用用户的邮箱集合（按 Normalize 归一化）。
func EnabledTenantUserEmailsTx(ctx context.Context, tx gdb.TX, tenantID string, receivers []string) (map[string]struct{}, error) {
	emails := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		emails = append(emails, Normalize(receiver))
	}
	enabled := make(map[string]struct{}, len(emails))
	if len(emails) == 0 {
		return enabled, nil
	}
	matched, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantID, Status: 1}).
		Where("LOWER(email) IN(?)", emails).Fields("DISTINCT LOWER(email) AS email").Array()
	if err != nil {
		return nil, err
	}
	for _, email := range matched {
		enabled[email.String()] = struct{}{}
	}
	return enabled, nil
}

// EnsureTenantUserEmailsTx 要求邮件接收人都是本租户启用用户的邮箱。告警邮件经平台发件账户发出，
// 不能被当作向任意外部地址发信的通道；投递时还会按当时的用户状态用 ScreenTx 再复核一次。
func EnsureTenantUserEmailsTx(ctx context.Context, tx gdb.TX, tenantID string, receivers []string) error {
	enabled, err := EnabledTenantUserEmailsTx(ctx, tx, tenantID, receivers)
	if err != nil {
		return err
	}
	for _, receiver := range receivers {
		if _, ok := enabled[Normalize(receiver)]; !ok {
			return inputerror.Invalid("notification.alert_email_receiver_invalid")
		}
	}
	return nil
}

// LockTenantBudgetTx 串行化同一租户“统计已发邮件、再领取或登记新邮件”的过程，使并发的投递进程和测试邮件不能一起越过额度。
// 任务中心和监控告警取同一把锁；取锁的事务只锁各自模块的投递行，不会形成锁环。锁随事务结束释放。
func LockTenantBudgetTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantID+":alert-email-budget")
	return err
}

// UsedTx 统计租户在 BudgetWindow 内已发出和正在发送的告警邮件，任务中心和监控告警（含测试邮件）合计。
// 任务中心投递成功时把 scheduled_at 与 sent_at 一起写为发送时刻，按 scheduled_at 统计可走它的派发索引；
// 监控告警按 sent_at 统计。
func UsedTx(ctx context.Context, tx gdb.TX, tenantID string, now time.Time) (int, error) {
	since := now.Add(-BudgetWindow)
	value, err := tx.Ctx(ctx).GetValue(`SELECT
		(SELECT COUNT(*) FROM job_alert_event WHERE tenant_id=$1 AND channel='email' AND deleted_at IS NULL
			AND ((status='sent' AND scheduled_at >= $2) OR status='sending'))
		+ (SELECT COUNT(*) FROM monitor_alert_delivery WHERE tenant_id=$1 AND channel='email'
			AND ((status='sent' AND sent_at >= $2) OR status='sending'))`, tenantID, since)
	if err != nil {
		return 0, err
	}
	return value.Int(), nil
}

// Candidate 是一封已领取、等待发送的告警邮件。Decrypted 为 false 表示接收人密文解不开，
// 这种投递留给发送环节按失败处理（与其他渠道一致），但仍占用额度。
type Candidate struct {
	ID        int64
	Receiver  string
	Decrypted bool
}

// Screening 是 ScreenTx 的结果：Invalid 是接收人已不是本租户启用用户邮箱的投递，OverBudget 是超出额度的投递。
type Screening struct {
	Invalid    map[int64]struct{}
	OverBudget map[int64]struct{}
}

// Skipped 判断一封邮件是否不再发送。
func (s Screening) Skipped(id int64) bool {
	_, invalid := s.Invalid[id]
	_, over := s.OverBudget[id]
	return invalid || over
}

// ScreenTx 按 candidates 的顺序（调用方先按计划时间排好）复核已领取的邮件：接收人必须仍是本租户启用用户的邮箱；
// 本窗口已用 used 封，加上本批达到 MaxTenantEmailsPerHour 后其余邮件不再发送。调用方须已持有 LockTenantBudgetTx。
func ScreenTx(ctx context.Context, tx gdb.TX, tenantID string, candidates []Candidate, used int) (Screening, error) {
	result := Screening{Invalid: map[int64]struct{}{}, OverBudget: map[int64]struct{}{}}
	addresses := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Decrypted {
			addresses = append(addresses, candidate.Receiver)
		}
	}
	enabled, err := EnabledTenantUserEmailsTx(ctx, tx, tenantID, addresses)
	if err != nil {
		return result, err
	}
	remaining := MaxTenantEmailsPerHour - used
	for _, candidate := range candidates {
		if candidate.Decrypted {
			if _, ok := enabled[Normalize(candidate.Receiver)]; !ok {
				result.Invalid[candidate.ID] = struct{}{}
				continue
			}
		}
		if remaining <= 0 {
			result.OverBudget[candidate.ID] = struct{}{}
			continue
		}
		remaining--
	}
	return result, nil
}
