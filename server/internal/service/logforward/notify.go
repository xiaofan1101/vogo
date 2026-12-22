package logforward

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	forward "vogo/internal/library/logforward"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/notification/inbox"
	systemguard "vogo/internal/service/system/guard"
	"vogo/utility/viewtime"
)

// 站内信的事件标识前缀：同一租户同一标识只写一次，靠站内信表的唯一约束去重，不另建记录表。
const noticeKeyPrefix = "log-forward:"

// noticeKey 是一条通知的事件标识：目标、设置版本、事件（started、disabled、deleted）、接收人。
func noticeKey(targetID int64, revision int, event string, userID int64) string {
	return fmt.Sprintf("%s%d:r%d:%s:%d", noticeKeyPrefix, targetID, revision, event, userID)
}

// noticeText 是通知的标题、内容和参数：写外发目标的名称、类型和日志种类，不写地址和账号。
func noticeText(target entity.LogForwardTarget, event string) inbox.SystemText {
	types := i18n.List{}
	for _, logType := range jsonStrings(target.LogTypes) {
		if logType != string(forward.Runtime) {
			types = append(types, i18n.M("logforward.types."+logType))
		}
	}
	params := i18n.Params{"name": target.Name, "kind": i18n.M("logforward.kinds." + target.Kind), "types": types}
	return inbox.SystemText{TitleKey: "inbox.log_forward_" + event + "_title", ContentKey: "inbox.log_forward_" + event + "_content", Params: params}
}

// notifyTenant 给租户的全部管理员各发一条站内信；同一事件只发一次。站内信在自己的事务里写好提交，第一次收到
// 这条站内信的管理员另发邮件和短信，交给发送协程（queueNoticeOutbound），不等发完。
func notifyTenant(ctx context.Context, target entity.LogForwardTarget, tenantID, event string) error {
	var firstNotified []noticeContact
	tenantName := ""
	err := tenancy.WithNewTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		admins, err := systemguard.TenantAdminUserIdsTx(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		text := noticeText(target, event)
		var added []int64
		for _, userID := range admins {
			created, err := inbox.RecordSystemOnceTx(ctx, tx, tenantID, "system", noticeKey(target.Id, target.Revision, event, userID), userID, text)
			if err != nil {
				return err
			}
			if created {
				added = append(added, userID)
			}
		}
		if len(added) == 0 {
			return nil
		}
		if tenantName, err = tenantNameTx(ctx, tx, tenantID); err != nil {
			return err
		}
		firstNotified, err = noticeContactsTx(ctx, tx, tenantID, added)
		return err
	})
	if err != nil || len(firstNotified) == 0 {
		return err
	}
	queueNoticeOutbound(ctx, noticeOutboundJob{target: target, tenantID: tenantID, tenantName: tenantName, event: event, contacts: firstNotified})
	return nil
}

// notifyStopped 平台目标停用或删除时，通知已经在外发的租户。在请求事务提交之后逐个租户写站内信、发邮件短信，
// 不在请求事务里另开连接；维护中的租户数据不能改，跳过并记日志。一个租户失败只记日志，不影响其他租户。
func notifyStopped(ctx context.Context, target entity.LogForwardTarget, tenants []string, event string) {
	tenancy.AfterCommit(ctx, func(ctx context.Context) {
		maintenance, err := tenancy.LoadMaintenanceTenants(ctx)
		if err != nil {
			g.Log().Warningf(ctx, "读取维护中的租户失败，日志外发停用通知没有发出 target=%d error=%s", target.Id, safelog.DiagnosticError(err))
			return
		}
		for _, tenantID := range tenants {
			if maintenance.Has(tenantID) {
				g.Log().Warningf(ctx, "租户维护中，没有发日志外发停用通知 tenant=%s target=%d event=%s", tenantID, target.Id, event)
				continue
			}
			if err := notifyTenant(ctx, target, tenantID, event); err != nil {
				g.Log().Warningf(ctx, "给租户管理员发日志外发通知失败 tenant=%s target=%d error=%s", tenantID, target.Id, safelog.DiagnosticError(err))
			}
		}
	})
}

