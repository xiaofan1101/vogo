package main

import (
	_ "github.com/gogf/gf/contrib/drivers/pgsql/v2"
	_ "github.com/gogf/gf/contrib/nosql/redis/v2"

	_ "vogo/internal/packed"

	"github.com/gogf/gf/v2/os/gctx"
	"github.com/gogf/gf/v2/os/glog"

	"vogo/internal/cmd"
)

func main() {
	// 设置日志输出为 JSON 格式
	glog.SetDefaultHandler(glog.HandlerJson)

	cmd.Main.Run(gctx.GetInitCtx())
}
