package main

import (
	_ "vogo/internal/packed"

	"github.com/gogf/gf/v2/os/gctx"

	"vogo/internal/cmd"
)

func main() {
	cmd.Main.Run(gctx.GetInitCtx())
}