// forwardedTenants 返回这个平台目标已经发出过日志的租户（有发送进度的），不含平台租户自己。在调用方的事务里逐个切到
// 租户的数据范围去数，不另开事务和连接；数不出来就报错，免得哪个租户漏发通知。
func forwardedTenants(ctx context.Context, tx gdb.TX, target entity.LogForwardTarget) ([]string, error) {
	if target.TenantId != consts.DefaultTenantId {
		return nil, nil
	}
	scopes, err := tenancy.ListTenantScopes(ctx, false)
	if err != nil {
		return nil, err
	}
	var tenants []string
	for _, scope := range scopes {
		if scope.Id == consts.DefaultTenantId || !covers(target, scope.Id) {
			continue
		}
		var count int
		if err := withTenantScopeTx(ctx, tx, scope.Id, func() error {
			var err error
			count, err = dao.LogForwardCursor.Ctx(ctx).TX(tx).Where(do.LogForwardCursor{TargetId: target.Id, TenantId: scope.Id}).Count()
			return err
		}); err != nil {
			return nil, err
		}
		if count > 0 {
			tenants = append(tenants, scope.Id)
		}
	}
	return tenants, nil
}

// Notices 列出平台目标给各租户管理员发过的通知（已通知的租户），最新的在前。
func (s *Service) Notices(ctx context.Context, id int64) ([]model.LogForwardNotice, error) {
	if !isPlatform(ctx) {
		return nil, inputerror.Invalid("logforward.target_not_found")
	}
	scopes, err := tenancy.ListTenantScopes(ctx, false)
	if err != nil {
		return nil, err
	}
	prefix := fmt.Sprintf("%s%d:", noticeKeyPrefix, id)
	var notices []model.LogForwardNotice
	// 在一个事务里逐个切到租户的数据范围去查，不给每个租户另开事务和连接。
	err = tenancy.WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, scope := range scopes {
			if scope.Id == consts.DefaultTenantId {
				continue
			}
			var rows []struct {
				SourceKey   string
				Username    string
				PublishedAt *gtime.Time
			}
			if err := withTenantScopeTx(ctx, tx, scope.Id, func() error {
				return dao.AdminNotice.Ctx(ctx).TX(tx).As("n").
					Fields("n.source_key, u.username, n.published_at").
					InnerJoin("admin_notice_recipient r", "r.tenant_id = n.tenant_id AND r.notice_id = n.id").
					InnerJoin("admin_user u", "u.tenant_id = r.tenant_id AND u.id = r.user_id").
					Where("n.tenant_id", scope.Id).Where("n.source_kind", "system").
					WhereLike("n.source_key", prefix+"%").
					OrderDesc("n.published_at").Limit(200).Scan(&rows)
			}); err != nil {
				return err
			}
			for _, row := range rows {
				parts := strings.Split(strings.TrimPrefix(row.SourceKey, prefix), ":")
				event := ""
				if len(parts) >= 2 {
					event = parts[1]
				}
				notices = append(notices, model.LogForwardNotice{TenantId: scope.Id, Username: row.Username, Kind: event, SentAt: viewtime.Format(row.PublishedAt)})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// 时间都是 UTC 的 RFC3339 文本，按文本排序即按时间排序。
	sort.SliceStable(notices, func(i, j int) bool { return notices[i].SentAt > notices[j].SentAt })
	if len(notices) > 500 {
		notices = notices[:500]
	}
	return notices, nil
}

// covers 判断目标是否外发这个租户的日志。
func covers(target entity.LogForwardTarget, tenantID string) bool {
	switch target.TenantScope {
	case ScopeOwn:
		return tenantID == target.TenantId
	case ScopePlatform:
		return tenantID == consts.DefaultTenantId
	case ScopeAll:
		return true
	case ScopeInclude:
		return containsString(jsonStrings(target.ScopeTenantIds), tenantID)
	case ScopeExclude:
		return !containsString(jsonStrings(target.ScopeTenantIds), tenantID)
	default:
		return false
	}
}

func containsString(values []string, value string) bool {
	return slices.Contains(values, value)
}

func jsonStrings(value *gjson.Json) []string {
	if value == nil {
		return []string{}
	}
	return value.Var().Strings()
}

// 测试外发的网络诊断只记在服务端，租户页面不返回 DNS 和内部地址。
func sendFailed(ctx context.Context, err error) error {
	g.Log().Warningf(withoutForward(ctx), "测试日志外发失败 error=%s", safelog.DiagnosticError(err))
	return inputerror.Invalid("logforward.send_failed")
}
