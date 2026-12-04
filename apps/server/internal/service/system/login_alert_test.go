package system

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

// 新设备：回看期内成功登录过的设备里没有它；新地点：回看期内登录过的地点里没有它（内网不算地点）。
// 账号第一次登录、或之前的记录都没有设备或地点信息（功能上线前的记录）时不判断，避免误报。
func TestUnfamiliarLogin(t *testing.T) {
	home := LoginSighting{DeviceHash: "d-home", Location: "中国 江苏省 南京市"}
	cases := []struct {
		name                   string
		previous               []LoginSighting
		current                LoginSighting
		newDevice, newLocation bool
	}{
		{"first login", nil, home, false, false},
		{"same device and place", []LoginSighting{home}, home, false, false},
		{"new device same place", []LoginSighting{home}, LoginSighting{DeviceHash: "d-new", Location: home.Location}, true, false},
		{"same device new place", []LoginSighting{home}, LoginSighting{DeviceHash: "d-home", Location: "中国 广东省 深圳市"}, false, true},
		{"no device id this time", []LoginSighting{home}, LoginSighting{Location: home.Location}, false, false},
		{"unknown place this time", []LoginSighting{home}, LoginSighting{DeviceHash: "d-home"}, false, false},
		{"internal network", []LoginSighting{home}, LoginSighting{DeviceHash: "d-home", Location: "内网"}, false, false},
		{"records before the feature", []LoginSighting{{}, {}}, LoginSighting{DeviceHash: "d-x", Location: "中国 北京市"}, false, false},
	}
	for _, c := range cases {
		newDevice, newLocation := UnfamiliarLogin(c.previous, c.current)
		if newDevice != c.newDevice || newLocation != c.newLocation {
			t.Errorf("%s: got device=%v location=%v, want %v %v", c.name, newDevice, newLocation, c.newDevice, c.newLocation)
		}
	}
}

// deleteLoginAlertNotices 删除测试账号收到的异常登录提醒；测试结束时硬删账号的用例要一并删掉，否则留下孤儿收件记录。
func deleteLoginAlertNotices(ctx context.Context, tenantID string, userID int64) error {
	if _, err := g.DB().Exec(ctx, `DELETE FROM shared.admin_notice n USING shared.admin_notice_recipient r
		WHERE r.tenant_id=n.tenant_id AND r.notice_id=n.id AND r.tenant_id=$1 AND r.user_id=$2 AND n.source_key LIKE 'login-alert:%'`, tenantID, userID); err != nil {
		return err
	}
	_, err := g.DB().Exec(ctx, `DELETE FROM shared.admin_notice_recipient r WHERE r.tenant_id=$1 AND r.user_id=$2
		AND NOT EXISTS (SELECT 1 FROM shared.admin_notice n WHERE n.tenant_id=r.tenant_id AND n.id=r.notice_id)`, tenantID, userID)
	return err
}

// 提醒内容写明是新设备还是新地点，带上时间、IP、地点、浏览器和系统，以及不是本人时该做什么。
func TestLoginAlertContent(t *testing.T) {
	title, content := LoginAlertMessage(true, true, LoginAlertDetail{Time: "2026-12-05 09:30", IP: "203.0.113.9", Location: "中国 广东省 深圳市", Browser: "Chrome", OS: "macOS"})
	for _, want := range []string{"新设备", "新地点"} {
		if !strings.Contains(title+content, want) {
			t.Errorf("message must mention %s: %s %s", want, title, content)
		}
	}
	for _, want := range []string{"2026-12-05 09:30", "203.0.113.9", "中国 广东省 深圳市", "Chrome", "macOS", "修改密码"} {
		if !strings.Contains(content, want) {
			t.Errorf("content must contain %q: %s", want, content)
		}
	}
}
