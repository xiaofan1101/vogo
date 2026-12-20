package auditlog

import (
	"encoding/json"
	"strings"
	"testing"

	"vogo/internal/library/i18n"
)

func TestLoginUserAgentIdentifiesMobileSystemsBeforeDesktopTokens(t *testing.T) {
	for _, tc := range []struct{ ua, browser, os string }{
		{"Mozilla/5.0 (Linux; Android 14) Chrome/120.0 Mobile Safari/537.36", "Chrome", "Android"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 17_1 like Mac OS X) Version/17.1 Mobile Safari/604.1", "Safari", "iOS"},
		{"Mozilla/5.0 (iPad; CPU OS 17_1 like Mac OS X) CriOS/120.0 Mobile Safari/604.1", "Chrome", "iOS"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X) Chrome/120.0 Safari/537.36 Edg/120.0", "Edge", "macOS"},
	} {
		if browser, os := ParseLoginUserAgent(tc.ua); browser != tc.browser || os != tc.os {
			t.Errorf("got %s on %s, want %s on %s", browser, os, tc.browser, tc.os)
		}
	}
}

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
