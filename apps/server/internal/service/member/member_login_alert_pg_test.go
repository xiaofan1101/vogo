package member

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

// 会员成功登录后与后台账号相同：第一次和同设备同地点不提醒；换设备、换地点各给会员发一条系统安全提醒；登录日志记下地点。
func TestMemberLoginAlertsOnNewDeviceOrLocationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		username := fmt.Sprintf("alert_member_%d", f.Actor)
		if err := NewMemberService().Create(ctx, &model.MemberCreateInput{Username: username, Password: "Member-Alert-3!", Status: consts.StatusEnabled}); err != nil {
			return err
		}
		memberID, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{TenantId: consts.DefaultTenantId, Username: username}).Value("id")
		if err != nil {
			return err
		}
		login := func(device, ip string) error {
			at := bizctx.WithValues(ctx, bizctx.Values{ClientIP: ip, DeviceID: device})
			return recordMemberLogin(at, consts.DefaultTenantId, memberID.Int64(), username, true, true, "member.login_succeeded")
		}
		alerts := func() (int, error) {
			return dao.TenantMemberNotice.Ctx(ctx).TX(tx).Where(do.TenantMemberNotice{TenantId: consts.DefaultTenantId, SourceKind: memberNoticeSourceSystem, Title: "inbox.login_alert_title"}).
				WhereLike("target_ids::text", fmt.Sprintf("%%%d%%", memberID.Int64())).Count()
		}
		const home, other = "member-home-0123456789", "member-other-0123456789"
		for _, step := range []struct {
			device, ip string
			alerts     int
		}{
			{home, "114.114.114.114", 0},
			{home, "114.114.114.114", 0},
			{other, "114.114.114.114", 1},
			{home, "202.96.128.86", 2},
		} {
			if err := login(step.device, step.ip); err != nil {
				return err
			}
			count, err := alerts()
			if err != nil {
				return err
			}
			if count != step.alerts {
				return fmt.Errorf("after signing in with %s from %s want %d alerts, got %d", step.device, step.ip, step.alerts, count)
			}
		}
		location, err := tx.GetValue(`SELECT location FROM tenant_member_login_log WHERE tenant_id=$1 AND member_id=$2 ORDER BY created_at DESC, id DESC LIMIT 1`, consts.DefaultTenantId, memberID.Int64())
		if err != nil || location.String() != "中国 广东省 广州市" {
			return fmt.Errorf("the member login log must record the location, got %q %v", location.String(), err)
		}
		return nil
	})
}
