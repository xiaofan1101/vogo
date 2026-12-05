package system

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"vogo/internal/i18n"

	"github.com/gogf/gf/v2/frame/g"
)

// 新设备：回看期内成功登录过的设备里没有它；新地点：回看期内登录过的地区里没有它，按「国家 + 省」比较，
// 同省换城市、只解析到省都不算新地点（内网不算地点）。账号第一次登录、或之前的记录都没有设备或地点信息
// （功能上线前的记录）时不判断，避免误报。
func TestUnfamiliarLogin(t *testing.T) {
	home := LoginSighting{DeviceHash: "d-home", IP: "114.114.114.114"} // 江苏 南京
	cases := []struct {
		name                   string
		previous               []LoginSighting
		current                LoginSighting
		newDevice, newLocation bool
	}{
		{"first login", nil, home, false, false},
		{"same device and place", []LoginSighting{home}, home, false, false},
		{"new device same place", []LoginSighting{home}, LoginSighting{DeviceHash: "d-new", IP: home.IP}, true, false},
		{"another city in the same province", []LoginSighting{home}, LoginSighting{DeviceHash: "d-home", IP: "114.217.110.86"}, false, false},
		{"same province resolved only to the province", []LoginSighting{home}, LoginSighting{DeviceHash: "d-home", IP: "36.152.194.218"}, false, false},
		{"another province", []LoginSighting{home}, LoginSighting{DeviceHash: "d-home", IP: "202.96.128.86"}, false, true},
		{"another country", []LoginSighting{home}, LoginSighting{DeviceHash: "d-home", IP: "8.8.8.8"}, false, true},
		{"no device id this time", []LoginSighting{home}, LoginSighting{IP: home.IP}, false, false},
		{"unknown place this time", []LoginSighting{home}, LoginSighting{DeviceHash: "d-home", IP: "not-an-ip"}, false, false},
		{"internal network", []LoginSighting{home}, LoginSighting{DeviceHash: "d-home", IP: "192.168.1.10"}, false, false},
		{"records before the feature", []LoginSighting{{IP: "192.168.1.10"}, {}}, LoginSighting{DeviceHash: "d-x", IP: "36.112.0.1"}, false, false},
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

// 提醒内容写明是新设备还是新地点，带上时间、IP、地点、浏览器和系统，以及不是本人时该做什么；存编码，按查看人语言渲染。
func TestLoginAlertContent(t *testing.T) {
	text := LoginAlertMessage(true, true, LoginAlertDetail{Time: "2026-12-05 09:30", IP: "203.0.113.9", Location: "中国 广东省 深圳市", Browser: "Chrome", OS: "macOS"})
	render := func(lang i18n.Lang) (string, string) {
		raw, err := json.Marshal(i18n.EncodeParams(text.Params))
		if err != nil {
			t.Fatal(err)
		}
		params := i18n.DecodeParams(string(raw))
		return i18n.Text(lang, text.TitleKey, params), i18n.Text(lang, text.ContentKey, params)
	}
	title, content := render(i18n.ZhCN)
	if title != "账号在新设备、新地点登录" {
		t.Errorf("zh title = %q", title)
	}
	for _, want := range []string{"2026-12-05 09:30", "203.0.113.9", "中国 广东省 深圳市", "Chrome", "macOS", "修改密码"} {
		if !strings.Contains(content, want) {
			t.Errorf("content must contain %q: %s", want, content)
		}
	}
	title, content = render(i18n.EnUS)
	if title != "New sign-in from a new device and location" || !strings.Contains(content, "change your password") || !strings.Contains(content, "203.0.113.9") {
		t.Errorf("en = %q / %q", title, content)
	}
	if text := LoginAlertMessage(true, false, LoginAlertDetail{}); i18n.Text(i18n.EnUS, text.ContentKey, text.Params) == "" ||
		!strings.Contains(i18n.Text(i18n.EnUS, text.ContentKey, text.Params), "location Unknown") {
		t.Errorf("unknown location must render as Unknown: %s", i18n.Text(i18n.EnUS, text.ContentKey, text.Params))
	}
}
