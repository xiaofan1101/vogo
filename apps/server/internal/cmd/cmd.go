package cmd

import (
	"context"

	"github.com/gogf/gf/v2/os/gcmd"

	"vogo/internal/boot"
)

var (
	Main = gcmd.Command{
		Name:  "main",
		Usage: "main",
		Brief: "Vogo 后台管理系统",
		Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {
			return boot.Run(ctx)
		},
	}
)
