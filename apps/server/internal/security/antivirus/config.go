// Package antivirus 用 ClamAV 的 clamd 守护进程扫描用户上传的文件。
//
// 只实现上传扫描需要的两条 clamd 命令：zINSTREAM 把文件分块发给 clamd 扫描，zPING 用于启动检查。
// 协议用标准库 net 实现，不依赖第三方客户端。配置在启动配置文件的 upload.antivirus 下。
package antivirus

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

const (
	configEnabledKey        = "upload.antivirus.enabled"
	configAddressKey        = "upload.antivirus.address"
	configTimeoutSecondsKey = "upload.antivirus.timeoutSeconds"
	configMaxSizeMbKey      = "upload.antivirus.maxSizeMb"

	// DefaultTimeoutSeconds 是单次扫描（连接、发送文件、等待结果）的默认总超时。
	DefaultTimeoutSeconds = 30
	// DefaultMaxSizeMb 与 clamd 的 StreamMaxLength 默认值 100M 一致。
	DefaultMaxSizeMb = 100
	// maxSizeMbLimit 与系统配置 upload.maxSizeMb 的最大值一致，扫描上限再大没有意义。
	maxSizeMbLimit = 5120

	unixAddressPrefix = "unix:"
	bytesPerMegabyte  = 1 << 20
)

// Config 是 upload.antivirus 的配置。
type Config struct {
	Enabled bool
	// Address 是 clamd 地址：TCP 写 host:port，unix socket 写 unix:/path/clamd.ctl。
	Address string
	// Timeout 是单次扫描的总超时，包括连接、发送文件和等待结果。
	Timeout time.Duration
	// MaxBytes 是能扫描的最大文件，应与 clamd 的 StreamMaxLength 相同；更大的文件不扫描，直接拒绝上传。
	MaxBytes int64
}

// LoadConfig 读取 upload.antivirus 配置。未启用时不校验其他项；启用时地址、超时和大小上限必须有效。
func LoadConfig(ctx context.Context) (Config, error) {
	cfg := g.Cfg()
	enabled := cfg.MustGet(ctx, configEnabledKey, false).Bool()
	if !enabled {
		return Config{}, nil
	}
	timeoutSeconds := cfg.MustGet(ctx, configTimeoutSecondsKey, DefaultTimeoutSeconds).Int64()
	if timeoutSeconds <= 0 {
		return Config{}, fmt.Errorf("%s 必须大于 0", configTimeoutSecondsKey)
	}
	maxSizeMb := cfg.MustGet(ctx, configMaxSizeMbKey, DefaultMaxSizeMb).Int64()
	if maxSizeMb <= 0 || maxSizeMb > maxSizeMbLimit {
		return Config{}, fmt.Errorf("%s 必须在 1 到 %d 之间", configMaxSizeMbKey, maxSizeMbLimit)
	}
	address := strings.TrimSpace(cfg.MustGet(ctx, configAddressKey).String())
	if _, _, err := parseAddress(address); err != nil {
		return Config{}, err
	}
	return Config{
		Enabled:  true,
		Address:  address,
		Timeout:  time.Duration(timeoutSeconds) * time.Second,
		MaxBytes: maxSizeMb * bytesPerMegabyte,
	}, nil
}

// parseAddress 把配置的地址拆成 net.Dial 用的网络类型和目标。
func parseAddress(address string) (network, target string, err error) {
	address = strings.TrimSpace(address)
	if path, ok := strings.CutPrefix(address, unixAddressPrefix); ok {
		path = strings.TrimSpace(path)
		if path == "" {
			return "", "", fmt.Errorf("%s 的 unix socket 路径不能为空", configAddressKey)
		}
		return "unix", path, nil
	}
	host, port, splitErr := net.SplitHostPort(address)
	if splitErr != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return "", "", fmt.Errorf("%s 必须是 host:port 或 unix:/path/clamd.ctl", configAddressKey)
	}
	return "tcp", address, nil
}
