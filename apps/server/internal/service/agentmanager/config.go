package agentmanager

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
)

const (
	defaultAddress        = ":8443"
	defaultReadTimeout    = 75 * time.Second
	defaultWriteTimeout   = 10 * time.Second
	defaultPingInterval   = 25 * time.Second
	defaultShutdownPeriod = 10 * time.Second
	defaultEnrollmentRate = 60
	defaultPendingLimit   = 100
	// defaultConnectionRate 是每个来源每分钟允许的长连接握手次数。一个任务 Agent 有 6 个通道，各占一条长连接；
	// 600 次允许同一出口地址后约 100 个 Agent 在一分钟内全部重连，更多 Agent 共用出口时按部署规模调大。
	defaultConnectionRate = 600
	// defaultMaxConnections 是网关同时保持的 TCP 连接数上限（含 TLS 握手中的连接），约 1600 个 Agent 的长连接；
	// 超出时新连接在内核队列里等待，不再占用文件描述符，避免拖垮同进程的管理接口。
	defaultMaxConnections = 10000
)

type Config struct {
	Enabled        bool
	Address        string
	CertFile       string
	KeyFile        string
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	PingInterval   time.Duration
	ShutdownPeriod time.Duration
	EnrollmentRate int
	PendingLimit   int
	ConnectionRate int
	MaxConnections int
}

func loadConfig(ctx context.Context) (Config, error) {
	config := Config{
		Enabled:        configBool(ctx, "agentManager.enabled", false),
		Address:        configString(ctx, "agentManager.address", defaultAddress),
		CertFile:       configString(ctx, "agentManager.tls.certFile", ""),
		KeyFile:        configString(ctx, "agentManager.tls.keyFile", ""),
		ReadTimeout:    configDuration(ctx, "agentManager.readTimeoutSeconds", defaultReadTimeout),
		WriteTimeout:   configDuration(ctx, "agentManager.writeTimeoutSeconds", defaultWriteTimeout),
		PingInterval:   configDuration(ctx, "agentManager.pingIntervalSeconds", defaultPingInterval),
		ShutdownPeriod: configDuration(ctx, "agentManager.shutdownTimeoutSeconds", defaultShutdownPeriod),
		EnrollmentRate: configInt(ctx, "agentManager.enrollment.rateLimitPerMinute", defaultEnrollmentRate),
		PendingLimit:   configInt(ctx, "agentManager.enrollment.pendingLimitPerTenant", defaultPendingLimit),
		ConnectionRate: configInt(ctx, "agentManager.connection.rateLimitPerMinute", defaultConnectionRate),
		MaxConnections: configInt(ctx, "agentManager.connection.maxConnections", defaultMaxConnections),
	}
	var err error
	if value, exists := os.LookupEnv("VOGO_AGENT_MANAGER_ENABLED"); exists {
		config.Enabled, err = strconv.ParseBool(strings.TrimSpace(value))
		if err != nil {
			return Config{}, gerror.Wrap(err, "VOGO_AGENT_MANAGER_ENABLED 必须为布尔值")
		}
	}
	overrideString(&config.Address, "VOGO_AGENT_MANAGER_ADDRESS")
	overrideString(&config.CertFile, "VOGO_AGENT_MANAGER_CERT_FILE")
	overrideString(&config.KeyFile, "VOGO_AGENT_MANAGER_KEY_FILE")
	if value, exists := os.LookupEnv("VOGO_AGENT_ENROLLMENT_RATE_LIMIT_PER_MINUTE"); exists {
		config.EnrollmentRate, err = strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return Config{}, gerror.Wrap(err, "VOGO_AGENT_ENROLLMENT_RATE_LIMIT_PER_MINUTE 必须为整数")
		}
	}
	if value, exists := os.LookupEnv("VOGO_AGENT_ENROLLMENT_PENDING_LIMIT_PER_TENANT"); exists {
		config.PendingLimit, err = strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return Config{}, gerror.Wrap(err, "VOGO_AGENT_ENROLLMENT_PENDING_LIMIT_PER_TENANT 必须为整数")
		}
	}
	if err = validateConfig(config); err != nil {
		return Config{}, err
	}
	return config, nil
}

func configBool(ctx context.Context, key string, fallback bool) bool {
	value, err := g.Cfg().Get(ctx, key, fallback)
	if err != nil {
		return fallback
	}
	return value.Bool()
}

func configString(ctx context.Context, key, fallback string) string {
	value, err := g.Cfg().Get(ctx, key, fallback)
	if err != nil {
		return fallback
	}
	return strings.TrimSpace(value.String())
}

func configDuration(ctx context.Context, key string, fallback time.Duration) time.Duration {
	value, err := g.Cfg().Get(ctx, key, int(fallback/time.Second))
	if err != nil || value.Int() <= 0 {
		return fallback
	}
	return time.Duration(value.Int()) * time.Second
}

func configInt(ctx context.Context, key string, fallback int) int {
	value, err := g.Cfg().Get(ctx, key, fallback)
	if err != nil {
		return fallback
	}
	return value.Int()
}

func overrideString(target *string, key string) {
	if value, exists := os.LookupEnv(key); exists {
		*target = strings.TrimSpace(value)
	}
}

func validateConfig(config Config) error {
	if config.EnrollmentRate < 1 || config.EnrollmentRate > 100000 {
		return gerror.New("agentManager.enrollment.rateLimitPerMinute 必须在 1 到 100000 之间")
	}
	if config.PendingLimit < 1 || config.PendingLimit > 1000000 {
		return gerror.New("agentManager.enrollment.pendingLimitPerTenant 必须在 1 到 1000000 之间")
	}
	if config.ConnectionRate < 1 || config.ConnectionRate > 1000000 {
		return gerror.New("agentManager.connection.rateLimitPerMinute 必须在 1 到 1000000 之间")
	}
	if config.MaxConnections < 1 || config.MaxConnections > 1000000 {
		return gerror.New("agentManager.connection.maxConnections 必须在 1 到 1000000 之间")
	}
	if !config.Enabled {
		return nil
	}
	if strings.TrimSpace(config.Address) == "" {
		return gerror.New("agentManager.address 不能为空")
	}
	if (strings.TrimSpace(config.CertFile) == "") != (strings.TrimSpace(config.KeyFile) == "") {
		return gerror.New("agentManager.tls.certFile 和 keyFile 必须同时配置或同时留空")
	}
	if config.PingInterval >= config.ReadTimeout {
		return gerror.New("agentManager.pingIntervalSeconds 必须小于 readTimeoutSeconds")
	}
	return nil
}
