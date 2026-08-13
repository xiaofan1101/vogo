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
)

type Config struct {
	Enabled        bool
	Address        string
	CertFile       string
	KeyFile        string
	ClientCAFile   string
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	PingInterval   time.Duration
	ShutdownPeriod time.Duration
}

func loadConfig(ctx context.Context) (Config, error) {
	config := Config{
		Enabled:        configBool(ctx, "agentManager.enabled", false),
		Address:        configString(ctx, "agentManager.address", defaultAddress),
		CertFile:       configString(ctx, "agentManager.tls.certFile", ""),
		KeyFile:        configString(ctx, "agentManager.tls.keyFile", ""),
		ClientCAFile:   configString(ctx, "agentManager.tls.clientCAFile", ""),
		ReadTimeout:    configDuration(ctx, "agentManager.readTimeoutSeconds", defaultReadTimeout),
		WriteTimeout:   configDuration(ctx, "agentManager.writeTimeoutSeconds", defaultWriteTimeout),
		PingInterval:   configDuration(ctx, "agentManager.pingIntervalSeconds", defaultPingInterval),
		ShutdownPeriod: configDuration(ctx, "agentManager.shutdownTimeoutSeconds", defaultShutdownPeriod),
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
	overrideString(&config.ClientCAFile, "VOGO_AGENT_MANAGER_CLIENT_CA_FILE")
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

func overrideString(target *string, key string) {
	if value, exists := os.LookupEnv(key); exists {
		*target = strings.TrimSpace(value)
	}
}

func validateConfig(config Config) error {
	if !config.Enabled {
		return nil
	}
	if strings.TrimSpace(config.Address) == "" {
		return gerror.New("agentManager.address 不能为空")
	}
	if strings.TrimSpace(config.CertFile) == "" || strings.TrimSpace(config.KeyFile) == "" || strings.TrimSpace(config.ClientCAFile) == "" {
		return gerror.New("Agent Manager 启用时必须配置服务端证书、私钥和客户端 CA")
	}
	if config.PingInterval >= config.ReadTimeout {
		return gerror.New("agentManager.pingIntervalSeconds 必须小于 readTimeoutSeconds")
	}
	return nil
}
