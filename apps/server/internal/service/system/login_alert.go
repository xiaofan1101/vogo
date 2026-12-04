package system

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"vogo/internal/security/iplocation"
)

// LoginAlertLookback 是判断新设备、新地点时回看的时长：这段时间内成功登录过的设备和地点都算见过。
// 90 天在登录日志默认保留期（180 天）以内；租户把登录日志保留期改得更短时，回看范围随之变短，提醒会变多。
const LoginAlertLookback = 90 * 24 * time.Hour

// loginAlertHistoryLimit 是回看时最多读取的成功登录记录数，频繁登录的账号也只读最近这些。
const loginAlertHistoryLimit = 500

// LoginSighting 是一次成功登录留下的设备标识哈希和 IP；新地点按 IP 重新解析出的国家和省比较。
type LoginSighting struct {
	DeviceHash string `json:"device_hash"`
	IP         string `json:"ip"`
}

// LoginAlertDetail 是提醒里展示的这次登录的信息。
type LoginAlertDetail struct {
	Time     string
	IP       string
	Location string
	Browser  string
	OS       string
}

// LoginDeviceHash 返回设备标识的哈希；没有设备标识时返回空串。登录日志只存哈希，不存浏览器里的原值。
func LoginDeviceHash(deviceID string) string {
	if deviceID == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("vogo:login-device:v1\x00" + deviceID))
	return hex.EncodeToString(sum[:])
}

// UnfamiliarLogin 判断这次成功登录是否来自新设备、新地点。previous 是回看期内之前的成功登录（不含这次）。
// 新地点按「国家 + 省」比较（iplocation.Region.SameArea）：同省换城市、同一个地方有时只解析到省都不算，
// 避免 IP 归属地精度不一致造成误报；代价是同省内换城市不提醒。
// 之前的记录里一条设备（或可解析的地点）都没有时不判断该项：账号第一次登录、或只有功能上线前的记录，都没有可比的基准。
// 这次取不到设备标识、地点是内网或查不到时，也不判断该项。
func UnfamiliarLogin(previous []LoginSighting, current LoginSighting) (newDevice, newLocation bool) {
	devices := make(map[string]struct{}, len(previous))
	regions := make([]iplocation.Region, 0, len(previous))
	seenIPs := make(map[string]struct{}, len(previous))
	for _, sighting := range previous {
		if sighting.DeviceHash != "" {
			devices[sighting.DeviceHash] = struct{}{}
		}
		if _, done := seenIPs[sighting.IP]; done {
			continue
		}
		seenIPs[sighting.IP] = struct{}{}
		if region := iplocation.LookupRegion(sighting.IP); region.Known() {
			regions = append(regions, region)
		}
	}
	if current.DeviceHash != "" && len(devices) > 0 {
		_, seen := devices[current.DeviceHash]
		newDevice = !seen
	}
	if region := iplocation.LookupRegion(current.IP); region.Known() && len(regions) > 0 {
		newLocation = !slices.ContainsFunc(regions, region.SameArea)
	}
	return newDevice, newLocation
}

// LoginAlertMessage 返回异常登录提醒的标题和正文，后台账号和会员共用。
func LoginAlertMessage(newDevice, newLocation bool, detail LoginAlertDetail) (string, string) {
	reasons := make([]string, 0, 2)
	if newDevice {
		reasons = append(reasons, "新设备")
	}
	if newLocation {
		reasons = append(reasons, "新地点")
	}
	reason := strings.Join(reasons, "、")
	location := detail.Location
	if location == "" {
		location = "未知"
	}
	content := fmt.Sprintf("您的账号刚刚在%s登录：时间 %s，IP %s，地点 %s，浏览器 %s，系统 %s。如果是您本人操作，可以忽略这条提醒；如果不是，请立即修改密码，并退出其他已登录的会话。",
		reason, detail.Time, detail.IP, location, detail.Browser, detail.OS)
	return "账号在" + reason + "登录", content
}
