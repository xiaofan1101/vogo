package main

import (
	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/nosql/redis/v2"

	_ "vogo/internal/packed"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/glog"

	"vogo/internal/cmd"
	"vogo/internal/configenv"
)

func main() {
	// 设置日志输出为 JSON 格式
	glog.SetDefaultHandler(glog.HandlerJson)

	ctx := gctx.GetInitCtx()
	// 环境变量提供的密钥要在任何配置读取（数据库、Redis 连接）之前叠加上去。
	if keys := configenv.Install(g.Cfg()); len(keys) > 0 {
		g.Log().Infof(ctx, "以下配置项使用环境变量的值: %v", keys)
	}
	migrate, err := cmd.NewMigrateCommand()
	if err == nil {
		err = cmd.Main.AddCommand(migrate, cmd.NewVersionCommand())
	}
	if err != nil {
		g.Log().Fatalf(ctx, "注册 migrate、version 命令失败: %v", err)
	}
	cmd.Main.Run(ctx)
}
