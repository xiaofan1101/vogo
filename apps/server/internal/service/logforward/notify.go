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

// notifyTenant 给租户的全部管理员各发一条通知；同一事件只发一次。
func notifyTenant(ctx context.Context, target entity.LogForwardTarget, tenantID, event string) error {
	return tenancy.Service().WithNewTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		admins, err := systemguard.TenantAdminUserIdsTx(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		text := noticeText(target, event)
		for _, userID := range admins {
			if _, err := inbox.RecordSystemOnceTx(ctx, tx, tenantID, "system", noticeKey(target.Id, target.Revision, event, userID), userID, text); err != nil {
				return err
			}
		}
		return nil
	})
}

// notifyStopped 平台目标停用或删除时，通知已经在外发的租户。
func notifyStopped(ctx context.Context, target entity.LogForwardTarget, tenants []string, event string) {
	for _, tenantID := range tenants {
		if err := notifyTenant(ctx, target, tenantID, event); err != nil {
			g.Log().Warningf(ctx, "给租户管理员发日志外发通知失败 tenant=%s target=%d error=%s", tenantID, target.Id, safelog.DiagnosticError(err))
		}
	}
}

// forwardedTenants 返回这个平台目标已经发出过日志的租户（有发送进度的），不含平台租户自己。
func forwardedTenants(ctx context.Context, target entity.LogForwardTarget) []string {
	if target.TenantId != consts.DefaultTenantId {
		return nil
	}
	scopes, err := tenancy.Service().ListTenantScopes(ctx, false)
	if err != nil {
		g.Log().Warningf(ctx, "读取租户列表失败 error=%s", safelog.DiagnosticError(err))
		return nil
	}
	var tenants []string
	for _, scope := range scopes {
		if scope.Id == consts.DefaultTenantId || !covers(target, scope.Id) {
			continue
		}
		var count int
		err := tenancy.Service().WithNewTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			var err error
			count, err = dao.LogForwardCursor.Ctx(ctx).TX(tx).Where(do.LogForwardCursor{TargetId: target.Id, TenantId: scope.Id}).Count()
			return err
		})
		if err == nil && count > 0 {
			tenants = append(tenants, scope.Id)
		}
	}
	return tenants
}

// Notices 列出平台目标给各租户管理员发过的通知（已通知的租户），最新的在前。
func (s *sLogForward) Notices(ctx context.Context, id int64) ([]model.LogForwardNotice, error) {
	if !isPlatform(ctx) {
		return nil, inputerror.Invalid("logforward.target_not_found")
	}
	scopes, err := tenancy.Service().ListTenantScopes(ctx, false)
	if err != nil {
		return nil, err
	}
	prefix := fmt.Sprintf("%s%d:", noticeKeyPrefix, id)
	var notices []model.LogForwardNotice
	for _, scope := range scopes {
		if scope.Id == consts.DefaultTenantId {
			continue
		}
		var rows []struct {
			SourceKey   string
			Username    string
			PublishedAt *gtime.Time
		}
		err := tenancy.Service().WithNewTenantContext(ctx, scope.Id, func(ctx context.Context, tx gdb.TX) error {
			return dao.AdminNotice.Ctx(ctx).TX(tx).As("n").
				Fields("n.source_key, u.username, n.published_at").
				InnerJoin("admin_notice_recipient r", "r.tenant_id = n.tenant_id AND r.notice_id = n.id").
				InnerJoin("admin_user u", "u.tenant_id = r.tenant_id AND u.id = r.user_id").
				Where("n.tenant_id", scope.Id).Where("n.source_kind", "system").
				WhereLike("n.source_key", prefix+"%").
				OrderDesc("n.published_at").Limit(200).Scan(&rows)
		})
		if err != nil {
			return nil, err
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

// sendFailed 把发送失败的原因转成给页面看的报错：去掉可能带凭据的内容。
func sendFailed(err error) error {
	return inputerror.Invalid("logforward.send_failed", i18n.Params{"error": safelog.PublicMessage(err, 500)})
}
