package cmd

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/utility/runmode"
)

// prepareProductionConnections 在首次取连接之前配置实际使用的驱动，错误只提示字段名。
func prepareProductionConnections(data map[string]any) error {
	database, _ := data["database"].(map[string]any)
	if _, ok := database["ddl"]; ok {
		return gerror.New("生产模式禁止配置开发专用的 database.ddl")
	}
	if err := prepareProductionDatabase(database["default"]); err != nil {
		return err
	}
	redis, _ := data["redis"].(map[string]any)
	node, _ := redis["default"].(map[string]any)
	if len(node) == 0 {
		return gerror.New("生产模式必须配置 redis.default")
	}
	if _, ok := node["tls"]; !ok {
		node["tls"] = true
	}
	tls, ok := node["tls"].(bool)
	if !ok {
		return gerror.New("redis.default.tls 必须是 true 或 false")
	}
	cfg, err := gredis.ConfigFromMap(node)
	if err != nil || cfg.TLS != tls || cfg.TLSSkipVerify || strings.TrimSpace(cfg.Address) == "" {
		return gerror.New("redis.default 配置无效，请检查地址和 TLS 证书校验设置")
	}
	return nil
}

// PostgreSQL 驱动将解码后的键和值以 key=value 写入连接串。link 中的参数还会被
// GoFrame 映射回 ConfigNode，必须在首次解析 link 之前排除覆盖连接身份和目标的选项。
func productionDatabaseOptions(raw string) (url.Values, error) {
	extra, err := url.ParseQuery(raw)
	invalid := gerror.New("database.default.extra 或 link 含无效、重复或不允许的连接选项")
	if err != nil {
		return nil, invalid
	}
	for key, values := range extra {
		if len(values) != 1 || values[0] == "" || !safeConnectionField(values[0]) {
			return nil, invalid
		}
		switch key {
		case "sslmode", "sslrootcert", "sslcert", "sslkey", "sslsni", "application_name", "fallback_application_name",
			"statement_timeout", "lock_timeout", "idle_in_transaction_session_timeout":
		case "connect_timeout":
			if _, err := strconv.ParseUint(values[0], 10, 31); err != nil {
				return nil, invalid
			}
		default:
			return nil, invalid
		}
	}
	return extra, nil
}

func safeConnectionField(value string) bool {
	return !strings.ContainsAny(value, " \t\n\r\f\v'\\\x00")
}

func prepareProductionDatabase(raw any) error {
	nodes, ok := raw.([]any)
	if !ok {
		nodes = []any{raw}
	}
	group := make(gdb.ConfigGroup, len(nodes))
	for i, node := range nodes {
		if err := gconv.Struct(node, &group[i]); err != nil {
			return gerror.New("database.default 配置无效")
		}
		if _, query, ok := strings.Cut(group[i].Link, "?"); ok {
			if group[i].Extra != "" {
				return gerror.New("database.default 的额外选项只能由 link 或 extra 指定一次")
			}
			if _, err := productionDatabaseOptions(query); err != nil {
				return err
			}
		}
	}
	// 由 GoFrame 解析 link 内的账号、密码和参数。禁止回显含凭据的解析错误。
	if len(group) == 0 || gdb.SetConfig(gdb.Config{gdb.DefaultGroupName: group}) != nil {
		return gerror.New("生产模式必须配置有效的 database.default")
	}
	group = slices.Clone(group)
	for i := range group {
		node := &group[i]
		if node.Type != "pgsql" || node.Host == "" || node.Name == "" || node.User == "" {
			return gerror.New("database.default 必须配置 PostgreSQL 主机、库名和运行账号")
		}
		if err := validateServicePasswordForMode(gmode.PRODUCT, "database.default.pass", node.Pass); err != nil {
			return err
		}
		for _, field := range []string{node.Host, node.Port, node.Name, node.User, node.Namespace, node.Timezone} {
			if !safeConnectionField(field) {
				return gerror.New("database.default 连接字段格式无效")
			}
		}
		// 当前驱动把密码原样插入单引号字面量，按 lib/pq 的连接语法转义。
		if strings.ContainsRune(node.Pass, 0) {
			return gerror.New("database.default.pass 格式无效")
		}
		node.Pass = strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(node.Pass)
		extra, err := productionDatabaseOptions(node.Extra)
		if err != nil {
			return err
		}
		modes, exists := extra["sslmode"]
		if !exists {
			// GoFrame 的 PostgreSQL 驱动先写 sslmode=disable，需用 extra 明确覆盖。
			extra.Set("sslmode", "verify-full")
		} else if len(modes) != 1 || (modes[0] != "verify-full" && modes[0] != "verify-ca" && modes[0] != "require" && modes[0] != "disable") {
			return gerror.New("database.default.extra 应只指定一个有效的 sslmode")
		}
		// 只保留解析后的字段，避免首次建立连接时旧 link 的查询参数再次覆盖 TLS 设置。
		node.Link = ""
		node.Extra = extra.Encode()
	}
	if !slices.ContainsFunc(group, func(n gdb.ConfigNode) bool { return n.Role != "slave" }) {
		return gerror.New("database.default 必须包含主节点")
	}
	return gdb.SetDefaultConfigGroup(group)
}

func validateStartupSecurity(ctx context.Context) error {
	mode := gmode.Mode()
	if !runmode.IsProduct(mode) {
		return nil
	}
	if err := validateCurrentDatabaseRole(ctx, mode); err != nil {
		return err
	}
	config, err := gredis.ConfigFromMap(g.Cfg().MustGet(ctx, "redis.default").Map())
	if err != nil {
		return gerror.New("redis.default 配置无效")
	}
	if !config.TLS {
		g.Log().Warning(ctx, "redis.default.tls 已关闭，请确认部署网络提供等效保护")
	}
	return probeRedis(ctx, *config)
}

const startupProbeTimeout = 5 * time.Second

// GoFrame 的默认 Redis 驱动没有启用基于上下文的读写截止时间。独立探测连接使用
// 有限的连接、读写和等待时间，整次探测到期后关闭连接，不修改运行时长连接的配置。
func probeRedis(ctx context.Context, cfg gredis.Config) error {
	ctx, cancel := context.WithTimeout(ctx, startupProbeTimeout)
	defer cancel()
	failure := gerror.New("Redis 启动检查失败，请检查地址、凭据和 TLS 设置")
	deadline, _ := ctx.Deadline()
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return failure
	}
	cfg.MinIdle = 0
	for _, timeout := range []*time.Duration{&cfg.DialTimeout, &cfg.ReadTimeout, &cfg.WriteTimeout, &cfg.WaitTimeout} {
		if *timeout <= 0 || *timeout > remaining {
			*timeout = remaining
		}
	}
	client, err := gredis.New(&cfg)
	if err != nil {
		return failure
	}
	defer client.Close(context.Background())
	done := make(chan bool, 1)
	go func() {
		pong, err := client.Do(ctx, "PING")
		done <- err == nil && pong != nil && strings.EqualFold(pong.String(), "PONG")
	}()
	select {
	case ok := <-done:
		if ok && ctx.Err() == nil {
			return nil
		}
	case <-ctx.Done():
	}
	return failure
}
