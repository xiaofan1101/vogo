package notification

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	systemsession "vogo/internal/service/system/session"
	"vogo/internal/test/bizfixture"
)

// 收件箱推送是长连接，心跳时按鉴权中间件的规则复核：退出登录或被踢下线、会话版本变化、账号停用后都要断开。
func TestInboxStreamSessionIsRevalidatedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		const sessionID = "inbox-stream-session"
		tenant := consts.DefaultTenantId
		t.Cleanup(func() {
			_ = systemsession.New().RemoveStaleSession(context.Background(), tenant, f.Actor, sessionID)
		})
		if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, tenant, f.Actor); err != nil {
			return err
		}
		version, err := systemsession.CurrentSessionVersionTx(ctx, tx, tenant, "admin", f.Actor)
		if err != nil {
			return err
		}
		login := func() error {
			return systemsession.New().SaveSession(ctx, tenant, f.Actor, sessionID, f.Username, "", "127.0.0.1", "test", 600, false)
		}
		if err := login(); err != nil {
			return err
		}
		if err := NewNoticeService().ValidateInboxStream(ctx, sessionID, version); err != nil {
			return fmt.Errorf("a live session must keep the stream open, got %v", err)
		}
		if err := NewNoticeService().ValidateInboxStream(ctx, sessionID, version-1); err == nil {
			return fmt.Errorf("a stream opened with an outdated session version must be closed")
		}
		if err := systemsession.New().RemoveStaleSession(ctx, tenant, f.Actor, sessionID); err != nil {
			return err
		}
		if err := NewNoticeService().ValidateInboxStream(ctx, sessionID, version); err == nil {
			return fmt.Errorf("a stream must be closed after logout or kick-out")
		}
		if err := login(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: f.Actor, TenantId: tenant}).Data(do.AdminUser{Status: 2}).Update(); err != nil {
			return err
		}
		if err := NewNoticeService().ValidateInboxStream(ctx, sessionID, version); err == nil {
			return fmt.Errorf("a stream must be closed after the account is disabled")
		}
		return nil
	})
}
