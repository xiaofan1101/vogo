package auditlog

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/test/bizfixture"
)

// 后台账号成功登录后：第一次和同设备同地点不提醒；换设备、换地点各发一条站内消息；登录日志填上地点。
func TestAdminLoginAlertsOnNewDeviceOrLocationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		login := func(device, ip string) error {
			at := bizctx.WithValues(ctx, bizctx.Values{ClientIP: ip, DeviceID: device, UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X) Chrome/120.0"})
			return NewLoginLogService().Record(at, consts.DefaultTenantId, f.Actor, "alert-test", true, "auth.login_succeeded")
		}
		alerts := func() ([]string, error) {
			// 提醒存编码和参数，按中文读出后再核对原因。
			rows, err := tx.GetAll(`SELECT n.title, n.text_params::text AS text_params FROM admin_notice n JOIN admin_notice_recipient r ON r.tenant_id=n.tenant_id AND r.notice_id=n.id
				WHERE r.tenant_id=$1 AND r.user_id=$2 AND n.title='inbox.login_alert_title' ORDER BY n.created_at, n.id`, consts.DefaultTenantId, f.Actor)
			titles := make([]string, 0, len(rows))
			for _, row := range rows {
				titles = append(titles, i18n.Text(i18n.ZhCN, row["title"].String(), i18n.DecodeParams(row["text_params"].String())))
			}
			return titles, err
		}
		const home, other = "device-home-0123456789", "device-other-0123456789"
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
			titles, err := alerts()
			if err != nil {
				return err
			}
			if len(titles) != step.alerts {
				return fmt.Errorf("after signing in with %s from %s want %d alerts, got %v", step.device, step.ip, step.alerts, titles)
			}
		}
		titles, _ := alerts()
		if !strings.Contains(titles[0], "新设备") || !strings.Contains(titles[1], "新地点") {
			return fmt.Errorf("alerts must name the reason, got %v", titles)
		}
		location, err := tx.GetValue(`SELECT location FROM sys_login_log WHERE tenant_id=$1 AND user_id=$2 ORDER BY login_time DESC, id DESC LIMIT 1`, consts.DefaultTenantId, f.Actor)
		if err != nil || location.String() != "中国 广东省 广州市" {
			return fmt.Errorf("the login log must record the location, got %q %v", location.String(), err)
		}
		return nil
	})
}
