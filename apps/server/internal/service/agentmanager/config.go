package agentmanager

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	systemconfig "vogo/internal/service/system/config"
)

const defaultAddress = ":8443"

// Config 是配置文件里的 Agent 网关启动项：是否启用、监听地址和文件证书。
// 其余运行参数由平台在后台「系统配置」里设置，用时读当前值，见下面的读取函数。
type Config struct {
	Enabled  bool
	Address  string
	CertFile string
	KeyFile  string
}

func loadConfig(ctx context.Context) (Config, error) {
	config := Config{
		Enabled:  configBool(ctx, "agentManager.enabled", false),
		Address:  configString(ctx, "agentManager.address", defaultAddress),
		CertFile: configString(ctx, "agentManager.tls.certFile", ""),
		KeyFile:  configString(ctx, "agentManager.tls.keyFile", ""),
	}
	if err := validateConfig(config); err != nil {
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

func validateConfig(config Config) error {
	if !config.Enabled {
		return nil
	}
	if strings.TrimSpace(config.Address) == "" {
		return gerror.New("agentManager.address 不能为空")
	}
	if (strings.TrimSpace(config.CertFile) == "") != (strings.TrimSpace(config.KeyFile) == "") {
		return gerror.New("agentManager.tls.certFile 和 keyFile 必须同时配置或同时留空")
	}
	return nil
}

// 下面是后台「系统配置」里的网关运行参数（只有平台能改，不填用默认值，取值范围和「心跳间隔小于读超时」在保存时校验）。
// 每次用时读当前值，改了不用重启：读写超时和心跳间隔对之后新建立的长连接生效，其余在下一次判断时生效。

// connectionTimeouts 是一条长连接建立时取定的读超时、写超时和心跳间隔。
type connectionTimeouts struct {
	read  time.Duration
	write time.Duration
	ping  time.Duration
}

func currentConnectionTimeouts() connectionTimeouts {
	// 三个值从同一份快照读：心跳间隔必须小于读超时，分开读可能赶上快照更新拿到新旧混合的值。
	seconds := systemconfig.Config().PlatformRuntimeInts(systemconfig.AgentReadTimeoutSecondsKey,
		systemconfig.AgentWriteTimeoutSecondsKey, systemconfig.AgentPingIntervalSecondsKey)
	return connectionTimeouts{
		read:  time.Duration(seconds[0]) * time.Second,
		write: time.Duration(seconds[1]) * time.Second,
		ping:  time.Duration(seconds[2]) * time.Second,
	}
}

// shutdownPeriod 是 Server 停止时等待 Agent 连接正常断开的最长时间。
func shutdownPeriod() time.Duration {
	return platformSeconds(systemconfig.AgentShutdownTimeoutSecondsKey)
}

// connectionDrainDefault 是 Server 停止时把已有连接分批断开所用的时间（用户 2026-12-12 定）：
// 停止等待默认 10 秒，5 秒断开，剩下的留给收尾。
const connectionDrainDefault = 5 * time.Second

// connectionDrainPeriod 返回分批断开所用的时间：停止等待不到 10 秒时用它的一半，保证断开在停止等待内做完。
func connectionDrainPeriod() time.Duration {
	if shutdown := shutdownPeriod(); shutdown < 2*connectionDrainDefault {
		return shutdown / 2
	}
	return connectionDrainDefault
}

// connectionRatePerMinute 是每个来源每分钟允许的长连接握手次数。一个任务 Agent 有 6 个通道，各占一条长连接；
// 默认 600 允许同一出口地址后约 100 个 Agent 在一分钟内全部重连，更多 Agent 共用出口时按部署规模调大。
func connectionRatePerMinute() int {
	return systemconfig.Config().PlatformRuntimeInt(systemconfig.AgentConnectionRatePerMinuteKey)
}

// maxConnections 是网关同时保持的 TCP 连接数上限（含 TLS 握手中的连接），默认 10000 约是 1600 个 Agent 的长连接；
// 超出时新连接在内核队列里等待，不再占用文件描述符，避免拖垮同进程的管理接口。
func maxConnections() int {
	return systemconfig.Config().PlatformRuntimeInt(systemconfig.AgentMaxConnectionsKey)
}

// enrollmentRatePerMinute 是每个来源每分钟允许的接入请求（首次接入、带票据接入、证书续期）次数。
func enrollmentRatePerMinute() int {
	return systemconfig.Config().PlatformRuntimeInt(systemconfig.AgentEnrollmentRatePerMinuteKey)
}

// pendingEnrollmentLimit 是每个租户最多保留的待审批节点数。
func pendingEnrollmentLimit() int {
	return systemconfig.Config().PlatformRuntimeInt(systemconfig.AgentPendingLimitPerTenantKey)
}

func platformSeconds(key string) time.Duration {
	return time.Duration(systemconfig.Config().PlatformRuntimeInt(key)) * time.Second
}
