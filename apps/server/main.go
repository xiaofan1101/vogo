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
	logforwardservice "vogo/internal/service/logforward"
)

func main() {
	// 运行日志按 JSON 写文件和标准输出，同时交给日志外发（启用了运行日志外发目标时才放进外发队列）。
	glog.SetDefaultHandler(logforwardservice.LogHandler)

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
