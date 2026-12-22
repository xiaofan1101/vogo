package pgtest

import (
	"context"
	"errors"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// blockedNode 是连不上的数据库地址：本机 1 号端口，连接会被立即拒绝。
func blockedNode() gdb.ConfigNode {
	return gdb.ConfigNode{
		Type: "pgsql",
		Host: "127.0.0.1",
		Port: "1",
		User: "vogo_db_tests_disabled",
		Name: "vogo_db_tests_disabled",
	}
}

// blockConfiguredDatabases 把配置文件里的每个数据库分组（至少 default）都换成连不上的地址。测试进程只能连
// VOGO_PG_INTEGRATION_DSN 指定的测试库；漏写跳过条件的测试会连接失败，不会连到配置文件里的开发库。
// GoFrame 只为还没有配置的分组读取配置文件，所以要在第一次用 g.DB() 之前调用。
func blockConfiguredDatabases() error {
	groups := map[string]struct{}{gdb.DefaultGroupName: {}}
	if value, err := g.Cfg().Get(context.Background(), "database"); err == nil && value != nil {
		for group := range value.Map() {
			groups[group] = struct{}{}
		}
	}
	for group := range groups {
		if err := gdb.SetConfigGroup(group, gdb.ConfigGroup{blockedNode()}); err != nil {
			return errors.New("block configured database group " + group + " failed")
		}
	}
	return nil
}
