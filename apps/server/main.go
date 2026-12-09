package main

import (
	"strings"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/nosql/redis/v2"

	"vogo/internal/library/safelog"
	_ "vogo/internal/packed"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/glog"

	"vogo/internal/cmd"
	"vogo/internal/library/configenv"
	"vogo/internal/library/datadir"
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
	// 日志默认写到数据目录的 logs/；GoFrame 配置里 logger.path 另外指定时按配置。
	if strings.TrimSpace(g.Cfg().MustGet(ctx, "logger.path").String()) == "" {
		// 先由 datadir 建目录（权限 700），不让 GoFrame 按默认权限建出数据目录。
		logDir, err := datadir.Ensure(datadir.Logs)
		if err == nil {
			err = g.Log().SetPath(logDir)
		}
		if err != nil {
			g.Log().Fatalf(ctx, "设置日志目录失败 error=%s", safelog.DiagnosticError(err))
		}
	}
	if err := cmd.Main.AddCommand(cmd.NewVersionCommand()); err != nil {
		g.Log().Fatalf(ctx, "注册 version 命令失败 error=%s", safelog.DiagnosticError(err))
	}
	cmd.Main.Run(ctx)
}
