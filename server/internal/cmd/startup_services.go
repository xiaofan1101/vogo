package cmd

import (
	"context"
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/utility/runmode"
)

const redisPasswordConfigKey = "redis.default.pass"

// validateRedisPasswordForMode 在生产模式下拒绝空的或仓库默认的 Redis 密码（在该环境的配置文件里填写）。
func validateRedisPasswordForMode(ctx context.Context, mode string) error {
	if !runmode.IsProduct(mode) {
		return nil
	}
	password, err := startupConfigString(ctx, redisPasswordConfigKey)
	if err != nil {
		return err
	}
	return validateServicePasswordForMode(mode, redisPasswordConfigKey, password)
}

// startupConfigString 读取启动检查要用的字符串配置项，读不到时报出配置项名。
func startupConfigString(ctx context.Context, key string) (string, error) {
	value, err := g.Cfg().Get(ctx, key, "")
	if err != nil {
		return "", gerror.Wrapf(err, "读取 %s 失败", key)
	}
	return value.String(), nil
}

// warnUnencryptedDatabaseConnections 对生产环境显式关闭 TLS 的连接记录告警，不阻止启动。
func warnUnencryptedDatabaseConnections(ctx context.Context, mode string) {
	if !runmode.IsProduct(mode) {
		return
	}
	nodes, _ := gdb.GetConfigGroup(gdb.DefaultGroupName)
	for _, node := range nodes {
		if sslDisabled(node.Extra) {
			g.Log().Warning(ctx, "database.default 的 TLS 已关闭，请确认部署网络提供等效保护")
			return
		}
	}
}

// sslDisabled 判断连接是否不加密。GoFrame 的 pgsql 驱动拼连接串时总是先写 sslmode=disable，
// extra 里的 sslmode 写在后面才会覆盖它，所以 extra 没写 sslmode 也是不加密。
func sslDisabled(extra string) bool {
	values, err := url.ParseQuery(extra)
	if err != nil {
		return false
	}
	mode := strings.TrimSpace(values.Get("sslmode"))
	return mode == "" || strings.EqualFold(mode, "disable")
}
