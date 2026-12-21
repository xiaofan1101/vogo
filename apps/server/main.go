package main

import (
	"fmt"
	"os"
	"strings"

	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/nosql/redis/v2"

	"vogo/internal/library/safelog"
	_ "vogo/internal/packed"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/glog"

	"vogo/internal/cmd"
	"vogo/internal/library/datadir"
	logforwardservice "vogo/internal/service/logforward"
)

func main() {
	ctx := gctx.GetInitCtx()
	diagnostic, err := cmd.NewEncryptionCommand()
	if err == nil {
		err = cmd.Main.AddCommand(diagnostic, cmd.NewVersionCommand())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, safelog.DiagnosticError(err))
		os.Exit(3)
	}
	if len(os.Args) > 1 && os.Args[1] == "version" {
		cmd.Main.Run(ctx)
		return
	}
	if err := cmd.LoadStartupConfig(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "config_unreadable", err.Error())
		os.Exit(3)
	}
	// 只读诊断不建立日志目录，不启动日志外发。单独返回诊断退出码。
	if len(os.Args) > 1 && os.Args[1] == "encryption" {
		value, err := cmd.Main.RunWithValueError(ctx)
		if err != nil {
			fmt.Fprintln(os.Stderr, "usage: vogo-server encryption check")
			os.Exit(3)
		}
		if code, ok := value.(int); ok {
			os.Exit(code)
		}
		return
	}

	// 运行日志按 JSON 写文件和标准输出，同时交给日志外发（启用了运行日志外发目标时才放进外发队列）。
	glog.SetDefaultHandler(logforwardservice.LogHandler)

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
	if err := cmd.Main.RunWithError(ctx); err != nil {
		fmt.Fprintln(os.Stderr, safelog.DiagnosticError(err))
		os.Exit(1)
	}
}
