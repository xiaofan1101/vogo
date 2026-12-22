// Package antivirus 用 ClamAV 的 clamd 守护进程扫描用户上传的文件。
//
// 只实现上传扫描需要的两条 clamd 命令：zINSTREAM 把文件分块发给 clamd 扫描，zPING 用于启动检查和保存设置前的连接测试。
// 协议用标准库 net 实现，不依赖第三方客户端。设置在后台「系统配置 → 上传配置」（平台级），由系统配置读出后经 NewConfig 校验。
package antivirus

import (
	"net"
	"strings"
	"time"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
)

const (
	// DefaultAddress 是 clamd 与服务在同一台主机时的地址（clamd 默认端口 3310）。
	DefaultAddress = "127.0.0.1:3310"
	// DefaultTimeoutSeconds 是单次扫描（连接、发送文件、等待结果）的默认总超时。
	DefaultTimeoutSeconds = 30
	// MaxTimeoutSeconds 是单次扫描超时的上限。
	MaxTimeoutSeconds = 300
	// DefaultMaxSizeMb 与 clamd 的 StreamMaxLength 默认值 100M 一致。
	DefaultMaxSizeMb = 100
	// MaxSizeMbLimit 与系统配置 upload.maxSizeMb 的最大值一致，扫描上限再大没有意义。
	MaxSizeMbLimit = 5120

	unixAddressPrefix = "unix:"
	bytesPerMegabyte  = 1 << 20
)

// Settings 是后台「系统配置 → 上传配置」里的病毒扫描设置。
type Settings struct {
	Enabled        bool
	Address        string
	TimeoutSeconds int64
	MaxSizeMb      int64
}

// DefaultSettings 返回后台没有保存过时的设置：不扫描，地址、超时和上限取默认值。
func DefaultSettings() Settings {
	return Settings{Address: DefaultAddress, TimeoutSeconds: DefaultTimeoutSeconds, MaxSizeMb: DefaultMaxSizeMb}
}

// Config 是 clamd 客户端的配置。
type Config struct {
	Enabled bool
	// Address 是 clamd 地址：TCP 写 host:port，unix socket 写 unix:/path/clamd.ctl。
	Address string
	// Timeout 是单次扫描的总超时，包括连接、发送文件和等待结果。
	Timeout time.Duration
	// MaxBytes 是能扫描的最大文件，应与 clamd 的 StreamMaxLength 相同；更大的文件不扫描，直接拒绝上传。
	MaxBytes int64
}

// NewConfig 校验设置并换成客户端配置。未开启时不校验其他项；开启时地址、超时和大小上限必须有效。
// 报错按编码创建，保存设置时原样返回给页面。
func NewConfig(settings Settings) (Config, error) {
	if !settings.Enabled {
		return Config{}, nil
	}
	if settings.TimeoutSeconds <= 0 || settings.TimeoutSeconds > MaxTimeoutSeconds {
		return Config{}, inputerror.Invalid("antivirus.timeout_out_of_range", i18n.Params{"max": MaxTimeoutSeconds})
	}
	if settings.MaxSizeMb <= 0 || settings.MaxSizeMb > MaxSizeMbLimit {
		return Config{}, inputerror.Invalid("antivirus.max_size_out_of_range", i18n.Params{"max": MaxSizeMbLimit})
	}
	address := strings.TrimSpace(settings.Address)
	if err := ValidateAddress(address); err != nil {
		return Config{}, err
	}
	return Config{
		Enabled:  true,
		Address:  address,
		Timeout:  time.Duration(settings.TimeoutSeconds) * time.Second,
		MaxBytes: settings.MaxSizeMb * bytesPerMegabyte,
	}, nil
}

// ValidateAddress 校验 clamd 地址的格式，报错按编码创建。
func ValidateAddress(address string) error {
	_, _, err := parseAddress(address)
	return err
}

// parseAddress 把配置的地址拆成 net.Dial 用的网络类型和目标。
func parseAddress(address string) (network, target string, err error) {
	address = strings.TrimSpace(address)
	if path, ok := strings.CutPrefix(address, unixAddressPrefix); ok {
		path = strings.TrimSpace(path)
		if path == "" {
			return "", "", inputerror.Invalid("antivirus.unix_socket_path_required")
		}
		return "unix", path, nil
	}
	host, port, splitErr := net.SplitHostPort(address)
	if splitErr != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return "", "", inputerror.Invalid("antivirus.address_invalid")
	}
	return "tcp", address, nil
}
